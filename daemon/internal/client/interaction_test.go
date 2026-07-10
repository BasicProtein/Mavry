package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAgentApprovalClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/session_1/approvals":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"approval_1","sessionId":"session_1","messageId":"message_1","kind":"command","summary":"Run tests","status":"pending"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-approvals/approval_1/resolve":
			_, _ = w.Write([]byte(`{"id":"approval_1","sessionId":"session_1","messageId":"message_1","kind":"command","summary":"Run tests","status":"approved"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	approval, err := CreateAgentApproval(server.URL, "token-value", "session_1", CreateAgentApprovalInput{Kind: "command", Summary: "Run tests"})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if approval.ID != "approval_1" {
		t.Fatalf("id = %q, want approval_1", approval.ID)
	}
	if approval.MessageID != "message_1" {
		t.Fatalf("message id = %q, want message_1", approval.MessageID)
	}

	resolved, err := ResolveAgentApproval(server.URL, "token-value", "approval_1", ResolveAgentApprovalInput{Status: "approved"})
	if err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	if resolved.Status != "approved" {
		t.Fatalf("status = %q, want approved", resolved.Status)
	}
	if resolved.MessageID != "message_1" {
		t.Fatalf("resolved message id = %q, want message_1", resolved.MessageID)
	}
}

func TestAgentInteractiveClientAndPending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/session_1/interactive":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"interactive_1","sessionId":"session_1","messageId":"message_1","question":"Continue?","status":"pending"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-interactive/interactive_1/answer":
			_, _ = w.Write([]byte(`{"id":"interactive_1","sessionId":"session_1","messageId":"message_1","question":"Continue?","status":"answered","answer":"yes"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/agent-sessions/session_1/requests":
			_, _ = w.Write([]byte(`{"approvals":[],"interactive":[{"id":"interactive_1","sessionId":"session_1","messageId":"message_1","question":"Continue?","status":"pending"}]}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	prompt, err := CreateAgentInteractive(server.URL, "token-value", "session_1", CreateAgentInteractiveInput{Question: "Continue?"})
	if err != nil {
		t.Fatalf("create interactive: %v", err)
	}
	if prompt.ID != "interactive_1" {
		t.Fatalf("id = %q, want interactive_1", prompt.ID)
	}
	if prompt.MessageID != "message_1" {
		t.Fatalf("message id = %q, want message_1", prompt.MessageID)
	}

	answered, err := AnswerAgentInteractive(server.URL, "token-value", "interactive_1", "yes")
	if err != nil {
		t.Fatalf("answer interactive: %v", err)
	}
	if answered.Status != "answered" {
		t.Fatalf("status = %q, want answered", answered.Status)
	}
	if answered.MessageID != "message_1" {
		t.Fatalf("answered message id = %q, want message_1", answered.MessageID)
	}

	pending, err := ListAgentRequests(server.URL, "token-value", "session_1")
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pending.Interactive) != 1 {
		t.Fatalf("interactive = %#v", pending.Interactive)
	}
	if pending.Interactive[0].MessageID != "message_1" {
		t.Fatalf("pending message id = %q, want message_1", pending.Interactive[0].MessageID)
	}
}
