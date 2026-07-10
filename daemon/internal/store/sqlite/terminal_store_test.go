package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/terminal"
)

func TestTerminalStorePersistsSessionsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	defer db.Close()
	now := time.Unix(5_000, 0).UTC()
	closedAt := now.Add(2 * time.Second)
	session := terminal.Session{
		ID:          "terminal_1",
		WorkspaceID: "workspace_1",
		CWD:         filepath.Join(t.TempDir(), "workspace"),
		Columns:     120,
		Rows:        40,
		Status:      "closed",
		CreatedAt:   now,
		UpdatedAt:   closedAt,
		ClosedAt:    &closedAt,
	}
	if err := db.Terminals.Save(session); err != nil {
		t.Fatalf("save terminal session: %v", err)
	}
	if err := db.Terminals.AppendEntry(terminal.Entry{
		ID:        "terminal_entry_1",
		SessionID: session.ID,
		Sequence:  1,
		Direction: "input",
		Data:      "go test ./...",
		CreatedAt: now.Add(time.Second),
	}); err != nil {
		t.Fatalf("save terminal input entry: %v", err)
	}
	if err := db.Terminals.AppendEntry(terminal.Entry{
		ID:        "terminal_entry_2",
		SessionID: session.ID,
		Sequence:  2,
		Direction: "output",
		Data:      "ok\n",
		CreatedAt: now.Add(1500 * time.Millisecond),
	}); err != nil {
		t.Fatalf("save terminal output entry: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	got, ok, err := reopened.Terminals.Get(session.ID)
	if err != nil {
		t.Fatalf("get terminal session: %v", err)
	}
	if !ok {
		t.Fatal("terminal session was not found")
	}
	if got.WorkspaceID != "workspace_1" || got.Columns != 120 || got.Rows != 40 || got.Status != "closed" {
		t.Fatalf("terminal session = %#v", got)
	}
	if got.ClosedAt == nil || !got.ClosedAt.Equal(closedAt) {
		t.Fatalf("closed at = %#v, want %v", got.ClosedAt, closedAt)
	}
	entries, err := reopened.Terminals.ListEntries(session.ID)
	if err != nil {
		t.Fatalf("list terminal entries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entry count = %d, want 2", len(entries))
	}
	if entries[0].Direction != "input" || entries[1].Direction != "output" || entries[1].Data != "ok\n" {
		t.Fatalf("entries = %#v", entries)
	}
	if next := reopened.Terminals.NextSequence(session.ID); next != 3 {
		t.Fatalf("next sequence = %d, want 3", next)
	}
	missing, ok, err := reopened.Terminals.Get("terminal_missing")
	if err != nil {
		t.Fatalf("get missing terminal session: %v", err)
	}
	if ok || missing.ID != "" {
		t.Fatalf("missing session = %#v, ok = %v", missing, ok)
	}
}
