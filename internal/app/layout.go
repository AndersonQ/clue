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
  height: 3.5rem;
}

.app-header-inner {
  max-width: 1200px;
  margin: 0 auto;
  width: 100%;
  padding: 0 2rem;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.brand {
  flex: 1;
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

.header-placeholder {
  flex: 1;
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

</style>
</head>
<body>
<div class="app-container">
  <header class="app-header">
    <div class="app-header-inner">
      <a href="/" class="brand">🔍 Clue <span class="brand-clue">diagnostic</span></a>
      <nav class="nav-links">
        {{range .Nav.Items}}<a href="{{if eq .Prefix "/"}}/{{else}}{{.Prefix}}/{{end}}" class="nav-item{{if eq .Prefix $.Nav.Active}} active{{end}}">{{.Label}}</a>{{end}}
      </nav>
      <div class="header-placeholder"></div>
    </div>
  </header>
  
  <div id="app-content-wrapper" class="app-content-wrapper">
    <main class="app-main">
      {{.Content}}
    </main>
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

// Make entire table rows clickable if they contain a link, while respecting standard actions
(function(){
  document.addEventListener('mouseover', function(e) {
    var row = e.target.closest('tr') || e.target.closest('li');
    if (row && !row.dataset.idx && row.querySelector('a')) {
      if (row.closest('.nav-links')) return;
      row.style.cursor = 'pointer';
    }
  });
  
  document.addEventListener('click', function(e) {
    var target = e.target;
    if (target.closest('a') || target.closest('button') || target.closest('details') || target.closest('summary') || target.closest('input') || target.closest('select') || target.closest('textarea')) {
      return;
    }
    
    var row = target.closest('tr');
    if (row) {
      if (row.dataset.idx) return;
      var link = row.querySelector('a');
      if (link) {
        link.click();
        return;
      }
    }
    
    var li = target.closest('li');
    if (li) {
      if (li.closest('.nav-links')) return;
      var link = li.querySelector('a');
      if (link) {
        link.click();
      }
    }
  });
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
