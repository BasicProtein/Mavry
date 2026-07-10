package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestWorkspaceFileRoutes(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "README.md"), "hello from files")
	writeTestFile(t, filepath.Join(root, "src", "main.go"), "package main")
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	listResponse := authedRequest(t, server, http.MethodGet, "/workspaces/"+workspaceID+"/files?path=", nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}

	var entries []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &entries); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entry count = %d, want 2", len(entries))
	}

	previewResponse := authedRequest(t, server, http.MethodGet, "/workspaces/"+workspaceID+"/files/preview?path=README.md", nil)
	if previewResponse.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", previewResponse.Code, previewResponse.Body.String())
	}

	var preview map[string]any
	if err := json.Unmarshal(previewResponse.Body.Bytes(), &preview); err != nil {
		t.Fatalf("decode preview response: %v", err)
	}
	if preview["content"] != "hello from files" {
		t.Fatalf("content = %q, want hello from files", preview["content"])
	}

	searchResponse := authedRequest(t, server, http.MethodGet, "/workspaces/"+workspaceID+"/files/search?q=package", nil)
	if searchResponse.Code != http.StatusOK {
		t.Fatalf("search status = %d, body = %s", searchResponse.Code, searchResponse.Body.String())
	}

	var results []map[string]any
	if err := json.Unmarshal(searchResponse.Body.Bytes(), &results); err != nil {
		t.Fatalf("decode search response: %v", err)
	}
	if len(results) != 1 || results[0]["path"] != "src/main.go" {
		t.Fatalf("search results = %#v", results)
	}
}

func TestWorkspaceFileRoutesRejectOutsidePath(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	response := authedRequest(t, server, http.MethodGet, "/workspaces/"+workspaceID+"/files/preview?path=../outside.txt", nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestWorkspaceFileMutationRoutes(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	writeBody := []byte(`{"path":"notes/today.md","content":"hello notes"}`)
	writeResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/write", writeBody)
	if writeResponse.Code != http.StatusOK {
		t.Fatalf("write status = %d, body = %s", writeResponse.Code, writeResponse.Body.String())
	}

	var written map[string]any
	if err := json.Unmarshal(writeResponse.Body.Bytes(), &written); err != nil {
		t.Fatalf("decode write response: %v", err)
	}
	if written["path"] != "notes/today.md" {
		t.Fatalf("written path = %q, want notes/today.md", written["path"])
	}

	mkdirResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/directory", []byte(`{"path":"archive"}`))
	if mkdirResponse.Code != http.StatusOK {
		t.Fatalf("mkdir status = %d, body = %s", mkdirResponse.Code, mkdirResponse.Body.String())
	}

	copyBody := []byte(`{"fromPath":"notes/today.md","toPath":"archive/today-copy.md"}`)
	copyResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/copy", copyBody)
	if copyResponse.Code != http.StatusOK {
		t.Fatalf("copy status = %d, body = %s", copyResponse.Code, copyResponse.Body.String())
	}
	var copied map[string]any
	if err := json.Unmarshal(copyResponse.Body.Bytes(), &copied); err != nil {
		t.Fatalf("decode copy response: %v", err)
	}
	if copied["path"] != "archive/today-copy.md" {
		t.Fatalf("copied path = %q, want archive/today-copy.md", copied["path"])
	}

	moveBody := []byte(`{"fromPath":"notes/today.md","toPath":"archive/today.md"}`)
	moveResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/move", moveBody)
	if moveResponse.Code != http.StatusOK {
		t.Fatalf("move status = %d, body = %s", moveResponse.Code, moveResponse.Body.String())
	}

	deleteResponse := authedRequest(t, server, http.MethodDelete, "/workspaces/"+workspaceID+"/files?path=archive/today.md", nil)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", deleteResponse.Code, deleteResponse.Body.String())
	}
}

func TestWorkspaceFileMutationRoutesPublishDirtyEvents(t *testing.T) {
	root := t.TempDir()
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"file.changed"})
	defer subscription.Close()
	_ = receiveFileFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})
	workspaceID := createWorkspaceForTest(t, server, root)

	writeBody := []byte(`{"path":"notes/today.md","content":"hello notes"}`)
	writeResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/write", writeBody)
	if writeResponse.Code != http.StatusOK {
		t.Fatalf("write status = %d, body = %s", writeResponse.Code, writeResponse.Body.String())
	}
	assertFileEvent(t, receiveFileFrame(t, subscription), workspaceID, "notes/today.md", "notes")

	mkdirResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/directory", []byte(`{"path":"archive"}`))
	if mkdirResponse.Code != http.StatusOK {
		t.Fatalf("mkdir status = %d, body = %s", mkdirResponse.Code, mkdirResponse.Body.String())
	}
	assertFileEvent(t, receiveFileFrame(t, subscription), workspaceID, "archive", "")

	copyBody := []byte(`{"fromPath":"notes/today.md","toPath":"archive/today-copy.md"}`)
	copyResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/copy", copyBody)
	if copyResponse.Code != http.StatusOK {
		t.Fatalf("copy status = %d, body = %s", copyResponse.Code, copyResponse.Body.String())
	}
	assertFileEvent(t, receiveFileFrame(t, subscription), workspaceID, "archive/today-copy.md", "archive")

	moveBody := []byte(`{"fromPath":"notes/today.md","toPath":"archive/today.md"}`)
	moveResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/files/move", moveBody)
	if moveResponse.Code != http.StatusOK {
		t.Fatalf("move status = %d, body = %s", moveResponse.Code, moveResponse.Body.String())
	}
	assertFileEvent(t, receiveFileFrame(t, subscription), workspaceID, "archive/today.md", "archive")

	deleteResponse := authedRequest(t, server, http.MethodDelete, "/workspaces/"+workspaceID+"/files?path=archive/today.md", nil)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", deleteResponse.Code, deleteResponse.Body.String())
	}
	assertFileEvent(t, receiveFileFrame(t, subscription), workspaceID, "archive/today.md", "archive")
}

func assertFileEvent(t *testing.T, frame events.ServerFrame, workspaceID string, path string, parentPath string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "file.changed" {
		t.Fatalf("topic = %q, want file.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["path"]; got != path {
		t.Fatalf("payload path = %#v, want %q", got, path)
	}
	if got := frame.Event.Payload["parentPath"]; got != parentPath {
		t.Fatalf("payload parent path = %#v, want %q", got, parentPath)
	}
}

func receiveFileFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	default:
		t.Fatal("missing file frame")
		return events.ServerFrame{}
	}
}

func createWorkspaceForTest(t *testing.T, server http.Handler, root string) string {
	t.Helper()
	body := []byte(`{"name":"Files Project","root":` + mustJSON(root) + `}`)
	response := authedRequest(t, server, http.MethodPost, "/workspaces", body)
	if response.Code != http.StatusCreated {
		t.Fatalf("create workspace status = %d, body = %s", response.Code, response.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}

	id, ok := created["id"].(string)
	if !ok || id == "" {
		t.Fatalf("created workspace id invalid: %#v", created)
	}
	return id
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func authedRequest(t *testing.T, server http.Handler, method string, target string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer secret-token")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder
}
