package app

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
)

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Clue &bull; Diagnostic Viewer</title>
<style>
:root {
  --bg-app: #f8fafc;
  --bg-card: #ffffff;
  --bg-nav: #ffffff;
  --text-primary: #0f172a;
  --text-secondary: #475569;
  --text-muted: #94a3b8;
  --accent: #4f46e5;
  --accent-hover: #4338ca;
  --accent-light: #f5f3ff;
  --border: #e2e8f0;
  --border-hover: #cbd5e1;
  --shadow-sm: 0 1px 2px 0 rgba(0, 0, 0, 0.05);
  --shadow: 0 4px 6px -1px rgba(0, 0, 0, 0.1), 0 2px 4px -2px rgba(0, 0, 0, 0.1);
  --shadow-lg: 0 10px 15px -3px rgba(0, 0, 0, 0.1), 0 4px 6px -4px rgba(0, 0, 0, 0.1);
  --radius-sm: 0.375rem;
  --radius: 0.5rem;
  --radius-lg: 0.75rem;
  --font-sans: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  --font-mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

* { box-sizing: border-box; }

body {
  font-family: var(--font-sans);
  background-color: var(--bg-app);
  color: var(--text-primary);
  margin: 0;
  padding: 0;
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
}

/* App Layout & Structure */
.app-container {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
}

.app-header {
  position: sticky;
  top: 0;
  z-index: 100;
  background-color: var(--bg-nav);
  border-bottom: 1px solid var(--border);
  box-shadow: var(--shadow-sm);
  padding: 0 2rem;
  height: 3.5rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.brand {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: 700;
  font-size: 1.15rem;
  color: var(--accent);
  text-decoration: none;
}

.brand-clue {
  color: var(--text-primary);
}

.nav-links {
  display: flex;
  gap: 1.5rem;
  align-items: center;
}

.nav-item {
  color: var(--text-secondary);
  text-decoration: none;
  font-size: 0.9rem;
  font-weight: 500;
  padding: 0.35rem 0.75rem;
  border-radius: var(--radius-sm);
  transition: all 0.15s ease;
}

.nav-item:hover {
  color: var(--text-primary);
  background-color: #f1f5f9;
}

.nav-item.active {
  color: var(--accent);
  background-color: var(--accent-light);
  font-weight: 600;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 1rem;
}

.app-content-wrapper {
  display: flex;
  flex: 1;
  position: relative;
  overflow: hidden;
}

.app-main {
  flex: 1;
  min-width: 0;
  padding: 2rem;
  max-width: 1200px;
  margin: 0 auto;
  width: 100%;
  transition: margin-right 0.3s ease-in-out;
}

.app-content-wrapper.scratchpad-open .app-main {
  max-width: calc(100% - 380px);
  margin-right: 380px;
  margin-left: 0;
}

/* Global Elements & Typography */
h1 {
  font-size: 1.5rem;
  font-weight: 700;
  margin-top: 0;
  margin-bottom: 1.5rem;
  color: var(--text-primary);
  letter-spacing: -0.025em;
}

h2 {
  font-size: 1.25rem;
  font-weight: 600;
  margin-top: 2rem;
  margin-bottom: 1rem;
  color: var(--text-primary);
  letter-spacing: -0.02em;
}

h3 {
  font-size: 1rem;
  font-weight: 600;
  margin-top: 0;
  margin-bottom: 0.75rem;
}

p {
  margin-top: 0;
  margin-bottom: 1rem;
  color: var(--text-secondary);
}

a {
  color: var(--accent);
  text-decoration: none;
  font-weight: 500;
  transition: color 0.15s ease;
}

a:hover {
  color: var(--accent-hover);
  text-decoration: underline;
}

/* Buttons */
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  font-family: inherit;
  font-size: 0.875rem;
  font-weight: 500;
  padding: 0.5rem 0.875rem;
  border-radius: var(--radius);
  border: 1px solid var(--border);
  background-color: #ffffff;
  color: var(--text-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
  user-select: none;
  box-shadow: var(--shadow-sm);
}

.btn:hover {
  color: var(--text-primary);
  border-color: var(--border-hover);
  background-color: #f8fafc;
}

.btn-primary {
  background-color: var(--accent);
  border-color: var(--accent);
  color: #ffffff;
}

.btn-primary:hover {
  background-color: var(--accent-hover);
  border-color: var(--accent-hover);
  color: #ffffff;
}

.btn-sm {
  font-size: 0.75rem;
  padding: 0.25rem 0.5rem;
  border-radius: var(--radius-sm);
}

.btn-xs {
  font-size: 0.7rem;
  padding: 0.15rem 0.35rem;
  border-radius: var(--radius-sm);
}

.btn-outline {
  color: var(--accent);
  border-color: var(--accent);
  background-color: transparent;
}

.btn-outline:hover {
  background-color: var(--accent-light);
  color: var(--accent-hover);
  border-color: var(--accent-hover);
}

/* Navigation Back Link */
.back-link {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.875rem;
  color: var(--text-secondary);
  margin-bottom: 1.5rem;
  text-decoration: none;
}

.back-link:hover {
  color: var(--accent);
  text-decoration: none;
}

/* Section Controls */
.section-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 1.5rem;
  margin-bottom: 1rem;
}

.section-controls h2 {
  margin: 0;
}

/* Tables */
table {
  width: 100%;
  border-collapse: collapse;
  margin: 1rem 0 2rem;
  background-color: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  overflow: hidden;
  box-shadow: var(--shadow-sm);
}

th {
  text-align: left;
  border-bottom: 2px solid var(--border);
  padding: 0.75rem 1rem;
  color: var(--text-primary);
  font-size: 0.8rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  background-color: #f8fafc;
}

td {
  border-bottom: 1px solid var(--border);
  padding: 0.65rem 1rem;
  color: var(--text-secondary);
  font-size: 0.875rem;
}

tr:last-child td {
  border-bottom: none;
}

tr:hover td {
  background-color: #f8fafc;
}

/* Pre / Code Blocks */
pre {
  background-color: #0f172a;
  color: #f1f5f9;
  padding: 1.25rem;
  border-radius: var(--radius);
  font-family: var(--font-mono);
  font-size: 0.85rem;
  line-height: 1.6;
  overflow: auto;
  max-height: 80vh;
  white-space: pre-wrap;
  word-break: break-all;
  border: 1px solid #1e293b;
  box-shadow: var(--shadow);
}

code {
  font-family: var(--font-mono);
  font-size: 0.875em;
  background-color: #e2e8f0;
  color: #0f172a;
  padding: 0.15rem 0.3rem;
  border-radius: var(--radius-sm);
}

pre code {
  background-color: transparent;
  color: inherit;
  padding: 0;
  font-size: inherit;
}

/* Lists */
ul {
  list-style: none;
  padding: 0;
  margin: 0 0 1.5rem;
}

li {
  margin: 0.5rem 0;
}

.count {
  color: var(--text-muted);
  font-size: 0.85rem;
  font-family: var(--font-mono);
  margin-left: 0.5rem;
}

/* Collapsible Details */
details {
  margin-bottom: 0.75rem;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background-color: var(--bg-card);
  box-shadow: var(--shadow-sm);
  overflow: hidden;
  transition: all 0.15s ease;
}

details[open] {
  box-shadow: var(--shadow);
}

summary {
  cursor: pointer;
  padding: 0.75rem 1rem;
  font-weight: 600;
  color: var(--text-primary);
  user-select: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  outline: none;
}

summary:hover {
  background-color: #f8fafc;
}

details.collapsible > summary {
  font-size: 0.95rem;
}

details.collapsible[open] > summary {
  border-bottom: 1px solid var(--border);
  background-color: #f8fafc;
}

details ul, details div.details-content {
  padding: 1rem;
  margin: 0;
}

details ul {
  padding-left: 2rem;
  list-style-type: disc;
}

/* Overview / Cards */
.info-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 1.5rem;
  margin-bottom: 2rem;
}

.card {
  background-color: var(--bg-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 1.25rem;
  box-shadow: var(--shadow-sm);
}

.card h3 {
  margin-top: 0;
  color: var(--text-secondary);
  font-size: 0.75rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  margin-bottom: 0.5rem;
}

.card .value {
  font-size: 1.5rem;
  font-weight: 700;
  color: var(--text-primary);
  word-break: break-all;
}

/* Scratchpad Drawer Sidebar */
.scratchpad-drawer {
  position: fixed;
  top: 3.5rem;
  right: 0;
  bottom: 0;
  width: 380px;
  background-color: var(--bg-card);
  border-left: 1px solid var(--border);
  box-shadow: var(--shadow-lg);
  z-index: 90;
  transform: translateX(100%);
  transition: transform 0.3s ease-in-out;
  display: flex;
  flex-direction: column;
}

.app-content-wrapper.scratchpad-open .scratchpad-drawer {
  transform: translateX(0);
}

.scratchpad-header {
  padding: 1rem 1.25rem;
  border-bottom: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  background-color: #f8fafc;
}

.scratchpad-header h3 {
  margin: 0;
  color: var(--text-primary);
  font-size: 1rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.scratchpad-body {
  padding: 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  flex: 1;
  overflow-y: auto;
}

.scratchpad-section-title {
  font-size: 0.8rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--text-secondary);
  margin-top: 0;
  margin-bottom: 0.5rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.scratchpad-textarea {
  width: 100%;
  height: 15rem;
  padding: 0.75rem;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  font-family: var(--font-sans);
  font-size: 0.875rem;
  resize: vertical;
  color: var(--text-primary);
  outline: none;
  background-color: #fafcfe;
  transition: all 0.15s ease;
}

.scratchpad-textarea:focus {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.15);
  background-color: #ffffff;
}

.scratchpad-pins-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.pin-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background-color: #f8fafc;
  transition: all 0.15s ease;
}

.pin-item:hover {
  border-color: var(--border-hover);
  background-color: #f1f5f9;
}

.pin-link {
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--text-primary);
  text-decoration: none;
  text-overflow: ellipsis;
  overflow: hidden;
  white-space: nowrap;
  flex: 1;
}

.pin-link:hover {
  color: var(--accent);
  text-decoration: none;
}

.pin-delete {
  color: var(--text-muted);
  background: none;
  border: none;
  cursor: pointer;
  padding: 0.15rem;
  border-radius: var(--radius-sm);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.15s ease;
}

.pin-delete:hover {
  color: #ef4444;
  background-color: #fee2e2;
}

/* Floating toggle button for scratchpad */
.scratchpad-floating-toggle {
  position: fixed;
  bottom: 2rem;
  right: 2rem;
  z-index: 80;
  width: 3.5rem;
  height: 3.5rem;
  border-radius: 50%;
  background-color: var(--accent);
  color: #ffffff;
  border: none;
  cursor: pointer;
  box-shadow: var(--shadow-lg);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 1.5rem;
  transition: all 0.2s cubic-bezier(0.4, 0, 0.2, 1);
}

.scratchpad-floating-toggle:hover {
  background-color: var(--accent-hover);
  transform: scale(1.05);
}

.app-content-wrapper.scratchpad-open .scratchpad-floating-toggle {
  transform: translateX(-380px) rotate(180deg);
}

@media (max-width: 768px) {
  .app-content-wrapper.scratchpad-open .app-main {
    max-width: 100%;
    margin-right: 0;
  }
  .scratchpad-drawer {
    width: 100%;
  }
  .app-content-wrapper.scratchpad-open .scratchpad-floating-toggle {
    transform: none;
  }
}
</style>
</head>
<body>
<div class="app-container">
  <header class="app-header">
    <a href="/" class="brand">🔍 Clue <span class="brand-clue">diagnostic</span></a>
    <nav class="nav-links">
      {{range .Nav.Items}}<a href="{{if eq .Prefix "/"}}/{{else}}{{.Prefix}}/{{end}}" class="nav-item{{if eq .Prefix $.Nav.Active}} active{{end}}">{{.Label}}</a>{{end}}
    </nav>
    <div class="header-actions">
      <button id="nav-scratchpad-toggle" class="btn btn-sm btn-outline">
        📝 Notes
      </button>
    </div>
  </header>
  
  <div id="app-content-wrapper" class="app-content-wrapper">
    <main class="app-main">
      {{.Content}}
    </main>
    
    <aside id="scratchpad-drawer" class="scratchpad-drawer">
      <div class="scratchpad-header">
        <h3>📝 Investigation Notes</h3>
        <button id="scratchpad-close-btn" class="btn btn-xs" aria-label="Close notes">&times; Close</button>
      </div>
      <div class="scratchpad-body">
        <div>
          <div class="scratchpad-section-title">Hypotheses & Logs</div>
          <textarea id="scratchpad-notes" class="scratchpad-textarea" placeholder="Jot down details, errors, patterns, or ideas here... Notes are auto-saved to your browser."></textarea>
        </div>
        
        <div>
          <div class="scratchpad-section-title">
            <span>📌 Pinned Views</span>
            <button id="pin-current-btn" class="btn btn-xs btn-outline">+ Pin Current</button>
          </div>
          <ul id="scratchpad-pins-list" class="scratchpad-pins-list">
            <!-- Loaded dynamically -->
          </ul>
        </div>
      </div>
    </aside>
    
    <button id="scratchpad-floating-toggle" class="scratchpad-floating-toggle" title="Toggle Notes">
      📝
    </button>
  </div>
</div>

<script>
// Toggle all collapsible details on a page
(function(){
  var details = Array.from(document.querySelectorAll('details.collapsible'));
  var buttons = Array.from(document.querySelectorAll('button.toggle-all'));
  if (!details.length || !buttons.length) return;
  function allOpen() { return details.every(function(d){ return d.open; }); }
  function sync() {
    var label = allOpen() ? 'Collapse all' : 'Expand all';
    buttons.forEach(function(b){ b.textContent = label; });
  }
  buttons.forEach(function(b){
    b.addEventListener('click', function() {
      var open = !allOpen();
      details.forEach(function(d){ d.open = open; });
      sync();
    });
  });
  details.forEach(function(d){ d.addEventListener('toggle', sync); });
  sync();
})();

// Investigation Scratchpad (Notes & Pinned Views)
(function(){
  var wrapper = document.getElementById('app-content-wrapper');
  var drawer = document.getElementById('scratchpad-drawer');
  var notesTextarea = document.getElementById('scratchpad-notes');
  var pinsList = document.getElementById('scratchpad-pins-list');
  var pinCurrentBtn = document.getElementById('pin-current-btn');
  
  var toggleBtns = [
    document.getElementById('nav-scratchpad-toggle'),
    document.getElementById('scratchpad-floating-toggle'),
    document.getElementById('scratchpad-close-btn')
  ];

  // Load Scratchpad open/close state
  var isScratchpadOpen = localStorage.getItem('clue_scratchpad_open') === 'true';
  setScratchpadState(isScratchpadOpen);

  function setScratchpadState(open) {
    if (open) {
      wrapper.classList.add('scratchpad-open');
    } else {
      wrapper.classList.remove('scratchpad-open');
    }
    localStorage.setItem('clue_scratchpad_open', open);
  }

  toggleBtns.forEach(function(btn) {
    if (btn) {
      btn.addEventListener('click', function(e) {
        e.preventDefault();
        var open = !wrapper.classList.contains('scratchpad-open');
        setScratchpadState(open);
      });
    }
  });

  // Notes Auto-save
  notesTextarea.value = localStorage.getItem('clue_notes') || '';
  notesTextarea.addEventListener('input', function() {
    localStorage.setItem('clue_notes', notesTextarea.value);
  });

  // Pinned Views
  function getPins() {
    try {
      return JSON.parse(localStorage.getItem('clue_pins')) || [];
    } catch (e) {
      return [];
    }
  }

  function savePins(pins) {
    localStorage.setItem('clue_pins', JSON.stringify(pins));
  }

  function getSmartTitle() {
    // Attempt to parse out a nice title for the current page
    var h1 = document.querySelector('h1');
    var h2 = document.querySelector('h2');
    var path = window.location.pathname;
    
    if (path.startsWith('/files/view')) {
      var urlParams = new URLSearchParams(window.location.search);
      var filePath = urlParams.get('path') || '';
      return '📄 File: ' + (filePath.split('/').pop() || filePath);
    }
    if (path.startsWith('/logs/component')) {
      var urlParams = new URLSearchParams(window.location.search);
      return '🪵 Logs: ' + (urlParams.get('id') || 'Component');
    }
    if (path.startsWith('/metrics/field')) {
      var urlParams = new URLSearchParams(window.location.search);
      var field = '';
      try {
        var segments = JSON.parse(urlParams.get('field'));
        field = '.' + segments.join('.');
      } catch(e) { field = urlParams.get('field') || ''; }
      return '📈 Metric: ' + field;
    }
    if (path.startsWith('/metrics/component')) {
      var urlParams = new URLSearchParams(window.location.search);
      return '📊 Component: ' + (urlParams.get('id') || 'Component');
    }
    if (path.startsWith('/pprof/view')) {
      var urlParams = new URLSearchParams(window.location.search);
      return '⚡ pprof: ' + (urlParams.get('profile') || 'profile');
    }
    
    // Look at page headings
    if (h1 && h1.textContent.trim()) {
      return h1.textContent.trim().split('—')[0].split('–')[0].trim();
    }
    if (h2 && h2.textContent.trim()) {
      return h2.textContent.trim().split('—')[0].split('–')[0].trim();
    }
    
    // Fallback to Nav Links or generic Overview
    var activeNav = document.querySelector('.nav-item.active');
    if (activeNav) return activeNav.textContent.trim();
    
    return 'Overview';
  }

  function renderPins() {
    var pins = getPins();
    pinsList.innerHTML = '';
    
    if (pins.length === 0) {
      pinsList.innerHTML = '<li style="color:var(--text-muted); font-size:0.85rem; text-align:center; padding:1rem 0;">No pinned views yet. Navigate to any view and click Pin Current to save it here.</li>';
      return;
    }
    
    pins.forEach(function(pin, idx) {
      var li = document.createElement('li');
      li.className = 'pin-item';
      
      var a = document.createElement('a');
      a.className = 'pin-link';
      a.href = pin.url;
      a.textContent = pin.title;
      a.title = pin.title;
      
      var delBtn = document.createElement('button');
      delBtn.className = 'pin-delete';
      delBtn.innerHTML = '&times;';
      delBtn.title = 'Remove pin';
      delBtn.addEventListener('click', function(e) {
        e.preventDefault();
        e.stopPropagation();
        removePin(idx);
      });
      
      li.appendChild(a);
      li.appendChild(delBtn);
      pinsList.appendChild(li);
    });
  }

  function addPin() {
    var title = getSmartTitle();
    var url = window.location.pathname + window.location.search;
    
    // Prompt to customize title (prefilled with smart title)
    var userTitle = prompt('Pin this view with title:', title);
    if (userTitle === null) return; // User canceled
    title = userTitle.trim() || title;

    var pins = getPins();
    // Avoid exact duplicate URLs
    pins = pins.filter(function(p) { return p.url !== url; });
    pins.unshift({ title: title, url: url, timestamp: new Date().toISOString() });
    savePins(pins);
    renderPins();
    
    // Open scratchpad automatically so they see the pin was added
    setScratchpadState(true);
  }

  function removePin(idx) {
    var pins = getPins();
    pins.splice(idx, 1);
    savePins(pins);
    renderPins();
  }

  if (pinCurrentBtn) {
    pinCurrentBtn.addEventListener('click', function(e) {
      e.preventDefault();
      addPin();
    });
  }

  renderPins();
})();
</script>
</body>
</html>`))

type pageData struct {
	Nav     NavData
	Content template.HTML
}

var homeTmpl = template.Must(template.New("home").Parse(
	`<h1>clue</h1>
<ul>
{{range .}}<li><a href="{{.Prefix}}/">{{.Label}}</a></li>
{{end}}</ul>`))

// Render executes tmpl with data and writes the result using RenderPage.
// It is the standard way for features to render a template into the shared layout.
func Render(w http.ResponseWriter, r *http.Request, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		log.Printf("%s template: %v", tmpl.Name(), err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	RenderPage(w, r, template.HTML(buf.String()))
}

// RenderPage writes a complete HTML page using the shared layout.
// content is the feature's inner HTML, already executed into a buffer.
func RenderPage(w http.ResponseWriter, r *http.Request, content template.HTML) {
	nav := NavFromContext(r)
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, pageData{Nav: nav, Content: content}); err != nil {
		http.Error(w, "layout render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
