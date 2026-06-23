// Package metrics serves a browser view of the periodic "Non-zero metrics
// in the last 30s" snapshots found in elastic-agent diagnostic bundle logs.
package metrics

import (
	"encoding/json"
	"html/template"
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

type componentEntry struct {
	ID           string
	Count        int
	MetricCount  int
	OtherPaths   []pathEntry
	DatasetPaths []pathEntry
}

type indexData struct {
	Components []componentEntry
	Total      int
}

// pathEntry is the presentation-layer form of a leaf metric path, ready for templates.
type pathEntry struct {
	Display string
	URL     string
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
	`<h1>Diagnostic Metrics</h1>
<p style="color:var(--text-secondary); margin-bottom: 1.5rem;">Browse and inspect periodic "Non-zero metrics" telemetry captured in the diagnostic bundle. Click on any component to see its metrics fields, and expand any metrics field to visualize its timeline chart or frequency table inline.</p>

<div class="section-controls" style="margin-bottom: 1.5rem;">
  <h2>Components & Metrics</h2>
  <button type="button" class="btn btn-sm toggle-all">Expand all</button>
</div>

<div style="display: flex; flex-direction: column; gap: 0.75rem;">
  {{range .Components}}
  <details class="collapsible component-details" id="comp-{{.ID}}">
    <summary>
      <span style="display: flex; align-items: center; gap: 0.5rem; font-family: var(--font-mono); font-weight: 600;">
        📊 {{.ID}}
      </span>
      <span class="count" style="background-color: var(--accent-light); color: var(--accent); padding: 0.15rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.75rem; font-weight: 600;">
        {{.MetricCount}} metric fields
      </span>
    </summary>
    <div class="details-content" style="padding: 1rem 1.25rem; display: flex; flex-direction: column; gap: 1rem; background-color: #fafbfe;">
      
      {{if .OtherPaths}}
      <div>
        <h3 style="font-size: 0.85rem; text-transform: uppercase; color: var(--text-secondary); letter-spacing: 0.05em; margin-bottom: 0.75rem;">Core Fields</h3>
        <div style="display: flex; flex-direction: column; gap: 0.5rem;">
          {{range .OtherPaths}}
          <details class="collapsible metric-details" data-url="{{.URL}}&amp;embed=true">
            <summary style="font-family: var(--font-mono); font-size: 0.875rem; padding: 0.5rem 0.75rem; font-weight: 500;">
              <span>⚡ {{.Display}}</span>
              <span class="badge" style="font-size: 0.7rem; color: var(--text-muted); font-family: var(--font-sans); border: 1px solid var(--border); padding: 0.1rem 0.4rem; border-radius: var(--radius-sm);">Expand visualization</span>
            </summary>
            <div class="metric-content details-content" style="padding: 1.25rem; background-color: #ffffff; display: flex; justify-content: center;">
              <!-- Loaded dynamically via JS fetch -->
            </div>
          </details>
          {{end}}
        </div>
      </div>
      {{end}}

      {{if .DatasetPaths}}
      <div>
        <h3 style="font-size: 0.85rem; text-transform: uppercase; color: var(--text-secondary); letter-spacing: 0.05em; margin-top: 0.5rem; margin-bottom: 0.75rem;">Dataset Fields (.monitoring.dataset)</h3>
        <div style="display: flex; flex-direction: column; gap: 0.5rem;">
          {{range .DatasetPaths}}
          <details class="collapsible metric-details" data-url="{{.URL}}&amp;embed=true">
            <summary style="font-family: var(--font-mono); font-size: 0.875rem; padding: 0.5rem 0.75rem; font-weight: 500;">
              <span>📊 {{.Display}}</span>
              <span class="badge" style="font-size: 0.7rem; color: var(--text-muted); font-family: var(--font-sans); border: 1px solid var(--border); padding: 0.1rem 0.4rem; border-radius: var(--radius-sm);">Expand visualization</span>
            </summary>
            <div class="metric-content details-content" style="padding: 1.25rem; background-color: #ffffff; display: flex; justify-content: center;">
              <!-- Loaded dynamically via JS fetch -->
            </div>
          </details>
          {{end}}
        </div>
      </div>
      {{end}}

    </div>
  </details>
  {{end}}
</div>

<script>
(function() {
  var metricDetails = document.querySelectorAll('details.metric-details');
  metricDetails.forEach(function(detail) {
    detail.addEventListener('toggle', function() {
      if (detail.open) {
        var contentDiv = detail.querySelector('.metric-content');
        if (contentDiv && contentDiv.dataset.loaded !== 'true') {
          contentDiv.innerHTML = '<div style="display:flex; align-items:center; gap:0.5rem; color:var(--text-secondary); font-size:0.875rem; padding:0.5rem 0;"><span class="spinner" style="border: 2px solid var(--border); border-top-color: var(--accent); border-radius: 50%; width: 1.25rem; height: 1.25rem; animation: spin 1s linear infinite; display: inline-block;"></span> Loading metric visualization...</div>';
          
          var url = detail.dataset.url;
          var fetchUrl = url.replace(/&amp;/g, '&');
          fetch(fetchUrl)
            .then(function(res) { 
              if (!res.ok) throw new Error("HTTP error " + res.status);
              return res.text(); 
            })
            .then(function(html) {
              contentDiv.innerHTML = html;
              contentDiv.dataset.loaded = 'true';
            })
            .catch(function(err) {
              contentDiv.innerHTML = '<div style="color:#ef4444; font-size:0.875rem; padding:0.5rem 0;">❌ Failed to load visualization: ' + err + '</div>';
            });
        }
      }
    });
  });
})();
</script>
<style>
@keyframes spin {
  to { transform: rotate(360deg); }
}
.spinner {
  vertical-align: middle;
}
</style>`))

var componentTmpl = template.Must(template.New("metrics-component").Parse(
	`<p><a href="/metrics/" class="back-link">&#8592; Back to Metrics Components</a></p>
<h1>📊 Metrics: {{.ID}}</h1>
<p style="color: var(--text-secondary); margin-bottom: 1.5rem;">Showing available telemetry metrics from <strong>{{.Count}}</strong> captured snapshots.</p>

<div class="card" style="margin-bottom: 2rem;">
  <h3 style="margin-bottom: 1rem;">Core Metrics Fields</h3>
  <ul style="padding-left: 0; list-style-type: none; margin: 0; display: flex; flex-direction: column; gap: 0.5rem;">
    {{range .OtherPaths}}
    <li style="margin: 0; padding: 0.35rem 0.5rem; border-bottom: 1px solid var(--border); display: flex; align-items: center;">
      <span style="color: var(--text-muted); font-size: 0.8rem; margin-right: 0.5rem;">⚡</span>
      <a href="{{.URL}}" style="font-family: var(--font-mono); font-size: 0.875rem;">{{.Display}}</a>
    </li>
    {{end}}
  </ul>
</div>

{{if .DatasetPaths}}
<details class="collapsible" open>
  <summary>.monitoring.dataset ({{len .DatasetPaths}} fields)</summary>
  <div class="details-content" style="padding: 1rem 1.25rem;">
    <ul style="padding-left: 0; list-style-type: none; margin: 0; display: flex; flex-direction: column; gap: 0.5rem;">
      {{range .DatasetPaths}}
      <li style="margin: 0; padding: 0.35rem 0.5rem; border-bottom: 1px solid var(--border); display: flex; align-items: center;">
        <span style="color: var(--text-muted); font-size: 0.8rem; margin-right: 0.5rem;">📊</span>
        <a href="{{.URL}}" style="font-family: var(--font-mono); font-size: 0.875rem;">{{.Display}}</a>
      </li>
      {{end}}
    </ul>
  </div>
</details>
{{end}}`))

var fieldTmpl = template.Must(template.New("metrics-field").Parse(
	`<p><a href="{{.BackURL}}" class="back-link">&#8592; Back to Component Metrics</a></p>
<h1>{{.Title}}</h1>

<div class="details-content" style="display: flex; justify-content: center; padding: 1.5rem; background-color: #fafbfe; border: 1px solid var(--border); border-radius: var(--radius-lg); box-shadow: var(--shadow-sm); margin-bottom: 2rem;">
  {{if .SVG}}
  <div style="width: 100%; max-width: 900px; background: white; border: 1px solid var(--border); border-radius: var(--radius); padding: 1rem; box-shadow: var(--shadow-sm); overflow-x: auto;">
    {{.SVG}}
  </div>
  {{else}}
  <table style="margin: 0; box-shadow: none; border-radius: var(--radius);">
    <thead>
      <tr>
        <th>Value</th>
        <th style="width: 150px;">Occurrences Count</th>
      </tr>
    </thead>
    <tbody>
      {{range .Counts}}
      <tr>
        <td style="font-family: var(--font-mono); font-weight: 500; color: var(--text-primary);">{{.Value}}</td>
        <td>
          <span class="badge" style="background-color: var(--accent-light); color: var(--accent); padding: 0.2rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.8rem; font-weight: 600; font-family: var(--font-mono);">{{.Count}}</span>
        </td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{end}}
</div>`))

var fieldEmbedTmpl = template.Must(template.New("metrics-field-embed").Parse(
	`{{if .SVG}}
<div style="width: 100%; max-width: 900px; background: white; border: 1px solid var(--border); border-radius: var(--radius); padding: 1rem; box-shadow: var(--shadow-sm); overflow-x: auto;">
  {{.SVG}}
</div>
{{else}}
<table style="margin: 0; box-shadow: none; border-radius: var(--radius); border: 1px solid var(--border); width: 100%;">
  <thead>
    <tr>
      <th>Value</th>
      <th style="width: 150px;">Occurrences Count</th>
    </tr>
  </thead>
  <tbody>
    {{range .Counts}}
    <tr>
      <td style="font-family: var(--font-mono); font-weight: 500; color: var(--text-primary); border-bottom: 1px solid var(--border);">{{.Value}}</td>
      <td style="border-bottom: 1px solid var(--border);">
        <span class="badge" style="background-color: var(--accent-light); color: var(--accent); padding: 0.2rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.8rem; font-weight: 600; font-family: var(--font-mono);">{{.Count}}</span>
      </td>
    </tr>
    {{end}}
  </tbody>
</table>
{{end}}`))

// --- handlers ---

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/metrics/" {
		http.NotFound(w, r)
		return
	}
	components := make([]componentEntry, len(f.s.ids))
	total := 0
	for i, id := range f.s.ids {
		count := len(f.s.byComponent[id])
		total += count

		var otherPaths, datasetPaths []pathEntry
		for _, lp := range f.s.leafPaths[id] {
			pe := leafPathToEntry(id, lp)
			if strings.HasPrefix(lp.Display, ".monitoring.dataset.") {
				datasetPaths = append(datasetPaths, pe)
			} else {
				otherPaths = append(otherPaths, pe)
			}
		}

		components[i] = componentEntry{
			ID:           id,
			Count:        count,
			MetricCount:  len(otherPaths) + len(datasetPaths),
			OtherPaths:   otherPaths,
			DatasetPaths: datasetPaths,
		}
	}
	app.Render(w, r, indexTmpl, indexData{Components: components, Total: total})
}

func (f *Feature) handleComponent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	recs, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var otherPaths, datasetPaths []pathEntry
	for _, lp := range f.s.leafPaths[id] {
		pe := leafPathToEntry(id, lp)
		if strings.HasPrefix(lp.Display, ".monitoring.dataset.") {
			datasetPaths = append(datasetPaths, pe)
		} else {
			otherPaths = append(otherPaths, pe)
		}
	}
	app.Render(w, r, componentTmpl, componentPageData{
		ID:           id,
		Count:        len(recs),
		OtherPaths:   otherPaths,
		DatasetPaths: datasetPaths,
	})
}

// leafPathToEntry converts a store-level leafPath into a template-ready pathEntry
// by building the URL at the HTTP layer rather than embedding it in the data store.
func leafPathToEntry(compID string, lp leafPath) pathEntry {
	segJSON, _ := json.Marshal(lp.Segments)
	q := url.Values{"id": {compID}, "field": {string(segJSON)}}
	return pathEntry{
		Display: lp.Display,
		URL:     "/metrics/field?" + q.Encode(),
	}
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

	embed := r.URL.Query().Get("embed") == "true"

	floatVals, floatLabels, hasNonFloat := collectFieldFloats(recs, segments)
	if !hasNonFloat && len(floatVals) > 0 {
		if embed {
			renderFieldChartEmbed(w, title, floatVals, floatLabels)
		} else {
			renderFieldChart(w, r, title, backURL, floatVals, floatLabels)
		}
	} else {
		if embed {
			renderFieldCountsEmbed(w, title, recs, segments)
		} else {
			renderFieldCounts(w, r, title, backURL, recs, segments)
		}
	}
}

// collectFieldFloats extracts all numeric values for segments across recs.
// hasNonFloat is true if any record has a non-numeric (or unparseable) value.
func collectFieldFloats(recs []record, segments []string) (vals []float64, labels []string, hasNonFloat bool) {
	for _, rec := range recs {
		v, ok := extractRaw(rec.Raw, segments)
		if !ok {
			continue
		}
		if n, isNum := v.(json.Number); isNum {
			if fv, err := n.Float64(); err == nil {
				vals = append(vals, fv)
				labels = append(labels, rec.Timestamp.Format("15:04:05"))
			} else {
				hasNonFloat = true
			}
		} else {
			hasNonFloat = true
		}
	}
	return
}

func renderFieldChart(w http.ResponseWriter, r *http.Request, title, backURL string, vals []float64, labels []string) {
	opt := charts.LineChartOption{
		Title:      charts.TitleOption{Text: title},
		XAxis:      charts.XAxisOption{Labels: labels},
		YAxis:      make([]charts.YAxisOption, 1),
		SeriesList: charts.NewSeriesListLine([][]float64{vals}),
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
	app.Render(w, r, fieldTmpl, fieldPageData{BackURL: backURL, Title: title, SVG: template.HTML(b)})
}

func renderFieldChartEmbed(w http.ResponseWriter, title string, vals []float64, labels []string) {
	opt := charts.LineChartOption{
		Title:      charts.TitleOption{Text: title},
		XAxis:      charts.XAxisOption{Labels: labels},
		YAxis:      make([]charts.YAxisOption, 1),
		SeriesList: charts.NewSeriesListLine([][]float64{vals}),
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = fieldEmbedTmpl.Execute(w, fieldPageData{Title: title, SVG: template.HTML(b)})
}

func renderFieldCounts(w http.ResponseWriter, r *http.Request, title, backURL string, recs []record, segments []string) {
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
	app.Render(w, r, fieldTmpl, fieldPageData{BackURL: backURL, Title: title, Counts: vc})
}

func renderFieldCountsEmbed(w http.ResponseWriter, title string, recs []record, segments []string) {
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = fieldEmbedTmpl.Execute(w, fieldPageData{Title: title, Counts: vc})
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
			if n, isNum := v.(json.Number); isNum {
				if fv, err := n.Float64(); err == nil {
					vals = append(vals, fv)
					labels = append(labels, rec.Timestamp.Format("15:04:05"))
				}
			}
		}
		if len(vals) > 0 {
			result = append(result, FloatSeries{ComponentID: id, Timestamps: labels, Values: vals})
		}
	}
	return result
}
