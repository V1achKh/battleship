package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"fleet/internal/gateway"
)

func main() {
	addr := envOr("WEB_ADDR", ":8080")
	handler, err := gateway.New(envOr("GAME_URL", "http://127.0.0.1:8081"), "web")
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("web server listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
