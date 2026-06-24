// Package logs serves a browser view of the elastic-agent log entries
// found in an elastic-agent diagnostic bundle.
package logs

import (
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/leehinman/clue/internal/app"
)

// Feature implements app.Feature for log entries from elastic-agent logs.
type Feature struct {
	s            *store
	dir          string
	defaultIndex string
}

// New returns an unloaded logs Feature.
func New() *Feature { return &Feature{} }

// Name returns the feature's short identifier.
func (f *Feature) Name() string { return "logs" }

// Prefix returns the URL prefix owned by this feature.
func (f *Feature) Prefix() string { return "/logs" }

// Load parses log entries from the bundle directory into the in-memory store.
func (f *Feature) Load(dir string) error {
	s, err := load(dir)
	if err != nil {
		return err
	}
	f.s = s
	f.dir = dir
	f.defaultIndex = sanitizeIndexName(filepath.Base(filepath.Clean(dir)))
	return nil
}

// Nav returns the nav bar entry for the logs feature.
func (f *Feature) Nav() app.NavItem {
	return app.NavItem{Label: "Logs", Prefix: "/logs"}
}

// Routes returns the HTTP handlers this feature registers.
func (f *Feature) Routes() []app.Route {
	return []app.Route{
		{Pattern: "/logs/", Handler: http.HandlerFunc(f.handleIndex)},
		{Pattern: "/logs/component", Handler: http.HandlerFunc(f.handleComponent)},
		{Pattern: "/logs/raw", Handler: http.HandlerFunc(f.handleRaw)},
		{Pattern: "/logs/upload", Handler: http.HandlerFunc(f.handleUpload)},
	}
}

// --- template data types ---

type idEntry struct {
	ID    string
	Count int
	URL   string
}

type indexData struct {
	Entries      []idEntry
	Total        int
	DefaultIndex string
}

type componentPageData struct {
	ID      string
	Entries []logEntry
	Levels  []string // distinct non-empty levels, sorted
}

// --- templates ---

var indexTmpl = template.Must(template.New("logs-index").Parse(
	`<h1>Log Components</h1>
<p style="color:var(--text-secondary); margin-bottom: 1.5rem;">Browse parsed log files included in the diagnostic bundle. Click on any component to expand and filter its log lines. Click on any log line row to view its structured JSON representation.</p>

<div class="section-controls" style="margin-bottom: 1.5rem;">
  <h2>Components</h2>
  <div style="display: flex; gap: 0.5rem;">
    <button type="button" class="btn btn-sm toggle-all">Expand all</button>
    <button type="button" id="logs-upload-open" class="btn btn-sm btn-primary">Upload to Elasticsearch</button>
  </div>
</div>

<div style="display: flex; flex-direction: column; gap: 0.75rem;">
  {{range .Entries}}
  <details class="collapsible logs-details" id="comp-{{.ID}}" data-url="/logs/component?id={{.ID | urlquery}}&amp;embed=true">
    <summary>
      <span style="display: flex; align-items: center; gap: 0.5rem; font-family: var(--font-mono); font-weight: 600;">
        🪵 {{.ID}}
      </span>
      <span class="count" style="background-color: var(--accent-light); color: var(--accent); padding: 0.15rem 0.5rem; border-radius: var(--radius-sm); font-size: 0.75rem; font-weight: 600;">
        {{.Count}} log entries
      </span>
    </summary>
    <div class="logs-content details-content" style="padding: 1rem 1.25rem; background-color: #fafbfe;">
      <!-- Loaded dynamically -->
    </div>
  </details>
  {{end}}
</div>

<!-- Upload Side Sheet -->
<div id="logs-upload-panel" class="upload-panel" data-default-index="{{.DefaultIndex}}" style="display: none; position: fixed; top: 3.5rem; right: 0; bottom: 0; width: 460px; background-color: var(--bg-card); border-left: 2px solid var(--border); box-shadow: var(--shadow-lg); z-index: 160; flex-direction: column; overflow: hidden; transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1); transform: translateX(100%);">
  <div style="padding: 1rem 1.25rem; border-bottom: 1px solid var(--border); background-color: #f8fafc; display: flex; justify-content: space-between; align-items: center;">
    <h3 style="margin: 0; font-size: 1rem; color: var(--text-primary); display: flex; align-items: center; gap: 0.4rem;">Upload Logs</h3>
    <button id="logs-upload-close" class="btn btn-xs" style="font-weight: bold;">&times; Close</button>
  </div>
  <div style="padding: 1rem 1.25rem; overflow-y: auto; flex: 1; display: flex; flex-direction: column; gap: 1rem;">
    <p style="margin: 0; font-size: 0.85rem;">Provide Elasticsearch details. If an API key is set, it is preferred over username/password.</p>
    <p style="margin: 0; font-size: 0.78rem; color: var(--text-muted); border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.6rem 0.7rem; background-color: #f8fafc;">
      Data view creation uses Kibana and may try the same host, <code>:5601</code>, and Elastic Cloud <code>.kb.</code> host variants automatically.
    </p>
    <form id="logs-upload-form" style="display: flex; flex-direction: column; gap: 0.85rem;">
      <label style="display: flex; flex-direction: column; gap: 0.35rem; font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">
        Elasticsearch Host
        <input id="logs-upload-host" class="btn" type="text" placeholder="https://localhost:9200" style="text-align: left; text-transform: none; cursor: text; box-shadow: none;">
      </label>
      <label style="display: flex; flex-direction: column; gap: 0.35rem; font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">
        Username
        <input id="logs-upload-username" class="btn" type="text" autocomplete="username" style="text-align: left; text-transform: none; cursor: text; box-shadow: none;">
      </label>
      <label style="display: flex; flex-direction: column; gap: 0.35rem; font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">
        Password
        <input id="logs-upload-password" class="btn" type="password" autocomplete="current-password" style="text-align: left; text-transform: none; cursor: text; box-shadow: none;">
      </label>
      <label style="display: flex; flex-direction: column; gap: 0.35rem; font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">
        API Key
        <input id="logs-upload-api-key" class="btn" type="password" placeholder="Base64 or encoded API key" style="text-align: left; text-transform: none; cursor: text; box-shadow: none;">
      </label>
      <label style="display: flex; flex-direction: column; gap: 0.35rem; font-size: 0.8rem; font-weight: 600; color: var(--text-secondary);">
        Index Name (optional)
        <input id="logs-upload-index" class="btn" type="text" placeholder="diagnostic index name" style="text-align: left; text-transform: none; cursor: text; box-shadow: none;">
      </label>
      <p id="logs-upload-index-preview" style="margin: 0; font-size: 0.8rem; color: var(--text-secondary); font-family: var(--font-mono);"></p>
      <label style="display: flex; align-items: center; gap: 0.5rem; font-size: 0.85rem; color: var(--text-primary); cursor: pointer;">
        <input id="logs-upload-create-dataview" type="checkbox" checked>
        Create data view
      </label>
    </form>
    <div id="logs-upload-status" class="upload-status upload-status-info" style="font-size: 0.85rem; border: 1px solid var(--border); border-radius: var(--radius); padding: 0.75rem; background-color: #f8fafc; color: var(--text-secondary);">
      Ready to upload.
    </div>
  </div>
  <div style="padding: 1rem 1.25rem; border-top: 1px solid var(--border); background-color: #f8fafc; display: flex; justify-content: flex-end;">
    <button id="logs-upload-submit" class="btn btn-primary">Upload</button>
  </div>
</div>

<!-- Log Details Side Sheet -->
<div id="det" class="det-panel" style="display: none; position: fixed; top: 3.5rem; right: 0; bottom: 0; width: 480px; background-color: var(--bg-card); border-left: 2px solid var(--border); box-shadow: var(--shadow-lg); z-index: 150; flex-direction: column; overflow: hidden; transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1); transform: translateX(100%);">
  <div style="padding: 1rem 1.25rem; border-bottom: 1px solid var(--border); background-color: #f8fafc; display: flex; justify-content: space-between; align-items: center;">
    <h3 style="margin: 0; font-size: 1rem; color: var(--text-primary); display: flex; align-items: center; gap: 0.4rem;">🪵 Log Entry Details</h3>
    <div style="display: flex; gap: 0.5rem;">
      <button id="det-copy" class="btn btn-xs btn-outline">📋 Copy JSON</button>
      <button id="det-close" class="btn btn-xs" style="font-weight: bold;">&times; Close</button>
    </div>
  </div>
  <div style="padding: 1.25rem; flex: 1; overflow-y: auto; background-color: #0f172a;">
    <pre id="det-pre" style="margin: 0; height: 100%; border: none; box-shadow: none; padding: 0; background-color: transparent; font-size: 0.8rem; color: #f1f5f9;"></pre>
  </div>
</div>

<style>
/* CSS for log level badges */
.level-badge {
  text-align: center;
  min-width: 55px;
}
.level-badge.level-error, .level-badge.level-err, .level-badge.level-fatal {
  background-color: #fee2e2;
  color: #991b1b;
}
.level-badge.level-warn, .level-badge.level-warning {
  background-color: #fef3c7;
  color: #92400e;
}
.level-badge.level-info {
  background-color: #e0f2fe;
  color: #075985;
}
.level-badge.level-debug, .level-badge.level-dbg {
  background-color: #f1f5f9;
  color: #475569;
}
.level-badge.level-trace {
  background-color: #faf5ff;
  color: #6b21a8;
}

.det-panel.open {
  display: flex !important;
  transform: translateX(0) !important;
}

.upload-panel.open {
  display: flex !important;
  transform: translateX(0) !important;
}

.upload-status.upload-status-info {
  border-color: #bfdbfe;
  background-color: #eff6ff;
  color: #1d4ed8;
}

.upload-status.upload-status-error {
  border-color: #fecaca;
  background-color: #fef2f2;
  color: #b91c1c;
}

.upload-status.upload-status-success {
  border-color: #bbf7d0;
  background-color: #f0fdf4;
  color: #166534;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
.spinner {
  vertical-align: middle;
}
</style>

<script>
(function(){
  var logsDetails = document.querySelectorAll('details.logs-details');
  var det = document.getElementById('det');
  var pre = document.getElementById('det-pre');
  var activeRow = null;
  var lastRawJson = "";
  var uploadPanel = document.getElementById('logs-upload-panel');
  var uploadOpenBtn = document.getElementById('logs-upload-open');
  var uploadCloseBtn = document.getElementById('logs-upload-close');
  var uploadSubmitBtn = document.getElementById('logs-upload-submit');
  var uploadStatus = document.getElementById('logs-upload-status');
  var uploadForm = document.getElementById('logs-upload-form');
  var hostInput = document.getElementById('logs-upload-host');
  var usernameInput = document.getElementById('logs-upload-username');
  var passwordInput = document.getElementById('logs-upload-password');
  var apiKeyInput = document.getElementById('logs-upload-api-key');
  var indexInput = document.getElementById('logs-upload-index');
  var createDataViewInput = document.getElementById('logs-upload-create-dataview');
  var indexPreview = document.getElementById('logs-upload-index-preview');
  var defaultIndex = uploadPanel ? (uploadPanel.dataset.defaultIndex || 'diagnostic-logs') : 'diagnostic-logs';

  logsDetails.forEach(function(detail) {
    detail.addEventListener('toggle', function() {
      if (detail.open) {
        var contentDiv = detail.querySelector('.logs-content');
        if (contentDiv && contentDiv.dataset.loaded !== 'true') {
          contentDiv.innerHTML = '<div style="display:flex; align-items:center; gap:0.5rem; color:var(--text-secondary); font-size:0.875rem; padding:0.5rem 0;"><span class="spinner" style="border: 2px solid var(--border); border-top-color: var(--accent); border-radius: 50%; width: 1.25rem; height: 1.25rem; animation: spin 1s linear infinite; display: inline-block;"></span> Loading component log entries...</div>';
          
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
              var container = contentDiv.querySelector('.logs-component-container');
              if (container) {
                applyFilter(container);
              }
            })
            .catch(function(err) {
              contentDiv.innerHTML = '<div style="color:#ef4444; font-size:0.875rem; padding:0.5rem 0;">❌ Failed to load logs: ' + err + '</div>';
            });
        }
      }
    });
  });

  // Global filters using delegation
  document.addEventListener('change', function(e) {
    if (e.target.classList.contains('logs-lvl-sel')) {
      applyFilter(e.target.closest('.logs-component-container'));
    }
  });

  document.addEventListener('input', function(e) {
    if (e.target.classList.contains('logs-search-input')) {
      applyFilter(e.target.closest('.logs-component-container'));
    }
  });

  function applyFilter(container) {
    if (!container) return;
    var sel = container.querySelector('.logs-lvl-sel');
    var searchInput = container.querySelector('.logs-search-input');
    var countEl = container.querySelector('.logs-shown-count');
    var rows = Array.from(container.querySelectorAll('.log-row'));
    
    var lvl = sel ? sel.value.toLowerCase() : '';
    var query = searchInput ? searchInput.value.toLowerCase().trim() : '';
    var visibleCount = 0;
    
    rows.forEach(function(r) {
      var rowLvl = (r.dataset.level || '').toLowerCase();
      var textContent = r.textContent.toLowerCase();
      
      var matchLvl = !lvl || rowLvl === lvl;
      var matchQuery = !query || textContent.includes(query);
      
      var show = matchLvl && matchQuery;
      r.style.display = show ? '' : 'none';
      if (show) visibleCount++;
    });
    
    if (countEl) {
      countEl.textContent = visibleCount + ' of ' + rows.length + ' shown';
    }
  }

  // Row selection handler
  document.addEventListener('click', function(e) {
    var row = e.target.closest('.log-row');
    if (row) {
      e.preventDefault();
      openDetails(row);
    }
  });

  function openDetails(row) {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
    }
    activeRow = row;
    activeRow.style.backgroundColor = 'var(--accent-light)';
    
    pre.textContent = 'Loading details…';
    det.classList.add('open');
    
    var compID = row.dataset.compId;
    var idx = row.dataset.idx;
    fetch('/logs/raw?id=' + encodeURIComponent(compID) + '&idx=' + idx)
      .then(function(res) { return res.text(); })
      .then(function(txt) {
        lastRawJson = txt;
        try { 
          pre.textContent = JSON.stringify(JSON.parse(txt), null, 2); 
        } catch(e) { 
          pre.textContent = txt; 
        }
      })
      .catch(function(e) { 
        pre.textContent = 'Error loading log: ' + e; 
        lastRawJson = "";
      });
  }

  function closeDetails() {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
      activeRow = null;
    }
    det.classList.remove('open');
  }

  function openUploadPanel() {
    if (!uploadPanel) return;
    uploadPanel.classList.add('open');
    renderIndexPreview();
    if (hostInput) hostInput.focus();
  }

  function closeUploadPanel() {
    if (!uploadPanel) return;
    uploadPanel.classList.remove('open');
  }

  function escapeHTML(value) {
    return String(value || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function sanitizeIndexName(raw) {
    var value = String(raw || '').trim().toLowerCase();
    if (!value) return 'diagnostic-logs';

    var out = '';
    var lastDash = false;
    for (var i = 0; i < value.length; i++) {
      var ch = value[i];
      var isAlpha = ch >= 'a' && ch <= 'z';
      var isDigit = ch >= '0' && ch <= '9';
      if (isAlpha || isDigit || ch === '-' || ch === '_' || ch === '.') {
        out += ch;
        lastDash = ch === '-';
      } else if (!lastDash) {
        out += '-';
        lastDash = true;
      }
    }
    out = out.replace(/^[-_.+]+/, '').replace(/[-_.+]+$/, '');
    if (!out || out === '.' || out === '..') {
      out = 'diagnostic-logs';
    }
    if (out.length > 255) {
      out = out.slice(0, 255).replace(/^[-_.+]+/, '').replace(/[-_.+]+$/, '');
      if (!out) out = 'diagnostic-logs';
    }
    return out;
  }

  function resolveIndexName() {
    if (!indexInput) return defaultIndex;
    var raw = indexInput.value.trim();
    if (!raw) return defaultIndex;
    return sanitizeIndexName(raw);
  }

  function renderIndexPreview() {
    if (!indexPreview) return;
    var raw = indexInput ? indexInput.value.trim() : '';
    var effective = resolveIndexName();
    if (!raw) {
      indexPreview.textContent = 'No index name provided. Will use diagnostic index: ' + effective;
    } else if (raw !== effective) {
      indexPreview.textContent = 'Index name will be sanitized to: ' + effective;
    } else {
      indexPreview.textContent = 'Index name to use: ' + effective;
    }
  }

  function setUploadStatus(message, kind, asHTML) {
    if (!uploadStatus) return;
    uploadStatus.classList.remove('upload-status-info', 'upload-status-error', 'upload-status-success');
    if (kind === 'error') {
      uploadStatus.classList.add('upload-status-error');
    } else if (kind === 'success') {
      uploadStatus.classList.add('upload-status-success');
    } else {
      uploadStatus.classList.add('upload-status-info');
    }
    if (asHTML) {
      uploadStatus.innerHTML = message;
    } else {
      uploadStatus.textContent = message;
    }
  }

  function parseResponseJSON(res) {
    return res.text().then(function(text) {
      if (!text) return {};
      try {
        return JSON.parse(text);
      } catch (e) {
        return { error: text };
      }
    });
  }

  if (uploadOpenBtn) {
    uploadOpenBtn.addEventListener('click', function(e) {
      e.preventDefault();
      openUploadPanel();
    });
  }

  if (uploadCloseBtn) {
    uploadCloseBtn.addEventListener('click', function(e) {
      e.preventDefault();
      closeUploadPanel();
    });
  }

  if (indexInput) {
    indexInput.addEventListener('input', renderIndexPreview);
    renderIndexPreview();
  }

  if (uploadForm) {
    uploadForm.addEventListener('submit', function(e) {
      e.preventDefault();
      if (uploadSubmitBtn) {
        uploadSubmitBtn.click();
      }
    });
  }

  if (uploadSubmitBtn) {
    uploadSubmitBtn.addEventListener('click', function(e) {
      e.preventDefault();

      var host = hostInput ? hostInput.value.trim() : '';
      var username = usernameInput ? usernameInput.value.trim() : '';
      var password = passwordInput ? passwordInput.value.trim() : '';
      var apiKey = apiKeyInput ? apiKeyInput.value.trim() : '';
      var rawIndex = indexInput ? indexInput.value.trim() : '';
      var resolvedIndex = resolveIndexName();
      var createDataView = !!(createDataViewInput && createDataViewInput.checked);

      if (!host) {
        setUploadStatus('Host is required.', 'error');
        return;
      }
      if (!apiKey && (!username || !password)) {
        setUploadStatus('Provide API key, or both username and password.', 'error');
        return;
      }

      if (!rawIndex) {
        setUploadStatus('No index name provided. Logs will be uploaded to "' + resolvedIndex + '". Upload started...', 'info');
      } else if (rawIndex !== resolvedIndex) {
        setUploadStatus('Index name sanitized to "' + resolvedIndex + '". Upload started...', 'info');
      } else {
        setUploadStatus('Upload started for index "' + resolvedIndex + '"...', 'info');
      }

      var originalLabel = uploadSubmitBtn.textContent;
      uploadSubmitBtn.disabled = true;
      uploadSubmitBtn.textContent = 'Uploading...';

      fetch('/logs/upload', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          host: host,
          username: username,
          password: password,
          api_key: apiKey,
          index_name: rawIndex,
          create_data_view: createDataView
        })
      })
        .then(function(res) {
          return parseResponseJSON(res).then(function(payload) {
            if (!res.ok) {
              throw { payload: payload };
            }
            return payload;
          });
        })
        .then(function(payload) {
          var html = 'Uploaded <strong>' + escapeHTML(payload.uploaded_count) + '</strong> log lines to <strong>' + escapeHTML(payload.index_name) + '</strong>.';
          if (payload.data_view_name) {
            html += ' Data view <strong>' + escapeHTML(payload.data_view_name) + '</strong> created';
            if (payload.data_view_url) {
              html += ' - <a href="' + escapeHTML(payload.data_view_url) + '" target="_blank" rel="noopener noreferrer">Open data view</a>.';
            } else {
              html += '.';
            }
          }
          setUploadStatus(html, 'success', true);
        })
        .catch(function(err) {
          var payload = err && err.payload ? err.payload : {};
          var msg = payload.error || 'Upload failed';
          if (payload.index_name) {
            msg += ' (index: ' + payload.index_name + ')';
          }
          if (payload.uploaded_count) {
            msg += '. Uploaded before failure: ' + payload.uploaded_count;
          }
          setUploadStatus(msg, 'error');
        })
        .finally(function() {
          uploadSubmitBtn.disabled = false;
          uploadSubmitBtn.textContent = originalLabel;
        });
    });
  }

  document.getElementById('det-close').addEventListener('click', function(e) {
    e.preventDefault();
    closeDetails();
  });

  // ESC key closes the detail panel
  window.addEventListener('keydown', function(e) {
    if (e.key === 'Escape') {
      closeUploadPanel();
      closeDetails();
    }
  });

  // Clipboard copy
  document.getElementById('det-copy').addEventListener('click', function(e) {
    e.preventDefault();
    if (!lastRawJson) return;
    
    var copyBtn = e.target;
    var originalText = copyBtn.textContent;
    
    navigator.clipboard.writeText(lastRawJson)
      .then(function() {
        copyBtn.textContent = '✅ Copied!';
        copyBtn.style.borderColor = '#10b981';
        copyBtn.style.color = '#10b981';
        setTimeout(function() {
          copyBtn.textContent = originalText;
          copyBtn.style.borderColor = '';
          copyBtn.style.color = '';
        }, 2000);
      })
      .catch(function(err) {
        alert('Failed to copy JSON: ' + err);
      });
  });
})();
</script>`))

var componentTmpl = template.Must(template.New("logs-component").Parse(
	`<p><a href="/logs/" class="back-link">&#8592; Back to Log Components</a></p>
<h1>🪵 Logs: {{.ID}}</h1>
<p style="color: var(--text-secondary); margin-bottom: 1.5rem;">Showing <strong>{{len .Entries}}</strong> log entries parsed from this component's log files.</p>

<div class="logs-component-container" data-comp-id="{{.ID}}">
  <div class="card" style="margin-bottom: 1.5rem; padding: 1rem; display: flex; flex-wrap: wrap; gap: 1rem; align-items: center; justify-content: space-between; background-color: #ffffff;">
    <div style="display: flex; flex-wrap: wrap; gap: 1.5rem; align-items: center;">
      <div>
        <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Filter Level</label>
        <select class="btn btn-sm logs-lvl-sel" style="height: 2.25rem; font-size: 0.85rem; padding-right: 2rem; background-color: white; border-color: var(--border);">
          <option value="">All Levels</option>
          {{range .Levels}}<option value="{{.}}">{{.}}</option>{{end}}
        </select>
      </div>
      <div>
        <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Search Log Content</label>
        <input type="text" class="btn btn-sm logs-search-input" placeholder="Search message, timestamps..." style="height: 2.25rem; font-size: 0.85rem; text-align: left; width: 320px; padding: 0 0.75rem; text-transform: none; cursor: text; box-shadow: none; background-color: white; border-color: var(--border);">
      </div>
    </div>
    <div style="text-align: right;">
      <span class="badge logs-shown-count" style="background-color: var(--accent-light); color: var(--accent); padding: 0.4rem 0.75rem; border-radius: var(--radius); font-size: 0.85rem; font-weight: 600; font-family: var(--font-mono);">
        {{len .Entries}} shown
      </span>
    </div>
  </div>

  <div style="overflow-x: auto; margin-bottom: 2rem;">
    <table class="logs-table" style="margin: 0; width: 100%;">
      <thead>
        <tr>
          <th style="width: 220px;">Timestamp</th>
          <th style="width: 100px;">Level</th>
          <th>Message</th>
        </tr>
      </thead>
      <tbody>
        {{range $i, $e := .Entries}}
        <tr class="log-row" data-idx="{{$i}}" data-level="{{$e.Level}}" data-comp-id="{{$.ID}}" style="cursor: pointer; transition: background-color 0.1s ease;">
          <td style="white-space: nowrap; font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-secondary);">{{$e.Timestamp.Format "2006-01-02 15:04:05.000"}}</td>
          <td>
            <span class="level-badge level-{{if $e.Level}}{{$e.Level}}{{else}}info{{end}}" style="display: inline-block; font-size: 0.7rem; font-weight: 700; text-transform: uppercase; padding: 0.15rem 0.4rem; border-radius: var(--radius-sm); font-family: var(--font-sans);">
              {{if $e.Level}}{{$e.Level}}{{else}}info{{end}}
            </span>
          </td>
          <td style="font-family: var(--font-mono); font-size: 0.825rem; word-break: break-all; color: #1e293b;">{{$e.Message}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </div>
</div>

<!-- Log Details Side Sheet -->
<div id="det" class="det-panel" style="display: none; position: fixed; top: 3.5rem; right: 0; bottom: 0; width: 480px; background-color: var(--bg-card); border-left: 2px solid var(--border); box-shadow: var(--shadow-lg); z-index: 150; flex-direction: column; overflow: hidden; transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1); transform: translateX(100%);">
  <div style="padding: 1rem 1.25rem; border-bottom: 1px solid var(--border); background-color: #f8fafc; display: flex; justify-content: space-between; align-items: center;">
    <h3 style="margin: 0; font-size: 1rem; color: var(--text-primary); display: flex; align-items: center; gap: 0.4rem;">🪵 Log Entry Details</h3>
    <div style="display: flex; gap: 0.5rem;">
      <button id="det-copy" class="btn btn-xs btn-outline">📋 Copy JSON</button>
      <button id="det-close" class="btn btn-xs" style="font-weight: bold;">&times; Close</button>
    </div>
  </div>
  <div style="padding: 1.25rem; flex: 1; overflow-y: auto; background-color: #0f172a;">
    <pre id="det-pre" style="margin: 0; height: 100%; border: none; box-shadow: none; padding: 0; background-color: transparent; font-size: 0.8rem; color: #f1f5f9;"></pre>
  </div>
</div>

<style>
/* CSS for log level badges */
.level-badge {
  text-align: center;
  min-width: 55px;
}
.level-badge.level-error, .level-badge.level-err, .level-badge.level-fatal {
  background-color: #fee2e2;
  color: #991b1b;
}
.level-badge.level-warn, .level-badge.level-warning {
  background-color: #fef3c7;
  color: #92400e;
}
.level-badge.level-info {
  background-color: #e0f2fe;
  color: #075985;
}
.level-badge.level-debug, .level-badge.level-dbg {
  background-color: #f1f5f9;
  color: #475569;
}
.level-badge.level-trace {
  background-color: #faf5ff;
  color: #6b21a8;
}

.det-panel.open {
  display: flex !important;
  transform: translateX(0) !important;
}
</style>

<script>
(function(){
  var container = document.querySelector('.logs-component-container');
  var det = document.getElementById('det');
  var pre = document.getElementById('det-pre');
  var activeRow = null;
  var lastRawJson = "";

  function applyFilter() {
    var sel = container.querySelector('.logs-lvl-sel');
    var searchInput = container.querySelector('.logs-search-input');
    var countEl = container.querySelector('.logs-shown-count');
    var rows = Array.from(container.querySelectorAll('.log-row'));
    
    var lvl = sel ? sel.value.toLowerCase() : '';
    var query = searchInput ? searchInput.value.toLowerCase().trim() : '';
    var visibleCount = 0;
    
    rows.forEach(function(r) {
      var rowLvl = (r.dataset.level || '').toLowerCase();
      var textContent = r.textContent.toLowerCase();
      
      var matchLvl = !lvl || rowLvl === lvl;
      var matchQuery = !query || textContent.includes(query);
      
      var show = matchLvl && matchQuery;
      r.style.display = show ? '' : 'none';
      if (show) visibleCount++;
    });
    
    if (countEl) {
      countEl.textContent = visibleCount + ' of ' + rows.length + ' shown';
    }
  }

  if (container) {
    var sel = container.querySelector('.logs-lvl-sel');
    var searchInput = container.querySelector('.logs-search-input');
    if (sel) sel.addEventListener('change', applyFilter);
    if (searchInput) searchInput.addEventListener('input', applyFilter);
    applyFilter();
  }

  document.addEventListener('click', function(e) {
    var row = e.target.closest('.log-row');
    if (row) {
      e.preventDefault();
      openDetails(row);
    }
  });

  function openDetails(row) {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
    }
    activeRow = row;
    activeRow.style.backgroundColor = 'var(--accent-light)';
    
    pre.textContent = 'Loading details…';
    det.classList.add('open');
    
    var compID = row.dataset.compId;
    var idx = row.dataset.idx;
    fetch('/logs/raw?id=' + encodeURIComponent(compID) + '&idx=' + idx)
      .then(function(res) { return res.text(); })
      .then(function(txt) {
        lastRawJson = txt;
        try { 
          pre.textContent = JSON.stringify(JSON.parse(txt), null, 2); 
        } catch(e) { 
          pre.textContent = txt; 
        }
      })
      .catch(function(e) { 
        pre.textContent = 'Error loading log: ' + e; 
        lastRawJson = "";
      });
  }

  function closeDetails() {
    if (activeRow) {
      activeRow.style.backgroundColor = '';
      activeRow = null;
    }
    det.classList.remove('open');
  }

  document.getElementById('det-close').addEventListener('click', function(e) {
    e.preventDefault();
    closeDetails();
  });

  window.addEventListener('keydown', function(e) {
    if (e.key === 'Escape') {
      closeDetails();
    }
  });

  document.getElementById('det-copy').addEventListener('click', function(e) {
    e.preventDefault();
    if (!lastRawJson) return;
    
    var copyBtn = e.target;
    var originalText = copyBtn.textContent;
    
    navigator.clipboard.writeText(lastRawJson)
      .then(function() {
        copyBtn.textContent = '✅ Copied!';
        copyBtn.style.borderColor = '#10b981';
        copyBtn.style.color = '#10b981';
        setTimeout(function() {
          copyBtn.textContent = originalText;
          copyBtn.style.borderColor = '';
          copyBtn.style.color = '';
        }, 2000);
      })
      .catch(function(err) {
        alert('Failed to copy JSON: ' + err);
      });
  });
})();
</script>`))

var componentEmbedTmpl = template.Must(template.New("logs-component-embed").Parse(
	`<div class="logs-component-container" data-comp-id="{{.ID}}">
  <div class="card" style="margin-bottom: 1.5rem; padding: 1rem; display: flex; flex-wrap: wrap; gap: 1rem; align-items: center; justify-content: space-between; background-color: #ffffff;">
    <div style="display: flex; flex-wrap: wrap; gap: 1.5rem; align-items: center;">
      <div>
        <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Filter Level</label>
        <select class="btn btn-sm logs-lvl-sel" style="height: 2.25rem; font-size: 0.85rem; padding-right: 2rem; background-color: white; border-color: var(--border);">
          <option value="">All Levels</option>
          {{range .Levels}}<option value="{{.}}">{{.}}</option>{{end}}
        </select>
      </div>
      <div>
        <label style="font-size: 0.8rem; font-weight: 600; color: var(--text-secondary); margin-bottom: 0.25rem; display: block;">Search Log Content</label>
        <input type="text" class="btn btn-sm logs-search-input" placeholder="Search message, timestamps..." style="height: 2.25rem; font-size: 0.85rem; text-align: left; width: 320px; padding: 0 0.75rem; text-transform: none; cursor: text; box-shadow: none; background-color: white; border-color: var(--border);">
      </div>
    </div>
    <div style="text-align: right;">
      <span class="badge logs-shown-count" style="background-color: var(--accent-light); color: var(--accent); padding: 0.4rem 0.75rem; border-radius: var(--radius); font-size: 0.85rem; font-weight: 600; font-family: var(--font-mono);">
        {{len .Entries}} shown
      </span>
    </div>
  </div>

  <div style="overflow-x: auto; margin-bottom: 1.5rem;">
    <table class="logs-table" style="margin: 0; width: 100%;">
      <thead>
        <tr>
          <th style="width: 220px;">Timestamp</th>
          <th style="width: 100px;">Level</th>
          <th>Message</th>
        </tr>
      </thead>
      <tbody>
        {{range $i, $e := .Entries}}
        <tr class="log-row" data-idx="{{$i}}" data-level="{{$e.Level}}" data-comp-id="{{$.ID}}" style="cursor: pointer; transition: background-color 0.1s ease;">
          <td style="white-space: nowrap; font-family: var(--font-mono); font-size: 0.8rem; color: var(--text-secondary);">{{$e.Timestamp.Format "2006-01-02 15:04:05.000"}}</td>
          <td>
            <span class="level-badge level-{{if $e.Level}}{{$e.Level}}{{else}}info{{end}}" style="display: inline-block; font-size: 0.7rem; font-weight: 700; text-transform: uppercase; padding: 0.15rem 0.4rem; border-radius: var(--radius-sm); font-family: var(--font-sans);">
              {{if $e.Level}}{{$e.Level}}{{else}}info{{end}}
            </span>
          </td>
          <td style="font-family: var(--font-mono); font-size: 0.825rem; word-break: break-all; color: #1e293b;">{{$e.Message}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </div>
</div>`))

// --- handlers ---

func (f *Feature) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/logs/" {
		http.NotFound(w, r)
		return
	}
	entries := make([]idEntry, len(f.s.ids))
	total := 0
	for i, id := range f.s.ids {
		count := len(f.s.byComponent[id])
		q := url.Values{"id": {id}}
		entries[i] = idEntry{ID: id, Count: count, URL: "/logs/component?" + q.Encode()}
		total += count
	}
	app.Render(w, r, indexTmpl, indexData{
		Entries:      entries,
		Total:        total,
		DefaultIndex: f.defaultIndex,
	})
}

func (f *Feature) handleComponent(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	entries, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	seen := make(map[string]bool)
	for _, e := range entries {
		if e.Level != "" {
			seen[e.Level] = true
		}
	}
	levels := make([]string, 0, len(seen))
	for l := range seen {
		levels = append(levels, l)
	}
	sort.Strings(levels)

	embed := r.URL.Query().Get("embed") == "true"
	if embed {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = componentEmbedTmpl.Execute(w, componentPageData{
			ID:      id,
			Entries: entries,
			Levels:  levels,
		})
	} else {
		app.Render(w, r, componentTmpl, componentPageData{
			ID:      id,
			Entries: entries,
			Levels:  levels,
		})
	}
}

func (f *Feature) handleRaw(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	entries, ok := f.s.byComponent[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	idx, err := strconv.Atoi(r.URL.Query().Get("idx"))
	if err != nil || idx < 0 || idx >= len(entries) {
		http.Error(w, "bad idx", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(entries[idx].Raw)
}
