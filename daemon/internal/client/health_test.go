package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetHealthReadsDaemonStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("path = %s, want /health", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer token-value" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"service":"mavry-daemon","status":"ok"}`))
	}))
	defer server.Close()

	health, err := GetHealth(server.URL, "token-value")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}

	if health.Status != "ok" {
		t.Fatalf("status = %q, want ok", health.Status)
	}
	if health.Service != "mavry-daemon" {
		t.Fatalf("service = %q, want mavry-daemon", health.Service)
	}
}
