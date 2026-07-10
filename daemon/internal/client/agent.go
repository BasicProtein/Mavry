package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

type AgentSession struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspaceId"`
	Provider     string `json:"provider"`
	Target       string `json:"target"`
	Status       string `json:"status"`
	StatusReason string `json:"statusReason"`
	Pinned       bool   `json:"pinned"`
}

type AgentMessage struct {
	ID             string               `json:"id"`
	SessionID      string               `json:"sessionId"`
	Version        int64                `json:"version"`
	Role           string               `json:"role"`
	Text           string               `json:"text"`
	ToolCalls      []AgentToolCall      `json:"toolCalls,omitempty"`
	GeneratedFiles []AgentGeneratedFile `json:"generatedFiles,omitempty"`
}

type AgentToolCall struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"`
	MessageID  string `json:"messageId"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	TerminalID string `json:"terminalId"`
}

type AgentGeneratedFile struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	MessageID string `json:"messageId"`
	Path      string `json:"path"`
	Change    string `json:"change"`
	Summary   string `json:"summary"`
}

type AgentTarget struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Target       string `json:"target"`
	Label        string `json:"label"`
	Status       string `json:"status"`
	AuthStatus   string `json:"authStatus"`
	StatusReason string `json:"statusReason"`
	Command      string `json:"command"`
	CommandPath  string `json:"commandPath"`
	DetectedBy   string `json:"detectedBy"`
	CheckedBy    string `json:"checkedBy"`
}

type CreateAgentSessionInput struct {
	Provider string `json:"provider"`
	Target   string `json:"target"`
}

type RecordAgentToolCallInput struct {
	MessageID  string `json:"messageId"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	TerminalID string `json:"terminalId"`
}

type RecordAgentGeneratedFileInput struct {
	MessageID string `json:"messageId"`
	Path      string `json:"path"`
	Change    string `json:"change"`
	Summary   string `json:"summary"`
}

func ListAgentTargets(endpoint string, token string) ([]AgentTarget, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/agent-targets", token, nil)
	if err != nil {
		return nil, err
	}

	var targets []AgentTarget
	if err := doJSON(request, http.StatusOK, &targets); err != nil {
		return nil, err
	}
	return targets, nil
}

func CreateAgentSession(endpoint string, token string, workspaceID string, input CreateAgentSessionInput) (AgentSession, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentSession{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/agent-sessions", token, bytes.NewReader(body))
	if err != nil {
		return AgentSession{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var session AgentSession
	if err := doJSON(request, http.StatusCreated, &session); err != nil {
		return AgentSession{}, err
	}
	return session, nil
}

func ListAgentSessions(endpoint string, token string, workspaceID string) ([]AgentSession, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/agent-sessions", token, nil)
	if err != nil {
		return nil, err
	}

	var sessions []AgentSession
	if err := doJSON(request, http.StatusOK, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}

func SendAgentInput(endpoint string, token string, sessionID string, text string) ([]AgentMessage, error) {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/input", token, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")

	var messages []AgentMessage
	if err := doJSON(request, http.StatusOK, &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func ListAgentMessages(endpoint string, token string, sessionID string, afterVersion int64) ([]AgentMessage, error) {
	route := "/agent-sessions/" + url.PathEscape(sessionID) + "/messages?afterVersion=" + url.QueryEscape(strconv.FormatInt(afterVersion, 10))
	request, err := newRequest(http.MethodGet, endpoint, route, token, nil)
	if err != nil {
		return nil, err
	}

	var messages []AgentMessage
	if err := doJSON(request, http.StatusOK, &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func RecordAgentToolCall(endpoint string, token string, sessionID string, input RecordAgentToolCallInput) (AgentToolCall, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentToolCall{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/tool-calls", token, bytes.NewReader(body))
	if err != nil {
		return AgentToolCall{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var call AgentToolCall
	if err := doJSON(request, http.StatusCreated, &call); err != nil {
		return AgentToolCall{}, err
	}
	return call, nil
}

func RecordAgentGeneratedFile(endpoint string, token string, sessionID string, input RecordAgentGeneratedFileInput) (AgentGeneratedFile, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentGeneratedFile{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/generated-files", token, bytes.NewReader(body))
	if err != nil {
		return AgentGeneratedFile{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var file AgentGeneratedFile
	if err := doJSON(request, http.StatusCreated, &file); err != nil {
		return AgentGeneratedFile{}, err
	}
	return file, nil
}

func CancelAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/cancel", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return AgentSession{}, err
	}

	var session AgentSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return AgentSession{}, err
	}
	return session, nil
}

func ResumeAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	return postAgentSession(endpoint, token, "/agent-sessions/"+url.PathEscape(sessionID)+"/resume")
}

func PinAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	return postAgentSession(endpoint, token, "/agent-sessions/"+url.PathEscape(sessionID)+"/pin")
}

func UnpinAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	return postAgentSession(endpoint, token, "/agent-sessions/"+url.PathEscape(sessionID)+"/unpin")
}

func HideAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	return postAgentSession(endpoint, token, "/agent-sessions/"+url.PathEscape(sessionID)+"/hide")
}

func DeleteAgentSession(endpoint string, token string, sessionID string) (AgentSession, error) {
	request, err := newRequest(http.MethodDelete, endpoint, "/agent-sessions/"+url.PathEscape(sessionID), token, nil)
	if err != nil {
		return AgentSession{}, err
	}

	var session AgentSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return AgentSession{}, err
	}
	return session, nil
}

func postAgentSession(endpoint string, token string, route string) (AgentSession, error) {
	request, err := newRequest(http.MethodPost, endpoint, route, token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return AgentSession{}, err
	}

	var session AgentSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return AgentSession{}, err
	}
	return session, nil
}
