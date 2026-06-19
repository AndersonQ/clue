package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/leehinman/clue/internal/app"
	"github.com/leehinman/clue/internal/feature/files"
	"github.com/leehinman/clue/internal/feature/metrics"
	"github.com/leehinman/clue/internal/feature/pprof"
)

func main() {
	dir  := flag.String("dir", ".", "elastic-agent diagnostic directory")
	port := flag.Int("port", 8080, "HTTP port to listen on")
	flag.Parse()

	reg := &app.Registry{}
	reg.Add(metrics.New())
	reg.Add(pprof.New())
	reg.Add(files.New())

	mux := reg.Build(*dir)

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
