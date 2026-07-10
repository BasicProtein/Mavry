package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAgentApprovalAndInteractiveRoutes(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)
	sessionID := createAgentSessionForHTTPTest(t, server, workspaceID)

	approvalResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/approvals", []byte(`{"kind":"command","summary":"Run tests"}`))
	if approvalResponse.Code != http.StatusCreated {
		t.Fatalf("approval status = %d, body = %s", approvalResponse.Code, approvalResponse.Body.String())
	}
	approvalID := decodeID(t, approvalResponse.Body.Bytes())

	resolveResponse := authedRequest(t, server, http.MethodPost, "/agent-approvals/"+approvalID+"/resolve", []byte(`{"status":"approved"}`))
	if resolveResponse.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, body = %s", resolveResponse.Code, resolveResponse.Body.String())
	}
	secondResolveResponse := authedRequest(t, server, http.MethodPost, "/agent-approvals/"+approvalID+"/resolve", []byte(`{"status":"denied"}`))
	if secondResolveResponse.Code != http.StatusBadRequest {
		t.Fatalf("second resolve status = %d, body = %s", secondResolveResponse.Code, secondResolveResponse.Body.String())
	}

	promptResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/interactive", []byte(`{"question":"Pick target","choices":["desktop","daemon"]}`))
	if promptResponse.Code != http.StatusCreated {
		t.Fatalf("interactive status = %d, body = %s", promptResponse.Code, promptResponse.Body.String())
	}
	promptID := decodeID(t, promptResponse.Body.Bytes())

	answerResponse := authedRequest(t, server, http.MethodPost, "/agent-interactive/"+promptID+"/answer", []byte(`{"answer":"daemon"}`))
	if answerResponse.Code != http.StatusOK {
		t.Fatalf("answer status = %d, body = %s", answerResponse.Code, answerResponse.Body.String())
	}
	secondAnswerResponse := authedRequest(t, server, http.MethodPost, "/agent-interactive/"+promptID+"/answer", []byte(`{"answer":"desktop"}`))
	if secondAnswerResponse.Code != http.StatusBadRequest {
		t.Fatalf("second answer status = %d, body = %s", secondAnswerResponse.Code, secondAnswerResponse.Body.String())
	}
}

func TestAgentPendingRequestsRoute(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)
	sessionID := createAgentSessionForHTTPTest(t, server, workspaceID)
	_ = authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/approvals", []byte(`{"kind":"command","summary":"Run tests"}`))
	_ = authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/interactive", []byte(`{"question":"Continue?"}`))

	response := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+sessionID+"/requests", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("pending status = %d, body = %s", response.Code, response.Body.String())
	}

	var pending map[string][]map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode pending response: %v", err)
	}
	if len(pending["approvals"]) != 1 {
		t.Fatalf("approvals = %#v", pending["approvals"])
	}
	if len(pending["interactive"]) != 1 {
		t.Fatalf("interactive = %#v", pending["interactive"])
	}
}

func TestAgentInteractiveAnswerRejectsAnswersOutsideChoices(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)
	sessionID := createAgentSessionForHTTPTest(t, server, workspaceID)
	promptResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/interactive", []byte(`{"question":"Pick target","choices":["desktop","daemon"]}`))
	if promptResponse.Code != http.StatusCreated {
		t.Fatalf("interactive status = %d, body = %s", promptResponse.Code, promptResponse.Body.String())
	}
	promptID := decodeID(t, promptResponse.Body.Bytes())

	answerResponse := authedRequest(t, server, http.MethodPost, "/agent-interactive/"+promptID+"/answer", []byte(`{"answer":"mobile"}`))
	if answerResponse.Code != http.StatusBadRequest {
		t.Fatalf("answer status = %d, body = %s", answerResponse.Code, answerResponse.Body.String())
	}

	pendingResponse := authedRequest(t, server, http.MethodGet, "/agent-sessions/"+sessionID+"/requests", nil)
	if pendingResponse.Code != http.StatusOK {
		t.Fatalf("pending status = %d, body = %s", pendingResponse.Code, pendingResponse.Body.String())
	}
	var pending map[string][]map[string]any
	if err := json.Unmarshal(pendingResponse.Body.Bytes(), &pending); err != nil {
		t.Fatalf("decode pending response: %v", err)
	}
	if len(pending["interactive"]) != 1 || pending["interactive"][0]["id"] != promptID {
		t.Fatalf("interactive pending = %#v", pending["interactive"])
	}
}

func TestAgentRequestRoutesRejectCanceledSessions(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)
	sessionID := createAgentSessionForHTTPTest(t, server, workspaceID)
	cancelResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/cancel", nil)
	if cancelResponse.Code != http.StatusOK {
		t.Fatalf("cancel status = %d, body = %s", cancelResponse.Code, cancelResponse.Body.String())
	}

	approvalResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/approvals", []byte(`{"kind":"command","summary":"Run tests"}`))
	if approvalResponse.Code != http.StatusBadRequest {
		t.Fatalf("approval status = %d, body = %s", approvalResponse.Code, approvalResponse.Body.String())
	}
	promptResponse := authedRequest(t, server, http.MethodPost, "/agent-sessions/"+sessionID+"/interactive", []byte(`{"question":"Continue?"}`))
	if promptResponse.Code != http.StatusBadRequest {
		t.Fatalf("interactive status = %d, body = %s", promptResponse.Code, promptResponse.Body.String())
	}
}

func createAgentSessionForHTTPTest(t *testing.T, server http.Handler, workspaceID string) string {
	t.Helper()
	response := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/agent-sessions", []byte(`{"provider":"codex","target":"local"}`))
	if response.Code != http.StatusCreated {
		t.Fatalf("create session status = %d, body = %s", response.Code, response.Body.String())
	}
	return decodeID(t, response.Body.Bytes())
}

func decodeID(t *testing.T, content []byte) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(content, &body); err != nil {
		t.Fatalf("decode id response: %v", err)
	}
	id, ok := body["id"].(string)
	if !ok || id == "" {
		t.Fatalf("id invalid: %#v", body)
	}
	return id
}
