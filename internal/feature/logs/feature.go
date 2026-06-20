package logs

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"net/url"

	"github.com/leehinman/clue/internal/app"
)

// Feature implements app.Feature for log entries from elastic-agent logs.
type Feature struct {
	s *store
}

func New() *Feature { return &Feature{} }

func (f *Feature) Name() string   { return "logs" }
func (f *Feature) Prefix() string { return "/logs" }

func (f *Feature) Load(dir string) error {
	s, err := load(dir)
	if err != nil {
		return err
	}
	f.s = s
	return nil
}

func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Logs", Prefix: "/logs"}
}

func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/logs/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/logs/component", Handler: http.HandlerFunc(f.handleComponent)},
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
<table>
<tr><th>timestamp</th><th>level</th><th>message</th></tr>
{{range .Entries}}<tr><td style="white-space:nowrap">{{.Timestamp.Format "2006-01-02T15:04:05Z"}}</td><td>{{.Level}}</td><td>{{.Message}}</td></tr>
{{end}}</table>`))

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
	render(w, r, componentTmpl, componentPageData{
		ID:      id,
		Entries: entries,
	})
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
