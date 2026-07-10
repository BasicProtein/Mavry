package workspace

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCreateWorkspaceStoresAbsoluteRoot(t *testing.T) {
	root := t.TempDir()
	service := NewService(NewMemoryStore())

	created, err := service.Create(CreateInput{
		Name: "Core Project",
		Root: root,
		Now:  time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	if created.ID == "" {
		t.Fatal("workspace id is empty")
	}
	if created.Name != "Core Project" {
		t.Fatalf("name = %q, want Core Project", created.Name)
	}
	if !filepath.IsAbs(created.Root) {
		t.Fatalf("root = %q, want absolute path", created.Root)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("timestamps were not set: %#v", created)
	}
}

func TestCreateWorkspaceRejectsMissingRoot(t *testing.T) {
	service := NewService(NewMemoryStore())

	_, err := service.Create(CreateInput{Name: "Missing", Root: filepath.Join(t.TempDir(), "missing")})
	if err == nil {
		t.Fatal("expected error for missing root")
	}
}

func TestListWorkspacesReturnsRecentlyUpdatedFirst(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	service := NewService(NewMemoryStore())

	_, err := service.Create(CreateInput{Name: "Older", Root: rootA, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create older workspace: %v", err)
	}
	newer, err := service.Create(CreateInput{Name: "Newer", Root: rootB, Now: time.Unix(200, 0).UTC()})
	if err != nil {
		t.Fatalf("create newer workspace: %v", err)
	}

	workspaces, err := service.List()
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}

	if len(workspaces) != 2 {
		t.Fatalf("workspace count = %d, want 2", len(workspaces))
	}
	if workspaces[0].ID != newer.ID {
		t.Fatalf("first workspace = %s, want %s", workspaces[0].ID, newer.ID)
	}
}
