package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/workbench"
	"github.com/mavry/mavry/daemon/internal/workspace"
)

func TestWorkspaceAndWorkbenchStoresPersistAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(2_000, 0).UTC()
	older := workspace.Workspace{
		ID:        "workspace_older",
		Name:      "Older",
		Root:      filepath.Join(t.TempDir(), "older"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	newer := workspace.Workspace{
		ID:        "workspace_newer",
		Name:      "Newer",
		Root:      filepath.Join(t.TempDir(), "newer"),
		CreatedAt: now.Add(time.Second),
		UpdatedAt: now.Add(2 * time.Second),
	}
	if err := db.Workspace.Save(older); err != nil {
		t.Fatalf("save older workspace: %v", err)
	}
	if err := db.Workspace.Save(newer); err != nil {
		t.Fatalf("save newer workspace: %v", err)
	}
	snapshot := workbench.Snapshot{
		WorkspaceID: newer.ID,
		Version:     3,
		ActiveNode:  "node_agent",
		Nodes: []workbench.Node{
			{ID: "node_agent", Kind: "agent", Title: "Agent"},
			{ID: "node_app", Kind: "app", Title: "Notes", State: map[string]string{"runtimeUrl": "http://127.0.0.1:48111"}},
		},
		UpdatedAt: now.Add(3 * time.Second),
	}
	if err := db.Workbench.Save(snapshot); err != nil {
		t.Fatalf("save workbench snapshot: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	workspaces, err := reopened.Workspace.List()
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}
	if len(workspaces) != 2 || workspaces[0].ID != newer.ID || workspaces[1].ID != older.ID {
		t.Fatalf("workspaces = %#v", workspaces)
	}
	gotWorkspace, ok, err := reopened.Workspace.Get(newer.ID)
	if err != nil {
		t.Fatalf("get workspace: %v", err)
	}
	if !ok || gotWorkspace.Name != "Newer" || gotWorkspace.Root != newer.Root {
		t.Fatalf("workspace = %#v, ok = %v", gotWorkspace, ok)
	}

	loaded, ok, err := reopened.Workbench.Load(newer.ID)
	if err != nil {
		t.Fatalf("load workbench snapshot: %v", err)
	}
	if !ok {
		t.Fatal("workbench snapshot was not found")
	}
	if loaded.Version != 3 || loaded.ActiveNode != "node_agent" || len(loaded.Nodes) != 2 {
		t.Fatalf("snapshot = %#v", loaded)
	}
	if loaded.Nodes[1].ID != "node_app" || loaded.Nodes[1].Title != "Notes" || loaded.Nodes[1].State["runtimeUrl"] != "http://127.0.0.1:48111" {
		t.Fatalf("snapshot nodes = %#v", loaded.Nodes)
	}
}

func TestWorkbenchStoreReturnsMissingSnapshot(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "mavry.db"))
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	defer db.Close()

	snapshot, ok, err := db.Workbench.Load("workspace_missing")
	if err != nil {
		t.Fatalf("load missing snapshot: %v", err)
	}
	if ok || snapshot.WorkspaceID != "" {
		t.Fatalf("snapshot = %#v, ok = %v", snapshot, ok)
	}
}
