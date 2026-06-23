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
	`<h1>Diagnostic Files</h1>
<p style="color: var(--text-secondary); margin-bottom: 1.5rem;">Explore configuration files, state files, and system descriptors included in the customer's diagnostic bundle.</p>

<div class="section-controls" style="margin-bottom: 1rem;">
  <h2>File Sections</h2>
  <button type="button" class="btn btn-sm toggle-all">Expand all</button>
</div>

<div style="margin-top: 1rem; display: flex; flex-direction: column; gap: 0.5rem;">
  {{range .}}
  <details class="collapsible" open>
    <summary>
      <span>📂 {{.Label}}</span>
      <span class="count" style="margin-left: 0.5rem; background-color: var(--accent-light); color: var(--accent); padding: 0.15rem 0.4rem; border-radius: var(--radius-sm); font-size: 0.75rem; font-weight: 600;">{{len .Entries}} files</span>
    </summary>
    <div class="details-content" style="padding: 1rem 1.25rem;">
      <ul style="list-style-type: none; padding-left: 0; display: flex; flex-direction: column; gap: 0.5rem; margin: 0;">
        {{range .Entries}}
        <li style="margin: 0; padding: 0.4rem 0.5rem; border-bottom: 1px solid var(--border); display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 0.5rem;">
          <div style="display: flex; align-items: center; gap: 0.5rem;">
            <span style="color: var(--text-muted); font-size: 0.9rem;">📄</span>
            <a href="/files/view?path={{.RelPath | urlquery}}" style="font-family: var(--font-mono); font-size: 0.875rem; font-weight: 600;">{{.Name}}</a>
          </div>
          <span style="font-size: 0.75rem; color: var(--text-muted); font-family: var(--font-mono);">{{.RelPath}}</span>
        </li>
        {{end}}
      </ul>
    </div>
  </details>
  {{end}}
</div>`))

type viewData struct {
	Name    string
	Content string
}

var viewTmpl = template.Must(template.New("files-view").Parse(
	`<p><a href="/files/" class="back-link">&#8592; Back to Diagnostic Files</a></p>

<div class="card" style="margin-bottom: 1.5rem; padding: 1.25rem; display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 1rem;">
  <div style="display: flex; align-items: center; gap: 0.75rem;">
    <span style="font-size: 1.75rem;">📄</span>
    <div>
      <h1 style="margin: 0; font-size: 1.2rem; font-family: var(--font-mono); word-break: break-all;">{{.Name}}</h1>
      <p style="margin: 0; font-size: 0.8rem; color: var(--text-secondary);">Diagnostic Bundle File</p>
    </div>
  </div>
  <button id="copy-file-btn" class="btn btn-sm btn-outline">📋 Copy File Content</button>
</div>

<div style="position: relative;">
  <pre id="file-content-pre" style="margin: 0; max-height: 80vh; overflow-y: auto;"><code>{{.Content}}</code></pre>
</div>

<script>
(function() {
  var copyBtn = document.getElementById('copy-file-btn');
  var pre = document.getElementById('file-content-pre');
  
  if (copyBtn && pre) {
    copyBtn.addEventListener('click', function(e) {
      e.preventDefault();
      var codeText = pre.textContent;
      var originalText = copyBtn.textContent;
      
      navigator.clipboard.writeText(codeText)
        .then(function() {
          copyBtn.textContent = '✅ Copied!';
          copyBtn.style.borderColor = '#10b981';
          copyBtn.style.color = '#10b981';
          setTimeout(function() {
            copyBtn.textContent = originalText;
            copyBtn.style.borderColor = '';
            copyBtn.style.color = '';
          }, 2000);
        })
        .catch(function(err) {
          alert('Failed to copy file content: ' + err);
        });
    });
  }
})();
</script>`))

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
