package workbench

import (
	"testing"
	"time"
)

func TestSaveAndLoadSnapshot(t *testing.T) {
	service := NewService(NewMemoryStore())
	snapshot := Snapshot{
		WorkspaceID: "workspace_1",
		Version:     1,
		ActiveNode:  "node_agent",
		Nodes: []Node{
			{ID: "node_agent", Kind: "agent", Title: "Agent"},
			{ID: "node_app", Kind: "app", Title: "Notes", State: map[string]string{"runtimeUrl": "http://127.0.0.1:48111"}},
		},
		UpdatedAt: time.Unix(100, 0).UTC(),
	}

	if err := service.Save(snapshot); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}

	loaded, err := service.Load("workspace_1")
	if err != nil {
		t.Fatalf("load snapshot: %v", err)
	}

	if loaded.ActiveNode != "node_agent" {
		t.Fatalf("active node = %q, want node_agent", loaded.ActiveNode)
	}
	if len(loaded.Nodes) != 2 {
		t.Fatalf("node count = %d, want 2", len(loaded.Nodes))
	}
	if loaded.Nodes[1].State["runtimeUrl"] != "http://127.0.0.1:48111" {
		t.Fatalf("app node state = %#v", loaded.Nodes[1].State)
	}
}

func TestLoadMissingSnapshotReturnsEmptyLayout(t *testing.T) {
	service := NewService(NewMemoryStore())

	loaded, err := service.Load("workspace_1")
	if err != nil {
		t.Fatalf("load missing snapshot: %v", err)
	}

	if loaded.WorkspaceID != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", loaded.WorkspaceID)
	}
	if loaded.Version != 1 {
		t.Fatalf("version = %d, want 1", loaded.Version)
	}
	if len(loaded.Nodes) != 0 {
		t.Fatalf("node count = %d, want 0", len(loaded.Nodes))
	}
}

func TestSaveRejectsNodesWithoutRequiredFields(t *testing.T) {
	service := NewService(NewMemoryStore())

	err := service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		Nodes: []Node{
			{ID: "", Kind: "agent", Title: "Agent"},
		},
	})
	if err == nil {
		t.Fatal("expected missing node id to fail")
	}

	err = service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		Nodes: []Node{
			{ID: "node_agent", Kind: "", Title: "Agent"},
		},
	})
	if err == nil {
		t.Fatal("expected missing node kind to fail")
	}
}

func TestSaveRejectsMissingActiveNode(t *testing.T) {
	service := NewService(NewMemoryStore())

	err := service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		ActiveNode:  "node_missing",
		Nodes: []Node{
			{ID: "node_files", Kind: "files", Title: "Files"},
		},
	})
	if err == nil {
		t.Fatal("expected missing active node to fail")
	}
}

func TestSaveRejectsOversizedNodeState(t *testing.T) {
	service := NewService(NewMemoryStore())
	state := map[string]string{}
	for index := 0; index < 17; index++ {
		state["key_"+string(rune('a'+index))] = "value"
	}

	err := service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		Nodes: []Node{
			{ID: "node_app", Kind: "app", Title: "Notes", State: state},
		},
	})
	if err == nil {
		t.Fatal("expected oversized node state to fail")
	}
}

func TestSaveValidatesBrowserAndAppNodeURLBoundaries(t *testing.T) {
	service := NewService(NewMemoryStore())

	err := service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		Nodes: []Node{
			{ID: "browser:local", Kind: "browser", Title: "Preview", State: map[string]string{"url": "http://127.0.0.1:48111"}},
			{ID: "app:notes", Kind: "app", Title: "Notes", State: map[string]string{"runtimeUrl": "http://localhost:49111"}},
		},
	})
	if err != nil {
		t.Fatalf("save loopback nodes: %v", err)
	}

	for _, node := range []Node{
		{ID: "browser:external", Kind: "browser", Title: "External", State: map[string]string{"url": "https://example.com"}},
		{ID: "app:external", Kind: "app", Title: "External", State: map[string]string{"runtimeUrl": "https://example.com"}},
	} {
		err := service.Save(Snapshot{WorkspaceID: "workspace_1", Nodes: []Node{node}})
		if err == nil {
			t.Fatalf("expected node %#v to fail", node)
		}
	}
}

func TestSaveRejectsUnknownWorkbenchNodeKind(t *testing.T) {
	service := NewService(NewMemoryStore())

	err := service.Save(Snapshot{
		WorkspaceID: "workspace_1",
		Nodes: []Node{
			{ID: "node_unknown", Kind: "unknown", Title: "Unknown"},
		},
	})
	if err == nil {
		t.Fatal("expected unknown workbench node kind to fail")
	}
}
