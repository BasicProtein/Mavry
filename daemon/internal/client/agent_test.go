package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateAgentSessionAndSendInput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/agent-sessions":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"codex","target":"local","status":"active"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/input":
			_, _ = w.Write([]byte(`[{"id":"msg_1","sessionId":"agent_session_1","version":1,"role":"user","text":"hello"}]`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	session, err := CreateAgentSession(server.URL, "token-value", "workspace_1", CreateAgentSessionInput{Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create agent session: %v", err)
	}
	if session.ID != "agent_session_1" {
		t.Fatalf("id = %q, want agent_session_1", session.ID)
	}

	messages, err := SendAgentInput(server.URL, "token-value", session.ID, "hello")
	if err != nil {
		t.Fatalf("send input: %v", err)
	}
	if len(messages) != 1 || messages[0].Text != "hello" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestListAgentTargets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agent-targets" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":"codex.local","provider":"codex","target":"local","label":"Codex CLI","status":"available","authStatus":"signed_in","command":"codex","commandPath":"C:/Tools/codex.exe","detectedBy":"path","checkedBy":"provider"},{"id":"claude.local","provider":"claude","target":"local","label":"Claude CLI","status":"setup_required","authStatus":"unknown","command":"claude","statusReason":"claude command was not found on PATH"}]`))
	}))
	defer server.Close()

	targets, err := ListAgentTargets(server.URL, "token-value")
	if err != nil {
		t.Fatalf("list agent targets: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("target count = %d, want 2", len(targets))
	}
	if targets[0].ID != "codex.local" || targets[0].Status != "available" || targets[0].DetectedBy != "path" {
		t.Fatalf("target = %#v", targets[0])
	}
	if targets[0].AuthStatus != "signed_in" || targets[0].CheckedBy != "provider" {
		t.Fatalf("target readiness = %#v", targets[0])
	}
	if targets[1].StatusReason != "claude command was not found on PATH" {
		t.Fatalf("target = %#v", targets[1])
	}
}

func TestListAgentSessionsMessagesAndCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/workspace_1/agent-sessions":
			_, _ = w.Write([]byte(`[{"id":"agent_session_1","workspaceId":"workspace_1","status":"failed","statusReason":"provider exited unexpectedly"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/agent-sessions/agent_session_1/messages":
			_, _ = w.Write([]byte(`[{"id":"msg_1","sessionId":"agent_session_1","version":2,"role":"assistant","text":"queued","toolCalls":[{"id":"tool_1","messageId":"msg_1","name":"write_file","status":"completed","summary":"Wrote notes.md","terminalId":"terminal_1"}],"generatedFiles":[{"id":"file_1","messageId":"msg_1","path":"notes.md","change":"created","summary":"Project notes"}]}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/cancel":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"canceled"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/resume":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"active"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/pin":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"active","pinned":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/unpin":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"active","pinned":false}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/hide":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"hidden"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/agent-sessions/agent_session_1":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","status":"deleted"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	sessions, err := ListAgentSessions(server.URL, "token-value", "workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("session count = %d, want 1", len(sessions))
	}
	if sessions[0].Status != "failed" || sessions[0].StatusReason != "provider exited unexpectedly" {
		t.Fatalf("session = %#v", sessions[0])
	}

	messages, err := ListAgentMessages(server.URL, "token-value", "agent_session_1", 1)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].Version != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	if len(messages[0].ToolCalls) != 1 || messages[0].ToolCalls[0].Summary != "Wrote notes.md" || messages[0].ToolCalls[0].TerminalID != "terminal_1" {
		t.Fatalf("tool calls = %#v", messages[0].ToolCalls)
	}
	if len(messages[0].GeneratedFiles) != 1 || messages[0].GeneratedFiles[0].Path != "notes.md" {
		t.Fatalf("generated files = %#v", messages[0].GeneratedFiles)
	}

	session, err := CancelAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("cancel session: %v", err)
	}
	if session.Status != "canceled" {
		t.Fatalf("status = %q, want canceled", session.Status)
	}

	resumed, err := ResumeAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}
	if resumed.Status != "active" {
		t.Fatalf("status = %q, want active", resumed.Status)
	}

	pinned, err := PinAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("pin session: %v", err)
	}
	if !pinned.Pinned {
		t.Fatalf("pinned = false, want true")
	}

	unpinned, err := UnpinAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("unpin session: %v", err)
	}
	if unpinned.Pinned {
		t.Fatalf("pinned = true, want false")
	}

	hidden, err := HideAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("hide session: %v", err)
	}
	if hidden.Status != "hidden" {
		t.Fatalf("status = %q, want hidden", hidden.Status)
	}

	deleted, err := DeleteAgentSession(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if deleted.Status != "deleted" {
		t.Fatalf("status = %q, want deleted", deleted.Status)
	}
}

func TestRecordAgentActivities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/tool-calls":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"tool_1","sessionId":"agent_session_1","messageId":"msg_1","name":"write_file","status":"completed","summary":"Wrote notes.md","terminalId":"terminal_1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/generated-files":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"file_1","sessionId":"agent_session_1","messageId":"msg_1","path":"notes.md","change":"created","summary":"Project notes"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	toolCall, err := RecordAgentToolCall(server.URL, "token-value", "agent_session_1", RecordAgentToolCallInput{
		MessageID:  "msg_1",
		Name:       "write_file",
		Status:     "completed",
		Summary:    "Wrote notes.md",
		TerminalID: "terminal_1",
	})
	if err != nil {
		t.Fatalf("record tool call: %v", err)
	}
	if toolCall.ID != "tool_1" || toolCall.Name != "write_file" || toolCall.TerminalID != "terminal_1" {
		t.Fatalf("tool call = %#v", toolCall)
	}

	generatedFile, err := RecordAgentGeneratedFile(server.URL, "token-value", "agent_session_1", RecordAgentGeneratedFileInput{
		MessageID: "msg_1",
		Path:      "notes.md",
		Change:    "created",
		Summary:   "Project notes",
	})
	if err != nil {
		t.Fatalf("record generated file: %v", err)
	}
	if generatedFile.ID != "file_1" || generatedFile.Path != "notes.md" {
		t.Fatalf("generated file = %#v", generatedFile)
	}
}

func TestAgentRequestClientMethods(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/agent-sessions/agent_session_1/requests":
			_, _ = w.Write([]byte(`{"approvals":[{"id":"approval_1","sessionId":"agent_session_1","kind":"command","summary":"Run tests","status":"pending"}],"interactive":[{"id":"prompt_1","sessionId":"agent_session_1","question":"Choose target","choices":["daemon"],"status":"pending"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/approvals":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"approval_1","sessionId":"agent_session_1","kind":"command","summary":"Run tests","status":"pending"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-approvals/approval_1/resolve":
			_, _ = w.Write([]byte(`{"id":"approval_1","sessionId":"agent_session_1","kind":"command","summary":"Run tests","status":"approved"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/interactive":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"prompt_1","sessionId":"agent_session_1","question":"Choose target","choices":["daemon"],"status":"pending"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-interactive/prompt_1/answer":
			_, _ = w.Write([]byte(`{"id":"prompt_1","sessionId":"agent_session_1","question":"Choose target","choices":["daemon"],"status":"answered","answer":"daemon"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	requests, err := ListAgentRequests(server.URL, "token-value", "agent_session_1")
	if err != nil {
		t.Fatalf("list requests: %v", err)
	}
	if len(requests.Approvals) != 1 || len(requests.Interactive) != 1 {
		t.Fatalf("requests = %#v", requests)
	}

	approval, err := CreateAgentApproval(server.URL, "token-value", "agent_session_1", CreateAgentApprovalInput{Kind: "command", Summary: "Run tests"})
	if err != nil {
		t.Fatalf("create approval: %v", err)
	}
	if approval.ID != "approval_1" || approval.Status != "pending" {
		t.Fatalf("approval = %#v", approval)
	}

	resolved, err := ResolveAgentApproval(server.URL, "token-value", "approval_1", ResolveAgentApprovalInput{Status: "approved"})
	if err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	if resolved.Status != "approved" {
		t.Fatalf("resolved approval = %#v", resolved)
	}

	prompt, err := CreateAgentInteractivePrompt(server.URL, "token-value", "agent_session_1", CreateAgentInteractivePromptInput{Question: "Choose target", Choices: []string{"daemon"}})
	if err != nil {
		t.Fatalf("create prompt: %v", err)
	}
	if prompt.ID != "prompt_1" || len(prompt.Choices) != 1 {
		t.Fatalf("prompt = %#v", prompt)
	}

	answered, err := AnswerAgentInteractivePrompt(server.URL, "token-value", "prompt_1", AnswerAgentInteractivePromptInput{Answer: "daemon"})
	if err != nil {
		t.Fatalf("answer prompt: %v", err)
	}
	if answered.Status != "answered" || answered.Answer != "daemon" {
		t.Fatalf("answered prompt = %#v", answered)
	}
}
