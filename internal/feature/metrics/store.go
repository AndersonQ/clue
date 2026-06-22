package metrics

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const targetMessage = "Non-zero metrics in the last 30s"

type record struct {
	Timestamp time.Time
	Raw       []byte
}

type pathEntry struct {
	Display string // ".monitoring.metrics.system.load.1"
	URL     string // pre-built href to /metrics/field
}

type store struct {
	byComponent map[string][]record
	ids         []string
	leafPaths   map[string][]pathEntry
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
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	n := 0
	for scanner.Scan() {
		line := scanner.Bytes()

		var row struct {
			Timestamp time.Time `json:"@timestamp"`
			Message   string    `json:"message"`
			Component struct {
				ID string `json:"id"`
			} `json:"component"`
			ComponentID string `json:"component.id"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			continue
		}
		compID := row.Component.ID
		if compID == "" {
			compID = row.ComponentID
		}
		if row.Message != targetMessage || compID == "" {
			continue
		}

		raw := make([]byte, len(line))
		copy(raw, line)
		byComponent[compID] = append(byComponent[compID], record{
			Timestamp: row.Timestamp,
			Raw:       raw,
		})
		n++
	}

	return n, scanner.Err()
}

// collectLeaves recursively walks a decoded JSON value and appends leaf
// segment paths to result. seen deduplicates across multiple records.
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
			URL:     "/metrics/field?" + q.Encode(),
		}
	}
	return entries
}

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
