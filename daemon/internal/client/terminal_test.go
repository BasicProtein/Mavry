package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateTerminalSendsWorkspaceRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/workspaces/workspace_1/terminals" {
			t.Fatalf("path = %s, want terminal create route", r.URL.Path)
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["columns"] != float64(100) {
			t.Fatalf("columns = %#v, want 100", body["columns"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"terminal_1","workspaceId":"workspace_1","status":"running","columns":100,"rows":30}`))
	}))
	defer server.Close()

	session, err := CreateTerminal(server.URL, "token-value", "workspace_1", CreateTerminalInput{Columns: 100, Rows: 30})
	if err != nil {
		t.Fatalf("create terminal: %v", err)
	}
	if session.ID != "terminal_1" {
		t.Fatalf("id = %q, want terminal_1", session.ID)
	}
}

func TestResizeSnapshotAndCloseTerminal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/resize":
			_, _ = w.Write([]byte(`{"id":"terminal_1","columns":120,"rows":40,"status":"running"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/input":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"entry_1","sessionId":"terminal_1","sequence":1,"direction":"input","data":"go test ./..."}`))
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/output":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"entry_2","sessionId":"terminal_1","sequence":2,"direction":"output","data":"ok\n"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/terminals/terminal_1":
			_, _ = w.Write([]byte(`{"id":"terminal_1","columns":120,"rows":40,"status":"running","output":"ok\n","transcript":[{"id":"entry_1","sessionId":"terminal_1","sequence":1,"direction":"input","data":"go test ./..."},{"id":"entry_2","sessionId":"terminal_1","sequence":2,"direction":"output","data":"ok\n"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/close":
			_, _ = w.Write([]byte(`{"id":"terminal_1","columns":120,"rows":40,"status":"closed"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	resized, err := ResizeTerminal(server.URL, "token-value", "terminal_1", 120, 40)
	if err != nil {
		t.Fatalf("resize terminal: %v", err)
	}
	if resized.Columns != 120 || resized.Rows != 40 {
		t.Fatalf("resized = %#v", resized)
	}

	input, err := SendTerminalInput(server.URL, "token-value", "terminal_1", "go test ./...")
	if err != nil {
		t.Fatalf("send terminal input: %v", err)
	}
	if input.Direction != "input" || input.Data != "go test ./..." {
		t.Fatalf("input = %#v", input)
	}

	output, err := AppendTerminalOutput(server.URL, "token-value", "terminal_1", "ok\n")
	if err != nil {
		t.Fatalf("append terminal output: %v", err)
	}
	if output.Direction != "output" || output.Data != "ok\n" {
		t.Fatalf("output = %#v", output)
	}

	snapshot, err := GetTerminal(server.URL, "token-value", "terminal_1")
	if err != nil {
		t.Fatalf("get terminal: %v", err)
	}
	if snapshot.Status != "running" {
		t.Fatalf("status = %q, want running", snapshot.Status)
	}
	if snapshot.Output != "ok\n" || len(snapshot.Transcript) != 2 {
		t.Fatalf("snapshot transcript = %#v", snapshot)
	}

	closed, err := CloseTerminal(server.URL, "token-value", "terminal_1")
	if err != nil {
		t.Fatalf("close terminal: %v", err)
	}
	if closed.Status != "closed" {
		t.Fatalf("status = %q, want closed", closed.Status)
	}
}
