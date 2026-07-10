package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	"github.com/mavry/mavry/daemon/internal/events"
)

func TestAgentRoutesCreateSendListAndCancel(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID, ok := created["id"].(string)
	if !ok || sessionID == "" {
		t.Fatalf("session id invalid: %#v", created)
	}

	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/input", []byte(`{"text":"build the dashboard"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}

	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+sessionID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}

	var messages []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode messages response: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}

	cancelResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/cancel", nil)
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel status = %d, body = %s", cancelResponse.Code, cancelResponse.Body.String())
	}

	resumeResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/resume", nil)
	if resumeResponse.Code != http.StatusOK {
		t.Fatalf("resume status = %d, body = %s", resumeResponse.Code, resumeResponse.Body.String())
	}
	var resumed map[string]any
	if err := json.Unmarshal(resumeResponse.Body.Bytes(), &resumed); err != nil {
		t.Fatalf("decode resume response: %v", err)
	}
	if resumed["status"] != "active" {
		t.Fatalf("resume status field = %q, want active", resumed["status"])
	}

	pinResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/pin", nil)
	if pinResponse.Code != http.StatusOK {
		t.Fatalf("pin status = %d, body = %s", pinResponse.Code, pinResponse.Body.String())
	}
	var pinned map[string]any
	if err := json.Unmarshal(pinResponse.Body.Bytes(), &pinned); err != nil {
		t.Fatalf("decode pin response: %v", err)
	}
	if pinned["pinned"] != true {
		t.Fatalf("pinned field = %#v, want true", pinned["pinned"])
	}

	unpinResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/unpin", nil)
	if unpinResponse.Code != http.StatusOK {
		t.Fatalf("unpin status = %d, body = %s", unpinResponse.Code, unpinResponse.Body.String())
	}
	var unpinned map[string]any
	if err := json.Unmarshal(unpinResponse.Body.Bytes(), &unpinned); err != nil {
		t.Fatalf("decode unpin response: %v", err)
	}
	if unpinned["pinned"] != false {
		t.Fatalf("pinned field = %#v, want false", unpinned["pinned"])
	}

	hideResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/hide", nil)
	if hideResponse.Code != http.StatusOK {
		t.Fatalf("hide status = %d, body = %s", hideResponse.Code, hideResponse.Body.String())
	}
	var hidden map[string]any
	if err := json.Unmarshal(hideResponse.Body.Bytes(), &hidden); err != nil {
		t.Fatalf("decode hide response: %v", err)
	}
	if hidden["status"] != "hidden" {
		t.Fatalf("hidden status field = %q, want hidden", hidden["status"])
	}

	deleteResponse := authedRequest(t, server, http.MethodDelete, "/agent-sessions/"+sessionID, nil)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", deleteResponse.Code, deleteResponse.Body.String())
	}
	var deleted map[string]any
	if err := json.Unmarshal(deleteResponse.Body.Bytes(), &deleted); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if deleted["status"] != "deleted" {
		t.Fatalf("deleted status field = %q, want deleted", deleted["status"])
	}
}

func TestAgentCreateRejectsUnavailableProviderTarget(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(string) (string, bool) {
			return "", false
		},
	})
	workspaceID := createWorkspaceForTest(t, server, root)

	response := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestAgentCreateRejectsActionRequiredProviderTarget(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(command string) (string, bool) {
			if command == "codex" {
				return "C:/Tools/codex.exe", true
			}
			return "", false
		},
		AgentReadinessChecker: func(target agent.ProviderTarget) agent.TargetReadiness {
			if target.ID == "codex.local" {
				return agent.TargetReadiness{
					AuthStatus: "action_required",
					Reason:     "Codex CLI needs sign-in before sessions can start",
					CheckedBy:  "provider",
				}
			}
			return agent.TargetReadiness{AuthStatus: "unknown"}
		},
	})
	workspaceID := createWorkspaceForTest(t, server, root)

	response := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestAgentTargetsRouteListsEnvironmentStatus(t *testing.T) {
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(command string) (string, bool) {
			if command == "codex" {
				return "C:/Tools/codex.exe", true
			}
			return "", false
		},
	})

	response := authedRequest(t, server, http.MethodGet, "/agent-targets", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}

	var targets []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &targets); err != nil {
		t.Fatalf("decode targets response: %v", err)
	}
	if len(targets) == 0 {
		t.Fatal("expected provider targets")
	}
	var codex map[string]any
	var claude map[string]any
	for _, target := range targets {
		switch target["id"] {
		case "codex.local":
			codex = target
		case "claude.local":
			claude = target
		}
	}
	if codex["status"] != "available" || codex["detectedBy"] != "path" || codex["commandPath"] != "C:/Tools/codex.exe" {
		t.Fatalf("codex target = %#v", codex)
	}
	if claude["status"] != "setup_required" || claude["statusReason"] != "claude command was not found on PATH" {
		t.Fatalf("claude target = %#v", claude)
	}
}

func TestAgentTargetsRouteListsReadinessStatus(t *testing.T) {
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(command string) (string, bool) {
			if command == "codex" {
				return "C:/Tools/codex.exe", true
			}
			return "", false
		},
		AgentReadinessChecker: func(target agent.ProviderTarget) agent.TargetReadiness {
			if target.ID == "codex.local" {
				return agent.TargetReadiness{
					AuthStatus: "action_required",
					Reason:     "Codex CLI needs sign-in before sessions can start",
					CheckedBy:  "provider",
				}
			}
			return agent.TargetReadiness{AuthStatus: "unknown"}
		},
	})

	response := authedRequest(t, server, http.MethodGet, "/agent-targets", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}

	var targets []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &targets); err != nil {
		t.Fatalf("decode targets response: %v", err)
	}
	var codex map[string]any
	for _, target := range targets {
		if target["id"] == "codex.local" {
			codex = target
			break
		}
	}
	if codex["status"] != "setup_required" {
		t.Fatalf("status = %#v, target = %#v", codex["status"], codex)
	}
	if codex["authStatus"] != "action_required" || codex["checkedBy"] != "provider" {
		t.Fatalf("codex target = %#v", codex)
	}
	if codex["statusReason"] != "Codex CLI needs sign-in before sessions can start" {
		t.Fatalf("statusReason = %#v", codex["statusReason"])
	}
}

func TestAgentListSessionsByWorkspace(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	_ = authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))

	listResponse := authedRequest(t, server, http.MethodGet, "/workspaces/"+workspaceID+"/agent-sessions", nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}

	var sessions []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &sessions); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("session count = %d, want 1", len(sessions))
	}
}

func TestAgentInputRouteRunsProviderCommandInWorkspaceRoot(t *testing.T) {
	root := t.TempDir()
	commandPath := writeHTTPProviderCommand(t, "mavry-http-provider-workspace-root", httpProviderWorkspaceRootScript(t))
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(command string) (string, bool) {
			if command == "codex" {
				return commandPath, true
			}
			return "", false
		},
	})
	workspaceID := createWorkspaceForTest(t, server, root)

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}

	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+created["id"].(string)+"/input", []byte(`{"text":"build notes"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(sendResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode send response: %v", err)
	}
	assistantText := messages[len(messages)-1]["text"].(string)
	for _, prefix := range []string{"cwd=", "root=", "contextRoot="} {
		value := providerOutputValue(assistantText, prefix)
		if value == "" {
			t.Fatalf("assistant text = %q, missing %s", assistantText, prefix)
		}
		if !samePath(value, root) {
			t.Fatalf("%s = %q, want %q", strings.TrimSuffix(prefix, "="), value, root)
		}
	}
}

func TestAgentCreateRejectsMissingWorkspace(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	response := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_missing/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestAgentMessagesRouteIncludesActivities(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	messages, err := agentService.SendInput(agent.SendInput{SessionID: session.ID, Text: "write notes"})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}
	assistantMessage := messages[1]
	_, err = agentService.RecordToolCall(agent.RecordToolCallInput{
		SessionID:  session.ID,
		MessageID:  assistantMessage.ID,
		Name:       "write_file",
		Status:     "completed",
		Summary:    "Wrote notes.md",
		TerminalID: "terminal_1",
		Now:        time.Unix(300, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("record tool call: %v", err)
	}
	_, err = agentService.RecordGeneratedFile(agent.RecordGeneratedFileInput{
		SessionID: session.ID,
		MessageID: assistantMessage.ID,
		Path:      "notes.md",
		Change:    "created",
		Summary:   "Project notes",
		Now:       time.Unix(301, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("record generated file: %v", err)
	}

	response := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", response.Code, response.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	last := listed[len(listed)-1]
	if len(last["toolCalls"].([]any)) != 1 {
		t.Fatalf("tool calls = %#v", last["toolCalls"])
	}
	if last["toolCalls"].([]any)[0].(map[string]any)["terminalId"] != "terminal_1" {
		t.Fatalf("tool calls = %#v", last["toolCalls"])
	}
	if len(last["generatedFiles"].([]any)) != 1 {
		t.Fatalf("generated files = %#v", last["generatedFiles"])
	}
}

func TestAgentInputRouteStoresRuntimeActivities(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(stubAgentRuntime{
		result: agent.RuntimeResult{
			AssistantText: "Updated notes.",
			ToolCalls: []agent.RuntimeToolCall{
				{Name: "write_file", Status: "completed", Summary: "Wrote notes.md", TerminalID: "terminal_1"},
			},
			GeneratedFiles: []agent.RuntimeGeneratedFile{
				{Path: "notes.md", Change: "created", Summary: "Project notes"},
			},
		},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"write notes"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}

	response := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", response.Code, response.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	last := listed[len(listed)-1]
	if last["text"] != "Updated notes." {
		t.Fatalf("assistant text = %#v", last["text"])
	}
	if len(last["toolCalls"].([]any)) != 1 {
		t.Fatalf("tool calls = %#v", last["toolCalls"])
	}
	if len(last["generatedFiles"].([]any)) != 1 {
		t.Fatalf("generated files = %#v", last["generatedFiles"])
	}
}

func TestAgentInputRouteRunsGenericShellCommand(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, t.TempDir())

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)

	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/input", []byte(`{"text":"shell: echo mavry-agent-http"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(sendResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode send response: %v", err)
	}
	assistantMessage := messages[len(messages)-1]
	if !strings.Contains(assistantMessage["text"].(string), "mavry-agent-http") {
		t.Fatalf("assistant text = %#v", assistantMessage["text"])
	}
	if len(assistantMessage["toolCalls"].([]any)) != 1 {
		t.Fatalf("tool calls = %#v", assistantMessage["toolCalls"])
	}
}

func TestAgentCancelRouteStopsRunningInputAndAllowsResume(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	runtime := newHTTPBlockingAgentRuntime()
	agentService.SetRuntime(runtime)
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendCh := make(chan int, 1)
	go func() {
		response := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"shell: slow command"}`))
		sendCh <- response.Code
	}()
	runtime.waitStarted(t)

	cancelResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/cancel", nil)
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel status = %d, body = %s", cancelResponse.Code, cancelResponse.Body.String())
	}
	select {
	case code := <-sendCh:
		if code != http.StatusBadRequest {
			t.Fatalf("send status = %d, want bad request after cancel", code)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for input route to stop")
	}

	runtime.releaseNext("Recovered output.")
	resumeResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/resume", nil)
	if resumeResponse.Code != http.StatusOK {
		t.Fatalf("resume status = %d, body = %s", resumeResponse.Code, resumeResponse.Body.String())
	}
	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}
	var storedMessages []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &storedMessages); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(storedMessages) != 2 || storedMessages[1]["text"] != "Recovered output." {
		t.Fatalf("recovery messages = %#v", storedMessages)
	}
	runtime.releaseNext("Continued output.")
	recoveredResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"shell: quick command"}`))
	if recoveredResponse.Code != http.StatusOK {
		t.Fatalf("recovered send status = %d, body = %s", recoveredResponse.Code, recoveredResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(recoveredResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode recovered response: %v", err)
	}
	if messages[len(messages)-1]["text"] != "Continued output." {
		t.Fatalf("recovered assistant text = %#v", messages[len(messages)-1]["text"])
	}
}

func TestAgentInputRouteStoresRuntimeRequests(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(stubAgentRuntime{
		result: agent.RuntimeResult{
			ApprovalRequests: []agent.RuntimeApprovalRequest{
				{Kind: "command", Summary: "Run tests"},
			},
			InteractiveRequests: []agent.RuntimeInteractiveRequest{
				{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
			},
		},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"continue safely"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}

	listResponse := authedRequest(t, server, http.MethodGet, "/workspaces/workspace_1/agent-sessions", nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}
	var sessions []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &sessions); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0]["status"] != "waiting" {
		t.Fatalf("sessions = %#v", sessions)
	}

	requestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/requests", nil)
	if requestsResponse.Code != http.StatusOK {
		t.Fatalf("requests status = %d, body = %s", requestsResponse.Code, requestsResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(requestsResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode pending requests: %v", err)
	}
	if len(pending["approvals"]) != 1 || pending["approvals"][0]["summary"] != "Run tests" {
		t.Fatalf("approvals = %#v", pending["approvals"])
	}
	if len(pending["interactive"]) != 1 || pending["interactive"][0]["question"] != "Choose target" {
		t.Fatalf("interactive = %#v", pending["interactive"])
	}
}

func TestAgentCancelRouteClearsPendingRuntimeRequests(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(stubAgentRuntime{
		result: agent.RuntimeResult{
			ApprovalRequests: []agent.RuntimeApprovalRequest{
				{Kind: "command", Summary: "Run tests"},
			},
			InteractiveRequests: []agent.RuntimeInteractiveRequest{
				{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
			},
		},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"continue safely"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	cancelResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/cancel", nil)
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel status = %d, body = %s", cancelResponse.Code, cancelResponse.Body.String())
	}

	requestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/requests", nil)
	if requestsResponse.Code != http.StatusOK {
		t.Fatalf("requests status = %d, body = %s", requestsResponse.Code, requestsResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(requestsResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode pending requests: %v", err)
	}
	if len(pending["approvals"]) != 0 || len(pending["interactive"]) != 0 {
		t.Fatalf("pending after cancel = %#v, want empty", pending)
	}
}

func TestAgentRequestRoutesContinueSessionAfterAllRequestsResolve(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(&sequenceAgentRuntime{
		results: []agent.RuntimeResult{
			{
				ApprovalRequests: []agent.RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
				InteractiveRequests: []agent.RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
			{AssistantText: "Requests resolved through API."},
		},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"continue safely"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	requestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/requests", nil)
	if requestsResponse.Code != http.StatusOK {
		t.Fatalf("requests status = %d, body = %s", requestsResponse.Code, requestsResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(requestsResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode requests: %v", err)
	}
	if len(pending["approvals"]) != 1 || len(pending["interactive"]) != 1 {
		t.Fatalf("pending requests = %#v, send body = %s", pending, sendResponse.Body.String())
	}
	approvalID := pending["approvals"][0]["id"].(string)
	promptID := pending["interactive"][0]["id"].(string)

	resolveResponse := authedRequest(t, server, http.MethodPost, "/agent-approvals/"+approvalID+"/resolve", []byte(`{"status":"approved"}`))
	if resolveResponse.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, body = %s", resolveResponse.Code, resolveResponse.Body.String())
	}
	answerResponse := authedRequest(t, server, http.MethodPost, "/agent-interactive/"+promptID+"/answer", []byte(`{"answer":"daemon"}`))
	if answerResponse.Code != http.StatusOK {
		t.Fatalf("answer status = %d, body = %s", answerResponse.Code, answerResponse.Body.String())
	}

	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("message count = %d, want 3", len(messages))
	}
	if messages[2]["text"] != "Requests resolved through API." {
		t.Fatalf("continued message = %#v", messages[2])
	}
	sessionsResponse := authedRequest(t, server, http.MethodGet, "/workspaces/workspace_1/agent-sessions", nil)
	if sessionsResponse.Code != http.StatusOK {
		t.Fatalf("sessions status = %d, body = %s", sessionsResponse.Code, sessionsResponse.Body.String())
	}
	var sessions []map[string]any
	if err := json.Unmarshal(sessionsResponse.Body.Bytes(), &sessions); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if sessions[0]["status"] != "active" {
		t.Fatalf("session status = %#v", sessions[0])
	}
}

func TestAgentRequestRoutesPassUserActionsToProviderCommand(t *testing.T) {
	commandPath := writeHTTPProviderCommand(t, "mavry-http-provider-actions", httpProviderUserActionsScript(t))
	server := NewServer(Config{
		Token: "secret-token",
		AgentCommandLookup: func(command string) (string, bool) {
			if command == "codex" {
				return commandPath, true
			}
			return "", false
		},
	})
	workspaceID := createWorkspaceForTest(t, server, t.TempDir())
	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)

	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/input", []byte(`{"text":"need user action"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	requestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+sessionID+"/requests", nil)
	if requestsResponse.Code != http.StatusOK {
		t.Fatalf("requests status = %d, body = %s", requestsResponse.Code, requestsResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(requestsResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode requests: %v", err)
	}
	approvalID := pending["approvals"][0]["id"].(string)
	promptID := pending["interactive"][0]["id"].(string)

	resolveResponse := authedRequest(t, server, http.MethodPost, "/agent-approvals/"+approvalID+"/resolve", []byte(`{"status":"approved"}`))
	if resolveResponse.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, body = %s", resolveResponse.Code, resolveResponse.Body.String())
	}
	answerResponse := authedRequest(t, server, http.MethodPost, "/agent-interactive/"+promptID+"/answer", []byte(`{"answer":"daemon"}`))
	if answerResponse.Code != http.StatusOK {
		t.Fatalf("answer status = %d, body = %s", answerResponse.Code, answerResponse.Body.String())
	}

	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+sessionID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("message count = %d, want 3", len(messages))
	}
	assistantText := messages[2]["text"].(string)
	for _, expected := range []string{
		"approval=command:Run tests:approved",
		"interactive=Choose target:daemon",
	} {
		if !strings.Contains(assistantText, expected) {
			t.Fatalf("assistant text = %q, want %q", assistantText, expected)
		}
	}
}

func TestAgentApprovalDenyRouteCancelsSessionAndClearsRequests(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(&sequenceAgentRuntime{
		results: []agent.RuntimeResult{
			{
				ApprovalRequests: []agent.RuntimeApprovalRequest{
					{Kind: "command", Summary: "Run tests"},
				},
				InteractiveRequests: []agent.RuntimeInteractiveRequest{
					{Question: "Choose target", Choices: []string{"desktop", "daemon"}},
				},
			},
			{AssistantText: "should not run"},
		},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"continue safely"}`))
	if sendResponse.Code != http.StatusOK {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}
	requestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/requests", nil)
	if requestsResponse.Code != http.StatusOK {
		t.Fatalf("requests status = %d, body = %s", requestsResponse.Code, requestsResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(requestsResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode requests: %v", err)
	}
	approvalID := pending["approvals"][0]["id"].(string)

	denyResponse := authedRequest(t, server, http.MethodPost, "/agent-approvals/"+approvalID+"/resolve", []byte(`{"status":"denied"}`))
	if denyResponse.Code != http.StatusOK {
		t.Fatalf("deny status = %d, body = %s", denyResponse.Code, denyResponse.Body.String())
	}
	afterRequestsResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/requests", nil)
	if afterRequestsResponse.Code != http.StatusOK {
		t.Fatalf("requests after deny status = %d, body = %s", afterRequestsResponse.Code, afterRequestsResponse.Body.String())
	}
	var afterPending map[string][]map[string]any
	if err := json.Unmarshal(afterRequestsResponse.Body.Bytes(), &afterPending); err != nil {
		t.Fatalf("decode requests after deny: %v", err)
	}
	if len(afterPending["approvals"]) != 0 || len(afterPending["interactive"]) != 0 {
		t.Fatalf("pending after deny = %#v", afterPending)
	}
	sessionsResponse := authedRequest(t, server, http.MethodGet, "/workspaces/workspace_1/agent-sessions", nil)
	if sessionsResponse.Code != http.StatusOK {
		t.Fatalf("sessions status = %d, body = %s", sessionsResponse.Code, sessionsResponse.Body.String())
	}
	var sessions []map[string]any
	if err := json.Unmarshal(sessionsResponse.Body.Bytes(), &sessions); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if sessions[0]["status"] != "canceled" || sessions[0]["statusReason"] != "approval denied" {
		t.Fatalf("session after deny = %#v", sessions[0])
	}
	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}
	var messages []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &messages); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2", len(messages))
	}
}

func TestAgentInputRouteMarksSessionFailedWhenRuntimeFails(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(stubAgentRuntime{err: errors.New("provider exited unexpectedly")})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	sendResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/input", []byte(`{"text":"continue work"}`))
	if sendResponse.Code != http.StatusBadRequest {
		t.Fatalf("send status = %d, body = %s", sendResponse.Code, sendResponse.Body.String())
	}

	listResponse := authedRequest(t, server, http.MethodGet, "/workspaces/workspace_1/agent-sessions", nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}
	var sessions []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &sessions); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("session count = %d, want 1", len(sessions))
	}
	if sessions[0]["status"] != "failed" || sessions[0]["statusReason"] != "provider exited unexpectedly" {
		t.Fatalf("session = %#v", sessions[0])
	}
}

func TestAgentActivityWriteRoutes(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	server := NewServer(Config{Token: "secret-token", AgentService: agentService})

	session, err := agentService.CreateSession(agent.CreateSessionInput{WorkspaceID: "workspace_1", Provider: "generic", Target: "shell"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	messages, err := agentService.SendInput(agent.SendInput{SessionID: session.ID, Text: "write notes"})
	if err != nil {
		t.Fatalf("send input: %v", err)
	}
	assistantMessage := messages[1]

	toolResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/tool-calls", []byte(`{"messageId":"`+assistantMessage.ID+`","name":"write_file","status":"completed","summary":"Wrote notes.md","terminalId":"terminal_1"}`))
	if toolResponse.Code != http.StatusCreated {
		t.Fatalf("tool call status = %d, body = %s", toolResponse.Code, toolResponse.Body.String())
	}
	var toolCall map[string]any
	if err := json.Unmarshal(toolResponse.Body.Bytes(), &toolCall); err != nil {
		t.Fatalf("decode tool call: %v", err)
	}
	if toolCall["messageId"] != assistantMessage.ID || toolCall["name"] != "write_file" {
		t.Fatalf("tool call = %#v", toolCall)
	}
	if toolCall["terminalId"] != "terminal_1" {
		t.Fatalf("tool call = %#v", toolCall)
	}

	fileResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+session.ID+"/generated-files", []byte(`{"messageId":"`+assistantMessage.ID+`","path":"notes.md","change":"created","summary":"Project notes"}`))
	if fileResponse.Code != http.StatusCreated {
		t.Fatalf("generated file status = %d, body = %s", fileResponse.Code, fileResponse.Body.String())
	}
	var generatedFile map[string]any
	if err := json.Unmarshal(fileResponse.Body.Bytes(), &generatedFile); err != nil {
		t.Fatalf("decode generated file: %v", err)
	}
	if generatedFile["messageId"] != assistantMessage.ID || generatedFile["path"] != "notes.md" {
		t.Fatalf("generated file = %#v", generatedFile)
	}

	messageResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion=0", nil)
	if messageResponse.Code != http.StatusOK {
		t.Fatalf("messages status = %d, body = %s", messageResponse.Code, messageResponse.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(messageResponse.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	last := listed[len(listed)-1]
	if len(last["toolCalls"].([]any)) != 1 {
		t.Fatalf("tool calls = %#v", last["toolCalls"])
	}
	if len(last["generatedFiles"].([]any)) != 1 {
		t.Fatalf("generated files = %#v", last["generatedFiles"])
	}

	incrementResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+session.ID+"/messages?afterVersion="+strconv.FormatInt(assistantMessage.Version, 10), nil)
	if incrementResponse.Code != http.StatusOK {
		t.Fatalf("increment status = %d, body = %s", incrementResponse.Code, incrementResponse.Body.String())
	}
	var increment []map[string]any
	if err := json.Unmarshal(incrementResponse.Body.Bytes(), &increment); err != nil {
		t.Fatalf("decode increment: %v", err)
	}
	if len(increment) != 1 {
		t.Fatalf("increment message count = %d, want 1", len(increment))
	}
	if increment[0]["id"] != assistantMessage.ID {
		t.Fatalf("increment message = %#v", increment[0])
	}
	if increment[0]["version"].(float64) <= float64(assistantMessage.Version) {
		t.Fatalf("increment version = %#v, want greater than %d", increment[0]["version"], assistantMessage.Version)
	}
}

type stubAgentRuntime struct {
	result agent.RuntimeResult
	err    error
}

func (r stubAgentRuntime) Process(agent.RuntimeInput) (agent.RuntimeResult, error) {
	return r.result, r.err
}

type sequenceAgentRuntime struct {
	results []agent.RuntimeResult
	err     error
}

func (r *sequenceAgentRuntime) Process(agent.RuntimeInput) (agent.RuntimeResult, error) {
	if r.err != nil {
		return agent.RuntimeResult{}, r.err
	}
	if len(r.results) == 0 {
		return agent.RuntimeResult{}, nil
	}
	result := r.results[0]
	r.results = r.results[1:]
	return result, nil
}

type httpBlockingAgentRuntime struct {
	mu       sync.Mutex
	started  chan struct{}
	releases []string
}

func newHTTPBlockingAgentRuntime() *httpBlockingAgentRuntime {
	return &httpBlockingAgentRuntime{started: make(chan struct{}, 1)}
}

func (r *httpBlockingAgentRuntime) Process(input agent.RuntimeInput) (agent.RuntimeResult, error) {
	select {
	case r.started <- struct{}{}:
	default:
	}
	release := r.nextRelease()
	if release != "" {
		return agent.RuntimeResult{AssistantText: release}, nil
	}
	<-input.Context.Done()
	return agent.RuntimeResult{}, input.Context.Err()
}

func (r *httpBlockingAgentRuntime) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-r.started:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for runtime to start")
	}
}

func (r *httpBlockingAgentRuntime) releaseNext(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releases = append(r.releases, text)
}

func (r *httpBlockingAgentRuntime) nextRelease() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.releases) == 0 {
		return ""
	}
	text := r.releases[0]
	r.releases = r.releases[1:]
	return text
}

func writeHTTPProviderCommand(t *testing.T, name string, script string) string {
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

func httpProviderWorkspaceRootScript(t *testing.T) string {
	t.Helper()
	command := "import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); print('cwd=' + os.getcwd()); print('root=' + os.environ.get('MAVRY_WORKSPACE_ROOT', '')); print('contextRoot=' + data.get('workspaceRoot', ''))"
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c " + quoteBatchArgument(command),
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c " + quoteShellArgument(command),
	}, "\n") + "\n"
}

func httpProviderUserActionsScript(t *testing.T) string {
	t.Helper()
	command := "import json, os; data=json.load(open(os.environ['MAVRY_AGENT_CONTEXT_FILE'], encoding='utf-8')); actions=data['userActions']; print('{\"assistantText\":\"Need user action.\",\"approvalRequests\":[{\"kind\":\"command\",\"summary\":\"Run tests\"}],\"interactiveRequests\":[{\"question\":\"Choose target\",\"choices\":[\"desktop\",\"daemon\"]}]}' if len(actions['approvals']) == 0 and len(actions['interactive']) == 0 else 'approval=' + actions['approvals'][0]['kind'] + ':' + actions['approvals'][0]['summary'] + ':' + actions['approvals'][0]['status'] + '\\ninteractive=' + actions['interactive'][0]['question'] + ':' + actions['interactive'][0]['answer'])"
	if runtime.GOOS == "windows" {
		return strings.Join([]string{
			"@echo off",
			"python -c " + quoteBatchArgument(command),
		}, "\r\n") + "\r\n"
	}
	return strings.Join([]string{
		"#!/bin/sh",
		"python3 -c " + quoteShellArgument(command),
	}, "\n") + "\n"
}

func quoteBatchArgument(value string) string {
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}

func quoteShellArgument(value string) string {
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
