// Command swell-view-web serves Surfline surf forecasts as a web app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/kleinsmk/swell-view-web/internal/service"
	"github.com/kleinsmk/swell-view-web/internal/spots"
	"github.com/kleinsmk/swell-view-web/internal/surfline"
	"github.com/kleinsmk/swell-view-web/internal/web"
)

var version = "dev"

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	defDays, err := strconv.Atoi(envOr("SWELL_DAYS", "5"))
	if err != nil {
		log.Fatalf("SWELL_DAYS must be an integer")
	}
	addr := flag.String("addr", envOr("SWELL_ADDR", ":8080"), "listen address (env SWELL_ADDR)")
	days := flag.Int("days", defDays, "forecast days to fetch, 1-16 (env SWELL_DAYS)")
	data := flag.String("data", envOr("SWELL_DATA", spots.DefaultPath()), "path to saved spots JSON (env SWELL_DATA)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *days < 1 || *days > 16 {
		log.Fatalf("--days must be between 1 and 16")
	}

	client := surfline.New()
	client.Token = os.Getenv("SURFLINE_TOKEN")
	handler := web.NewServer(service.New(client, *days, 15*time.Minute), spots.Open(*data))

	srv := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("swell-view-web %s listening on %s (spots: %s)", version, *addr, *data)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
