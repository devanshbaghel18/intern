package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	browserfixtures "github.com/devansh/internpilot/testdata/browser-fixtures"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4100", "listen address for local browser fixture server")
	flag.Parse()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           browserfixtures.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("InternPilot browser fixture server listening on http://%s", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("fixture server failed: %v", err)
	}
}
