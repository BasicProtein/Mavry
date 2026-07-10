package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthDoesNotRequireBearerToken(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}

	if body["status"] != "ok" {
		t.Fatalf("status field = %q, want ok", body["status"])
	}
	if body["service"] != "mavry-daemon" {
		t.Fatalf("service field = %q, want mavry-daemon", body["service"])
	}
}

func TestProtectedRoutesRejectMissingBearerToken(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/workspaces", nil)
	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	if body["code"] != "unauthorized" {
		t.Fatalf("code = %q, want unauthorized", body["code"])
	}
}

func TestProtectedRoutesAcceptConfiguredBearerToken(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/workspaces", nil)
	request.Header.Set("Authorization", "Bearer secret-token")
	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestDefaultListenAddressUsesLoopback(t *testing.T) {
	config := DefaultConfig()

	if config.Addr != "127.0.0.1:0" {
		t.Fatalf("addr = %q, want loopback random port", config.Addr)
	}
}
