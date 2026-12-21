package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"shortener/internal/app"
	"shortener/internal/auth"
	"shortener/internal/storage"
)

const baseURL = "http://localhost:8080"

type link struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func newHandler() http.Handler {
	return app.New(storage.New(), auth.New([]byte("test signing key")), baseURL)
}

func request(t *testing.T, handler http.Handler, method, path, body string, cookie *http.Cookie, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: got status %d, want %d (body: %q)", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	return rec
}

func issuedCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	result := rec.Result()
	defer result.Body.Close()
	cookies := result.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "user_id" || cookies[0].Value == "" {
		t.Fatalf("expected one user_id cookie, got %v", cookies)
	}
	return cookies[0]
}

func shorten(t *testing.T, handler http.Handler, original string, cookie *http.Cookie) (link, *httptest.ResponseRecorder) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": original})
	if err != nil {
		t.Fatal(err)
	}
	rec := request(t, handler, http.MethodPost, "/api/shorten", string(body), cookie, http.StatusCreated)
	var response struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(response.Result, baseURL+"/") || response.Result == baseURL+"/" {
		t.Fatalf("invalid short URL %q", response.Result)
	}
	return link{ShortURL: response.Result, OriginalURL: original}, rec
}

func userLinks(t *testing.T, handler http.Handler, cookie *http.Cookie) []link {
	t.Helper()
	rec := request(t, handler, http.MethodGet, "/api/user/urls", "", cookie, http.StatusOK)
	var links []link
	if err := json.Unmarshal(rec.Body.Bytes(), &links); err != nil {
		t.Fatal(err)
	}
	return links
}

func TestShortenAndRedirect(t *testing.T) {
	handler := newHandler()
	first, rec := shorten(t, handler, "https://example.com/some/long/path?q=1#section", nil)
	issuedCookie(t, rec)

	rec = request(t, handler, http.MethodGet, strings.TrimPrefix(first.ShortURL, baseURL), "", nil, http.StatusTemporaryRedirect)
	if got := rec.Header().Get("Location"); got != first.OriginalURL {
		t.Fatalf("Location = %q, want %q", got, first.OriginalURL)
	}
	request(t, handler, http.MethodGet, "/unknown", "", nil, http.StatusNotFound)
}

func TestShortenRejectsInvalidRequest(t *testing.T) {
	handler := newHandler()
	for _, body := range []string{
		`{}`,
		`{"url":7}`,
		`{"url":"https://"}`,
		`{"url":"//example.com"}`,
		`{"url":"https://example.com"} {}`,
		`{"url":`,
	} {
		request(t, handler, http.MethodPost, "/api/shorten", body, nil, http.StatusBadRequest)
	}
	request(t, handler, http.MethodPost, "/api/shorten", strings.Repeat(" ", 65537), nil, http.StatusRequestEntityTooLarge)
}

func TestUserLinksAreIsolated(t *testing.T) {
	handler := newHandler()
	first, rec := shorten(t, handler, "https://example.com/first", nil)
	alice := issuedCookie(t, rec)
	second, rec := shorten(t, handler, "https://example.com/second", alice)
	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("valid cookie was unexpectedly replaced")
	}
	third, rec := shorten(t, handler, first.OriginalURL, nil)
	bob := issuedCookie(t, rec)
	if alice.Value == bob.Value || first.ShortURL == second.ShortURL || first.ShortURL == third.ShortURL || second.ShortURL == third.ShortURL {
		t.Fatal("users or short URLs have colliding identifiers")
	}
	if got := userLinks(t, handler, alice); !reflect.DeepEqual(got, []link{first, second}) {
		t.Fatalf("first user got %+v, want %+v", got, []link{first, second})
	}
	if got := userLinks(t, handler, bob); !reflect.DeepEqual(got, []link{third}) {
		t.Fatalf("second user got %+v, want %+v", got, []link{third})
	}
}

func TestUserURLsWithNoLinks(t *testing.T) {
	handler := newHandler()
	rec := request(t, handler, http.MethodGet, "/api/user/urls", "", nil, http.StatusNoContent)
	cookie := issuedCookie(t, rec)
	rec = request(t, handler, http.MethodGet, "/api/user/urls", "", cookie, http.StatusNoContent)
	if rec.Body.Len() != 0 || rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("expected an empty response and no replacement for a valid cookie")
	}
}

func TestMalformedCookie(t *testing.T) {
	handler := newHandler()
	for _, value := range []string{"", ":abc", "invalid-format", "id:", "id:one:two"} {
		cookie := &http.Cookie{Name: "user_id", Value: value}
		request(t, handler, http.MethodGet, "/api/user/urls", "", cookie, http.StatusUnauthorized)
	}
	cookie := &http.Cookie{Name: "user_id", Value: ":abc"}
	_, rec := shorten(t, handler, "https://example.com", cookie)
	if got := issuedCookie(t, rec); got.Value == cookie.Value {
		t.Fatal("malformed cookie was not replaced")
	}
}

func TestTamperedCookie(t *testing.T) {
	handler := newHandler()
	original, rec := shorten(t, handler, "https://example.com/first", nil)
	cookie := issuedCookie(t, rec)
	suffix := "0"
	if strings.HasSuffix(cookie.Value, suffix) {
		suffix = "1"
	}
	tampered := &http.Cookie{Name: cookie.Name, Value: cookie.Value[:len(cookie.Value)-1] + suffix}

	rec = request(t, handler, http.MethodGet, "/api/user/urls", "", tampered, http.StatusNoContent)
	if got := issuedCookie(t, rec); got.Value == cookie.Value || got.Value == tampered.Value {
		t.Fatal("tampered cookie was not replaced with a new identity")
	}

	newLink, rec := shorten(t, handler, "https://example.com/second", tampered)
	replacement := issuedCookie(t, rec)
	if got := userLinks(t, handler, replacement); !reflect.DeepEqual(got, []link{newLink}) {
		t.Fatalf("replacement user got %+v, want %+v", got, []link{newLink})
	}
	if got := userLinks(t, handler, cookie); !reflect.DeepEqual(got, []link{original}) {
		t.Fatalf("original user got %+v, want %+v", got, []link{original})
	}
}
