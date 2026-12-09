package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"time"
)

func startPprof() (func(), error) {
	if os.Getenv("PPROF_ENABLED") != "true" {
		return func() {}, nil
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)

	server := &http.Server{
		Addr:              "127.0.0.1:6060",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return nil, err
	}

	go func() {
		log.Println("pprof started on 127.0.0.1:6060")

		if err := server.Serve(listener); err != nil &&
			err != http.ErrServerClosed {
			log.Printf("pprof error: %v", err)
		}
	}()

	return func() {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			2*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			server.Close()
		}

		log.Println("pprof server stopped")
	}, nil
}
