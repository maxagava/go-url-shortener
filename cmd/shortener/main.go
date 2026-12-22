package main

import (
	"log"
	"net/http"
	"time"

	"go-url-shortener/internal/app"
)

const (
	addr      = "127.0.0.1:8080"
	baseURL   = "http://localhost:8080"
	cookieKey = "go-url-shortener-educational-key"
)

func main() {
	server := &http.Server{
		Addr:              addr,
		Handler:           app.New(baseURL, cookieKey),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
	}

	log.Printf("listening at %s", baseURL)
	log.Fatal(server.ListenAndServe())
}
