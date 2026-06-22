package metrics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/leehinman/clue/internal/bundle"
)

const targetMessage = "Non-zero metrics in the last 30s"

type record struct {
	Timestamp time.Time
	Raw       []byte
}

type leafPath struct {
	Display  string   // ".monitoring.metrics.system.load.1"
	Segments []string // individual path segments for field lookup
}

type store struct {
	byComponent map[string][]record
	ids         []string
	leafPaths   map[string][]leafPath
}

func load(dir string) (*store, error) {
	byComponent := make(map[string][]record)
	if err := bundle.ScanLogs(dir, func(rec bundle.LogRecord) {
		if rec.Message != targetMessage || rec.ComponentID == "" {
			return
		}
		byComponent[rec.ComponentID] = append(byComponent[rec.ComponentID], record{
			Timestamp: rec.Timestamp,
			Raw:       rec.Raw,
		})
	}); err != nil {
		return nil, err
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

	leafPaths := make(map[string][]leafPath, len(ids))
	for _, id := range ids {
		leafPaths[id] = buildLeafPaths(byComponent[id])
		log.Printf("  %s: %d leaf fields", id, len(leafPaths[id]))
	}

	return &store{byComponent: byComponent, ids: ids, leafPaths: leafPaths}, nil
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

func buildLeafPaths(records []record) []leafPath {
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

	entries := make([]leafPath, len(allSegs))
	for i, segs := range allSegs {
		entries[i] = leafPath{
			Display:  "." + strings.Join(segs, "."),
			Segments: segs,
		}
	}
	return entries
}

func extractRaw(raw []byte, segments []string) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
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
	case json.Number:
		return val.String() // preserves original representation, e.g. "1234567" not "1.234567e+06"
	case bool:
		return fmt.Sprintf("%v", val)
	case nil:
		return "null"
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}
