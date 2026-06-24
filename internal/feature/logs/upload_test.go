package logs

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSanitizeIndexName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: defaultIndexName},
		{name: "trim and lowercase", in: "  Agent-Logs  ", want: "agent-logs"},
		{name: "invalid chars replaced", in: "agent logs / prod", want: "agent-logs-prod"},
		{name: "strip invalid prefix", in: "__index", want: "index"},
		{name: "all invalid fallback", in: "!!!", want: defaultIndexName},
		{name: "dots only fallback", in: "..", want: defaultIndexName},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeIndexName(tc.in)
			if got != tc.want {
				t.Fatalf("sanitizeIndexName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeLogLineDeduplicatesKeys(t *testing.T) {
	line := []byte(`{"ecs.version":"8.17.0","message":"first","ecs.version":"8.18.0"}`)
	got, changed, err := normalizeLogLine(line)
	if err != nil {
		t.Fatalf("normalizeLogLine returned error: %v", err)
	}
	if !changed {
		t.Fatal("expected normalizeLogLine to report duplicate-key fix")
	}

	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("normalized line is not JSON: %v", err)
	}

	v, ok := doc["ecs.version"].(string)
	if !ok {
		t.Fatalf("normalized line missing ecs.version: %v", doc)
	}
	if v != "8.18.0" {
		t.Fatalf("ecs.version = %q, want %q", v, "8.18.0")
	}
}

func TestNormalizeLogLineNoFixNeeded(t *testing.T) {
	line := []byte(`{"ecs.version":"8.18.0","message":"ok"}`)
	_, changed, err := normalizeLogLine(line)
	if err != nil {
		t.Fatalf("normalizeLogLine returned error: %v", err)
	}
	if changed {
		t.Fatal("expected normalizeLogLine to report no fix needed")
	}
}

func TestKibanaHostCandidates(t *testing.T) {
	candidates := kibanaHostCandidates("https://example.es.us-central1.gcp.elastic-cloud.com:443")
	if !slices.Contains(candidates, "https://example.es.us-central1.gcp.elastic-cloud.com:443") {
		t.Fatalf("missing original host candidate: %v", candidates)
	}
	if !slices.Contains(candidates, "https://example.kb.us-central1.gcp.elastic-cloud.com:443") {
		t.Fatalf("missing .kb host candidate: %v", candidates)
	}
}
