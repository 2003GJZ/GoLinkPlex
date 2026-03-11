package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"GoLinkPlex/internal/app/configui"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:18080", "local UI listen address")
	flag.Parse()

	server := &http.Server{
		Addr:              *listenAddr,
		Handler:           configui.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	fmt.Printf("Go-LinkPlex config UI listening on http://%s\n", *listenAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "config ui stopped with error: %v\n", err)
		os.Exit(1)
	}
}
