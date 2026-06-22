// Package metrics serves a browser view of the periodic "Non-zero metrics
// in the last 30s" snapshots found in elastic-agent diagnostic bundle logs.
package metrics

import (
	"bytes"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/go-analyze/charts"
	"github.com/leehinman/clue/internal/app"
)

// Feature implements app.Feature for metrics from elastic-agent logs.
type Feature struct {
	s *store
}

// New returns an unloaded metrics Feature.
func New() *Feature { return &Feature{} }

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "metrics" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/metrics" }

// Load extracts the periodic "Non-zero metrics in the last 30s" snapshots
// from the bundle's logs into the in-memory store.
func (f *Feature) Load(dir string) error {
	s, err := load(dir)
	if err != nil {
		return err
	}
	f.s = s
	return nil
}

// Nav returns the nav bar entry for the metrics feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Metrics", Prefix: "/metrics"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/metrics/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/metrics/component", Handler: http.HandlerFunc(f.handleComponent)},
		{Pattern: "/metrics/field", Handler: http.HandlerFunc(f.handleField)},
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
	ID           string
	Count        int
	OtherPaths   []pathEntry
	DatasetPaths []pathEntry
}

type valueCount struct {
	Value string
	Count int
}

type fieldPageData struct {
	BackURL string
	Title   string
	SVG     template.HTML
	Counts  []valueCount
}

// --- templates (inner HTML only; the shared layout provides the page shell) ---

var indexTmpl = template.Must(template.New("metrics-index").Parse(
	`<h1>Components &mdash; {{.Total}} total records</h1>
<ul>
{{range .Entries}}<li><a href="{{.URL}}">{{.ID}}</a><span class="count">({{.Count}})</span></li>
{{end}}</ul>`))

var componentTmpl = template.Must(template.New("metrics-component").Parse(
	`<p><a href="/metrics/">&#8592; back</a></p>
<h1>{{.ID}} &mdash; {{.Count}} records</h1>
<ul>
{{range .OtherPaths}}<li><a href="{{.URL}}">{{.Display}}</a></li>
{{end}}</ul>
{{if .DatasetPaths}}
<details>
<summary>.monitoring.dataset ({{len .DatasetPaths}} fields)</summary>
<ul>
{{range .DatasetPaths}}<li><a href="{{.URL}}">{{.Display}}</a></li>
{{end}}</ul>
</details>
{{end}}`))

var fieldTmpl = template.Must(template.New("metrics-field").Parse(
	`<p><a href="{{.BackURL}}">&#8592; back</a></p>
{{if .SVG}}<div>{{.SVG}}</div>
{{else}}<h1>{{.Title}}</h1>
<table>
<tr><th>value</th><th>count</th></tr>
{{range .Counts}}<tr><td>{{.Value}}</td><td>{{.Count}}</td></tr>
{{end}}</table>{{end}}`))

// --- handlers ---

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/metrics/" {
		http.NotFound(w, r)
		return
	}
	entries := make([]idEntry, len(f.s.ids))
	total := 0
	for i, id := range f.s.ids {
		count := len(f.s.byComponent[id])
		q := url.Values{"id": {id}}
		entries[i] = idEntry{ID: id, Count: count, URL: "/metrics/component?" + q.Encode()}
		total += count
	}
	render(w, r, indexTmpl, indexData{Entries: entries, Total: total})
}

func (f *Feature) handleComponent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	recs, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var otherPaths, datasetPaths []pathEntry
	for _, p := range f.s.leafPaths[id] {
		if strings.HasPrefix(p.Display, ".monitoring.dataset.") {
			datasetPaths = append(datasetPaths, p)
		} else {
			otherPaths = append(otherPaths, p)
		}
	}
	render(w, r, componentTmpl, componentPageData{
		ID:           id,
		Count:        len(recs),
		OtherPaths:   otherPaths,
		DatasetPaths: datasetPaths,
	})
}

func (f *Feature) handleField(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	recs, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var segments []string
	if err := json.Unmarshal([]byte(r.URL.Query().Get("field")), &segments); err != nil || len(segments) == 0 {
		http.Error(w, "bad field parameter", http.StatusBadRequest)
		return
	}

	title := "." + strings.Join(segments, ".")
	backURL := "/metrics/component?" + url.Values{"id": {id}}.Encode()

	// Single pass: collect float values and detect any non-float values.
	var floatVals []float64
	var floatLabels []string
	hasNonFloat := false
	for _, rec := range recs {
		v, ok := extractRaw(rec.Raw, segments)
		if !ok {
			continue
		}
		if fv, isFloat := v.(float64); isFloat {
			floatVals = append(floatVals, fv)
			floatLabels = append(floatLabels, rec.Timestamp.Format("15:04:05"))
		} else {
			hasNonFloat = true
		}
	}

	data := fieldPageData{BackURL: backURL, Title: title}

	if !hasNonFloat && len(floatVals) > 0 {
		opt := charts.LineChartOption{
			Title:      charts.TitleOption{Text: title},
			XAxis:      charts.XAxisOption{Labels: floatLabels},
			YAxis:      make([]charts.YAxisOption, 1),
			SeriesList: charts.NewSeriesListLine([][]float64{floatVals}),
		}
		painter := charts.NewPainter(charts.PainterOptions{
			OutputFormat: charts.ChartOutputSVG,
			Width:        900,
			Height:       400,
		})
		if err := painter.LineChart(opt); err != nil {
			http.Error(w, "chart render: "+err.Error(), http.StatusInternalServerError)
			return
		}
		b, err := painter.Bytes()
		if err != nil {
			http.Error(w, "chart bytes: "+err.Error(), http.StatusInternalServerError)
			return
		}
		data.SVG = template.HTML(b)
	} else {
		counts := make(map[string]int)
		for _, rec := range recs {
			v, ok := extractRaw(rec.Raw, segments)
			if !ok {
				continue
			}
			counts[rawToString(v)]++
		}
		vc := make([]valueCount, 0, len(counts))
		for val, n := range counts {
			vc = append(vc, valueCount{Value: val, Count: n})
		}
		sort.Slice(vc, func(i, j int) bool {
			if vc[i].Count != vc[j].Count {
				return vc[i].Count > vc[j].Count
			}
			return vc[i].Value < vc[j].Value
		})
		data.Counts = vc
	}

	render(w, r, fieldTmpl, data)
}

// FloatSeries holds a component's extracted float64 time series.
type FloatSeries struct {
	ComponentID string
	Timestamps  []string
	Values      []float64
}

// ComponentSeries extracts float64 values for segments from every component's records.
func (f *Feature) ComponentSeries(segments []string) []FloatSeries {
	if f.s == nil {
		return nil
	}
	var result []FloatSeries
	for _, id := range f.s.ids {
		var vals []float64
		var labels []string
		for _, rec := range f.s.byComponent[id] {
			v, ok := extractRaw(rec.Raw, segments)
			if !ok {
				continue
			}
			if fv, isFloat := v.(float64); isFloat {
				vals = append(vals, fv)
				labels = append(labels, rec.Timestamp.Format("15:04:05"))
			}
		}
		if len(vals) > 0 {
			result = append(result, FloatSeries{ComponentID: id, Timestamps: labels, Values: vals})
		}
	}
	return result
}

// render executes tmpl with data and wraps the result in the shared page layout.
func render(w http.ResponseWriter, r *http.Request, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		log.Printf("%s template: %v", tmpl.Name(), err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}
