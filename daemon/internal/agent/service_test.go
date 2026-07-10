package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestCreateSessionStoresProviderAndPublishesEvent(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"agent.session.changed"})
	defer subscription.Close()
	<-subscription.Frames()

	service := NewService(NewMemoryStore(), hub)
	session, err := service.CreateSession(CreateSessionInput{
		WorkspaceID: "workspace_1",
		Provider:    "codex",
		Target:      "local",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if session.ID == "" {
		t.Fatal("session id is empty")
	}
	if session.Status != "active" {
		t.Fatalf("status = %q, want active", session.Status)
	}

	frame := receiveAgentFrame(t, subscription)
	if frame.Event.Topic != "agent.session.changed" {
		t.Fatalf("topic = %q, want agent.session.changed", frame.Event.Topic)
	}
}

func TestCreateSessionRejectsUnavailableProviderTarget(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(string) (string, bool) {
		return "", false
	})

	_, err := service.CreateSession(CreateSessionInput{
		WorkspaceID: "workspace_1",
		Provider:    "codex",
		Target:      "local",
	})
	if err == nil {
		t.Fatal("expected unavailable provider target to fail")
	}
}

func TestCreateSessionAllowsGenericShellTarget(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(string) (string, bool) {
		return "", false
	})

	session, err := service.CreateSession(CreateSessionInput{
		WorkspaceID: "workspace_1",
		Provider:    "generic",
		Target:      "shell",
	})
	if err != nil {
		t.Fatalf("create generic shell session: %v", err)
	}
	if session.Provider != "generic" || session.Target != "shell" {
		t.Fatalf("session = %#v", session)
	}
}

func TestListProviderTargetsMarksActionRequiredReadiness(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return "C:/Tools/codex.exe", true
		}
		return "", false
	})
	service.SetReadinessChecker(func(target ProviderTarget) TargetReadiness {
		if target.ID == "codex.local" {
			return TargetReadiness{
				AuthStatus: "action_required",
				Reason:     "Codex CLI needs sign-in before sessions can start",
				CheckedBy:  "provider",
			}
		}
		return TargetReadiness{AuthStatus: "unknown"}
	})

	targets := service.ListProviderTargets()
	codex := findTarget(t, targets, "codex.local")
	if codex.Status != "setup_required" {
		t.Fatalf("status = %q, want setup_required", codex.Status)
	}
	if codex.AuthStatus != "action_required" {
		t.Fatalf("authStatus = %q, want action_required", codex.AuthStatus)
	}
	if codex.StatusReason != "Codex CLI needs sign-in before sessions can start" {
		t.Fatalf("statusReason = %q", codex.StatusReason)
	}
	if codex.CheckedBy != "provider" {
		t.Fatalf("checkedBy = %q, want provider", codex.CheckedBy)
	}
}

func TestCreateSessionRejectsActionRequiredProviderTarget(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return "C:/Tools/codex.exe", true
		}
		return "", false
	})
	service.SetReadinessChecker(func(target ProviderTarget) TargetReadiness {
		if target.ID == "codex.local" {
			return TargetReadiness{AuthStatus: "action_required", Reason: "Codex CLI needs sign-in before sessions can start"}
		}
		return TargetReadiness{AuthStatus: "unknown"}
	})

	_, err := service.CreateSession(CreateSessionInput{
		WorkspaceID: "workspace_1",
		Provider:    "codex",
		Target:      "local",
	})
	if err == nil {
		t.Fatal("expected action-required provider target to fail")
	}
}

func TestSendInputStoresUserMessageAndAssistantPlaceholder(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "build the workspace",
		Now:       time.Unix(200, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
	if messages[0].Role != "user" || messages[0].Text != "build the workspace" {
		t.Fatalf("user message = %#v", messages[0])
	}
	if messages[1].Role != "assistant" || messages[1].Text == "" {
		t.Fatalf("assistant message = %#v", messages[1])
	}
	if messages[1].Version <= messages[0].Version {
		t.Fatalf("versions = %d, %d", messages[0].Version, messages[1].Version)
	}
}

func TestSendInputStoresRuntimeResult(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &stubRuntime{
		result: RuntimeResult{
			AssistantText: "Updated notes.",
			ToolCalls: []RuntimeToolCall{
				{Name: "write_file", Status: "completed", Summary: "Wrote notes.md", TerminalID: "terminal_1"},
			},
			GeneratedFiles: []RuntimeGeneratedFile{
				{Path: "notes.md", Change: "created", Summary: "Project notes"},
			},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "write notes",
		Now:       time.Unix(210, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if runtime.input.Session.ID != session.ID || runtime.input.Text != "write notes" {
		t.Fatalf("runtime input = %#v", runtime.input)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
	assistantMessage := messages[1]
	if assistantMessage.Text != "Updated notes." {
		t.Fatalf("assistant text = %q, want runtime text", assistantMessage.Text)
	}
	if len(assistantMessage.ToolCalls) != 1 || assistantMessage.ToolCalls[0].Name != "write_file" {
		t.Fatalf("tool calls = %#v", assistantMessage.ToolCalls)
	}
	if assistantMessage.ToolCalls[0].TerminalID != "terminal_1" {
		t.Fatalf("terminal id = %q, want terminal_1", assistantMessage.ToolCalls[0].TerminalID)
	}
	if len(assistantMessage.GeneratedFiles) != 1 || assistantMessage.GeneratedFiles[0].Path != "notes.md" {
		t.Fatalf("generated files = %#v", assistantMessage.GeneratedFiles)
	}
}

func TestSendInputStoresUserMessageBeforeRuntimeCompletes(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"agent.message.changed"})
	defer subscription.Close()
	<-subscription.Frames()

	service := NewService(NewMemoryStore(), hub)
	runtime := newReleaseRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	resultCh := make(chan error, 1)
	go func() {
		_, err := service.SendInput(SendInput{
			SessionID: session.ID,
			Text:      "start slow work",
			Now:       time.Unix(211, 0).UTC(),
		})
		resultCh <- err
	}()
	runtime.waitStarted(t)

	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages while runtime runs: %v", err)
	}
	if len(messages) != 1 || messages[0].Role != "user" || messages[0].Text != "start slow work" {
		t.Fatalf("messages while runtime runs = %#v", messages)
	}
	frame := receiveAgentFrame(t, subscription)
	if frame.Event.Topic != "agent.message.changed" {
		t.Fatalf("topic = %q, want agent.message.changed", frame.Event.Topic)
	}
	if got := frame.Event.Payload["version"]; got != int64(1) {
		t.Fatalf("version payload = %#v, want 1", got)
	}

	runtime.release("Slow work finished.")
	select {
	case err := <-resultCh:
		if err != nil {
			t.Fatalf("send input: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for slow runtime")
	}
}

func TestSendInputMarksSessionRunningWhileRuntimeIsProcessing(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"agent.session.changed"})
	defer subscription.Close()
	<-subscription.Frames()

	service := NewService(NewMemoryStore(), hub)
	runtime := newReleaseRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	receiveAgentFrame(t, subscription)

	resultCh := make(chan error, 1)
	go func() {
		_, err := service.SendInput(SendInput{
			SessionID: session.ID,
			Text:      "start visible work",
			Now:       time.Unix(212, 0).UTC(),
		})
		resultCh <- err
	}()
	runtime.waitStarted(t)

	running, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get running session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if running.Status != "running" {
		t.Fatalf("status while runtime runs = %q, want running", running.Status)
	}
	frame := receiveAgentFrame(t, subscription)
	if frame.Event.Topic != "agent.session.changed" {
		t.Fatalf("topic = %q, want agent.session.changed", frame.Event.Topic)
	}
	if frame.Event.Payload["sessionId"] != session.ID {
		t.Fatalf("payload = %#v, want session id %q", frame.Event.Payload, session.ID)
	}

	runtime.release("Visible work finished.")
	select {
	case err := <-resultCh:
		if err != nil {
			t.Fatalf("send input: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for runtime")
	}

	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get stored session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "active" {
		t.Fatalf("status after runtime completes = %q, want active", stored.Status)
	}
}

func TestSendInputRejectsConcurrentInputWithoutStoringMessage(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := newReleaseRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	resultCh := make(chan error, 1)
	go func() {
		_, err := service.SendInput(SendInput{
			SessionID: session.ID,
			Text:      "first slow input",
			Now:       time.Unix(212, 0).UTC(),
		})
		resultCh <- err
	}()
	runtime.waitStarted(t)

	_, err = service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "second input",
		Now:       time.Unix(213, 0).UTC(),
	})
	if !errors.Is(err, errAgentRuntimeAlreadyRunning) {
		t.Fatalf("second input err = %v, want runtime already running", err)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].Text != "first slow input" {
		t.Fatalf("messages after rejected input = %#v", messages)
	}

	runtime.release("First input finished.")
	select {
	case err := <-resultCh:
		if err != nil {
			t.Fatalf("first input: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first input")
	}
}

func TestSendInputPassesWorkspaceRootToRuntime(t *testing.T) {
	workspaceRoot := t.TempDir()
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &stubRuntime{result: RuntimeResult{AssistantText: "Ready."}}
	service.SetRuntime(runtime)
	service.SetWorkspaceRootResolver(func(workspaceID string) (string, bool, error) {
		if workspaceID == "workspace_1" {
			return workspaceRoot, true, nil
		}
		return "", false, nil
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "write notes"}); err != nil {
		t.Fatalf("send input: %v", err)
	}

	if !samePath(runtime.input.WorkspaceRoot, workspaceRoot) {
		t.Fatalf("workspace root = %q, want %q", runtime.input.WorkspaceRoot, workspaceRoot)
	}
}

func TestSendInputPassesMessageHistoryToRuntime(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &stubRuntime{result: RuntimeResult{AssistantText: "second response"}}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "first", Now: time.Unix(210, 0).UTC()}); err != nil {
		t.Fatalf("send first input: %v", err)
	}

	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "second", Now: time.Unix(211, 0).UTC()}); err != nil {
		t.Fatalf("send second input: %v", err)
	}

	if len(runtime.input.Messages) != 3 {
		t.Fatalf("runtime messages = %#v, want prior messages plus current input", runtime.input.Messages)
	}
	if runtime.input.Messages[0].Role != "user" || runtime.input.Messages[0].Text != "first" {
		t.Fatalf("first history message = %#v", runtime.input.Messages[0])
	}
	if runtime.input.Messages[1].Role != "assistant" || runtime.input.Messages[1].Text != "second response" {
		t.Fatalf("assistant history message = %#v", runtime.input.Messages[1])
	}
	if runtime.input.Messages[2].Role != "user" || runtime.input.Messages[2].Text != "second" {
		t.Fatalf("current input message = %#v", runtime.input.Messages[2])
	}
}

func TestSendInputUsesConfiguredProviderCommandLookup(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-service-provider", providerCommandScript(t, "service provider output"))
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "build notes",
		Now:       time.Unix(211, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if !strings.Contains(messages[1].Text, "service provider output") {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
	if len(messages[1].ToolCalls) != 1 || messages[1].ToolCalls[0].Name != "codex.local" || messages[1].ToolCalls[0].Status != "completed" {
		t.Fatalf("tool calls = %#v", messages[1].ToolCalls)
	}
}

func TestSendInputStoresStructuredProviderRequests(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-service-provider-json", providerJSONScript(t))
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "build notes", Now: time.Unix(212, 0).UTC()})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if messages[1].Text != "Structured provider response." {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "waiting" {
		t.Fatalf("status = %q, want waiting", stored.Status)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 || pending.Approvals[0].Summary != "Run tests" {
		t.Fatalf("approvals = %#v", pending.Approvals)
	}
	if len(pending.Interactive) != 1 || pending.Interactive[0].Question != "Choose target" {
		t.Fatalf("interactive = %#v", pending.Interactive)
	}
}

func TestSendInputStoresStructuredProviderOutputWithLogs(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-service-provider-json-with-logs", providerJSONWithLogsScript(t))
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "build notes", Now: time.Unix(213, 0).UTC()})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if messages[1].Text != "Structured provider response." {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
	if len(messages[1].ToolCalls) != 1 || messages[1].ToolCalls[0].Name != "write_file" {
		t.Fatalf("tool calls = %#v", messages[1].ToolCalls)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 || pending.Approvals[0].Summary != "Run tests" {
		t.Fatalf("approvals = %#v", pending.Approvals)
	}
}

func TestSendInputStoresProviderResultEnvelopeRequests(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-service-provider-result-envelope", providerResultEnvelopeScript(t))
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetCommandLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "build notes", Now: time.Unix(214, 0).UTC()})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if messages[1].Text != "Envelope provider response." {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "waiting" {
		t.Fatalf("status = %q, want waiting", stored.Status)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 || pending.Approvals[0].Summary != "Run checks" {
		t.Fatalf("approvals = %#v", pending.Approvals)
	}
	if len(pending.Interactive) != 1 || pending.Interactive[0].Question != "Choose lane" {
		t.Fatalf("interactive = %#v", pending.Interactive)
	}
}

func TestGenericShellRuntimeRunsExplicitShellCommand(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	messages, err := service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "shell: echo mavry-agent-runtime",
		Now:       time.Unix(212, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
	assistantMessage := messages[1]
	if !strings.Contains(assistantMessage.Text, "mavry-agent-runtime") {
		t.Fatalf("assistant text = %q, want command output", assistantMessage.Text)
	}
	if len(assistantMessage.ToolCalls) != 1 || assistantMessage.ToolCalls[0].Name != "shell" || assistantMessage.ToolCalls[0].Status != "completed" {
		t.Fatalf("tool calls = %#v", assistantMessage.ToolCalls)
	}
}

func TestSendInputStoresRuntimeRequestsAndWaitsForUserAction(t *testing.T) {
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

	messages, err := service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "continue safely",
		Now:       time.Unix(215, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
	if messages[1].Text != "Waiting for user action." {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "waiting" {
		t.Fatalf("status = %q, want waiting", stored.Status)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 || pending.Approvals[0].Kind != "command" || pending.Approvals[0].Summary != "Run tests" {
		t.Fatalf("approvals = %#v", pending.Approvals)
	}
	if pending.Approvals[0].MessageID != messages[1].ID {
		t.Fatalf("approval message id = %q, want %q", pending.Approvals[0].MessageID, messages[1].ID)
	}
	if len(pending.Interactive) != 1 || pending.Interactive[0].Question != "Choose target" || len(pending.Interactive[0].Choices) != 2 {
		t.Fatalf("interactive = %#v", pending.Interactive)
	}
	if pending.Interactive[0].MessageID != messages[1].ID {
		t.Fatalf("interactive message id = %q, want %q", pending.Interactive[0].MessageID, messages[1].ID)
	}
}

func TestResolvingRuntimeRequestsReactivatesWaitingSession(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetRuntime(&sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
				InteractiveRequests: []RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
			{AssistantText: "continued"},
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

	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	stillWaiting, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stillWaiting.Status != "waiting" {
		t.Fatalf("status after one request = %q, want waiting", stillWaiting.Status)
	}

	if _, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC()); err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}
	active, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if active.Status != "active" {
		t.Fatalf("status after all requests = %q, want active", active.Status)
	}
}

func TestResolvingRuntimeRequestsContinuesSession(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
				InteractiveRequests: []RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
			{AssistantText: "Requests resolved; continuing with daemon."},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}

	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	if _, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC()); err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	if len(runtime.inputs) != 2 {
		t.Fatalf("runtime call count = %d, want 2", len(runtime.inputs))
	}
	if !strings.Contains(runtime.inputs[1].Text, "Run tests: approved") || !strings.Contains(runtime.inputs[1].Text, "Choose target: daemon") {
		t.Fatalf("continuation input = %q", runtime.inputs[1].Text)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("message count = %d, want 3", len(messages))
	}
	if messages[2].Role != "assistant" || messages[2].Text != "Requests resolved; continuing with daemon." {
		t.Fatalf("continued message = %#v", messages[2])
	}
	active, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if active.Status != "active" {
		t.Fatalf("status = %q, want active", active.Status)
	}
}

func TestResolvingRuntimeRequestsPassesUserActionsToRuntime(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests:    []RuntimeApprovalRequest{{Kind: "command", Summary: "Run tests"}},
				InteractiveRequests: []RuntimeInteractiveRequest{{Question: "Choose target", Choices: []string{"desktop", "daemon"}}},
			},
			{AssistantText: "continued"},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	if _, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC()); err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	if len(runtime.inputs) != 2 {
		t.Fatalf("runtime call count = %d, want 2", len(runtime.inputs))
	}
	if len(runtime.inputs[1].UserActions.Approvals) != 1 || runtime.inputs[1].UserActions.Approvals[0].Status != "approved" {
		t.Fatalf("approval actions = %#v", runtime.inputs[1].UserActions.Approvals)
	}
	if len(runtime.inputs[1].UserActions.Interactive) != 1 || runtime.inputs[1].UserActions.Interactive[0].Answer != "daemon" {
		t.Fatalf("interactive actions = %#v", runtime.inputs[1].UserActions.Interactive)
	}
}

func TestDenyingLastRuntimeApprovalCancelsSessionWithoutContinuation(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
			},
			{AssistantText: "should not run"},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}

	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "denied", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("deny approval: %v", err)
	}

	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "canceled" {
		t.Fatalf("status = %q, want canceled", stored.Status)
	}
	if len(runtime.inputs) != 1 {
		t.Fatalf("runtime call count = %d, want 1", len(runtime.inputs))
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
}

func TestDenyingRuntimeApprovalClearsRemainingRequests(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
				InteractiveRequests: []RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}

	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "denied", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("deny approval: %v", err)
	}

	remaining, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list remaining pending: %v", err)
	}
	if len(remaining.Approvals) != 0 || len(remaining.Interactive) != 0 {
		t.Fatalf("remaining pending = %#v", remaining)
	}
	if _, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC()); err == nil {
		t.Fatal("expected canceled prompt to reject answers")
	}
}

func TestContinuationInputOnlyIncludesRequestsSinceLastAssistantMessage(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
			},
			{
				AssistantText: "Need target.",
				InteractiveRequests: []RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
			{AssistantText: "Continued with daemon."},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	firstPending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list first pending: %v", err)
	}
	if _, err := service.ResolveApproval(firstPending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve first approval: %v", err)
	}
	secondPending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list second pending: %v", err)
	}
	if len(secondPending.Interactive) != 1 {
		t.Fatalf("second pending = %#v", secondPending)
	}

	if _, err := service.AnswerInteractive(secondPending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC()); err != nil {
		t.Fatalf("answer second prompt: %v", err)
	}

	if len(runtime.inputs) != 3 {
		t.Fatalf("runtime call count = %d, want 3", len(runtime.inputs))
	}
	if strings.Contains(runtime.inputs[2].Text, "Run tests: approved") {
		t.Fatalf("second continuation input repeated first request: %q", runtime.inputs[2].Text)
	}
	if !strings.Contains(runtime.inputs[2].Text, "Choose target: daemon") {
		t.Fatalf("second continuation input = %q, want second request answer", runtime.inputs[2].Text)
	}
}

func TestResumeWaitingSessionDoesNotBypassPendingRequests(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{
				ApprovalRequests: []RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
			},
			{AssistantText: "continued"},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely"}); err != nil {
		t.Fatalf("send input: %v", err)
	}

	resumed, err := service.Resume(session.ID, time.Unix(218, 0).UTC())
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}

	if resumed.Status != "waiting" {
		t.Fatalf("status = %q, want waiting", resumed.Status)
	}
	if len(runtime.inputs) != 1 {
		t.Fatalf("runtime call count = %d, want 1", len(runtime.inputs))
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if len(pending.Approvals) != 1 {
		t.Fatalf("pending approvals = %#v", pending.Approvals)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
}

func TestResumeWaitingSessionDoesNotDuplicateRunningContinuation(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := newContinuationGateRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}

	answerDone := make(chan error, 1)
	go func() {
		_, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC())
		answerDone <- err
	}()
	runtime.waitCall(t, 2)

	resumed, err := service.Resume(session.ID, time.Unix(218, 0).UTC())
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}
	callCountBeforeRelease := runtime.callCount()
	runtime.releaseContinuation()
	if err := <-answerDone; err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	if resumed.Status != "running" {
		t.Fatalf("status during continuation = %q, want running", resumed.Status)
	}
	if callCountBeforeRelease != 2 {
		t.Fatalf("runtime call count before release = %d, want 2", callCountBeforeRelease)
	}
	if runtime.callCount() != 2 {
		t.Fatalf("runtime call count = %d, want 2", runtime.callCount())
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 3 || messages[2].Text != "continued once" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestResolveApprovalPublishesBeforeContinuationCompletes(t *testing.T) {
	hub := events.NewHub()
	service := NewService(NewMemoryStore(), hub)
	runtime := newApprovalContinuationGateRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}

	subscription := hub.Subscribe([]string{"agent.request.changed"})
	defer subscription.Close()
	ready := receiveAgentFrame(t, subscription)
	if ready.Type != "ready" {
		t.Fatalf("ready frame = %#v", ready)
	}

	resolveDone := make(chan error, 1)
	go func() {
		_, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC())
		resolveDone <- err
	}()
	runtime.waitCall(t, 2)
	releaseOnce := sync.Once{}
	defer releaseOnce.Do(runtime.releaseContinuation)

	frame := receiveAgentFrame(t, subscription)
	if frame.Event.Topic != "agent.request.changed" {
		t.Fatalf("topic = %q, want agent.request.changed", frame.Event.Topic)
	}
	if frame.Event.Payload["requestId"] != pending.Approvals[0].ID {
		t.Fatalf("payload = %#v", frame.Event.Payload)
	}

	releaseOnce.Do(runtime.releaseContinuation)
	if err := <-resolveDone; err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
}

func TestAnswerInteractivePublishesBeforeContinuationCompletes(t *testing.T) {
	hub := events.NewHub()
	service := NewService(NewMemoryStore(), hub)
	runtime := newContinuationGateRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue safely", Now: time.Unix(215, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	pending, err := service.ListPendingRequests(session.ID)
	if err != nil {
		t.Fatalf("list pending requests: %v", err)
	}
	if _, err := service.ResolveApproval(pending.Approvals[0].ID, "approved", time.Unix(216, 0).UTC()); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}

	subscription := hub.Subscribe([]string{"agent.request.changed"})
	defer subscription.Close()
	ready := receiveAgentFrame(t, subscription)
	if ready.Type != "ready" {
		t.Fatalf("ready frame = %#v", ready)
	}

	answerDone := make(chan error, 1)
	go func() {
		_, err := service.AnswerInteractive(pending.Interactive[0].ID, "daemon", time.Unix(217, 0).UTC())
		answerDone <- err
	}()
	runtime.waitCall(t, 2)
	releaseOnce := sync.Once{}
	defer releaseOnce.Do(runtime.releaseContinuation)

	frame := receiveAgentFrame(t, subscription)
	if frame.Event.Topic != "agent.request.changed" {
		t.Fatalf("topic = %q, want agent.request.changed", frame.Event.Topic)
	}
	if frame.Event.Payload["requestId"] != pending.Interactive[0].ID {
		t.Fatalf("payload = %#v", frame.Event.Payload)
	}

	releaseOnce.Do(runtime.releaseContinuation)
	if err := <-answerDone; err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}
}

func TestResumeWaitingSessionWithNoPendingRequestsContinuesRuntime(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{{AssistantText: "Recovered continuation."}},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	session.Status = "waiting"
	session.UpdatedAt = time.Unix(218, 0).UTC()
	if err := service.store.SaveSession(session); err != nil {
		t.Fatalf("save session: %v", err)
	}

	resumed, err := service.Resume(session.ID, time.Unix(219, 0).UTC())
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}

	if resumed.Status != "active" {
		t.Fatalf("status = %q, want active", resumed.Status)
	}
	if len(runtime.inputs) != 1 {
		t.Fatalf("runtime call count = %d, want 1", len(runtime.inputs))
	}
	if runtime.inputs[0].Text != "Continue after user actions." {
		t.Fatalf("continuation input = %q", runtime.inputs[0].Text)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].Text != "Recovered continuation." {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestAnswerInteractiveRejectsAnswersOutsideChoices(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	prompt, err := service.CreateInteractive(CreateInteractiveInput{
		SessionID: session.ID,
		Question:  "Choose target",
		Choices:   []string{"desktop", "daemon"},
		Now:       time.Unix(219, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create interactive prompt: %v", err)
	}

	if _, err := service.AnswerInteractive(prompt.ID, "mobile", time.Unix(220, 0).UTC()); err == nil {
		t.Fatal("expected answer outside choices to fail")
	}

	stored, ok, err := service.store.GetInteractive(prompt.ID)
	if err != nil {
		t.Fatalf("get interactive prompt: %v", err)
	}
	if !ok {
		t.Fatal("interactive prompt was not found")
	}
	if stored.Status != "pending" || stored.Answer != "" || stored.AnsweredAt != nil {
		t.Fatalf("stored prompt = %#v, want still pending", stored)
	}
}

func TestAnswerInteractiveAllowsFreeTextWhenChoicesAreEmpty(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	prompt, err := service.CreateInteractive(CreateInteractiveInput{
		SessionID: session.ID,
		Question:  "What should we call it?",
		Now:       time.Unix(219, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create interactive prompt: %v", err)
	}

	answered, err := service.AnswerInteractive(prompt.ID, "Launch Notes", time.Unix(220, 0).UTC())
	if err != nil {
		t.Fatalf("answer interactive prompt: %v", err)
	}

	if answered.Status != "answered" || answered.Answer != "Launch Notes" {
		t.Fatalf("answered prompt = %#v", answered)
	}
}

func TestSendInputMarksSessionFailedWhenRuntimeFails(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	service.SetRuntime(&stubRuntime{err: errors.New("provider exited unexpectedly")})
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	_, err = service.SendInput(SendInput{
		SessionID: session.ID,
		Text:      "continue work",
		Now:       time.Unix(220, 0).UTC(),
	})
	if err == nil {
		t.Fatal("expected runtime failure")
	}

	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "failed" {
		t.Fatalf("status = %q, want failed", stored.Status)
	}
	if stored.StatusReason != "provider exited unexpectedly" {
		t.Fatalf("statusReason = %q", stored.StatusReason)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 || messages[0].Role != "user" || messages[0].Text != "continue work" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestResumeFailedSessionRunsRecoveryRuntime(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{
		results: []RuntimeResult{
			{},
			{AssistantText: "Recovered from failure."},
		},
	}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := service.SendInput(SendInput{SessionID: session.ID, Text: "first", Now: time.Unix(220, 0).UTC()}); err != nil {
		t.Fatalf("send input: %v", err)
	}
	stored, ok, err := service.store.GetSession(session.ID)
	if err != nil || !ok {
		t.Fatalf("get session: %#v %v", stored, err)
	}
	stored.Status = "failed"
	stored.StatusReason = "provider exited unexpectedly"
	if err := service.store.SaveSession(stored); err != nil {
		t.Fatalf("save session: %v", err)
	}

	resumed, err := service.Resume(session.ID, time.Unix(221, 0).UTC())
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}

	if resumed.Status != "active" || resumed.StatusReason != "" {
		t.Fatalf("resumed session = %#v", resumed)
	}
	if len(runtime.inputs) != 2 {
		t.Fatalf("runtime call count = %d, want 2", len(runtime.inputs))
	}
	recovery := runtime.inputs[1].Recovery
	if recovery.Kind != "failed" || recovery.Reason != "provider exited unexpectedly" {
		t.Fatalf("recovery = %#v", recovery)
	}
	if !strings.Contains(runtime.inputs[1].Text, "Resume after failed session") {
		t.Fatalf("recovery text = %q", runtime.inputs[1].Text)
	}
	messages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if messages[len(messages)-1].Text != "Recovered from failure." {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestListMessagesAfterVersion(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "first"})
	if err != nil {
		t.Fatalf("send first input: %v", err)
	}
	_, err = service.SendInput(SendInput{SessionID: session.ID, Text: "second"})
	if err != nil {
		t.Fatalf("send second input: %v", err)
	}

	after, err := service.ListMessages(session.ID, messages[1].Version)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}

	if len(after) != 2 {
		t.Fatalf("message count = %d, want 2", len(after))
	}
	if after[0].Text != "second" {
		t.Fatalf("first returned message = %#v", after[0])
	}
}

func TestMessageActivitiesAreReturnedWithMessages(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "write notes"})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}
	assistantMessage := messages[1]

	toolCall, err := service.RecordToolCall(RecordToolCallInput{
		SessionID:  session.ID,
		MessageID:  assistantMessage.ID,
		Name:       "write_file",
		Status:     "completed",
		Summary:    "Wrote notes.md",
		TerminalID: "terminal_1",
		Now:        time.Unix(250, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("record tool call: %v", err)
	}
	generatedFile, err := service.RecordGeneratedFile(RecordGeneratedFileInput{
		SessionID: session.ID,
		MessageID: assistantMessage.ID,
		Path:      "notes.md",
		Change:    "created",
		Summary:   "Project notes",
		Now:       time.Unix(260, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("record generated file: %v", err)
	}

	listed, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	last := listed[len(listed)-1]
	if len(last.ToolCalls) != 1 || last.ToolCalls[0].ID != toolCall.ID || last.ToolCalls[0].Summary != "Wrote notes.md" || last.ToolCalls[0].TerminalID != "terminal_1" {
		t.Fatalf("tool calls = %#v", last.ToolCalls)
	}
	if len(last.GeneratedFiles) != 1 || last.GeneratedFiles[0].ID != generatedFile.ID || last.GeneratedFiles[0].Path != "notes.md" {
		t.Fatalf("generated files = %#v", last.GeneratedFiles)
	}
}

func TestRecordingActivityAdvancesMessageVersion(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "write notes"})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}
	assistantMessage := messages[1]

	_, err = service.RecordToolCall(RecordToolCallInput{
		SessionID: session.ID,
		MessageID: assistantMessage.ID,
		Name:      "write_file",
		Status:    "completed",
		Summary:   "Wrote notes.md",
		Now:       time.Unix(270, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("record tool call: %v", err)
	}

	updated, err := service.ListMessages(session.ID, assistantMessage.Version)
	if err != nil {
		t.Fatalf("list messages after activity: %v", err)
	}
	if len(updated) != 1 {
		t.Fatalf("message count = %d, want 1", len(updated))
	}
	if updated[0].ID != assistantMessage.ID {
		t.Fatalf("message id = %q, want %q", updated[0].ID, assistantMessage.ID)
	}
	if updated[0].Version <= assistantMessage.Version {
		t.Fatalf("updated version = %d, want greater than %d", updated[0].Version, assistantMessage.Version)
	}
	if len(updated[0].ToolCalls) != 1 {
		t.Fatalf("tool calls = %#v", updated[0].ToolCalls)
	}
}

func TestCancelSessionMarksCanceled(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	canceled, err := service.Cancel(session.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("cancel session: %v", err)
	}

	if canceled.Status != "canceled" {
		t.Fatalf("status = %q, want canceled", canceled.Status)
	}
}

func TestCanceledSessionRejectsInputUntilResumed(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := &sequenceRuntime{results: []RuntimeResult{{AssistantText: "Ready after cancel."}, {AssistantText: "Continued."}}}
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	_, err = service.Cancel(session.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("cancel session: %v", err)
	}

	_, err = service.SendInput(SendInput{SessionID: session.ID, Text: "continue"})
	if err == nil {
		t.Fatal("expected canceled session to reject input")
	}

	resumed, err := service.Resume(session.ID, time.Unix(400, 0).UTC())
	if err != nil {
		t.Fatalf("resume session: %v", err)
	}
	if resumed.Status != "active" {
		t.Fatalf("status = %q, want active", resumed.Status)
	}
	if runtime.inputs[0].Recovery.Kind != "canceled" {
		t.Fatalf("recovery = %#v", runtime.inputs[0].Recovery)
	}
	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "continue"})
	if err != nil {
		t.Fatalf("send after resume: %v", err)
	}
	if len(messages) != 2 || messages[1].Text != "Continued." {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestCancelInterruptsRunningInputAndResumeAllowsRecovery(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	runtime := newBlockingRuntime()
	service.SetRuntime(runtime)
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	resultCh := make(chan error, 1)
	go func() {
		_, err := service.SendInput(SendInput{SessionID: session.ID, Text: "shell: slow command"})
		resultCh <- err
	}()
	runtime.waitStarted(t)

	canceled, err := service.Cancel(session.ID, time.Unix(320, 0).UTC())
	if err != nil {
		t.Fatalf("cancel session: %v", err)
	}
	if canceled.Status != "canceled" {
		t.Fatalf("status = %q, want canceled", canceled.Status)
	}

	select {
	case err := <-resultCh:
		if err == nil || !strings.Contains(err.Error(), "canceled") {
			t.Fatalf("send error = %v, want canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for running input to stop")
	}
	stored, ok, err := service.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok {
		t.Fatal("session was not found")
	}
	if stored.Status != "canceled" {
		t.Fatalf("stored status = %q, want canceled", stored.Status)
	}

	runtime.releaseNext("Recovered output.")
	if _, err := service.Resume(session.ID, time.Unix(330, 0).UTC()); err != nil {
		t.Fatalf("resume session: %v", err)
	}
	storedMessages, err := service.ListMessages(session.ID, 0)
	if err != nil {
		t.Fatalf("list messages after resume: %v", err)
	}
	if len(storedMessages) != 2 || storedMessages[1].Text != "Recovered output." {
		t.Fatalf("recovery messages = %#v", storedMessages)
	}
	runtime.releaseNext("Continued output.")
	messages, err := service.SendInput(SendInput{SessionID: session.ID, Text: "shell: quick command"})
	if err != nil {
		t.Fatalf("send after resume: %v", err)
	}
	if messages[1].Text != "Continued output." {
		t.Fatalf("assistant text = %q", messages[1].Text)
	}
}

func TestSessionListManagementMarksPinnedHiddenAndDeleted(t *testing.T) {
	service := NewService(NewMemoryStore(), events.NewHub())
	session, err := service.CreateSession(CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	pinned, err := service.SetPinned(session.ID, true, time.Unix(500, 0).UTC())
	if err != nil {
		t.Fatalf("pin session: %v", err)
	}
	if !pinned.Pinned {
		t.Fatalf("pinned = false, want true")
	}

	unpinned, err := service.SetPinned(session.ID, false, time.Unix(600, 0).UTC())
	if err != nil {
		t.Fatalf("unpin session: %v", err)
	}
	if unpinned.Pinned {
		t.Fatalf("pinned = true, want false")
	}

	hidden, err := service.Hide(session.ID, time.Unix(700, 0).UTC())
	if err != nil {
		t.Fatalf("hide session: %v", err)
	}
	if hidden.Status != "hidden" {
		t.Fatalf("status = %q, want hidden", hidden.Status)
	}

	deleted, err := service.Delete(session.ID, time.Unix(800, 0).UTC())
	if err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if deleted.Status != "deleted" {
		t.Fatalf("status = %q, want deleted", deleted.Status)
	}

	sessions, err := service.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("sessions = %#v, want none after delete", sessions)
	}
}

func receiveAgentFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for agent event")
		return events.ServerFrame{}
	}
}

type stubRuntime struct {
	input  RuntimeInput
	result RuntimeResult
	err    error
}

func (r *stubRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	r.input = input
	return r.result, r.err
}

type sequenceRuntime struct {
	inputs  []RuntimeInput
	results []RuntimeResult
	err     error
}

func (r *sequenceRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	r.inputs = append(r.inputs, input)
	if r.err != nil {
		return RuntimeResult{}, r.err
	}
	if len(r.results) == 0 {
		return RuntimeResult{}, nil
	}
	result := r.results[0]
	r.results = r.results[1:]
	return result, nil
}

type blockingRuntime struct {
	mu       sync.Mutex
	started  chan struct{}
	releases []string
}

func newBlockingRuntime() *blockingRuntime {
	return &blockingRuntime{started: make(chan struct{}, 1)}
}

func (r *blockingRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	select {
	case r.started <- struct{}{}:
	default:
	}
	release := r.nextRelease()
	if release != "" {
		return RuntimeResult{AssistantText: release}, nil
	}
	<-input.Context.Done()
	return RuntimeResult{}, input.Context.Err()
}

func (r *blockingRuntime) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-r.started:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for runtime to start")
	}
}

func (r *blockingRuntime) releaseNext(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releases = append(r.releases, text)
}

func (r *blockingRuntime) nextRelease() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.releases) == 0 {
		return ""
	}
	text := r.releases[0]
	r.releases = r.releases[1:]
	return text
}

type releaseRuntime struct {
	started  chan struct{}
	released chan RuntimeResult
}

func newReleaseRuntime() *releaseRuntime {
	return &releaseRuntime{
		started:  make(chan struct{}, 1),
		released: make(chan RuntimeResult, 1),
	}
}

func (r *releaseRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	select {
	case r.started <- struct{}{}:
	default:
	}
	select {
	case result := <-r.released:
		return result, nil
	case <-input.Context.Done():
		return RuntimeResult{}, input.Context.Err()
	}
}

func (r *releaseRuntime) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-r.started:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for runtime to start")
	}
}

func (r *releaseRuntime) release(text string) {
	r.released <- RuntimeResult{AssistantText: text}
}

type continuationGateRuntime struct {
	mu      sync.Mutex
	calls   int
	started chan int
	release chan struct{}
}

func newContinuationGateRuntime() *continuationGateRuntime {
	return &continuationGateRuntime{
		started: make(chan int, 4),
		release: make(chan struct{}),
	}
}

func (r *continuationGateRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	r.mu.Lock()
	r.calls++
	callNumber := r.calls
	r.mu.Unlock()
	r.started <- callNumber
	if callNumber == 1 {
		return RuntimeResult{
			ApprovalRequests:    []RuntimeApprovalRequest{{Kind: "command", Summary: "Run tests"}},
			InteractiveRequests: []RuntimeInteractiveRequest{{Question: "Choose target", Choices: []string{"desktop", "daemon"}}},
		}, nil
	}
	if callNumber == 2 {
		<-r.release
		return RuntimeResult{AssistantText: "continued once"}, nil
	}
	return RuntimeResult{AssistantText: "unexpected duplicate"}, nil
}

func (r *continuationGateRuntime) waitCall(t *testing.T, want int) {
	t.Helper()
	for {
		select {
		case got := <-r.started:
			if got == want {
				return
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for runtime call %d", want)
		}
	}
}

func (r *continuationGateRuntime) releaseContinuation() {
	close(r.release)
}

func (r *continuationGateRuntime) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

type approvalContinuationGateRuntime struct {
	mu      sync.Mutex
	calls   int
	started chan int
	release chan struct{}
}

func newApprovalContinuationGateRuntime() *approvalContinuationGateRuntime {
	return &approvalContinuationGateRuntime{
		started: make(chan int, 4),
		release: make(chan struct{}),
	}
}

func (r *approvalContinuationGateRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	r.mu.Lock()
	r.calls++
	callNumber := r.calls
	r.mu.Unlock()
	r.started <- callNumber
	if callNumber == 1 {
		return RuntimeResult{
			ApprovalRequests: []RuntimeApprovalRequest{{Kind: "command", Summary: "Run tests"}},
		}, nil
	}
	if callNumber == 2 {
		<-r.release
		return RuntimeResult{AssistantText: "continued once"}, nil
	}
	return RuntimeResult{AssistantText: "unexpected duplicate"}, nil
}

func (r *approvalContinuationGateRuntime) waitCall(t *testing.T, want int) {
	t.Helper()
	for {
		select {
		case got := <-r.started:
			if got == want {
				return
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for runtime call %d", want)
		}
	}
}

func (r *approvalContinuationGateRuntime) releaseContinuation() {
	close(r.release)
}

var _ = context.Canceled
