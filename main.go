// Command clue is a web-based viewer for elastic-agent diagnostic bundles.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/leehinman/clue/internal/app"
	"github.com/leehinman/clue/internal/feature/files"
	"github.com/leehinman/clue/internal/feature/logs"
	"github.com/leehinman/clue/internal/feature/metrics"
	"github.com/leehinman/clue/internal/feature/overview"
	"github.com/leehinman/clue/internal/feature/pprof"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dir := flag.String("dir", ".", "elastic-agent diagnostic directory")
	port := flag.Int("port", 8080, "HTTP port to listen on")
	tmp := flag.String("tmp", "", "parent directory for pprof cache (default: system temp); the cache itself is removed on exit")
	flag.Parse()

	m := metrics.New()
	p := pprof.New(*tmp)

	reg := &app.Registry{}
	reg.Add(overview.New(m))
	reg.Add(m)
	reg.Add(logs.New())
	reg.Add(p)
	reg.Add(files.New())

	mux := reg.Build(*dir)
	defer p.Close()

	srv := &http.Server{Addr: fmt.Sprintf(":%d", *port), Handler: mux}

	// Trigger graceful shutdown on SIGINT/SIGTERM so the pprof cache dir
	// gets removed before exit.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("listening on http://localhost:%d", *port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
