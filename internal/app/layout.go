package app

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
)

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>clue</title>
<style>
body    { font-family: monospace; padding: 0; margin: 0; }
nav     { background: #f6f8fa; border-bottom: 1px solid #d1d5da; padding: 0.5em 2em; display: flex; gap: 1.5em; align-items: center; }
nav a   { color: #0366d6; text-decoration: none; font-size: 0.95em; }
nav a.active { font-weight: bold; color: #24292e; }
main    { padding: 1em 2em; max-width: 960px; }
h1      { font-size: 1.2em; }
ul      { list-style: none; padding: 0; }
li      { margin: 0.4em 0; }
a       { color: #0366d6; text-decoration: none; }
a:hover { text-decoration: underline; }
.count  { color: #666; font-size: 0.9em; margin-left: 0.5em; }
details         { margin-top: 0.8em; }
summary         { cursor: pointer; color: #444; }
details ul      { margin-top: 0.4em; padding-left: 1.2em; }
details.collapsible > summary       { font-size: 1.05em; font-weight: bold; color: #24292e; padding: 0.2em 0; }
details.collapsible[open] > summary { margin-bottom: 0.5em; border-bottom: 1px solid #eaecef; }
.section-controls                   { display: flex; align-items: center; gap: 1em; margin-top: 1em; }
.section-controls h2                { margin: 0; }
.section-controls button            { font-family: inherit; font-size: 0.9em; cursor: pointer; padding: 0.2em 0.8em; }
table           { border-collapse: collapse; }
th { text-align: left; border-bottom: 2px solid #d1d5da; padding: 0.3em 1.5em 0.3em 0; color: #444; }
td { border-bottom: 1px solid #eaecef; padding: 0.25em 1.5em 0.25em 0; }
pre { background: #f6f8fa; padding: 1em; border-radius: 4px; font-size: 0.85em; overflow: auto; max-height: 80vh; white-space: pre-wrap; word-break: break-all; }
</style>
</head>
<body>
<nav>{{range .Nav.Items}}<a href="{{if eq .Prefix "/"}}/{{else}}{{.Prefix}}/{{end}}"{{if eq .Prefix $.Nav.Active}} class="active"{{end}}>{{.Label}}</a> {{end}}</nav>
<main>{{.Content}}</main>
<script>
// Wires up any ".toggle-all" button to expand/collapse every
// "details.collapsible" on the page, keeping the button label in sync.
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
