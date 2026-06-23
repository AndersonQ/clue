// Package files serves a browser view of the non-pprof artifacts in an
// elastic-agent diagnostic bundle.
package files

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/leehinman/clue/internal/app"
)

type fileEntry struct {
	Name    string
	RelPath string // slash-separated, relative to bundle root
}

type section struct {
	Label   string
	Entries []fileEntry
}

// Feature implements app.Feature for browsing non-pprof files in the bundle.
type Feature struct {
	dir      string
	sections []section
}

// New returns an unloaded files Feature.
func New() *Feature { return &Feature{} }

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "files" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/files" }

// Load scans the bundle directory for files to expose. It records the
// top-level files and any files found under components/<id>/, and returns
// an error if nothing is found.
func (f *Feature) Load(dir string) error {
	f.dir = dir

	// Top-level files; subdirectories (logs/, components/) are naturally skipped.
	if entries := scanFiles(dir, dir); len(entries) > 0 {
		f.sections = append(f.sections, section{Label: "elastic-agent", Entries: entries})
	}

	compRoot := filepath.Join(dir, "components")
	dirEntries, err := os.ReadDir(compRoot)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading components dir: %w", err)
	}
	for _, e := range dirEntries {
		if !e.IsDir() {
			continue
		}
		d := filepath.Join(compRoot, e.Name())
		entries := scanFiles(d, dir)
		if len(entries) == 0 {
			continue
		}
		f.sections = append(f.sections, section{Label: e.Name(), Entries: entries})
	}

	if len(f.sections) == 0 {
		return fmt.Errorf("no files found in %s", dir)
	}
	return nil
}

// scanFiles returns non-pprof.gz regular files in dir, paths relative to root.
func scanFiles(dir, root string) []fileEntry {
	entries, _ := os.ReadDir(dir)
	var result []fileEntry
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".pprof.gz") || strings.HasSuffix(name, ".pprof") {
			continue
		}
		rel, err := filepath.Rel(root, filepath.Join(dir, name))
		if err != nil {
			continue
		}
		result = append(result, fileEntry{Name: name, RelPath: filepath.ToSlash(rel)})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// Nav returns the nav bar entry for the files feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Files", Prefix: "/files"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/files/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/files/view", Handler: http.HandlerFunc(f.handleView)},
	}
}

var indexTmpl = template.Must(template.New("files-index").Parse(
	`<div class="section-controls">
  <h2>Files</h2>
  <button type="button" class="toggle-all">Expand all</button>
</div>
{{range .}}<details class="collapsible">
  <summary>{{.Label}}<span class="count">({{len .Entries}})</span></summary>
  <ul>
  {{range .Entries}}<li><a href="/files/view?path={{.RelPath | urlquery}}">{{.Name}}</a></li>
  {{end}}</ul>
</details>
{{end}}`))

type viewData struct {
	Name    string
	Content string
}

var viewTmpl = template.Must(template.New("files-view").Parse(
	`<p><a href="/files/">&#8592; back</a></p>
<h2>{{.Name}}</h2>
<pre>{{.Content}}</pre>`))

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/files/" {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	if err := indexTmpl.Execute(&buf, f.sections); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}

const maxFileSize = 2 << 20 // 2 MB

func (f *Feature) handleView(w http.ResponseWriter, r *http.Request) {
	rawPath := r.URL.Query().Get("path")
	rel := filepath.Clean(filepath.FromSlash(rawPath))
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}

	abs := filepath.Join(f.dir, rel)
	data, err := os.ReadFile(abs)
	if err != nil {
		http.Error(w, "reading file: "+err.Error(), http.StatusNotFound)
		return
	}

	content := string(data)
	if len(data) > maxFileSize {
		content = string(data[:maxFileSize]) + "\n... (truncated)"
	} else if strings.HasSuffix(rel, ".json") {
		var v any
		if jsonErr := json.Unmarshal(data, &v); jsonErr == nil {
			b, _ := json.MarshalIndent(v, "", "  ")
			content = string(b)
		}
	}

	var buf bytes.Buffer
	if err := viewTmpl.Execute(&buf, viewData{Name: filepath.Base(rel), Content: content}); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}
