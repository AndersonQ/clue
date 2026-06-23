// Package overview serves the bundle landing page summarizing agent
// version, OS, architecture, and configured components.
package overview

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/go-analyze/charts"
	"github.com/leehinman/clue/internal/app"
	"github.com/leehinman/clue/internal/feature/metrics"
)

type component struct {
	ID      string
	Message string
}

type data struct {
	Version    string
	OS         string
	Arch       string
	Components []component
}

type chartEntry struct {
	Title string
	URL   string
}

type pageData struct {
	data
	Charts []chartEntry
}

// SeriesProvider supplies per-component float64 time series for overview charts.
// metrics.Feature satisfies this interface; any other implementation works too.
type SeriesProvider interface {
	ComponentSeries(segments []string) []metrics.FloatSeries
}

// Feature implements app.Feature for the bundle overview page.
type Feature struct {
	d data
	m SeriesProvider
}

// New returns an unloaded overview Feature. m sources the summary charts shown
// on the overview page; pass the metrics Feature or any SeriesProvider.
func New(m SeriesProvider) *Feature { return &Feature{m: m} }

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "overview" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/" }

// Load reads version.txt, agent-info.yaml, and state.yml from the bundle
// directory. Missing files are tolerated; the corresponding cells render
// empty.
func (f *Feature) Load(dir string) error {
	if b, err := os.ReadFile(filepath.Join(dir, "version.txt")); err == nil {
		for line := range strings.SplitSeq(string(b), "\n") {
			if val, ok := strings.CutPrefix(line, "version:"); ok {
				f.d.Version = strings.TrimSpace(val)
				break
			}
		}
	}

	if b, err := os.ReadFile(filepath.Join(dir, "agent-info.yaml")); err == nil {
		var info struct {
			Metadata struct {
				OS struct {
					Fullname string `yaml:"fullname"`
				} `yaml:"os"`
				Host struct {
					Arch string `yaml:"arch"`
				} `yaml:"host"`
			} `yaml:"metadata"`
		}
		if err := yaml.Unmarshal(b, &info); err == nil {
			f.d.OS = info.Metadata.OS.Fullname
			f.d.Arch = info.Metadata.Host.Arch
		}
	}

	if b, err := os.ReadFile(filepath.Join(dir, "state.yml")); err == nil {
		var s struct {
			Components []struct {
				ID      string `yaml:"id"`
				Message string `yaml:"message"`
			} `yaml:"components"`
		}
		if err := yaml.Unmarshal(b, &s); err == nil {
			for _, c := range s.Components {
				f.d.Components = append(f.d.Components, component{ID: c.ID, Message: c.Message})
			}
		}
	}

	return nil // overview always loads; missing files show empty cells
}

// Nav returns the nav bar entry for the overview feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Overview", Prefix: "/"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/chart", Handler: http.HandlerFunc(f.handleChart)},
	}
}

var tmpl = template.Must(template.New("overview").Parse(
	`<h1>Overview</h1>
<div class="info-grid">
  <div class="card">
    <h3>Agent Version</h3>
    <div class="value">{{if .Version}}{{.Version}}{{else}}<span style="color:var(--text-muted);font-weight:normal;font-size:1rem;">Not available</span>{{end}}</div>
  </div>
  <div class="card">
    <h3>Operating System</h3>
    <div class="value">{{if .OS}}{{.OS}}{{else}}<span style="color:var(--text-muted);font-weight:normal;font-size:1rem;">Not available</span>{{end}}</div>
  </div>
  <div class="card">
    <h3>Architecture</h3>
    <div class="value">{{if .Arch}}{{.Arch}}{{else}}<span style="color:var(--text-muted);font-weight:normal;font-size:1rem;">Not available</span>{{end}}</div>
  </div>
</div>

{{if .Components}}
<h2>Component States</h2>
<table>
  <thead>
    <tr><th>Component ID</th><th>Status Message</th></tr>
  </thead>
  <tbody>
    {{range .Components}}
    <tr>
      <td style="font-family: var(--font-mono); font-weight: 600; color: var(--text-primary);">{{.ID}}</td>
      <td>{{.Message}}</td>
    </tr>
    {{end}}
  </tbody>
</table>
{{end}}

{{if .Charts}}
<div class="section-controls">
  <h2>Diagnostic Metrics</h2>
  <button type="button" class="btn btn-sm toggle-all">Expand all</button>
</div>
<div style="margin-top: 1rem;">
  {{range .Charts}}
  <details class="collapsible">
    <summary>{{.Title}}</summary>
    <div class="details-content" style="display: flex; justify-content: center; padding: 1.5rem; background-color: #fafbfe;">
      <div style="width: 100%; max-width: 900px; background: white; border: 1px solid var(--border); border-radius: var(--radius); padding: 1rem; box-shadow: var(--shadow-sm); overflow-x: auto;">
        <img src="{{.URL}}" width="900" height="400" alt="{{.Title}}" style="display: block; max-width: 100%; height: auto;" loading="lazy" />
      </div>
    </div>
  </details>
  {{end}}
</div>
{{end}}`))

// chartDefs lists the metrics graphs shown on the overview page, in order.
var chartDefs = []struct {
	title    string
	segments []string
}{
	{"beat.memstats.rss", []string{"monitoring", "metrics", "beat", "memstats", "rss"}},
	{"system.load.norm.1", []string{"monitoring", "metrics", "system", "load", "norm", "1"}},
	{"beat.cpu.total.time.ms", []string{"monitoring", "metrics", "beat", "cpu", "total", "time", "ms"}},
	{"beat.handles.open", []string{"monitoring", "metrics", "beat", "handles", "open"}},
	{"beat.runtime.goroutines", []string{"monitoring", "metrics", "beat", "runtime", "goroutines"}},
	{"libbeat.output.events.acked", []string{"monitoring", "metrics", "libbeat", "output", "events", "acked"}},
	{"libbeat.output.write.latency.histogram.mean", []string{"monitoring", "metrics", "libbeat", "output", "write", "latency", "histogram", "mean"}},
	{"libbeat.output.write.latency_delta.histogram.mean", []string{"monitoring", "metrics", "libbeat", "output", "write", "latency_delta", "histogram", "mean"}},
	{"libbeat.pipeline.queue.filled.pct", []string{"monitoring", "metrics", "libbeat", "pipeline", "queue", "filled", "pct"}},
}

func (f *Feature) componentChartBytes(segments []string, title string) []byte {
	series := f.m.ComponentSeries(segments)
	if len(series) == 0 {
		return nil
	}
	var xLabels []string
	for _, s := range series {
		if len(s.Timestamps) > len(xLabels) {
			xLabels = s.Timestamps
		}
	}
	values := make([][]float64, len(series))
	names := make([]string, len(series))
	for i, s := range series {
		values[i] = s.Values
		names[i] = s.ComponentID
	}
	opt := charts.LineChartOption{
		Title:      charts.TitleOption{Text: title},
		XAxis:      charts.XAxisOption{Labels: xLabels},
		YAxis:      make([]charts.YAxisOption, 1),
		SeriesList: charts.NewSeriesListLine(values, charts.LineSeriesOption{Names: names}),
	}
	painter := charts.NewPainter(charts.PainterOptions{
		OutputFormat: charts.ChartOutputSVG,
		Width:        900,
		Height:       400,
	})
	if err := painter.LineChart(opt); err != nil {
		return nil
	}
	b, err := painter.Bytes()
	if err != nil {
		return nil
	}
	return b
}

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	pd := pageData{data: f.d}
	for _, def := range chartDefs {
		q := url.Values{"name": {def.title}}
		pd.Charts = append(pd.Charts, chartEntry{
			Title: def.title,
			URL:   "/chart?" + q.Encode(),
		})
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, pd); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
		return
	}
	app.RenderPage(w, r, template.HTML(buf.String()))
}

func (f *Feature) handleChart(w http.ResponseWriter, r *http.Request) {
	title := r.URL.Query().Get("name")
	var segments []string
	found := false
	for _, def := range chartDefs {
		if def.title == title {
			segments = def.segments
			found = true
			break
		}
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	svgBytes := f.componentChartBytes(segments, title)
	w.Header().Set("Content-Type", "image/svg+xml")
	if len(svgBytes) == 0 {
		placeholder := fmt.Sprintf(
			`<svg xmlns="http://www.w3.org/2000/svg" width="900" height="400" viewBox="0 0 900 400">
  <rect width="900" height="400" fill="#f8f9fa" rx="4" />
  <text x="450" y="35" font-family="monospace" font-size="16" font-weight="bold" fill="#24292e" text-anchor="middle">%s</text>
  <text x="450" y="200" font-family="monospace" font-size="14" fill="#666" text-anchor="middle">No data available</text>
</svg>`,
			template.HTMLEscapeString(title),
		)
		_, _ = w.Write([]byte(placeholder))
		return
	}

	_, _ = w.Write(svgBytes)
}
