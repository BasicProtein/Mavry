package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDefaultRuntimeRunsDetectedProviderCommand(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider", providerCommandScript(t, "provider adapter output"))
	commandLookup := func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}
	runtimeUnderTest := newDefaultRuntimeWithLookup(commandLookup, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{
			ID:        "agent_session_1",
			Provider:  "codex",
			Target:    "local",
			CreatedAt: time.Unix(100, 0).UTC(),
			UpdatedAt: time.Unix(100, 0).UTC(),
		},
		Text:    "build notes",
		Now:     time.Unix(200, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if !strings.Contains(result.AssistantText, "provider adapter output") {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ToolCalls) != 1 {
		t.Fatalf("tool call count = %d, want 1", len(result.ToolCalls))
	}
	if result.ToolCalls[0].Name != "codex.local" || result.ToolCalls[0].Status != "completed" {
		t.Fatalf("tool call = %#v", result.ToolCalls[0])
	}
}

func TestDefaultRuntimePassesProviderCommandContext(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-context", providerContextScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{
			ID:          "agent_session_context",
			WorkspaceID: "workspace_context",
			Provider:    "codex",
			Target:      "local",
		},
		Text:    "build notes",
		Now:     time.Unix(220, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	for _, expected := range []string{
		"session=agent_session_context",
		"workspace=workspace_context",
		"provider=codex",
		"target=local",
		"input=build notes",
		"now=1970-01-01T00:03:40Z",
	} {
		if !strings.Contains(result.AssistantText, expected) {
			t.Fatalf("assistant text = %q, want %q", result.AssistantText, expected)
		}
	}
}

func TestDefaultRuntimeWritesProviderContextFile(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-context-file", providerContextFileScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{
			ID:          "agent_session_context_file",
			WorkspaceID: "workspace_context_file",
			Provider:    "codex",
			Target:      "local",
		},
		Text:    "build structured context",
		Now:     time.Unix(260, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	for _, expected := range []string{
		"session=agent_session_context_file",
		"workspace=workspace_context_file",
		"provider=codex",
		"target=local",
		"text=build structured context",
		"now=1970-01-01T00:04:20Z",
	} {
		if !strings.Contains(result.AssistantText, expected) {
			t.Fatalf("assistant text = %q, want %q", result.AssistantText, expected)
		}
	}
}

func TestDefaultRuntimeRunsProviderCommandInWorkspaceRoot(t *testing.T) {
	workspaceRoot := t.TempDir()
	commandPath := writeProviderCommand(t, "mavry-provider-workspace-root", providerWorkspaceRootScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session:       Session{ID: "agent_session_workspace_root", WorkspaceID: "workspace_root", Provider: "codex", Target: "local"},
		Text:          "build notes",
		WorkspaceRoot: workspaceRoot,
		Now:           time.Unix(270, 0).UTC(),
		Context:       context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	for _, prefix := range []string{"cwd=", "root=", "contextRoot="} {
		value := providerOutputValue(result.AssistantText, prefix)
		if value == "" {
			t.Fatalf("assistant text = %q, missing %s", result.AssistantText, prefix)
		}
		if !samePath(value, workspaceRoot) {
			t.Fatalf("%s = %q, want %q", strings.TrimSuffix(prefix, "="), value, workspaceRoot)
		}
	}
}

func TestDefaultRuntimeRemovesProviderContextFile(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-context-path", providerContextPathScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_context_path", WorkspaceID: "workspace_context_path", Provider: "codex", Target: "local"},
		Text:    "check cleanup",
		Now:     time.Unix(280, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	contextPath := strings.TrimPrefix(strings.TrimSpace(result.AssistantText), "context=")
	if contextPath == result.AssistantText || contextPath == "" {
		t.Fatalf("assistant text = %q, want context path", result.AssistantText)
	}
	if _, err := os.Stat(contextPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("context file stat err = %v, want not exist", err)
	}
}

func TestDefaultRuntimeParsesStructuredProviderOutput(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-json", providerJSONScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_1", WorkspaceID: "workspace_1", Provider: "codex", Target: "local"},
		Text:    "build notes",
		Now:     time.Unix(240, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if result.AssistantText != "Structured provider response." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "write_file" || result.ToolCalls[0].Status != "completed" {
		t.Fatalf("tool calls = %#v", result.ToolCalls)
	}
	if result.ToolCalls[0].TerminalID != "terminal_1" {
		t.Fatalf("terminal id = %q, want terminal_1", result.ToolCalls[0].TerminalID)
	}
	if len(result.GeneratedFiles) != 1 || result.GeneratedFiles[0].Path != "notes.md" || result.GeneratedFiles[0].Change != "created" {
		t.Fatalf("generated files = %#v", result.GeneratedFiles)
	}
	if len(result.ApprovalRequests) != 1 || result.ApprovalRequests[0].Kind != "command" || result.ApprovalRequests[0].Summary != "Run tests" {
		t.Fatalf("approval requests = %#v", result.ApprovalRequests)
	}
	if len(result.InteractiveRequests) != 1 || result.InteractiveRequests[0].Question != "Choose target" || len(result.InteractiveRequests[0].Choices) != 2 {
		t.Fatalf("interactive requests = %#v", result.InteractiveRequests)
	}
}

func TestDefaultRuntimeParsesStructuredProviderOutputWithLogs(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-json-with-logs", providerJSONWithLogsScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_logs", WorkspaceID: "workspace_logs", Provider: "codex", Target: "local"},
		Text:    "build notes",
		Now:     time.Unix(245, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if result.AssistantText != "Structured provider response." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "write_file" || result.ToolCalls[0].Status != "completed" {
		t.Fatalf("tool calls = %#v", result.ToolCalls)
	}
	if result.ToolCalls[0].TerminalID != "terminal_1" {
		t.Fatalf("terminal id = %q, want terminal_1", result.ToolCalls[0].TerminalID)
	}
	if len(result.ApprovalRequests) != 1 || result.ApprovalRequests[0].Summary != "Run tests" {
		t.Fatalf("approval requests = %#v", result.ApprovalRequests)
	}
}

func TestDefaultRuntimeParsesProviderResultEnvelope(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-result-envelope", providerResultEnvelopeScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_envelope", WorkspaceID: "workspace_envelope", Provider: "codex", Target: "local"},
		Text:    "build notes",
		Now:     time.Unix(246, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if result.AssistantText != "Envelope provider response." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ApprovalRequests) != 1 || result.ApprovalRequests[0].Summary != "Run checks" {
		t.Fatalf("approval requests = %#v", result.ApprovalRequests)
	}
	if len(result.InteractiveRequests) != 1 || result.InteractiveRequests[0].Question != "Choose lane" || len(result.InteractiveRequests[0].Choices) != 2 {
		t.Fatalf("interactive requests = %#v", result.InteractiveRequests)
	}
}

func TestDefaultRuntimeAggregatesProviderEvents(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-events", providerEventsScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_events", WorkspaceID: "workspace_events", Provider: "codex", Target: "local"},
		Text:    "build notes",
		Now:     time.Unix(247, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if result.AssistantText != "Event provider response." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ApprovalRequests) != 1 || result.ApprovalRequests[0].Summary != "Run checks" {
		t.Fatalf("approval requests = %#v", result.ApprovalRequests)
	}
	if len(result.InteractiveRequests) != 1 || result.InteractiveRequests[0].Question != "Choose lane" || len(result.InteractiveRequests[0].Choices) != 2 {
		t.Fatalf("interactive requests = %#v", result.InteractiveRequests)
	}
}

func TestDefaultRuntimeAggregatesProviderActivityEvents(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-activity-events", providerActivityEventsScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_activity_events", WorkspaceID: "workspace_activity_events", Provider: "codex", Target: "local"},
		Text:    "build notes",
		Now:     time.Unix(248, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if result.AssistantText != "Activity event response." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "write_file" || result.ToolCalls[0].Status != "completed" {
		t.Fatalf("tool calls = %#v", result.ToolCalls)
	}
	if len(result.GeneratedFiles) != 1 || result.GeneratedFiles[0].Path != "notes.md" || result.GeneratedFiles[0].Change != "created" {
		t.Fatalf("generated files = %#v", result.GeneratedFiles)
	}
}

func TestDefaultRuntimeWritesProviderHistoryAndActions(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-context-history", providerHistoryAndActionsScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_context_history", WorkspaceID: "workspace_context_history", Provider: "codex", Target: "local"},
		Text:    "continue",
		Messages: []RuntimeMessage{
			{ID: "message_1", Version: 1, Role: "user", Text: "first"},
			{ID: "message_2", Version: 2, Role: "assistant", Text: "Need approval"},
			{Role: "user", Text: "continue"},
		},
		UserActions: RuntimeUserActions{
			Approvals:   []RuntimeApprovalAction{{ID: "approval_1", MessageID: "message_2", Kind: "command", Summary: "Run tests", Status: "approved"}},
			Interactive: []RuntimeInteractiveAction{{ID: "interactive_1", MessageID: "message_2", Question: "Choose target", Answer: "daemon"}},
		},
		Now:     time.Unix(300, 0).UTC(),
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	for _, expected := range []string{
		"messages=3",
		"last=user:continue",
		"approval=command:Run tests:approved",
		"interactive=Choose target:daemon",
	} {
		if !strings.Contains(result.AssistantText, expected) {
			t.Fatalf("assistant text = %q, want %q", result.AssistantText, expected)
		}
	}
}

func TestDefaultRuntimeCancelsProviderCommand(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-slow", providerSleepScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, 5*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_1", Provider: "codex", Target: "local"},
		Text:    "continue",
		Context: ctx,
	})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context canceled", err)
	}
}

func TestDefaultRuntimeWritesProviderRecoveryContext(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-recovery", providerRecoveryScript(t))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "codex" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session:  Session{ID: "agent_session_recovery", WorkspaceID: "workspace_recovery", Provider: "codex", Target: "local"},
		Text:     "Resume after failed session: provider exited unexpectedly",
		Recovery: RuntimeRecovery{Kind: "failed", Reason: "provider exited unexpectedly"},
		Now:      time.Unix(320, 0).UTC(),
		Context:  context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}
	for _, expected := range []string{
		"kind=failed",
		"reason=provider exited unexpectedly",
	} {
		if !strings.Contains(result.AssistantText, expected) {
			t.Fatalf("assistant text = %q, want %q", result.AssistantText, expected)
		}
	}
}

func TestDefaultRuntimeReportsProviderCommandFailure(t *testing.T) {
	commandPath := writeProviderCommand(t, "mavry-provider-fail", providerCommandScript(t, "provider failed", "exit 7"))
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(command string) (string, bool) {
		if command == "claude" {
			return commandPath, true
		}
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_1", Provider: "claude", Target: "local"},
		Text:    "continue",
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process provider command: %v", err)
	}

	if !strings.Contains(result.AssistantText, "provider failed") {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "claude.local" || result.ToolCalls[0].Status != "failed" {
		t.Fatalf("tool calls = %#v", result.ToolCalls)
	}
}

func TestDefaultRuntimeFallsBackWhenProviderCommandIsUnavailable(t *testing.T) {
	runtimeUnderTest := newDefaultRuntimeWithLookup(func(string) (string, bool) {
		return "", false
	}, time.Second)

	result, err := runtimeUnderTest.Process(RuntimeInput{
		Session: Session{ID: "agent_session_1", Provider: "codex", Target: "local"},
		Text:    "continue",
		Context: context.Background(),
	})
	if err != nil {
		t.Fatalf("process fallback: %v", err)
	}
	if result.AssistantText != "Request queued for provider processing." {
		t.Fatalf("assistant text = %q", result.AssistantText)
	}
}

func writeProviderCommand(t *testing.T, name string, script string) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, name+".bat")
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatalf("write provider command: %v", err)
		}
		return path
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write provider command: %v", err)
	}
	return path
}

func providerCommandScript(t *testing.T, output string, extra ...string) string {
	t.Helper()
	quoted := shellQuote(output)
	if runtime.GOOS == "windows" {
		lines := []string{"@echo off", "echo " + output}
		lines = append(lines, extra...)
		return strings.Join(lines, "\r\n") + "\r\n"
	}
	lines := []string{"#!/bin/sh", "printf '%s\\n' " + quoted}
	lines = append(lines, extra...)
	return strings.Join(lines, "\n") + "\n"
}

func providerContextScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"set /p INPUT=",
			"echo session=%MAVRY_AGENT_SESSION_ID%",
			"echo workspace=%MAVRY_WORKSPACE_ID%",
			"echo provider=%MAVRY_AGENT_PROVIDER%",
			"echo target=%MAVRY_AGENT_TARGET%",
			"echo input=%INPUT%",
			"echo now=%MAVRY_AGENT_NOW%",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"INPUT=$(cat)",
		"printf '%s\\n' \"session=$MAVRY_AGENT_SESSION_ID\"",
		"printf '%s\\n' \"workspace=$MAVRY_WORKSPACE_ID\"",
		"printf '%s\\n' \"provider=$MAVRY_AGENT_PROVIDER\"",
		"printf '%s\\n' \"target=$MAVRY_AGENT_TARGET\"",
		"printf '%s\\n' \"input=$INPUT\"",
		"printf '%s\\n' \"now=$MAVRY_AGENT_NOW\"",
	}, "\n") + "\n"
}

func providerContextFileScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c \"import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); print('session=' + data['session']['id']); print('workspace=' + data['session']['workspaceId']); print('provider=' + data['session']['provider']); print('target=' + data['session']['target']); print('text=' + data['input']['text']); print('now=' + data['now'])\"",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c \"import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); print('session=' + data['session']['id']); print('workspace=' + data['session']['workspaceId']); print('provider=' + data['session']['provider']); print('target=' + data['session']['target']); print('text=' + data['input']['text']); print('now=' + data['now'])\"",
	}, "\n") + "\n"
}

func providerWorkspaceRootScript(t *testing.T) string {
	t.Helper()
	command := "import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); print('cwd=' + os.getcwd()); print('root=' + os.environ.get('MAVRY_WORKSPACE_ROOT', '')); print('contextRoot=' + data.get('workspaceRoot', ''))"
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c " + shellQuoteForBatch(command),
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c " + shellQuote(command),
	}, "\n") + "\n"
}

func providerContextPathScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo context=%MAVRY_AGENT_CONTEXT_FILE%",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\n' \"context=$MAVRY_AGENT_CONTEXT_FILE\"",
	}, "\n") + "\n"
}

func providerHistoryAndActionsScript(t *testing.T) string {
	t.Helper()
	command := "import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); print('messages=' + str(len(data['messages']))); last=data['messages'][-1]; print('last=' + last['role'] + ':' + last['text']); approval=data['userActions']['approvals'][0]; print('approval=' + approval['kind'] + ':' + approval['summary'] + ':' + approval['status']); prompt=data['userActions']['interactive'][0]; print('interactive=' + prompt['question'] + ':' + prompt['answer'])"
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c " + shellQuoteForBatch(command),
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c " + shellQuote(command),
	}, "\n") + "\n"
}

func shellQuoteForBatch(value string) string {
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}

func providerRecoveryScript(t *testing.T) string {
	t.Helper()
	command := "import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); recovery=data['recovery']; print('kind=' + recovery['kind']); print('reason=' + recovery['reason'])"
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c " + shellQuoteForBatch(command),
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c " + shellQuote(command),
	}, "\n") + "\n"
}
func providerSleepScript(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"ping -n 6 127.0.0.1 > nul",
			"echo finished",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"sleep 5",
		"printf '%s\\n' finished",
	}, "\n") + "\n"
}

func providerJSONScript(t *testing.T) string {
	t.Helper()
	payload := `{"assistantText":"Structured provider response.","toolCalls":[{"name":"write_file","status":"completed","summary":"Wrote notes.md","terminalId":"terminal_1"}],"generatedFiles":[{"path":"notes.md","change":"created","summary":"Project notes"}],"approvalRequests":[{"kind":"command","summary":"Run tests"}],"interactiveRequests":[{"question":"Choose target","choices":["desktop","daemon"]}]}`
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo " + payload,
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' " + shellQuote(payload),
	}, "\n") + "\n"
}

func providerJSONWithLogsScript(t *testing.T) string {
	t.Helper()
	payload := `{"assistantText":"Structured provider response.","toolCalls":[{"name":"write_file","status":"completed","summary":"Wrote notes.md","terminalId":"terminal_1"}],"approvalRequests":[{"kind":"command","summary":"Run tests"}]}`
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo preparing provider",
			"echo " + payload,
			"echo provider finished",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' 'preparing provider'",
		"printf '%s\\n' " + shellQuote(payload),
		"printf '%s\\n' 'provider finished'",
	}, "\n") + "\n"
}

func providerResultEnvelopeScript(t *testing.T) string {
	t.Helper()
	payload := `{"type":"mavry.agent.result","payload":{"assistantText":"Envelope provider response.","approvalRequests":[{"kind":"command","summary":"Run checks"}],"interactiveRequests":[{"question":"Choose lane","choices":["desktop","daemon"]}]}}`
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo preparing provider",
			"echo " + payload,
			"echo provider finished",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' 'preparing provider'",
		"printf '%s\\n' " + shellQuote(payload),
		"printf '%s\\n' 'provider finished'",
	}, "\n") + "\n"
}

func providerEventsScript(t *testing.T) string {
	t.Helper()
	message := `{"type":"mavry.agent.message","payload":{"assistantText":"Event provider response."}}`
	approval := `{"type":"mavry.agent.approval","payload":{"kind":"command","summary":"Run checks"}}`
	prompt := `{"type":"mavry.agent.interactive","payload":{"question":"Choose lane","choices":["desktop","daemon"]}}`
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo preparing provider",
			"echo " + message,
			"echo " + approval,
			"echo " + prompt,
			"echo provider finished",
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' 'preparing provider'",
		"printf '%s\\n' " + shellQuote(message),
		"printf '%s\\n' " + shellQuote(approval),
		"printf '%s\\n' " + shellQuote(prompt),
		"printf '%s\\n' 'provider finished'",
	}, "\n") + "\n"
}

func providerActivityEventsScript(t *testing.T) string {
	t.Helper()
	message := `{"type":"mavry.agent.message","payload":{"assistantText":"Activity event response."}}`
	toolCall := `{"type":"mavry.agent.tool","payload":{"name":"write_file","status":"completed","summary":"Wrote notes.md"}}`
	generatedFile := `{"type":"mavry.agent.file","payload":{"path":"notes.md","change":"created","summary":"Project notes"}}`
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"echo " + message,
			"echo " + toolCall,
			"echo " + generatedFile,
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"printf '%s\\n' " + shellQuote(message),
		"printf '%s\\n' " + shellQuote(toolCall),
		"printf '%s\\n' " + shellQuote(generatedFile),
	}, "\n") + "\n"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func providerOutputValue(text string, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}

func samePath(left string, right string) bool {
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	if leftErr != nil || rightErr != nil {
		return left == right
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(leftAbs, rightAbs)
	}
	return leftAbs == rightAbs
}

var _ = exec.Command
