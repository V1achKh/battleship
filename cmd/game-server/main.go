package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"fleet/internal/game"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	address := os.Getenv("GAME_ADDR")
	if address == "" {
		address = "127.0.0.1:8081"
	}

	roomContext, cancelRooms := context.WithCancel(context.Background())
	defer cancelRooms()
	server := &http.Server{
		Addr:              address,
		Handler:           game.NewHandler(roomContext),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serving := make(chan error, 1)
	go func() {
		log.Printf("game server listening on %s", address)
		serving <- server.ListenAndServe()
	}()
	select {
	case err := <-serving:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
