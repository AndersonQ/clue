// Command clue is a web-based viewer for elastic-agent diagnostic bundles.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/leehinman/clue/internal/app"
	"github.com/leehinman/clue/internal/feature/files"
	"github.com/leehinman/clue/internal/feature/logs"
	"github.com/leehinman/clue/internal/feature/metrics"
	"github.com/leehinman/clue/internal/feature/overview"
	"github.com/leehinman/clue/internal/feature/pprof"
)

func main() {
	dir := flag.String("dir", ".", "elastic-agent diagnostic directory")
	port := flag.Int("port", 8080, "HTTP port to listen on")
	flag.Parse()

	m := metrics.New()

	reg := &app.Registry{}
	reg.Add(overview.New(m))
	reg.Add(m)
	reg.Add(logs.New())
	reg.Add(pprof.New())
	reg.Add(files.New())

	mux := reg.Build(*dir)

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
