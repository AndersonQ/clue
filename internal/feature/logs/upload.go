package logs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/leehinman/clue/internal/bundle"
)

const (
	uploadRequestMaxBytes = 64 << 10
	bulkBatchSize         = 500
	defaultIndexName      = "diagnostic-logs"
)

type uploadRequest struct {
	Host           string `json:"host"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	APIKey         string `json:"api_key"`
	IndexName      string `json:"index_name"`
	CreateDataView *bool  `json:"create_data_view"`
}

type uploadResponse struct {
	Message       string `json:"message"`
	IndexName     string `json:"index_name"`
	UploadedCount int    `json:"uploaded_count"`
	DataViewName  string `json:"data_view_name,omitempty"`
	DataViewURL   string `json:"data_view_url,omitempty"`
}

type uploadErrorResponse struct {
	Error         string `json:"error"`
	IndexName     string `json:"index_name,omitempty"`
	UploadedCount int    `json:"uploaded_count,omitempty"`
}

type elasticUploader struct {
	baseURL    string
	authHeader string
	client     *http.Client
}

type dataViewResult struct {
	Name string
	URL  string
}

type uploadResult struct {
	UploadedCount int
}

func (f *Feature) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if f.dir == "" {
		respondUploadError(w, http.StatusInternalServerError, "logs directory is not initialized", "", 0)
		return
	}

	var req uploadRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, uploadRequestMaxBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		respondUploadError(w, http.StatusBadRequest, "invalid upload payload: "+err.Error(), "", 0)
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		respondUploadError(w, http.StatusBadRequest, "invalid upload payload: expected single JSON object", "", 0)
		return
	}

	baseURL, err := normalizeElasticsearchHost(req.Host)
	if err != nil {
		respondUploadError(w, http.StatusBadRequest, err.Error(), "", 0)
		return
	}

	authHeader, err := buildAuthHeader(req)
	if err != nil {
		respondUploadError(w, http.StatusBadRequest, err.Error(), "", 0)
		return
	}

	indexName := sanitizeIndexName(req.IndexName)
	if strings.TrimSpace(req.IndexName) == "" {
		indexName = f.defaultIndex
	}
	if indexName == "" {
		indexName = defaultIndexName
	}

	uploader := &elasticUploader{
		baseURL:    baseURL,
		authHeader: authHeader,
		client:     &http.Client{Timeout: 60 * time.Second},
	}

	if err := uploader.validateCredentials(r.Context()); err != nil {
		respondUploadError(w, http.StatusUnauthorized, "credential validation failed: "+err.Error(), indexName, 0)
		return
	}

	result, err := uploader.uploadLogs(r.Context(), f.dir, indexName)
	if err != nil {
		respondUploadError(w, http.StatusBadGateway, "upload failed: "+err.Error(), indexName, result.UploadedCount)
		return
	}

	resp := uploadResponse{
		Message:       fmt.Sprintf("Uploaded %d log lines to %q.", result.UploadedCount, indexName),
		IndexName:     indexName,
		UploadedCount: result.UploadedCount,
	}

	if shouldCreateDataView(req.CreateDataView) {
		dataView, dvErr := uploader.createDataView(r.Context(), indexName)
		if dvErr != nil {
			respondUploadError(w, http.StatusBadGateway, "logs uploaded, but data view creation failed: "+dvErr.Error(), indexName, result.UploadedCount)
			return
		}
		resp.DataViewName = dataView.Name
		resp.DataViewURL = dataView.URL
		resp.Message = fmt.Sprintf("Uploaded %d log lines to %q and created data view %q.", result.UploadedCount, indexName, dataView.Name)
	}

	writeJSON(w, http.StatusOK, resp)
}

func shouldCreateDataView(v *bool) bool {
	if v == nil {
		return true
	}
	return *v
}

func buildAuthHeader(req uploadRequest) (string, error) {
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey != "" {
		return "ApiKey " + apiKey, nil
	}

	username := strings.TrimSpace(req.Username)
	password := strings.TrimSpace(req.Password)
	if username == "" || password == "" {
		return "", errors.New("provide either api key, or both username and password")
	}

	token := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	return "Basic " + token, nil
}

func sanitizeIndexName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return defaultIndexName
	}

	var b strings.Builder
	b.Grow(len(s))

	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
			lastDash = false
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
			lastDash = r == '-'
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}

	out := strings.Trim(b.String(), "-_.+")
	if out == "" || out == "." || out == ".." {
		out = defaultIndexName
	}
	if len(out) > 255 {
		out = strings.Trim(out[:255], "-_.+")
		if out == "" {
			out = defaultIndexName
		}
	}
	return out
}

func normalizeElasticsearchHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("host is required")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid host: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("host must use http or https")
	}
	if u.Host == "" {
		return "", errors.New("host must include hostname")
	}
	u.Fragment = ""
	u.RawQuery = ""
	if u.Path == "/" {
		u.Path = ""
	} else {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	return u.String(), nil
}

func endpointURL(baseURL, path string) string {
	base := strings.TrimRight(baseURL, "/")
	if strings.HasPrefix(path, "/") {
		return base + path
	}
	return base + "/" + path
}

func (u *elasticUploader) validateCredentials(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpointURL(u.baseURL, "/_security/_authenticate"), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", u.authHeader)

	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return u.validateReachability(ctx)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp, "credential validation endpoint")
	}
	return nil
}

func (u *elasticUploader) validateReachability(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpointURL(u.baseURL, "/"), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", u.authHeader)

	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp, "Elasticsearch root endpoint")
	}
	return nil
}

func (u *elasticUploader) uploadLogs(ctx context.Context, diagDir, indexName string) (uploadResult, error) {
	var result uploadResult

	logsDir, err := bundle.FindLogsDir(diagDir)
	if err != nil {
		return result, err
	}
	files, err := filepath.Glob(filepath.Join(logsDir, "*.ndjson"))
	if err != nil {
		return result, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return result, fmt.Errorf("no .ndjson files found in %s", logsDir)
	}

	var bulkBody bytes.Buffer
	batchDocs := 0
	flush := func() error {
		if batchDocs == 0 {
			return nil
		}
		uploaded, uploadErr := u.bulkIndex(ctx, bulkBody.Bytes(), batchDocs)
		if uploadErr != nil {
			return uploadErr
		}
		result.UploadedCount += uploaded
		bulkBody.Reset()
		batchDocs = 0
		return nil
	}

	action := []byte(fmt.Sprintf(`{"index":{"_index":"%s"}}`, indexName))
	for _, path := range files {
		if err := scanLogFile(path, func(line []byte) error {
			doc, parseErr := normalizeLogLine(line)
			if parseErr != nil {
				return parseErr
			}
			if _, writeErr := bulkBody.Write(action); writeErr != nil {
				return writeErr
			}
			if writeErr := bulkBody.WriteByte('\n'); writeErr != nil {
				return writeErr
			}
			if _, writeErr := bulkBody.Write(doc); writeErr != nil {
				return writeErr
			}
			if writeErr := bulkBody.WriteByte('\n'); writeErr != nil {
				return writeErr
			}
			batchDocs++
			if batchDocs >= bulkBatchSize {
				return flush()
			}
			return nil
		}); err != nil {
			return result, fmt.Errorf("%s: %w", path, err)
		}
	}

	if err := flush(); err != nil {
		return result, err
	}
	if result.UploadedCount == 0 {
		return result, errors.New("no log lines were uploaded")
	}
	return result, nil
}

func scanLogFile(path string, onLine func([]byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReaderSize(f, 1024*1024)
	lineNo := 0
	for {
		lineBytes, readErr := r.ReadBytes('\n')
		lineNo++

		line := bytes.TrimSpace(lineBytes)
		if len(line) > 0 {
			if err := onLine(line); err != nil {
				return fmt.Errorf("line %d: %w", lineNo, err)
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

func normalizeLogLine(line []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()

	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if err := ensureSingleJSONValue(dec); err != nil {
		return nil, err
	}

	normalized, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("normalizing JSON: %w", err)
	}
	return normalized, nil
}

func ensureSingleJSONValue(dec *json.Decoder) error {
	var trailing any
	err := dec.Decode(&trailing)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("invalid trailing JSON: %w", err)
	}
	return errors.New("line contains multiple JSON values")
}

func (u *elasticUploader) bulkIndex(ctx context.Context, body []byte, expectedDocs int) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL(u.baseURL, "/_bulk"), bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", u.authHeader)
	req.Header.Set("Content-Type", "application/x-ndjson")

	resp, err := u.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, responseError(resp, "bulk upload")
	}

	var out struct {
		Errors bool `json:"errors"`
		Items  []map[string]struct {
			Status int `json:"status"`
			Error  struct {
				Type   string `json:"type"`
				Reason string `json:"reason"`
			} `json:"error"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, fmt.Errorf("decoding bulk response: %w", err)
	}

	if len(out.Items) != expectedDocs {
		return 0, fmt.Errorf("bulk response item count mismatch: expected %d, got %d", expectedDocs, len(out.Items))
	}

	uploaded := 0
	for _, item := range out.Items {
		for _, action := range item {
			if action.Status >= 200 && action.Status < 300 {
				uploaded++
				continue
			}
			return uploaded, fmt.Errorf("bulk item failed (status %d): %s %s", action.Status, action.Error.Type, action.Error.Reason)
		}
	}
	if out.Errors {
		return uploaded, errors.New("bulk response reported errors")
	}
	return uploaded, nil
}

func (u *elasticUploader) createDataView(ctx context.Context, indexName string) (dataViewResult, error) {
	candidates := kibanaHostCandidates(u.baseURL)
	var lastErr error
	for _, kbBase := range candidates {
		dataView, err := u.createDataViewOnHost(ctx, kbBase, indexName)
		if err == nil {
			return dataView, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no Kibana host candidates")
	}
	return dataViewResult{}, lastErr
}

func kibanaHostCandidates(esBase string) []string {
	u, err := url.Parse(esBase)
	if err != nil {
		return []string{esBase}
	}

	var candidates []string
	add := func(v string) {
		for _, existing := range candidates {
			if existing == v {
				return
			}
		}
		candidates = append(candidates, v)
	}

	add(strings.TrimRight(esBase, "/"))

	host := u.Hostname()
	port := u.Port()
	if host != "" && port == "9200" {
		u5601 := *u
		u5601.Host = host + ":5601"
		add(strings.TrimRight(u5601.String(), "/"))
	}

	if strings.Contains(host, ".es.") {
		kbHost := strings.Replace(host, ".es.", ".kb.", 1)
		ukb := *u
		if port != "" {
			ukb.Host = kbHost + ":" + port
		} else {
			ukb.Host = kbHost
		}
		add(strings.TrimRight(ukb.String(), "/"))
	}

	return candidates
}

func (u *elasticUploader) createDataViewOnHost(ctx context.Context, kibanaBase, indexName string) (dataViewResult, error) {
	payload := map[string]any{
		"data_view": map[string]any{
			"name":          indexName,
			"title":         indexName,
			"timeFieldName": "@timestamp",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return dataViewResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL(kibanaBase, "/api/data_views/data_view"), bytes.NewReader(body))
	if err != nil {
		return dataViewResult{}, err
	}
	req.Header.Set("Authorization", u.authHeader)
	req.Header.Set("kbn-xsrf", "clue")
	req.Header.Set("Content-Type", "application/json")

	resp, err := u.client.Do(req)
	if err != nil {
		return dataViewResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusConflict {
		return dataViewResult{
			Name: indexName,
			URL:  endpointURL(kibanaBase, "/app/management/kibana/dataViews"),
		}, nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return dataViewResult{}, responseError(resp, "data view creation on "+kibanaBase)
	}

	var out struct {
		DataView struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Title string `json:"title"`
		} `json:"data_view"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return dataViewResult{}, fmt.Errorf("decoding data view response: %w", err)
	}

	name := out.DataView.Name
	if name == "" {
		name = out.DataView.Title
	}
	if name == "" {
		name = indexName
	}
	link := endpointURL(kibanaBase, "/app/management/kibana/dataViews")
	if out.DataView.ID != "" {
		link = endpointURL(kibanaBase, "/app/management/kibana/dataViews/dataView/"+url.PathEscape(out.DataView.ID))
	}

	return dataViewResult{Name: name, URL: link}, nil
}

func responseError(resp *http.Response, operation string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("%s failed (%d): %s", operation, resp.StatusCode, msg)
}

func respondUploadError(w http.ResponseWriter, status int, message, indexName string, uploadedCount int) {
	writeJSON(w, status, uploadErrorResponse{
		Error:         message,
		IndexName:     indexName,
		UploadedCount: uploadedCount,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
