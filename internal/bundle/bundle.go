// Package bundle provides utilities for reading elastic-agent diagnostic bundles.
package bundle

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

// FindLogsDir returns the path to the first subdirectory under diagDir/logs/
// that contains *.ndjson files. Directories named "events" are skipped.
func FindLogsDir(diagDir string) (string, error) {
	logsDir := filepath.Join(diagDir, "logs")
	entries, err := os.ReadDir(logsDir)
	if err != nil {
		return "", fmt.Errorf("opening logs/ in %s: %w", diagDir, err)
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "events" {
			continue
		}
		subdir := filepath.Join(logsDir, e.Name())
		matches, err := filepath.Glob(filepath.Join(subdir, "*.ndjson"))
		if err != nil || len(matches) == 0 {
			continue
		}
		return subdir, nil
	}
	return "", fmt.Errorf("no subdirectory with *.ndjson files found in %s", logsDir)
}

// LogRecord is a single parsed line from an elastic-agent ndjson log file.
type LogRecord struct {
	Timestamp   time.Time
	ComponentID string // empty if no component field found in the entry
	Message     string
	Level       string
	Raw         []byte // original JSON bytes of the line
}

// ScanLogs calls fn for each valid log record found in the elastic-agent logs
// directory under diagDir. File-level errors are logged and skipped.
func ScanLogs(diagDir string, fn func(LogRecord)) error {
	logsSubdir, err := FindLogsDir(diagDir)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(logsSubdir, "*.ndjson"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		log.Printf("warning: no .ndjson files found in %s", logsSubdir)
	}
	for _, path := range files {
		if err := scanFile(path, fn); err != nil {
			log.Printf("warning: %s: %v", path, err)
		}
	}
	return nil
}

func scanFile(path string, fn func(LogRecord)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	reader := bufio.NewReaderSize(f, 1024*1024)
	for {
		lineBytes, readErr := reader.ReadBytes('\n')
		line := bytes.TrimRight(lineBytes, "\r\n")
		if len(line) > 0 {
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
			if err := json.Unmarshal(line, &row); err == nil {
				compID := row.Component.ID
				if compID == "" {
					compID = row.ComponentID
				}
				level := row.Log.Level
				if level == "" {
					level = row.LogLevel
				}
				raw := make([]byte, len(line))
				copy(raw, line)
				fn(LogRecord{
					Timestamp:   row.Timestamp,
					ComponentID: compID,
					Message:     row.Message,
					Level:       level,
					Raw:         raw,
				})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return nil
}
