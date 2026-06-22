package logs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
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

	byComponent := make(map[string][]logEntry)
	for _, f := range files {
		n, err := loadFile(f, byComponent)
		if err != nil {
			log.Printf("warning: %s: %v", f, err)
		} else {
			log.Printf("  logs %s: %d entries", f, n)
		}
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

func loadFile(path string, byComponent map[string][]logEntry) (int, error) {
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
			Log         struct {
				Level string `json:"level"`
			} `json:"log"`
			LogLevel string `json:"log.level"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			continue
		}

		if row.Message == metricsMessage {
			continue
		}

		compID := row.Component.ID
		if compID == "" {
			compID = row.ComponentID
		}
		if compID == "" {
			compID = noComponent
		}

		level := row.Log.Level
		if level == "" {
			level = row.LogLevel
		}

		raw := make([]byte, len(line))
		copy(raw, line)
		byComponent[compID] = append(byComponent[compID], logEntry{
			Timestamp: row.Timestamp,
			Level:     level,
			Message:   row.Message,
			Raw:       raw,
		})
		n++
	}

	return n, scanner.Err()
}
