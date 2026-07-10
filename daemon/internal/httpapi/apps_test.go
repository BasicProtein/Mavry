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

func TestAppRoutesInstallListStartAndStop(t *testing.T) {
	packageDir := t.TempDir()
	writeAppManifest(t, filepath.Join(packageDir, "mavry.app.json"))
	server := NewServer(Config{Token: "secret-token"})

	installRequest := httptest.NewRequest(http.MethodPost, "/workspaces/workspace_1/apps", bytes.NewReader([]byte(`{"packageDir":`+mustJSON(packageDir)+`}`)))
	installRequest.Header.Set("Authorization", "Bearer secret-token")
	installRecorder := httptest.NewRecorder()
	server.ServeHTTP(installRecorder, installRequest)

	if installRecorder.Code != http.StatusCreated {
		t.Fatalf("install status = %d, body = %s", installRecorder.Code, installRecorder.Body.String())
	}

	var installed map[string]any
	if err := json.Unmarshal(installRecorder.Body.Bytes(), &installed); err != nil {
		t.Fatalf("decode install response: %v", err)
	}
	if installed["id"] == "" {
		t.Fatalf("installation id is empty: %#v", installed)
	}
	if installed["status"] != "stopped" {
		t.Fatalf("status = %q, want stopped", installed["status"])
	}
	for _, key := range []string{"dataDir", "logDir", "runDir"} {
		if installed[key] == "" {
			t.Fatalf("%s is empty in install response: %#v", key, installed)
		}
	}
	logs, ok := installed["logs"].(map[string]any)
	if !ok {
		t.Fatalf("logs are missing from install response: %#v", installed)
	}
	if logs["stdoutPath"] == "" || logs["stderrPath"] == "" {
		t.Fatalf("logs are incomplete: %#v", logs)
	}
	if err := os.WriteFile(logs["stdoutPath"].(string), []byte("ready\n"), 0o600); err != nil {
		t.Fatalf("write stdout log: %v", err)
	}
	if err := os.WriteFile(logs["stderrPath"].(string), []byte("warning\n"), 0o600); err != nil {
		t.Fatalf("write stderr log: %v", err)
	}

	logRequest := httptest.NewRequest(http.MethodGet, "/apps/"+installed["id"].(string)+"/logs", nil)
	logRequest.Header.Set("Authorization", "Bearer secret-token")
	logRecorder := httptest.NewRecorder()
	server.ServeHTTP(logRecorder, logRequest)

	if logRecorder.Code != http.StatusOK {
		t.Fatalf("logs status = %d, body = %s", logRecorder.Code, logRecorder.Body.String())
	}
	var appLogs map[string]any
	if err := json.Unmarshal(logRecorder.Body.Bytes(), &appLogs); err != nil {
		t.Fatalf("decode logs response: %v", err)
	}
	if appLogs["stdout"] != "ready\n" || appLogs["stderr"] != "warning\n" {
		t.Fatalf("app logs = %#v", appLogs)
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/workspaces/workspace_1/apps", nil)
	listRequest.Header.Set("Authorization", "Bearer secret-token")
	listRecorder := httptest.NewRecorder()
	server.ServeHTTP(listRecorder, listRequest)

	if listRecorder.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listRecorder.Code, listRecorder.Body.String())
	}

	var listed []map[string]any
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("app count = %d, want 1", len(listed))
	}

	appID := installed["id"].(string)
	startRequest := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/start", nil)
	startRequest.Header.Set("Authorization", "Bearer secret-token")
	startRecorder := httptest.NewRecorder()
	server.ServeHTTP(startRecorder, startRequest)

	if startRecorder.Code != http.StatusOK {
		t.Fatalf("start status = %d, body = %s", startRecorder.Code, startRecorder.Body.String())
	}
	var running map[string]any
	if err := json.Unmarshal(startRecorder.Body.Bytes(), &running); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if running["status"] != "running" {
		t.Fatalf("status = %q, want running", running["status"])
	}

	stopRequest := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/stop", nil)
	stopRequest.Header.Set("Authorization", "Bearer secret-token")
	stopRecorder := httptest.NewRecorder()
	server.ServeHTTP(stopRecorder, stopRequest)

	if stopRecorder.Code != http.StatusOK {
		t.Fatalf("stop status = %d, body = %s", stopRecorder.Code, stopRecorder.Body.String())
	}

	restartRequest := httptest.NewRequest(http.MethodPost, "/apps/"+appID+"/restart", nil)
	restartRequest.Header.Set("Authorization", "Bearer secret-token")
	restartRecorder := httptest.NewRecorder()
	server.ServeHTTP(restartRecorder, restartRequest)

	if restartRecorder.Code != http.StatusOK {
		t.Fatalf("restart status = %d, body = %s", restartRecorder.Code, restartRecorder.Body.String())
	}
	var restarted map[string]any
	if err := json.Unmarshal(restartRecorder.Body.Bytes(), &restarted); err != nil {
		t.Fatalf("decode restart response: %v", err)
	}
	if restarted["status"] != "running" {
		t.Fatalf("status = %q, want running", restarted["status"])
	}

	uninstallRequest := httptest.NewRequest(http.MethodDelete, "/apps/"+appID, nil)
	uninstallRequest.Header.Set("Authorization", "Bearer secret-token")
	uninstallRecorder := httptest.NewRecorder()
	server.ServeHTTP(uninstallRecorder, uninstallRequest)

	if uninstallRecorder.Code != http.StatusOK {
		t.Fatalf("uninstall status = %d, body = %s", uninstallRecorder.Code, uninstallRecorder.Body.String())
	}
	var removed map[string]any
	if err := json.Unmarshal(uninstallRecorder.Body.Bytes(), &removed); err != nil {
		t.Fatalf("decode uninstall response: %v", err)
	}
	if removed["status"] != "uninstalled" {
		t.Fatalf("status = %q, want uninstalled", removed["status"])
	}

	emptyListRequest := httptest.NewRequest(http.MethodGet, "/workspaces/workspace_1/apps", nil)
	emptyListRequest.Header.Set("Authorization", "Bearer secret-token")
	emptyListRecorder := httptest.NewRecorder()
	server.ServeHTTP(emptyListRecorder, emptyListRequest)

	var emptyList []map[string]any
	if err := json.Unmarshal(emptyListRecorder.Body.Bytes(), &emptyList); err != nil {
		t.Fatalf("decode empty list response: %v", err)
	}
	if len(emptyList) != 0 {
		t.Fatalf("app count = %d, want 0", len(emptyList))
	}
}

func TestAppRoutesPublishDirtyEvents(t *testing.T) {
	packageDir := t.TempDir()
	writeAppManifest(t, filepath.Join(packageDir, "mavry.app.json"))
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"app.changed"})
	defer subscription.Close()
	_ = receiveAppFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})

	installResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/apps", []byte(`{"packageDir":`+mustJSON(packageDir)+`}`))
	if installResponse.Code != http.StatusCreated {
		t.Fatalf("install status = %d, body = %s", installResponse.Code, installResponse.Body.String())
	}
	var installed map[string]any
	if err := json.Unmarshal(installResponse.Body.Bytes(), &installed); err != nil {
		t.Fatalf("decode install response: %v", err)
	}
	appID := installed["id"].(string)

	for _, request := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/apps/" + appID + "/start"},
		{http.MethodPost, "/apps/" + appID + "/stop"},
		{http.MethodPost, "/apps/" + appID + "/restart"},
		{http.MethodDelete, "/apps/" + appID},
	} {
		response := authedRequest(t, server, request.method, request.path, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d, body = %s", request.method, request.path, response.Code, response.Body.String())
		}
	}

	var topics []string
	for range 5 {
		select {
		case frame := <-subscription.Frames():
			topics = append(topics, frame.Event.Topic)
			if frame.Type != "event" || frame.Event.WorkspaceID != "workspace_1" || frame.Event.Payload["appId"] != appID {
				t.Fatalf("frame = %#v", frame)
			}
		default:
			t.Fatalf("missing app dirty event, got topics %#v", topics)
		}
	}
	if len(topics) != 5 {
		t.Fatalf("event count = %d, want 5", len(topics))
	}
	for _, topic := range topics {
		if topic != "app.changed" {
			t.Fatalf("topic = %q, want app.changed", topic)
		}
	}
}

func receiveAppFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	default:
		t.Fatal("missing app frame")
		return events.ServerFrame{}
	}
}

func writeAppManifest(t *testing.T, path string) {
	t.Helper()
	content := []byte(`{"schemaVersion":"mavry.app.v1","appId":"notes","version":"0.1.0","name":"Notes","runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	bootstrap := filepath.Join(filepath.Dir(path), "bootstrap.ps1")
	if err := os.WriteFile(bootstrap, []byte(`Write-Output "app ready"; Start-Sleep -Seconds 30`), 0o600); err != nil {
		t.Fatalf("write bootstrap: %v", err)
	}
}
