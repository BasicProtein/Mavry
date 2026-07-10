package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateWorkspaceSendsBearerTokenAndBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/workspaces" {
			t.Fatalf("path = %s, want /workspaces", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer token-value" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}

		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body["name"] != "Core Project" {
			t.Fatalf("name = %q, want Core Project", body["name"])
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"workspace_1","name":"Core Project","root":"E:/Project"}`))
	}))
	defer server.Close()

	workspace, err := CreateWorkspace(server.URL, "token-value", CreateWorkspaceInput{
		Name: "Core Project",
		Root: "E:/Project",
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	if workspace.ID != "workspace_1" {
		t.Fatalf("id = %q, want workspace_1", workspace.ID)
	}
}

func TestListWorkspacesReadsArrayResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/workspaces" {
			t.Fatalf("path = %s, want /workspaces", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":"workspace_1","name":"Core Project","root":"E:/Project"}]`))
	}))
	defer server.Close()

	workspaces, err := ListWorkspaces(server.URL, "token-value")
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}

	if len(workspaces) != 1 {
		t.Fatalf("workspace count = %d, want 1", len(workspaces))
	}
	if workspaces[0].Name != "Core Project" {
		t.Fatalf("name = %q, want Core Project", workspaces[0].Name)
	}
}

func TestWorkbenchClientLoadAndSaveSnapshot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-value" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":1,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"}]}`))
		case r.Method == http.MethodPut && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			var body WorkbenchSnapshot
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode save body: %v", err)
			}
			if body.ActiveNode != "node_terminal" || len(body.Nodes) != 2 {
				t.Fatalf("save body = %#v", body)
			}
			if body.Nodes[1].State["shell"] != "pwsh" {
				t.Fatalf("save body node state = %#v", body.Nodes[1].State)
			}
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":2,"activeNode":"node_terminal","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"node_terminal","kind":"terminal","title":"Terminal","state":{"shell":"pwsh"}}]}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	loaded, err := GetWorkbenchSnapshot(server.URL, "token-value", "workspace / 1")
	if err != nil {
		t.Fatalf("get workbench snapshot: %v", err)
	}
	if loaded.ActiveNode != "node_files" || loaded.Nodes[0].Kind != "files" {
		t.Fatalf("loaded snapshot = %#v", loaded)
	}

	saved, err := SaveWorkbenchSnapshot(server.URL, "token-value", "workspace / 1", WorkbenchSnapshot{
		Version:    2,
		ActiveNode: "node_terminal",
		Nodes: []WorkbenchNode{
			{ID: "node_files", Kind: "files", Title: "Files"},
			{ID: "node_terminal", Kind: "terminal", Title: "Terminal", State: map[string]string{"shell": "pwsh"}},
		},
	})
	if err != nil {
		t.Fatalf("save workbench snapshot: %v", err)
	}
	if saved.WorkspaceID != "workspace / 1" || saved.ActiveNode != "node_terminal" {
		t.Fatalf("saved snapshot = %#v", saved)
	}
	if saved.Nodes[1].State["shell"] != "pwsh" {
		t.Fatalf("saved node state = %#v", saved.Nodes[1].State)
	}
}
