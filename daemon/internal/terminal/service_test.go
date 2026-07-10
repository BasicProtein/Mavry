package terminal

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCreateSessionStoresWorkspaceRootCWD(t *testing.T) {
	root := t.TempDir()
	service := NewService(NewMemoryStore())

	session, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Root:        root,
		CWD:         "",
		Columns:     120,
		Rows:        40,
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create terminal session: %v", err)
	}

	if session.ID == "" {
		t.Fatal("session id is empty")
	}
	if session.CWD != root {
		t.Fatalf("cwd = %q, want root %q", session.CWD, root)
	}
	if session.Status != "running" {
		t.Fatalf("status = %q, want running", session.Status)
	}
	if session.Columns != 120 || session.Rows != 40 {
		t.Fatalf("size = %dx%d, want 120x40", session.Columns, session.Rows)
	}
}

func TestCreateSessionRejectsCWDOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Dir(root)
	service := NewService(NewMemoryStore())

	_, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Root:        root,
		CWD:         outside,
	})
	if err == nil {
		t.Fatal("expected outside cwd to be rejected")
	}
}

func TestResizeAndSnapshot(t *testing.T) {
	root := t.TempDir()
	service := NewService(NewMemoryStore())

	session, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Root: root})
	if err != nil {
		t.Fatalf("create terminal session: %v", err)
	}

	resized, err := service.Resize(session.ID, 88, 22)
	if err != nil {
		t.Fatalf("resize terminal session: %v", err)
	}
	if resized.Columns != 88 || resized.Rows != 22 {
		t.Fatalf("size = %dx%d, want 88x22", resized.Columns, resized.Rows)
	}

	snapshot, err := service.Snapshot(session.ID)
	if err != nil {
		t.Fatalf("snapshot terminal session: %v", err)
	}
	if snapshot.ID != session.ID || snapshot.Columns != 88 || snapshot.Rows != 22 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestInputOutputAndSnapshotTranscript(t *testing.T) {
	root := t.TempDir()
	service := NewService(NewMemoryStore())
	session, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Root: root})
	if err != nil {
		t.Fatalf("create terminal session: %v", err)
	}

	input, err := service.WriteInput(session.ID, "go test ./...", time.Unix(150, 0).UTC())
	if err != nil {
		t.Fatalf("write terminal input: %v", err)
	}
	if input.Direction != "input" || input.Data != "go test ./..." {
		t.Fatalf("input entry = %#v", input)
	}

	output, err := service.AppendOutput(session.ID, "ok\n", time.Unix(151, 0).UTC())
	if err != nil {
		t.Fatalf("append terminal output: %v", err)
	}
	if output.Direction != "output" || output.Data != "ok\n" {
		t.Fatalf("output entry = %#v", output)
	}

	snapshot, err := service.Snapshot(session.ID)
	if err != nil {
		t.Fatalf("snapshot terminal session: %v", err)
	}
	if len(snapshot.Transcript) != 2 {
		t.Fatalf("transcript = %#v", snapshot.Transcript)
	}
	if snapshot.Transcript[0].Direction != "input" || snapshot.Transcript[1].Direction != "output" {
		t.Fatalf("transcript order = %#v", snapshot.Transcript)
	}
	if snapshot.Output != "ok\n" {
		t.Fatalf("snapshot output = %q, want ok", snapshot.Output)
	}
}

func TestCloseMarksSessionClosed(t *testing.T) {
	root := t.TempDir()
	service := NewService(NewMemoryStore())

	session, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Root: root})
	if err != nil {
		t.Fatalf("create terminal session: %v", err)
	}

	closed, err := service.Close(session.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("close terminal session: %v", err)
	}

	if closed.Status != "closed" {
		t.Fatalf("status = %q, want closed", closed.Status)
	}
	if closed.ClosedAt == nil || !closed.ClosedAt.Equal(time.Unix(200, 0).UTC()) {
		t.Fatalf("closedAt = %#v", closed.ClosedAt)
	}
}
