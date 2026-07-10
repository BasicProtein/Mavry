package agent

import (
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestCreateAndResolveApproval(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)

	approval, err := service.CreateApproval(CreateApprovalInput{
		SessionID: session.ID,
		Kind:      "command",
		Summary:   "Run tests",
		Now:       time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if approval.Status != "pending" {
		t.Fatalf("status = %q, want pending", approval.Status)
	}

	resolved, err := service.ResolveApproval(approval.ID, "approved", time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	if resolved.Status != "approved" {
		t.Fatalf("status = %q, want approved", resolved.Status)
	}
	if resolved.ResolvedAt == nil || !resolved.ResolvedAt.Equal(time.Unix(200, 0).UTC()) {
		t.Fatalf("resolvedAt = %#v", resolved.ResolvedAt)
	}
}

func TestResolveApprovalRejectsResolvedRequests(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)
	approval, err := service.CreateApproval(CreateApprovalInput{
		SessionID: session.ID,
		Kind:      "command",
		Summary:   "Run tests",
	})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if _, err := service.ResolveApproval(approval.ID, "approved", time.Unix(200, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}

	_, err = service.ResolveApproval(approval.ID, "denied", time.Unix(300, 0).UTC())
	if err == nil {
		t.Fatal("expected resolved approval to reject a second resolution")
	}
	stored, ok, err := service.store.GetApproval(approval.ID)
	if err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if !ok {
		t.Fatal("approval was not found")
	}
	if stored.Status != "approved" {
		t.Fatalf("status = %q, want approved", stored.Status)
	}
}

func TestCreateAndAnswerInteractivePrompt(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)

	prompt, err := service.CreateInteractive(CreateInteractiveInput{
		SessionID: session.ID,
		Question:  "Pick target",
		Choices:   []string{"desktop", "daemon"},
	})
	if err != nil {
		t.Fatalf("create interactive prompt: %v", err)
	}

	answered, err := service.AnswerInteractive(prompt.ID, "daemon", time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	if answered.Status != "answered" {
		t.Fatalf("status = %q, want answered", answered.Status)
	}
	if answered.Answer != "daemon" {
		t.Fatalf("answer = %q, want daemon", answered.Answer)
	}
}

func TestAnswerInteractiveRejectsAnsweredPrompts(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)
	prompt, err := service.CreateInteractive(CreateInteractiveInput{
		SessionID: session.ID,
		Question:  "Pick target",
		Choices:   []string{"desktop", "daemon"},
	})
	if err != nil {
		t.Fatalf("create interactive prompt: %v", err)
	}
	if _, err := service.AnswerInteractive(prompt.ID, "daemon", time.Unix(300, 0).UTC()); err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	_, err = service.AnswerInteractive(prompt.ID, "desktop", time.Unix(400, 0).UTC())
	if err == nil {
		t.Fatal("expected answered prompt to reject a second answer")
	}
	stored, ok, err := service.store.GetInteractive(prompt.ID)
	if err != nil {
		t.Fatalf("get interactive prompt: %v", err)
	}
	if !ok {
		t.Fatal("interactive prompt was not found")
	}
	if stored.Answer != "daemon" {
		t.Fatalf("answer = %q, want daemon", stored.Answer)
	}
}

func TestListPendingRequests(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)
	approval, err := service.CreateApproval(CreateApprovalInput{SessionID: session.ID, Kind: "command", Summary: "Run tests"})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	prompt, err := service.CreateInteractive(CreateInteractiveInput{SessionID: session.ID, Question: "Continue?"})
	if err != nil {
		t.Fatalf("create interactive prompt: %v", err)
	}
	resolved, err := service.CreateApproval(CreateApprovalInput{SessionID: session.ID, Kind: "file", Summary: "Write file"})
	if err != nil {
		t.Fatalf("create resolved approval: %v", err)
	}
	_, err = service.ResolveApproval(resolved.ID, "approved", time.Now().UTC())
	if err != nil {
		t.Fatalf("resolve approval: %v", err)
	}

	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}

	if len(pending.Approvals) != 1 || pending.Approvals[0].ID != approval.ID {
		t.Fatalf("pending approvals = %#v", pending.Approvals)
	}
	if len(pending.Interactive) != 1 || pending.Interactive[0].ID != prompt.ID {
		t.Fatalf("pending interactive = %#v", pending.Interactive)
	}
}

func TestCancelWaitingSessionClearsPendingRequests(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetRuntime(&stubRuntime{
		result: RuntimeResult{
			ApprovalRequests: []RuntimeApprovalRequest{
				{Kind: "command", Summary: "Run tests"},
			},
			InteractiveRequests: []RuntimeInteractiveRequest{
				{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
			},
		},
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely"}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 || len(pending.Interactive) != 1 {
		t.Fatalf("pending before cancel = %#v", pending)
	}

	if _, err := service.Cancel(session.ID, time.Unix(400, 0).UTC()); err != nil {
		t.Fatalf("cancel session: %v", err)
	}

	pending, err = service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending after cancel: %v", err)
	}
	if len(pending.Approvals) != 0 || len(pending.Interactive) != 0 {
		t.Fatalf("pending after cancel = %#v, want empty", pending)
	}
	approval, ok, err := service.store.GetApproval(pendingApprovalID(t, service, session.ID))
	if err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if !ok || approval.Status != "canceled" {
		t.Fatalf("approval after cancel = %#v, found = %v", approval, ok)
	}
	prompt, ok, err := service.store.GetInteractive(pendingPromptID(t, service, session.ID))
	if err != nil {
		t.Fatalf("get interactive: %v", err)
	}
	if !ok || prompt.Status != "canceled" {
		t.Fatalf("interactive after cancel = %#v, found = %v", prompt, ok)
	}
}

func TestCreateRequestsRejectsInactiveSessions(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session := createAgentSessionForTest(t, service)
	if _, err := service.Cancel(session.ID, time.Unix(500, 0).UTC()); err != nil {
		t.Fatalf("cancel session: %v", err)
	}

	if _, err := service.CreateApproval(CreateApprovalInput{SessionID: session.ID, Kind: "command", Summary: "Run tests"}); err == nil {
		t.Fatal("expected canceled session to reject approval creation")
	}
	if _, err := service.CreateInteractive(CreateInteractiveInput{SessionID: session.ID, Question: "Continue?"}); err == nil {
		t.Fatal("expected canceled session to reject interactive creation")
	}

	deleted := createAgentSessionForTest(t, service)
	if _, err := service.Delete(deleted.ID, time.Unix(510, 0).UTC()); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if _, err := service.CreateApproval(CreateApprovalInput{SessionID: deleted.ID, Kind: "command", Summary: "Run tests"}); err == nil {
		t.Fatal("expected deleted session to reject approval creation")
	}
	if _, err := service.CreateInteractive(CreateInteractiveInput{SessionID: deleted.ID, Question: "Continue?"}); err == nil {
		t.Fatal("expected deleted session to reject interactive creation")
	}
}

func createAgentSessionForTest(t *testing.T, service *Service) Session {
	t.Helper()
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return session
}

func pendingApprovalID(t *testing.T, service *Service, sessionID string) string {
	t.Helper()
	approvals, err := service.store.ListApprovals(sessionID, "")
	if err != nil {
		t.Fatalf("list approvals: %v", err)
	}
	if len(approvals) != 1 {
		t.Fatalf("approvals = %#v", approvals)
	}
	return approvals[0].ID
}

func pendingPromptID(t *testing.T, service *Service, sessionID string) string {
	t.Helper()
	prompts, err := service.store.ListInteractive(sessionID, "")
	if err != nil {
		t.Fatalf("list interactive: %v", err)
	}
	if len(prompts) != 1 {
		t.Fatalf("interactive prompts = %#v", prompts)
	}
	return prompts[0].ID
}
