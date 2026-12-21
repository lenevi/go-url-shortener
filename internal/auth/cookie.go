package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

const cookieName = "user_id"

var (
	ErrMalformedCookie  = errors.New("malformed user cookie")
	ErrInvalidSignature = errors.New("invalid user cookie signature")
)

type Cookies struct {
	key []byte
}

func New(key []byte) *Cookies {
	return &Cookies{key: append([]byte(nil), key...)}
}

func (c *Cookies) Read(r *http.Request) (string, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return "", err
	}

	userID, signature, ok := strings.Cut(cookie.Value, ":")
	if !ok || userID == "" || signature == "" || strings.Contains(signature, ":") {
		return "", ErrMalformedCookie
	}

	actual, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(c.sign(userID), actual) {
		return "", ErrInvalidSignature
	}

	return userID, nil
}

func (c *Cookies) Issue(w http.ResponseWriter, r *http.Request) (string, error) {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", err
	}

	userID := hex.EncodeToString(randomID[:])
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    userID + ":" + hex.EncodeToString(c.sign(userID)),
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	return userID, nil
}

func (c *Cookies) sign(userID string) []byte {
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte(userID))
	return mac.Sum(nil)
}
