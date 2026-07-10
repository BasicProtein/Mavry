package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestCreateAndListWorkspaceRoutes(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})

	createBody := []byte(`{"name":"Core Project","root":` + mustJSON(root) + `}`)
	createRequest := httptest.NewRequest(http.MethodPost, "/workspaces", bytes.NewReader(createBody))
	createRequest.Header.Set("Authorization", "Bearer secret-token")
	createRecorder := httptest.NewRecorder()
	server.ServeHTTP(createRecorder, createRequest)

	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRecorder.Code, createRecorder.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created["id"] == "" {
		t.Fatalf("created id is empty: %#v", created)
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/workspaces", nil)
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
		t.Fatalf("workspace count = %d, want 1", len(listed))
	}
	if listed[0]["name"] != "Core Project" {
		t.Fatalf("workspace name = %q, want Core Project", listed[0]["name"])
	}
}

func TestWorkspaceRoutesPublishDirtyEvents(t *testing.T) {
	root := t.TempDir()
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"workspace.changed"})
	defer subscription.Close()
	_ = receiveWorkspaceFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})

	createBody := []byte(`{"name":"Core Project","root":` + mustJSON(root) + `}`)
	response := authedRequest(t, server, http.MethodPost, "/workspaces", createBody)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", response.Code, response.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	workspaceID := created["id"].(string)
	frame := receiveWorkspaceFrame(t, subscription)
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "workspace.changed" {
		t.Fatalf("topic = %q, want workspace.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["workspaceId"]; got != workspaceID {
		t.Fatalf("payload workspace id = %#v, want %q", got, workspaceID)
	}
}

func TestWorkbenchSnapshotRoutes(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	body := []byte(`{"version":1,"activeNode":"node_app","nodes":[{"id":"node_app","kind":"app","title":"Notes","state":{"runtimeUrl":"http://127.0.0.1:48111"}}]}`)
	saveRequest := httptest.NewRequest(http.MethodPut, "/workspaces/workspace_1/workbench", bytes.NewReader(body))
	saveRequest.Header.Set("Authorization", "Bearer secret-token")
	saveRecorder := httptest.NewRecorder()
	server.ServeHTTP(saveRecorder, saveRequest)

	if saveRecorder.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %s", saveRecorder.Code, saveRecorder.Body.String())
	}

	loadRequest := httptest.NewRequest(http.MethodGet, "/workspaces/workspace_1/workbench", nil)
	loadRequest.Header.Set("Authorization", "Bearer secret-token")
	loadRecorder := httptest.NewRecorder()
	server.ServeHTTP(loadRecorder, loadRequest)

	if loadRecorder.Code != http.StatusOK {
		t.Fatalf("load status = %d, body = %s", loadRecorder.Code, loadRecorder.Body.String())
	}

	var snapshot map[string]any
	if err := json.Unmarshal(loadRecorder.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	if snapshot["workspaceId"] != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", snapshot["workspaceId"])
	}
	if snapshot["activeNode"] != "node_app" {
		t.Fatalf("active node = %q, want node_app", snapshot["activeNode"])
	}
	nodes := snapshot["nodes"].([]any)
	state := nodes[0].(map[string]any)["state"].(map[string]any)
	if state["runtimeUrl"] != "http://127.0.0.1:48111" {
		t.Fatalf("node state = %#v", state)
	}
}

func TestWorkbenchSnapshotRouteRejectsMissingActiveNode(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	body := []byte(`{"version":1,"activeNode":"node_missing","nodes":[{"id":"node_files","kind":"files","title":"Files"}]}`)
	response := authedRequest(t, server, http.MethodPut, "/workspaces/workspace_1/workbench", body)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("save status = %d, body = %s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("active workbench node was not found")) {
		t.Fatalf("response body = %s", response.Body.String())
	}
}

func TestWorkbenchSnapshotRoutesPublishDirtyEvents(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"workbench.changed"})
	defer subscription.Close()
	_ = receiveWorkspaceFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})

	body := []byte(`{"version":1,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"}]}`)
	response := authedRequest(t, server, http.MethodPut, "/workspaces/workspace_1/workbench", body)
	if response.Code != http.StatusOK {
		t.Fatalf("save status = %d, body = %s", response.Code, response.Body.String())
	}

	frame := receiveWorkspaceFrame(t, subscription)
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "workbench.changed" {
		t.Fatalf("topic = %q, want workbench.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", frame.Event.WorkspaceID)
	}
	if got := frame.Event.Payload["workspaceId"]; got != "workspace_1" {
		t.Fatalf("payload workspace id = %#v, want workspace_1", got)
	}
}

func receiveWorkspaceFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	default:
		t.Fatal("missing workspace frame")
		return events.ServerFrame{}
	}
}

func mustJSON(value string) string {
	content, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(content)
}
