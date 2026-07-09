package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("ORANGECORE_TEST_VALUE", "  configured  ")

	if got := envOrDefault("ORANGECORE_TEST_VALUE", "fallback"); got != "configured" {
		t.Fatalf("envOrDefault returned %q", got)
	}

	if got := envOrDefault("ORANGECORE_TEST_EMPTY", "fallback"); got != "fallback" {
		t.Fatalf("envOrDefault fallback returned %q", got)
	}
}

func TestHealthHandler(t *testing.T) {
	recorder := httptest.NewRecorder()
	handler := jsonHandler(func() healthResponse {
		return healthResponse{Status: "ok", Service: "orangecore-edge", Version: version}
	})

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	var body healthResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if body.Status != "ok" || body.Service != "orangecore-edge" {
		t.Fatalf("unexpected health body: %+v", body)
	}
}

func TestStaticOrDiagnosticHandlerServesSPAAndAssets(t *testing.T) {
	webDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("kiosk index"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(webDir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log('ok')"), 0644); err != nil {
		t.Fatal(err)
	}

	handler := staticOrDiagnosticHandler(webDir)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "console.log") {
		t.Fatalf("asset response code=%d body=%q", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/nested/route", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "kiosk index") {
		t.Fatalf("SPA fallback code=%d body=%q", recorder.Code, recorder.Body.String())
	}
}

func TestStaticOrDiagnosticHandlerWhenWebDistMissing(t *testing.T) {
	handler := staticOrDiagnosticHandler(t.TempDir())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected diagnostic page 200, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "Edge Service") {
		t.Fatalf("expected diagnostic page, got %q", recorder.Body.String())
	}
}

func TestStaticHandlerDoesNotServeUnknownAPI(t *testing.T) {
	handler := staticOrDiagnosticHandler(t.TempDir())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/missing", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown API route, got %d", recorder.Code)
	}
}
