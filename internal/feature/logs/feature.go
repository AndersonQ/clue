// Package logs serves a browser view of the elastic-agent log entries
// found in an elastic-agent diagnostic bundle.
package logs

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"github.com/leehinman/clue/internal/app"
)

// Feature implements app.Feature for log entries from elastic-agent logs.
type Feature struct {
	s *store
}

// New returns an unloaded logs Feature.
func New() *Feature { return &Feature{} }

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "logs" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/logs" }

// Load parses log entries from the bundle directory into the in-memory store.
func (f *Feature) Load(dir string) error {
	s, err := load(dir)
	if err != nil {
		return err
	}
	f.s = s
	return nil
}

// Nav returns the nav bar entry for the logs feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Logs", Prefix: "/logs"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/logs/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/logs/component", Handler: http.HandlerFunc(f.handleComponent)},
		{Pattern: "/logs/raw", Handler: http.HandlerFunc(f.handleRaw)},
	}
}

// --- template data types ---

type idEntry struct {
	ID    string
	Count int
	URL   string
}

type indexData struct {
	Entries []idEntry
	Total   int
}

type componentPageData struct {
	ID      string
	Entries []logEntry
	Levels  []string // distinct non-empty levels, sorted
}

// --- templates ---

var indexTmpl = template.Must(template.New("logs-index").Parse(
	`<h1>Log Components &mdash; {{.Total}} total entries</h1>
<ul>
{{range .Entries}}<li><a href="{{.URL}}">{{.ID}}</a><span class="count">({{.Count}})</span></li>
{{end}}</ul>`))

var componentTmpl = template.Must(template.New("logs-component").Parse(
	`<p><a href="/logs/">&#8592; back</a></p>
<h1>{{.ID}} &mdash; {{len .Entries}} log entries</h1>
<div style="margin-bottom:0.8em">
  <label>Level: <select id="lvl-sel">
    <option value="">all</option>
    {{range .Levels}}<option value="{{.}}">{{.}}</option>{{end}}
  </select></label>
  <span id="shown-count" style="color:#666;margin-left:1em"></span>
</div>
<table>
<tr><th>timestamp</th><th>level</th><th>message</th></tr>
{{range $i, $e := .Entries}}<tr data-idx="{{$i}}" data-level="{{$e.Level}}">
  <td style="white-space:nowrap">{{$e.Timestamp.Format "2006-01-02T15:04:05Z"}}</td>
  <td>{{$e.Level}}</td>
  <td>{{$e.Message}}</td>
</tr>{{end}}
</table>
<div id="det" style="display:none;position:sticky;bottom:0;background:#f6f8fa;border-top:2px solid #d1d5da;padding:0.8em 1em;max-height:40vh;overflow:auto">
  <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:0.4em">
    <strong>Full entry</strong>
    <a href="#" id="det-close" style="color:#0366d6">close &#x2715;</a>
  </div>
  <pre id="det-pre" style="margin:0;white-space:pre-wrap;word-break:break-all"></pre>
</div>
<script>
(function(){
  var compID = "{{.ID}}";
  var sel    = document.getElementById('lvl-sel');
  var rows   = Array.from(document.querySelectorAll('tr[data-idx]'));
  var countEl = document.getElementById('shown-count');
  var det    = document.getElementById('det');
  var pre    = document.getElementById('det-pre');
  var active = null;

  function applyFilter() {
    var lvl = sel.value;
    var n = 0;
    rows.forEach(function(r) {
      var show = !lvl || r.dataset.level === lvl;
      r.style.display = show ? '' : 'none';
      if (show) n++;
    });
    countEl.textContent = '(' + n + ' shown)';
  }
  sel.addEventListener('change', applyFilter);
  applyFilter();

  rows.forEach(function(r) {
    r.style.cursor = 'pointer';
    r.addEventListener('click', function() {
      if (active === r) { closeDet(); return; }
      active = r;
      pre.textContent = 'loading…';
      det.style.display = '';
      fetch('/logs/raw?id=' + encodeURIComponent(compID) + '&idx=' + r.dataset.idx)
        .then(function(res) { return res.text(); })
        .then(function(txt) {
          try { pre.textContent = JSON.stringify(JSON.parse(txt), null, 2); }
          catch(e) { pre.textContent = txt; }
        })
        .catch(function(e) { pre.textContent = 'error: ' + e; });
    });
  });

  document.getElementById('det-close').addEventListener('click', function(e) {
    e.preventDefault(); closeDet();
  });

  function closeDet() { det.style.display = 'none'; active = null; }
})();
</script>`))

// --- handlers ---

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/logs/" {
		http.NotFound(w, r)
		return
	}
	entries := make([]idEntry, len(f.s.ids))
	total := 0
	for i, id := range f.s.ids {
		count := len(f.s.byComponent[id])
		q := url.Values{"id": {id}}
		entries[i] = idEntry{ID: id, Count: count, URL: "/logs/component?" + q.Encode()}
		total += count
	}
	render(w, r, indexTmpl, indexData{Entries: entries, Total: total})
}

func (f *Feature) handleComponent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	entries, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	seen := make(map[string]bool)
	for _, e := range entries {
		if e.Level != "" {
			seen[e.Level] = true
		}
	}
	levels := make([]string, 0, len(seen))
	for l := range seen {
		levels = append(levels, l)
	}
	sort.Strings(levels)
	render(w, r, componentTmpl, componentPageData{
		ID:      id,
		Entries: entries,
		Levels:  levels,
	})
}

func (f *Feature) handleRaw(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	entries, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	idx, err := strconv.Atoi(r.URL.Query().Get("idx"))
	if err != nil || idx < 0 || idx >= len(entries) {
		http.Error(w, "bad idx", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(entries[idx].Raw)
}

func render(w http.ResponseWriter, r *http.Request, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		log.Printf("%s template: %v", tmpl.Name(), err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}
