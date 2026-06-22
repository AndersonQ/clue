// Package app defines the Feature contract and a Registry that mounts
// features onto an http.ServeMux with a shared navigation bar.
package app

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
)

// NavItem is the navigation entry a Feature contributes to the shared nav bar.
type NavItem struct {
	Label  string // display text, e.g. "Metrics"
	Prefix string // URL prefix this feature owns, e.g. "/metrics"
}

// NavData is passed to every handler via request context.
type NavData struct {
	Items  []NavItem
	Active string // Prefix of the currently active feature
}

// Route pairs a URL pattern with its handler.
type Route struct {
	Pattern string
	Handler http.Handler
}

// Feature is the contract for a bundle viewer.
//
// The registry calls Load once. If Load returns non-nil the feature is
// omitted from the nav bar and its routes are not registered.
// Nav and Routes are only called after a successful Load.
type Feature interface {
	Name() string          // short identifier: "metrics", "pprof"
	Prefix() string        // URL prefix owned exclusively by this feature
	Load(dir string) error // parse data from the bundle directory
	Nav() NavItem          // nav bar entry (only called after Load succeeds)
	Routes() []Route       // handlers to register (only called after Load succeeds)
}

type navContextKey struct{}

// WithNav wraps h to inject nav into the request context.
func WithNav(h http.Handler, nav NavData) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), navContextKey{}, nav)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// NavFromContext retrieves the NavData injected by the registry.
func NavFromContext(r *http.Request) NavData {
	nav, _ := r.Context().Value(navContextKey{}).(NavData)
	return nav
}

// Registry holds registered features and wires them onto an http.ServeMux.
type Registry struct {
	features []Feature
}

// Add registers a feature. Features are loaded and mounted in registration order.
func (reg *Registry) Add(f Feature) {
	reg.features = append(reg.features, f)
}

// Build calls Load on each feature against dir, skipping any that fail, then
// registers the surviving features' routes on a new mux and returns it.
func (reg *Registry) Build(dir string) *http.ServeMux {
	// Detect prefix conflicts before loading anything.
	seen := map[string]string{}
	for _, f := range reg.features {
		p := f.Prefix()
		if owner, ok := seen[p]; ok {
			panic(fmt.Sprintf("prefix %q claimed by both %q and %q", p, owner, f.Name()))
		}
		seen[p] = f.Name()
	}

	type ready struct {
		f    Feature
		item NavItem
	}
	var available []ready
	for _, f := range reg.features {
		if err := f.Load(dir); err != nil {
			log.Printf("feature %q unavailable: %v", f.Name(), err)
			continue
		}
		available = append(available, ready{f, f.Nav()})
	}

	navItems := make([]NavItem, len(available))
	for i, a := range available {
		navItems[i] = a.item
	}

	mux := http.NewServeMux()
	registeredPatterns := map[string]bool{}
	for _, a := range available {
		nav := NavData{Items: navItems, Active: a.item.Prefix}
		for _, route := range a.f.Routes() {
			mux.Handle(route.Pattern, WithNav(route.Handler, nav))
			registeredPatterns[route.Pattern] = true
		}
	}

	// Register a fallback home page only when no feature claimed "/".
	if !registeredPatterns["/"] {
		homeNav := NavData{Items: navItems, Active: ""}
		mux.Handle("/", WithNav(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			var buf bytes.Buffer
			if err := homeTmpl.Execute(&buf, navItems); err != nil {
				http.Error(w, "home render: "+err.Error(), http.StatusInternalServerError)
				return
			}
			RenderPage(w, r, template.HTML(buf.String()))
		}), homeNav))
	}

	return mux
}
