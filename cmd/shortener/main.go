package main

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"time"

	"shortener/internal/app"
	"shortener/internal/auth"
	"shortener/internal/storage"
)

func main() {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		log.Fatalf("generate cookie signing key: %v", err)
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           app.New(storage.New(), auth.New(key), "http://localhost:8080"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Print("listening on http://localhost:8080")
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
