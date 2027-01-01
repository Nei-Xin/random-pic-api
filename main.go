package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Nei-Xin/random-pic-api/internal/randompic"
)

func main() {
	addr := flag.String("listen", envOr("RANDOM_PIC_LISTEN", ":8080"), "HTTP listen address")
	root := flag.String("root", envOr("RANDOM_PIC_ROOT", "./photos"), "parent directory of landscape and portrait")
	check := flag.Bool("healthcheck", false, "check HTTP service and gallery access, then exit")
	flag.Parse()
	if *check {
		if err := probe(*addr); err != nil {
			log.Fatal(err)
		}
		if !checkGalleries(*root) {
			log.Fatal("no readable images in either gallery")
		}
		return
	}
	checkGalleries(*root)
	if err := run(*addr, *root); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func probe(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: %s", res.Status)
	}
	return nil
}

// A deployment with only one populated gallery remains usable.
func checkGalleries(base string) bool {
	usable := false
	for _, dir := range []string{"landscape", "portrait"} {
		path := filepath.Join(base, dir)
		if err := randompic.CheckGallery(path); err != nil {
			log.Printf("gallery %s: %v", path, err)
			continue
		}
		usable = true
	}
	return usable
}

func run(addr, root string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr:              addr,
		Handler:           randompic.NewHandler(root),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	log.Printf("Random Pic API listening on %s, gallery %s", addr, root)
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
