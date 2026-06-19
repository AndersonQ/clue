package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-analyze/charts"
)

const targetMessage = "Non-zero metrics in the last 30s"

type record struct {
	Timestamp time.Time
	Raw       []byte
}

type pathEntry struct {
	Display string // ".monitoring.metrics.system.load.1"
	URL     string // pre-built href to /field
}

type store struct {
	byComponent map[string][]record
	ids         []string
	leafPaths   map[string][]pathEntry
}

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

var indexTmpl = template.Must(template.New("index").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Clue</title>
<style>
body { font-family: monospace; padding: 1em 2em; max-width: 900px; }
h1 { font-size: 1.2em; }
ul { list-style: none; padding: 0; }
li { margin: 0.4em 0; }
a { color: #0366d6; text-decoration: none; }
a:hover { text-decoration: underline; }
.count { color: #666; font-size: 0.9em; margin-left: 0.5em; }
</style>
</head>
<body>
<h1>Components &mdash; {{.Total}} total records</h1>
<ul>
{{range .Entries}}<li><a href="{{.URL}}">{{.ID}}</a><span class="count">({{.Count}})</span></li>
{{end}}</ul>
</body>
</html>`))

var componentTmpl = template.Must(template.New("component").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Clue &mdash; {{.ID}}</title>
<style>
body { font-family: monospace; padding: 1em 2em; max-width: 900px; }
h1 { font-size: 1.2em; }
ul { list-style: none; padding: 0; }
li { margin: 0.3em 0; }
a { color: #0366d6; text-decoration: none; }
a:hover { text-decoration: underline; }
details { margin-top: 0.8em; }
summary { cursor: pointer; color: #444; }
details ul { margin-top: 0.4em; padding-left: 1.2em; }
</style>
</head>
<body>
<p><a href="/">&#8592; back</a></p>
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
{{end}}
</body>
</html>`))

var fieldTmpl = template.Must(template.New("field").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Clue</title>
<style>
body { font-family: monospace; padding: 1em 2em; max-width: 960px; }
h1 { font-size: 1.2em; }
a { color: #0366d6; text-decoration: none; }
a:hover { text-decoration: underline; }
table { border-collapse: collapse; width: 100%; }
th { text-align: left; border-bottom: 2px solid #d1d5da; padding: 0.3em 1.5em 0.3em 0; color: #444; }
td { border-bottom: 1px solid #eaecef; padding: 0.25em 1.5em 0.25em 0; }
</style>
</head>
<body>
<p><a href="{{.BackURL}}">&#8592; back</a></p>
{{if .SVG}}<div>{{.SVG}}</div>
{{else}}<h1>{{.Title}}</h1>
<table>
<tr><th>value</th><th>count</th></tr>
{{range .Counts}}<tr><td>{{.Value}}</td><td>{{.Count}}</td></tr>
{{end}}</table>{{end}}
</body>
</html>`))

// collectLeaves recursively walks a decoded JSON value and appends leaf
// segment paths to result. segments is the path from the document root to v.
// seen deduplicates across multiple records (keyed by null-joined segments).
func collectLeaves(v any, segments []string, seen map[string]bool, result *[][]string) {
	switch val := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			next := make([]string, len(segments)+1)
			copy(next, segments)
			next[len(segments)] = k
			collectLeaves(val[k], next, seen, result)
		}
	case []any:
		// skip arrays
	default:
		key := strings.Join(segments, "\x00")
		if !seen[key] {
			seen[key] = true
			segs := make([]string, len(segments))
			copy(segs, segments)
			*result = append(*result, segs)
		}
	}
}

// buildLeafPaths collects all unique monitoring leaf paths across records for
// one component, sorts them, and returns path entries with pre-built URLs.
func buildLeafPaths(compID string, records []record) []pathEntry {
	seen := make(map[string]bool)
	var allSegs [][]string

	for _, rec := range records {
		var doc struct {
			Monitoring json.RawMessage `json:"monitoring"`
		}
		if err := json.Unmarshal(rec.Raw, &doc); err != nil || doc.Monitoring == nil {
			continue
		}
		var m any
		if err := json.Unmarshal(doc.Monitoring, &m); err != nil {
			continue
		}
		collectLeaves(m, []string{"monitoring"}, seen, &allSegs)
	}

	sort.Slice(allSegs, func(i, j int) bool {
		return strings.Join(allSegs[i], ".") < strings.Join(allSegs[j], ".")
	})

	entries := make([]pathEntry, len(allSegs))
	for i, segs := range allSegs {
		segJSON, _ := json.Marshal(segs)
		q := url.Values{"id": {compID}, "field": {string(segJSON)}}
		entries[i] = pathEntry{
			Display: "." + strings.Join(segs, "."),
			URL:     "/field?" + q.Encode(),
		}
	}
	return entries
}

// extractRaw navigates segments from the document root and returns the raw Go value.
func extractRaw(raw []byte, segments []string) (any, bool) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, false
	}
	cur := doc
	for _, seg := range segments {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[seg]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func rawToString(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return fmt.Sprintf("%g", val)
	case bool:
		return fmt.Sprintf("%v", val)
	case nil:
		return "null"
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}

func findLogsDir(diagDir string) (string, error) {
	logsDir := filepath.Join(diagDir, "logs")
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return "", fmt.Errorf("opening logs/ in %s: %w", diagDir, err)
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "elastic-agent-") {
			return filepath.Join(logsDir, e.Name()), nil
		}
	}
	return "", fmt.Errorf("no elastic-agent-* subdirectory found in %s", logsDir)
}

func load(dir string) (*store, error) {
	logsSubdir, err := findLogsDir(dir)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(logsSubdir, "*.ndjson"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		log.Printf("warning: no .ndjson files found in %s", logsSubdir)
	}

	byComponent := make(map[string][]record)

	for _, f := range files {
		n, err := loadFile(f, byComponent)
		if err != nil {
			log.Printf("warning: %s: %v", f, err)
		} else {
			log.Printf("  %s: %d matching records", f, n)
		}
	}

	for id := range byComponent {
		sort.Slice(byComponent[id], func(i, j int) bool {
			return byComponent[id][i].Timestamp.Before(byComponent[id][j].Timestamp)
		})
	}

	ids := make([]string, 0, len(byComponent))
	for id := range byComponent {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	leafPaths := make(map[string][]pathEntry, len(ids))
	for _, id := range ids {
		leafPaths[id] = buildLeafPaths(id, byComponent[id])
		log.Printf("  %s: %d leaf fields", id, len(leafPaths[id]))
	}

	return &store{byComponent: byComponent, ids: ids, leafPaths: leafPaths}, nil
}

func loadFile(path string, byComponent map[string][]record) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	n := 0
	for scanner.Scan() {
		line := scanner.Bytes()

		var r struct {
			Timestamp time.Time `json:"@timestamp"`
			Message   string    `json:"message"`
			Component struct {
				ID string `json:"id"`
			} `json:"component"`
			ComponentID string `json:"component.id"`
		}
		if err := json.Unmarshal(line, &r); err != nil {
			continue
		}
		compID := r.Component.ID
		if compID == "" {
			compID = r.ComponentID
		}
		if r.Message != targetMessage || compID == "" {
			continue
		}

		raw := make([]byte, len(line))
		copy(raw, line)
		byComponent[compID] = append(byComponent[compID], record{
			Timestamp: r.Timestamp,
			Raw:       raw,
		})
		n++
	}

	return n, scanner.Err()
}

func (s *store) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	entries := make([]idEntry, len(s.ids))
	total := 0
	for i, id := range s.ids {
		count := len(s.byComponent[id])
		q := url.Values{"id": {id}}
		entries[i] = idEntry{ID: id, Count: count, URL: "/component?" + q.Encode()}
		total += count
	}
	if err := indexTmpl.Execute(w, indexData{Entries: entries, Total: total}); err != nil {
		log.Printf("index template: %v", err)
	}
}

func (s *store) handleComponent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	recs, ok := s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var otherPaths, datasetPaths []pathEntry
	for _, p := range s.leafPaths[id] {
		if strings.HasPrefix(p.Display, ".monitoring.dataset.") {
			datasetPaths = append(datasetPaths, p)
		} else {
			otherPaths = append(otherPaths, p)
		}
	}
	if err := componentTmpl.Execute(w, componentPageData{
		ID:           id,
		Count:        len(recs),
		OtherPaths:   otherPaths,
		DatasetPaths: datasetPaths,
	}); err != nil {
		log.Printf("component template: %v", err)
	}
}

func (s *store) handleField(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	recs, ok := s.byComponent[id]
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
	q := url.Values{"id": {id}}
	backURL := "/component?" + q.Encode()

	// Single pass: collect float values and detect any non-float values.
	var floatVals []float64
	var floatLabels []string
	hasNonFloat := false
	for _, rec := range recs {
		v, ok := extractRaw(rec.Raw, segments)
		if !ok {
			continue
		}
		if f, isFloat := v.(float64); isFloat {
			floatVals = append(floatVals, f)
			floatLabels = append(floatLabels, rec.Timestamp.Format("15:04:05"))
		} else {
			hasNonFloat = true
		}
	}

	data := fieldPageData{BackURL: backURL, Title: title}

	if !hasNonFloat && len(floatVals) > 0 {
		// Numeric field — render SVG line chart.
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
		// Non-numeric field — count unique string values.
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

	if err := fieldTmpl.Execute(w, data); err != nil {
		log.Printf("field template: %v", err)
	}
}

func main() {
	dir := flag.String("dir", ".", "elastic-agent diagnostic directory (contains logs/elastic-agent-*/)")
	port := flag.Int("port", 8080, "HTTP port to listen on")
	flag.Parse()

	log.Printf("scanning %s", *dir)
	s, err := load(*dir)
	if err != nil {
		log.Fatalf("load: %v", err)
	}
	log.Printf("loaded %d component IDs", len(s.ids))

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/component", s.handleComponent)
	mux.HandleFunc("/field", s.handleField)

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
