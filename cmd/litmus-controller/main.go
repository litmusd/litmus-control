package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"git.tryst.online/potato/litmus-controller/internal/engine"
	"git.tryst.online/potato/litmus-controller/internal/server"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := os.Getenv("LITMUS_CONTROLLER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	apiToken := os.Getenv("LITMUS_API_TOKEN")
	if apiToken == "" {
		return errors.New("set LITMUS_API_TOKEN")
	}
	dialCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	client, err := engine.Dial(dialCtx, os.Getenv("LITMUS_ENGINE_SOCKET"), os.Getenv("LITMUS_CONTROLLER_TOKEN"))
	cancel()
	if err != nil {
		return err
	}
	defer client.Close()
	srv := &http.Server{
		Addr:              addr,
		Handler:           server.NewRouter(client, apiToken),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go func() {
		log.Printf("starting litmus-controller on %s", addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-client.Done():
		return errors.New("engine connection closed")
	case <-ctx.Done():
		stop()
		client.Close() // release open event streams before waiting for HTTP shutdown
		log.Print("shutting down litmus-controller")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Print("litmus-controller stopped")
	return nil
}
