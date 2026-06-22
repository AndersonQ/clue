package logs

import (
	"sort"
	"time"

	"github.com/leehinman/clue/internal/bundle"
)

const metricsMessage = "Non-zero metrics in the last 30s"
const noComponent = "(no component)"

type logEntry struct {
	Timestamp time.Time
	Level     string
	Message   string
	Raw       []byte
}

type store struct {
	byComponent map[string][]logEntry
	ids         []string // sorted component IDs; noComponent appended last if present
}

func load(dir string) (*store, error) {
	byComponent := make(map[string][]logEntry)
	if err := bundle.ScanLogs(dir, func(rec bundle.LogRecord) {
		if rec.Message == metricsMessage {
			return
		}
		compID := rec.ComponentID
		if compID == "" {
			compID = noComponent
		}
		byComponent[compID] = append(byComponent[compID], logEntry{
			Timestamp: rec.Timestamp,
			Level:     rec.Level,
			Message:   rec.Message,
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
		if id != noComponent {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if _, ok := byComponent[noComponent]; ok {
		ids = append(ids, noComponent)
	}

	return &store{byComponent: byComponent, ids: ids}, nil
}
