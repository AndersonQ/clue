// Package logs serves a browser view of the elastic-agent log entries
// found in an elastic-agent diagnostic bundle.
package logs

import (
	"html/template"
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
	`<h1>Log Components</h1>
<p style="color:var(--text-secondary); margin-bottom: 1.5rem;">Total indexed entries: <strong>{{.Total}}</strong> across all components in the diagnostic bundle.</p>

<table>
  <thead>
    <tr>
      <th>Component ID</th>
      <th>Log Entries Count</th>
      <th style="text-align: right;">Action</th>
    </tr>
  </thead>
  <tbody>
    {{range .Entries}}
    <tr>
      <td>
        <a href="{{.URL}}" style="font-family: var(--font-mono); font-weight: 600;">{{.ID}}</a>
      </td>
      <td>
        <span class="badge" style="background-color: var(--accent-light); color: var(--accent); padding: 0.2rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.8rem; font-weight: 600; font-family: var(--font-mono);">{{.Count}}</span>
      </td>
      <td style="text-align: right;">
        <a href="{{.URL}}" class="btn btn-sm">View Logs &rarr;</a>
      </td>
    </tr>
    {{end}}
  </tbody>
</table>`))

var componentTmpl = template.Must(template.New("logs-component").Parse(
	`<p><a href="/logs/" class="back-link">&#8592; Back to Log Components</a></p>
<h1>🪵 Logs: {{.ID}}</h1>
<p style="color: var(--text-secondary); margin-bottom: 1.5rem;">Showing <strong>{{len .Entries}}</strong> log entries parsed from this component's log files.</p>

<div class="card" style="margin-bottom: 1.5rem; padding: 1rem; display: flex; flex-wrap: wrap; gap: 1rem; align-items: center; justify-content: space-between;">
  <div style="display: flex; flex-wrap: wrap; gap: 1.5rem; align-items: center;">
    <div>
      <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Filter Level</label>
      <select id="lvl-sel" class="btn btn-sm" style="height: 2.25rem; font-size: 0.85rem; padding-right: 2rem; background-color: white; border-color: var(--border);">
        <option value="">All Levels</option>
        {{range .Levels}}<option value="{{.}}">{{.}}</option>{{end}}
      </select>
    </div>
    <div>
      <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Search Log Content</label>
      <input type="text" id="search-input" placeholder="Search message, timestamps..." class="btn btn-sm" style="height: 2.25rem; font-size: 0.85rem; text-align: left; width: 320px; padding: 0 0.75rem; text-transform: none; cursor: text; box-shadow: none; background-color: white; border-color: var(--border);">
    </div>
  </div>
  <div style="text-align: right;">
    <span id="shown-count" class="badge" style="background-color: var(--accent-light); color: var(--accent); padding: 0.4rem 0.75rem; border-radius: var(--radius); font-size: 0.85rem; font-weight: 600; font-family: var(--font-mono);"></span>
  </div>
</div>

<div style="overflow-x: auto; border: 1px solid var(--border); border-radius: var(--radius-lg); box-shadow: var(--shadow-sm); background-color: var(--bg-card); margin-bottom: 2rem;">
  <table style="border: none; box-shadow: none; margin: 0; border-radius: 0;">
    <thead>
      <tr style="background-color: #f8fafc;">
        <th style="width: 220px; border-bottom: 1px solid var(--border);">Timestamp</th>
        <th style="width: 100px; border-bottom: 1px solid var(--border);">Level</th>
        <th style="border-bottom: 1px solid var(--border);">Message</th>
      </tr>
    </thead>
    <tbody id="logs-tbody">
      {{range $i, $e := .Entries}}
      <tr data-idx="{{$i}}" data-level="{{$e.Level}}" style="cursor: pointer; transition: background-color 0.1s ease;">
        <td style="white-space: nowrap; font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-secondary);">{{$e.Timestamp.Format "2006-01-02 15:04:05.000"}}</td>
        <td>
          <span class="level-badge level-{{if $e.Level}}{{$e.Level}}{{else}}info{{end}}" style="display: inline-block; font-size: 0.7rem; font-weight: 700; text-transform: uppercase; padding: 0.15rem 0.4rem; border-radius: var(--radius-sm); font-family: var(--font-sans);">
            {{if $e.Level}}{{$e.Level}}{{else}}info{{end}}
          </span>
        </td>
        <td style="font-family: var(--font-mono); font-size: 0.825rem; word-break: break-all; color: #1e293b;">{{$e.Message}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
</div>

<!-- Log Details Side Sheet -->
<div id="det" class="det-panel" style="display: none; position: fixed; top: 3.5rem; right: 0; bottom: 0; width: 480px; background-color: var(--bg-card); border-left: 2px solid var(--border); box-shadow: var(--shadow-lg); z-index: 150; flex-direction: column; overflow: hidden; transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1); transform: translateX(100%);">
  <div style="padding: 1rem 1.25rem; border-bottom: 1px solid var(--border); background-color: #f8fafc; display: flex; justify-content: space-between; align-items: center;">
    <h3 style="margin: 0; font-size: 1rem; color: var(--text-primary); display: flex; align-items: center; gap: 0.4rem;">🪵 Log Entry Details</h3>
    <div style="display: flex; gap: 0.5rem;">
      <button id="det-copy" class="btn btn-xs btn-outline">📋 Copy JSON</button>
      <button id="det-close" class="btn btn-xs" style="font-weight: bold;">&times; Close</button>
    </div>
  </div>
  <div style="padding: 1.25rem; flex: 1; overflow-y: auto; background-color: #0f172a;">
    <pre id="det-pre" style="margin: 0; height: 100%; border: none; box-shadow: none; padding: 0; background-color: transparent; font-size: 0.8rem; color: #f1f5f9;"></pre>
  </div>
</div>

<style>
/* CSS for log level badges */
.level-badge {
  text-align: center;
  min-width: 55px;
}
.level-badge.level-error, .level-badge.level-err, .level-badge.level-fatal {
  background-color: #fee2e2;
  color: #991b1b;
}
.level-badge.level-warn, .level-badge.level-warning {
  background-color: #fef3c7;
  color: #92400e;
}
.level-badge.level-info {
  background-color: #e0f2fe;
  color: #075985;
}
.level-badge.level-debug, .level-badge.level-dbg {
  background-color: #f1f5f9;
  color: #475569;
}
.level-badge.level-trace {
  background-color: #faf5ff;
  color: #6b21a8;
}

.det-panel.open {
  display: flex !important;
  transform: translateX(0) !important;
}
</style>

<script>
(function(){
  var compID = "{{.ID}}";
  var sel = document.getElementById('lvl-sel');
  var searchInput = document.getElementById('search-input');
  var rows = Array.from(document.querySelectorAll('#logs-tbody tr'));
  var countEl = document.getElementById('shown-count');
  var det = document.getElementById('det');
  var pre = document.getElementById('det-pre');
  var activeRow = null;
  var lastRawJson = "";

  function applyFilter() {
    var lvl = sel.value.toLowerCase();
    var query = searchInput.value.toLowerCase().trim();
    var visibleCount = 0;
    
    rows.forEach(function(r) {
      var rowLvl = (r.dataset.level || '').toLowerCase();
      var textContent = r.textContent.toLowerCase();
      
      var matchLvl = !lvl || rowLvl === lvl;
      var matchQuery = !query || textContent.includes(query);
      
      var show = matchLvl && matchQuery;
      r.style.display = show ? '' : 'none';
      if (show) visibleCount++;
    });
    
    countEl.textContent = visibleCount + ' of ' + rows.length + ' shown';
  }

  sel.addEventListener('change', applyFilter);
  searchInput.addEventListener('input', applyFilter);
  applyFilter();

  function openDetails(row) {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
    }
    activeRow = row;
    activeRow.style.backgroundColor = 'var(--accent-light)';
    
    pre.textContent = 'Loading details…';
    det.classList.add('open');
    
    var idx = row.dataset.idx;
    fetch('/logs/raw?id=' + encodeURIComponent(compID) + '&idx=' + idx)
      .then(function(res) { return res.text(); })
      .then(function(txt) {
        lastRawJson = txt;
        try { 
          pre.textContent = JSON.stringify(JSON.parse(txt), null, 2); 
        } catch(e) { 
          pre.textContent = txt; 
        }
      })
      .catch(function(e) { 
        pre.textContent = 'Error loading log: ' + e; 
        lastRawJson = "";
      });
  }

  function closeDetails() {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
      activeRow = null;
    }
    det.classList.remove('open');
  }

  rows.forEach(function(r) {
    r.addEventListener('click', function(e) {
      e.preventDefault();
      openDetails(r);
    });
  });

  document.getElementById('det-close').addEventListener('click', function(e) {
    e.preventDefault();
    closeDetails();
  });

  // ESC key closes the detail panel
  window.addEventListener('keydown', function(e) {
    if (e.key === 'Escape') {
      closeDetails();
    }
  });

  // Clipboard copy
  document.getElementById('det-copy').addEventListener('click', function(e) {
    e.preventDefault();
    if (!lastRawJson) return;
    
    var copyBtn = e.target;
    var originalText = copyBtn.textContent;
    
    navigator.clipboard.writeText(lastRawJson)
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
        alert('Failed to copy JSON: ' + err);
      });
  });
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
	app.Render(w, r, indexTmpl, indexData{Entries: entries, Total: total})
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
	app.Render(w, r, componentTmpl, componentPageData{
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
