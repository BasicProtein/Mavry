package sqlite

import (
	"database/sql"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	_ "modernc.org/sqlite"
)

func TestAgentStorePersistsSessionsMessagesActivitiesAndRequests(t *testing.T) {
	store := newAgentStoreForTest(t)
	now := time.Unix(1_700, 0).UTC()
	session := agent.Session{
		ID:           "agent_session_1",
		WorkspaceID:  "workspace_1",
		Provider:     "generic",
		Target:       "shell",
		Status:       "active",
		StatusReason: "provider warming up",
		Pinned:       true,
		CreatedAt:    now,
		UpdatedAt:    now.Add(time.Second),
	}

	if err := store.SaveSession(session); err != nil {
		t.Fatalf("save session: %v", err)
	}
	gotSession, ok, err := store.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("saved session was not found")
	}
	if gotSession.ID != session.ID || gotSession.WorkspaceID != session.WorkspaceID || !gotSession.Pinned {
		t.Fatalf("session = %#v", gotSession)
	}
	if gotSession.StatusReason != "provider warming up" {
		t.Fatalf("statusReason = %q", gotSession.StatusReason)
	}

	if err := store.SaveSession(agent.Session{ID: "agent_session_deleted", WorkspaceID: "workspace_1", Status: "deleted", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("save deleted session: %v", err)
	}
	sessions, err := store.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != session.ID {
		t.Fatalf("sessions = %#v", sessions)
	}

	messages := []agent.Message{
		{ID: "agent_message_1", SessionID: session.ID, Version: 1, Role: "user", Text: "Build it", CreatedAt: now.Add(2 * time.Second)},
		{ID: "agent_message_2", SessionID: session.ID, Version: 2, Role: "assistant", Text: "Queued", CreatedAt: now.Add(3 * time.Second)},
	}
	if err := store.AppendMessages(session.ID, messages); err != nil {
		t.Fatalf("append messages: %v", err)
	}
	if next := store.NextVersion(session.ID); next != 3 {
		t.Fatalf("next version = %d, want 3", next)
	}
	afterFirst, err := store.ListMessages(session.ID, 1)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(afterFirst) != 1 || afterFirst[0].ID != "agent_message_2" || afterFirst[0].Text != "Queued" {
		t.Fatalf("messages after version = %#v", afterFirst)
	}
	touchedMessage, err := store.TouchMessage(session.ID, "agent_message_2", now.Add(4*time.Second))
	if err != nil {
		t.Fatalf("touch message: %v", err)
	}
	if touchedMessage.Version != 3 {
		t.Fatalf("touched version = %d, want 3", touchedMessage.Version)
	}
	afterTouch, err := store.ListMessages(session.ID, 2)
	if err != nil {
		t.Fatalf("list messages after touch: %v", err)
	}
	if len(afterTouch) != 1 || afterTouch[0].ID != "agent_message_2" || afterTouch[0].Version != 3 {
		t.Fatalf("messages after touch = %#v", afterTouch)
	}

	if err := store.SaveToolCall(agent.ToolCall{
		ID:         "tool_call_1",
		SessionID:  session.ID,
		MessageID:  "agent_message_2",
		Name:       "write_file",
		Status:     "completed",
		Summary:    "Wrote notes.md",
		TerminalID: "terminal_1",
		CreatedAt:  now.Add(4 * time.Second),
		UpdatedAt:  now.Add(5 * time.Second),
	}); err != nil {
		t.Fatalf("save tool call: %v", err)
	}
	calls, err := store.ListToolCalls(session.ID)
	if err != nil {
		t.Fatalf("list tool calls: %v", err)
	}
	if len(calls) != 1 || calls[0].MessageID != "agent_message_2" || calls[0].Summary != "Wrote notes.md" || calls[0].TerminalID != "terminal_1" {
		t.Fatalf("tool calls = %#v", calls)
	}

	if err := store.SaveGeneratedFile(agent.GeneratedFile{
		ID:        "generated_file_1",
		SessionID: session.ID,
		MessageID: "agent_message_2",
		Path:      "notes.md",
		Change:    "created",
		Summary:   "Project notes",
		CreatedAt: now.Add(6 * time.Second),
		UpdatedAt: now.Add(7 * time.Second),
	}); err != nil {
		t.Fatalf("save generated file: %v", err)
	}
	files, err := store.ListGeneratedFiles(session.ID)
	if err != nil {
		t.Fatalf("list generated files: %v", err)
	}
	if len(files) != 1 || files[0].MessageID != "agent_message_2" || files[0].Change != "created" {
		t.Fatalf("generated files = %#v", files)
	}

	approval := agent.Approval{
		ID:        "approval_1",
		SessionID: session.ID,
		MessageID: "agent_message_2",
		Kind:      "command",
		Summary:   "Run tests",
		Status:    "pending",
		CreatedAt: now.Add(8 * time.Second),
	}
	if err := store.SaveApproval(approval); err != nil {
		t.Fatalf("save approval: %v", err)
	}
	pendingApprovals, err := store.ListApprovals(session.ID, "pending")
	if err != nil {
		t.Fatalf("list pending approvals: %v", err)
	}
	if len(pendingApprovals) != 1 || pendingApprovals[0].ID != approval.ID {
		t.Fatalf("pending approvals = %#v", pendingApprovals)
	}
	resolvedAt := now.Add(9 * time.Second)
	approval.Status = "approved"
	approval.ResolvedAt = &resolvedAt
	if err := store.SaveApproval(approval); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	pendingApprovals, err = store.ListApprovals(session.ID, "pending")
	if err != nil {
		t.Fatalf("list pending approvals after resolve: %v", err)
	}
	if len(pendingApprovals) != 0 {
		t.Fatalf("pending approvals after resolve = %#v", pendingApprovals)
	}
	gotApproval, ok, err := store.GetApproval(approval.ID)
	if err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if !ok || gotApproval.ResolvedAt == nil || !gotApproval.ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("approval = %#v, ok = %v", gotApproval, ok)
	}
	if gotApproval.MessageID != "agent_message_2" {
		t.Fatalf("approval message id = %q, want agent_message_2", gotApproval.MessageID)
	}

	prompt := agent.InteractivePrompt{
		ID:        "interactive_1",
		SessionID: session.ID,
		MessageID: "agent_message_2",
		Question:  "Pick a mode",
		Choices:   []string{"fast", "careful"},
		Status:    "pending",
		CreatedAt: now.Add(10 * time.Second),
	}
	if err := store.SaveInteractive(prompt); err != nil {
		t.Fatalf("save interactive prompt: %v", err)
	}
	prompt.Choices[0] = "mutated"
	gotPrompt, ok, err := store.GetInteractive("interactive_1")
	if err != nil {
		t.Fatalf("get interactive prompt: %v", err)
	}
	if !ok || gotPrompt.Choices[0] != "fast" {
		t.Fatalf("interactive prompt = %#v, ok = %v", gotPrompt, ok)
	}
	if gotPrompt.MessageID != "agent_message_2" {
		t.Fatalf("interactive message id = %q, want agent_message_2", gotPrompt.MessageID)
	}
	answerTime := now.Add(11 * time.Second)
	gotPrompt.Status = "answered"
	gotPrompt.Answer = "fast"
	gotPrompt.AnsweredAt = &answerTime
	if err := store.SaveInteractive(gotPrompt); err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}
	pendingPrompts, err := store.ListInteractive(session.ID, "pending")
	if err != nil {
		t.Fatalf("list pending interactive prompts: %v", err)
	}
	if len(pendingPrompts) != 0 {
		t.Fatalf("pending prompts after answer = %#v", pendingPrompts)
	}
}

func newAgentStoreForTest(t *testing.T) agent.Store {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		_ = db.Close()
	})
	if _, err := db.Exec(coreSchemaSQL); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return NewAgentStore(db)
}
