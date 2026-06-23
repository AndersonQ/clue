// Package pprof exposes the pprof profiles bundled in an elastic-agent
// diagnostic directory through the standard pprof web UI.
package pprof

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/pprof/driver"
	"github.com/google/pprof/profile"
	"github.com/leehinman/clue/internal/app"
)

// source represents one pprof data source: the agent itself or a component.
type source struct {
	ID       string   // "agent" or component ID, e.g. "cel-19e46187-..."
	Label    string   // display name
	dir      string   // absolute directory containing *.pprof.gz or *.pprof files
	Profiles []string // sorted profile names: "allocs", "goroutine", "heap", ...
}

type pprofProcess struct {
	port  int
	ready chan struct{} // closed once the server is accepting connections (or failed)
	err   error         // set before ready is closed, on startup failure
}

// Feature implements app.Feature for pprof profiles.
type Feature struct {
	sources   []source
	mu        sync.Mutex
	running   map[string]*pprofProcess // "sourceID/profile" → process
	parentDir string                   // parent directory for the per-process tmp dir; "" means system default
	tmpDir    string                   // per-process PPROF_TMPDIR, removed by Close
}

// New returns an unloaded pprof Feature. parentDir is the parent under
// which Load creates a unique pprof cache directory; if empty, the system
// default temporary directory is used. The cache directory itself is
// always removed on Close.
func New(parentDir string) *Feature {
	return &Feature{
		running:   make(map[string]*pprofProcess),
		parentDir: parentDir,
	}
}

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "pprof" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/pprof" }

// Load discovers pprof sources in the bundle: agent-level profiles at the
// bundle root plus per-component profiles under components/<id>/. It
// returns an error if no profiles are found.
func (f *Feature) Load(dir string) error {
	// Agent-level profiles sit at the bundle root.
	if profiles := scanProfiles(dir); len(profiles) > 0 {
		f.sources = append(f.sources, source{
			ID:       "agent",
			Label:    "elastic-agent",
			dir:      dir,
			Profiles: profiles,
		})
	}

	// Per-component profiles live under components/<id>/.
	compRoot := filepath.Join(dir, "components")
	entries, err := os.ReadDir(compRoot)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading components dir: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		d := filepath.Join(compRoot, e.Name())
		profiles := scanProfiles(d)
		if len(profiles) == 0 {
			continue
		}
		f.sources = append(f.sources, source{
			ID:       e.Name(),
			Label:    e.Name(),
			dir:      d,
			Profiles: profiles,
		})
	}

	if len(f.sources) == 0 {
		return fmt.Errorf("no pprof files in %s", dir)
	}

	// Redirect pprof's cache out of $HOME/pprof into a temp dir we own and
	// will remove on Close. If either step fails, log and fall back to the
	// pprof default rather than failing the feature.
	if f.parentDir != "" {
		if err := os.MkdirAll(f.parentDir, 0o700); err != nil {
			log.Printf("pprof: creating parent tmpdir %s: %v (falling back to default)", f.parentDir, err)
			f.parentDir = ""
		}
	}
	if tmp, err := os.MkdirTemp(f.parentDir, "clue-pprof-*"); err != nil {
		log.Printf("pprof: creating tmpdir: %v (falling back to default)", err)
	} else {
		f.tmpDir = tmp
		if err := os.Setenv("PPROF_TMPDIR", tmp); err != nil {
			log.Printf("pprof: setting PPROF_TMPDIR: %v", err)
		}
	}

	return nil
}

// Close removes the per-process pprof cache directory created by Load.
// It is safe to call when Load was never called or failed.
func (f *Feature) Close() {
	if f.tmpDir == "" {
		return
	}
	if err := os.RemoveAll(f.tmpDir); err != nil {
		log.Printf("pprof: removing tmpdir %s: %v", f.tmpDir, err)
	}
	f.tmpDir = ""
}

// profileSuffixes lists the recognized profile file extensions, in
// preferred order when resolving a name to an on-disk file.
var profileSuffixes = []string{".pprof.gz", ".pprof"}

// scanProfiles returns the sorted list of profile names (e.g. "heap") found
// in dir, matching either profile extension. If both compressed and
// uncompressed forms are present for the same name, the name is reported once.
func scanProfiles(dir string) []string {
	seen := make(map[string]struct{})
	for _, suffix := range profileSuffixes {
		matches, _ := filepath.Glob(filepath.Join(dir, "*"+suffix))
		for _, m := range matches {
			seen[strings.TrimSuffix(filepath.Base(m), suffix)] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// resolveProfilePath returns the on-disk path for the given profile name in
// dir, preferring a .pprof.gz file but falling back to .pprof. Returns ""
// if neither exists.
func resolveProfilePath(dir, name string) string {
	for _, suffix := range profileSuffixes {
		p := filepath.Join(dir, name+suffix)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// Nav returns the nav bar entry for the pprof feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Profiles", Prefix: "/pprof"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/pprof/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/pprof/source", Handler: http.HandlerFunc(f.handleSource)},
		{Pattern: "/pprof/view", Handler: http.HandlerFunc(f.handleView)},
	}
}

// --- templates (inner HTML only; the shared layout provides the page shell) ---

var indexTmpl = template.Must(template.New("pprof-index").Parse(
	`<h1>Performance Profiles (pprof)</h1>
<p style="color:var(--text-secondary); margin-bottom: 1.5rem;">Select a profile source to view runtime performance details (CPU, memory allocation, active goroutines, and locks). Click on any component to expand its available profile sessions.</p>

<div class="section-controls" style="margin-bottom: 1.5rem;">
  <h2>Profile Sources</h2>
  <button type="button" class="btn btn-sm toggle-all">Expand all</button>
</div>

<div style="display: flex; flex-direction: column; gap: 0.75rem;">
  {{range .}}
  {{$srcID := .ID}}
  <details class="collapsible profile-details" id="source-{{.ID}}">
    <summary>
      <span style="display: flex; align-items: center; gap: 0.5rem; font-family: var(--font-mono); font-weight: 600;">
        ⚡ {{.Label}}
      </span>
      <span class="count" style="background-color: var(--accent-light); color: var(--accent); padding: 0.15rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.75rem; font-weight: 600;">
        {{len .Profiles}} profiles available
      </span>
    </summary>
    <div class="details-content" style="padding: 1rem 1.25rem; background-color: #fafbfe;">
      <table style="margin: 0; box-shadow: none; border-radius: var(--radius); border: 1px solid var(--border); width: 100%;">
        <thead>
          <tr>
            <th>Profile Type</th>
            <th style="text-align: right;">Action</th>
          </tr>
        </thead>
        <tbody>
          {{range .Profiles}}
          <tr>
            <td>
              <a href="/pprof/view?id={{$srcID}}&amp;profile={{.}}" style="font-family: var(--font-mono); font-weight: 600; display: inline-flex; align-items: center; gap: 0.5rem;">
                <span>⏱️</span> {{.}}
              </a>
            </td>
            <td style="text-align: right;">
              <a href="/pprof/view?id={{$srcID}}&amp;profile={{.}}" class="btn btn-xs">Launch Viewer &rarr;</a>
            </td>
          </tr>
          {{end}}
        </tbody>
      </table>
    </div>
  </details>
  {{end}}
</div>`))

var sourceTmpl = template.Must(template.New("pprof-source").Parse(
	`<p><a href="/pprof/" class="back-link">&#8592; Back to Performance Profiles</a></p>
<h1>⚡ Profiles: {{.Label}}</h1>
<p style="color: var(--text-secondary); margin-bottom: 1.5rem;">Clicking a profile launches an interactive, localized Google pprof driver web session.</p>

<div class="card" style="margin-bottom: 2rem;">
  <h3 style="margin-bottom: 1rem;">Available Profile Types</h3>
  <ul style="padding-left: 0; list-style-type: none; margin: 0; display: flex; flex-direction: column; gap: 0.5rem;">
    {{range .Profiles}}
    <li style="margin: 0; padding: 0.35rem 0.5rem; border-bottom: 1px solid var(--border); display: flex; align-items: center; justify-content: space-between;">
      <div style="display: flex; align-items: center; gap: 0.5rem;">
        <span style="color: var(--text-muted); font-size: 0.9rem;">⚡</span>
        <a href="/pprof/view?id={{$.ID}}&amp;profile={{.}}" style="font-family: var(--font-mono); font-size: 0.875rem; font-weight: 600;">{{.}}</a>
      </div>
      <a href="/pprof/view?id={{$.ID}}&amp;profile={{.}}" class="btn btn-xs">Launch Viewer &rarr;</a>
    </li>
    {{end}}
  </ul>
</div>`))

// --- handlers ---

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/pprof/" {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	if err := indexTmpl.Execute(&buf, f.sources); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}

func (f *Feature) handleSource(w http.ResponseWriter, r *http.Request) {
	src, ok := f.sourceByID(r.URL.Query().Get("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	if err := sourceTmpl.Execute(&buf, src); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}

// handleView starts a pprof web UI for the requested profile (reusing an
// existing one if still running) and redirects the browser to it.
// Concurrent requests for the same profile share a single startup attempt.
func (f *Feature) handleView(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	src, ok := f.sourceByID(q.Get("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	profileName := q.Get("profile")
	if !src.hasProfile(profileName) {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	key := src.ID + "/" + profileName

	f.mu.Lock()
	proc, exists := f.running[key]
	if !exists {
		port, err := freePort()
		if err != nil {
			f.mu.Unlock()
			http.Error(w, "no free port: "+err.Error(), http.StatusInternalServerError)
			return
		}
		profilePath := resolveProfilePath(src.dir, profileName)
		if profilePath == "" {
			f.mu.Unlock()
			http.Error(w, "profile file not found", http.StatusNotFound)
			return
		}

		proc = &pprofProcess{port: port, ready: make(chan struct{})}
		f.running[key] = proc
		f.mu.Unlock()

		// Drive the pprof server; clean up the registry entry when it exits.
		go func() {
			if err := driver.PProf(&driver.Options{
				Flagset: &pprofFlagSet{httpAddr: fmt.Sprintf("localhost:%d", port), source: profilePath},
				Fetch:   &pprofFetcher{},
				UI:      &pprofUI{},
			}); err != nil {
				log.Printf("pprof %s: %v", key, err)
			}
			f.mu.Lock()
			if f.running[key] == proc {
				delete(f.running, key)
			}
			f.mu.Unlock()
		}()

		// Signal waiters once the port is accepting connections (or on timeout).
		go func() {
			deadline := time.Now().Add(5 * time.Second)
			for !portAlive(proc.port) {
				if time.Now().After(deadline) {
					proc.err = fmt.Errorf("pprof server did not start in time")
					f.mu.Lock()
					if f.running[key] == proc {
						delete(f.running, key)
					}
					f.mu.Unlock()
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			close(proc.ready)
		}()
	} else {
		f.mu.Unlock()
	}

	// Wait for startup to complete (or context cancellation).
	// proc.ready is already closed for an established server, so this returns immediately.
	select {
	case <-proc.ready:
	case <-r.Context().Done():
		http.Error(w, "request canceled", http.StatusServiceUnavailable)
		return
	}

	if proc.err != nil {
		http.Error(w, "pprof server: "+proc.err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("http://localhost:%d", proc.port), http.StatusFound)
}

// --- pprof driver interface implementations ---

// pprofFlagSet satisfies driver.FlagSet. It injects the HTTP address flag
// and the profile path without touching os.Args.
type pprofFlagSet struct {
	httpAddr string // e.g. "localhost:12345"
	source   string // absolute path to the profile file (.pprof.gz or .pprof)
}

func (f *pprofFlagSet) Bool(name string, def bool, usage string) *bool { //nolint:revive // signature required by driver.FlagSet
	v := def
	return &v
}

func (f *pprofFlagSet) Int(name string, def int, usage string) *int { //nolint:revive // signature required by driver.FlagSet
	v := def
	return &v
}

func (f *pprofFlagSet) Float64(name string, def float64, usage string) *float64 { //nolint:revive // signature required by driver.FlagSet
	v := def
	return &v
}

func (f *pprofFlagSet) String(name string, def string, usage string) *string { //nolint:revive // signature required by driver.FlagSet
	if name == "http" {
		return &f.httpAddr
	}
	v := def
	return &v
}

func (f *pprofFlagSet) StringList(name string, def string, usage string) *[]*string { //nolint:revive // signature required by driver.FlagSet
	v := []*string{}
	return &v
}

func (f *pprofFlagSet) ExtraUsage() string          { return "" }
func (f *pprofFlagSet) AddExtraUsage(eu string)     {}                            //nolint:revive // signature required by driver.FlagSet
func (f *pprofFlagSet) Parse(usage func()) []string { return []string{f.source} } //nolint:revive // signature required by driver.FlagSet

// pprofFetcher satisfies driver.Fetcher by opening and parsing the profile
// file whose path was returned from Parse.
type pprofFetcher struct{}

func (pprofFetcher) Fetch(src string, duration, timeout time.Duration) (*profile.Profile, string, error) { //nolint:revive // signature required by driver.Fetcher
	f, err := os.Open(src)
	if err != nil {
		return nil, "", fmt.Errorf("opening %s: %w", src, err)
	}
	defer func() { _ = f.Close() }()
	prof, err := profile.Parse(f)
	if err != nil {
		return nil, "", fmt.Errorf("parsing %s: %w", src, err)
	}
	return prof, src, nil
}

// pprofUI satisfies driver.UI. It suppresses browser-open and logs messages
// to the clue process stderr.
type pprofUI struct{}

func (pprofUI) ReadLine(prompt string) (string, error)       { return "", io.EOF } //nolint:revive // signature required by driver.UI
func (pprofUI) Print(args ...any)                            { log.Print(args...) }
func (pprofUI) PrintErr(args ...any)                         { log.Print(args...) }
func (pprofUI) IsTerminal() bool                             { return false }
func (pprofUI) WantBrowser() bool                            { return false }
func (pprofUI) SetAutoComplete(complete func(string) string) {} //nolint:revive // signature required by driver.UI

// --- helpers ---

// freePort returns an available TCP port by briefly binding to :0.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// portAlive returns true if something is accepting TCP connections on port.
func portAlive(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("localhost:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (f *Feature) sourceByID(id string) (source, bool) {
	for _, s := range f.sources {
		if s.ID == id {
			return s, true
		}
	}
	return source{}, false
}

func (s source) hasProfile(name string) bool {
	return slices.Contains(s.Profiles, name)
}
