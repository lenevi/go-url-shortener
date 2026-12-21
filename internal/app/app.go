package app

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

const maxRequestBody = 64 << 10

type service struct {
	links   *storage.Memory
	cookies *auth.Cookies
	baseURL string
}

type shortenRequest struct {
	URL string `json:"url"`
}

type shortenResponse struct {
	Result string `json:"result"`
}

type userURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func New(links *storage.Memory, cookies *auth.Cookies, baseURL string) http.Handler {
	s := &service{links: links, cookies: cookies, baseURL: baseURL}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", s.shorten)
	mux.HandleFunc("GET /api/user/urls", s.userURLs)
	mux.HandleFunc("GET /{id}", s.redirect)
	return mux
}

func (s *service) shorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	var request shortenRequest
	err := decoder.Decode(&request)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if err == nil {
			err = errors.New("multiple JSON values")
		} else if err == io.EOF {
			err = nil
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "expected one JSON object with a url field", http.StatusBadRequest)
		}
		return
	}

	original, err := url.Parse(request.URL)
	if err != nil || original.Hostname() == "" || (original.Scheme != "http" && original.Scheme != "https") {
		http.Error(w, "url must be an absolute HTTP or HTTPS URL", http.StatusBadRequest)
		return
	}

	userID, err := s.cookies.Read(r)
	if err != nil {
		userID, err = s.cookies.Issue(w, r)
		if err != nil {
			serverError(w, err)
			return
		}
	}

	link, err := s.links.Save(userID, request.URL)
	if err != nil {
		serverError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, shortenResponse{Result: s.baseURL + "/" + link.ID})
}

func (s *service) redirect(w http.ResponseWriter, r *http.Request) {
	originalURL, ok := s.links.Find(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

func (s *service) userURLs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, err := s.cookies.Read(r)
	switch err {
	case nil:
	case auth.ErrMalformedCookie:
		http.Error(w, "malformed user cookie", http.StatusUnauthorized)
		return
	default:
		if _, err := s.cookies.Issue(w, r); err != nil {
			serverError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	links := s.links.UserLinks(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	result := make([]userURL, 0, len(links))
	for _, link := range links {
		result = append(result, userURL{
			ShortURL:    s.baseURL + "/" + link.ID,
			OriginalURL: link.OriginalURL,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("shortener: %v", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
