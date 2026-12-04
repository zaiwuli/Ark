package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zaiwuli/Ark/internal/config"
)

func TestArchiverProxyRedirectPreservesQuery(t *testing.T) {
	srv := NewServer(config.Config{
		NoAuth:      true,
		ArchiverURL: "http://127.0.0.1:5657",
	}, nil, nil, nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/archiver?embed=1&theme=light", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected status 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/archiver/?embed=1&theme=light" {
		t.Fatalf("expected Location /archiver/?embed=1&theme=light, got %q", loc)
	}
}

func TestArchiverProxyForwardsPostStripsPrefixPreservesHostAndHeaders(t *testing.T) {
	var gotPath string
	var gotHost string
	var gotPrefix string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotHost = r.Host
		gotPrefix = r.Header.Get("X-Forwarded-Prefix")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	srv := NewServer(config.Config{
		NoAuth:      true,
		ArchiverURL: upstream.URL,
	}, nil, nil, nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "http://example.local:5656/archiver/api/v1/scan", strings.NewReader(`{}`))
	req.Host = "example.local:5656"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if gotPath != "/api/v1/scan" {
		t.Fatalf("expected upstream path /api/v1/scan, got %q", gotPath)
	}
	if gotHost != "example.local:5656" {
		t.Fatalf("expected upstream Host example.local:5656, got %q", gotHost)
	}
	if gotPrefix != "/archiver" {
		t.Fatalf("expected X-Forwarded-Prefix /archiver, got %q", gotPrefix)
	}
	xfo := rec.Header().Values("X-Frame-Options")
	if len(xfo) != 1 || xfo[0] != "SAMEORIGIN" {
		t.Fatalf("expected single X-Frame-Options=SAMEORIGIN, got %v", xfo)
	}
}

func TestArchiverProxyUnavailableReturnsJSONAndHTML(t *testing.T) {
	// Point to an unserved local port.
	srv := NewServer(config.Config{
		NoAuth:      true,
		ArchiverURL: "http://127.0.0.1:1",
	}, nil, nil, nil, nil, nil)

	apiReq := httptest.NewRequest(http.MethodGet, "/archiver/api/v1/status", nil)
	apiRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(apiRec, apiReq)

	if apiRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for API, got %d", apiRec.Code)
	}
	if ct := apiRec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("expected application/json Content-Type, got %q", ct)
	}
	var payload map[string]string
	if err := json.Unmarshal(apiRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if payload["error"] != "ARCHIVER_UNAVAILABLE" {
		t.Fatalf("expected error ARCHIVER_UNAVAILABLE, got %q", payload["error"])
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/archiver/?theme=light", nil)
	pageRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pageRec, pageReq)

	if pageRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for page, got %d", pageRec.Code)
	}
	if ct := pageRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html Content-Type, got %q", ct)
	}
	if !strings.Contains(pageRec.Body.String(), "重新加载") {
		t.Fatalf("expected HTML fallback to contain 重新加载")
	}
}
