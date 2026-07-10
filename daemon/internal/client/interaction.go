package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
)

type AgentApproval struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"`
	MessageID  string `json:"messageId"`
	Kind       string `json:"kind"`
	Summary    string `json:"summary"`
	Status     string `json:"status"`
	CreatedAt  string `json:"createdAt"`
	ResolvedAt string `json:"resolvedAt"`
}

type AgentInteractive struct {
	ID         string   `json:"id"`
	SessionID  string   `json:"sessionId"`
	MessageID  string   `json:"messageId"`
	Question   string   `json:"question"`
	Choices    []string `json:"choices"`
	Status     string   `json:"status"`
	Answer     string   `json:"answer,omitempty"`
	CreatedAt  string   `json:"createdAt"`
	AnsweredAt string   `json:"answeredAt"`
}

type AgentRequests struct {
	Approvals   []AgentApproval    `json:"approvals"`
	Interactive []AgentInteractive `json:"interactive"`
}

type CreateAgentApprovalInput struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
}

type CreateAgentInteractiveInput struct {
	Question string   `json:"question"`
	Choices  []string `json:"choices,omitempty"`
}

type ResolveAgentApprovalInput struct {
	Status string `json:"status"`
}

type AnswerAgentInteractivePromptInput struct {
	Answer string `json:"answer"`
}

type CreateAgentInteractivePromptInput = CreateAgentInteractiveInput
type AgentInteractivePrompt = AgentInteractive

func CreateAgentApproval(endpoint string, token string, sessionID string, input CreateAgentApprovalInput) (AgentApproval, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentApproval{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/approvals", token, bytes.NewReader(body))
	if err != nil {
		return AgentApproval{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var approval AgentApproval
	if err := doJSON(request, http.StatusCreated, &approval); err != nil {
		return AgentApproval{}, err
	}
	return approval, nil
}

func ResolveAgentApproval(endpoint string, token string, approvalID string, input ResolveAgentApprovalInput) (AgentApproval, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentApproval{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-approvals/"+url.PathEscape(approvalID)+"/resolve", token, bytes.NewReader(body))
	if err != nil {
		return AgentApproval{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var approval AgentApproval
	if err := doJSON(request, http.StatusOK, &approval); err != nil {
		return AgentApproval{}, err
	}
	return approval, nil
}

func CreateAgentInteractive(endpoint string, token string, sessionID string, input CreateAgentInteractiveInput) (AgentInteractive, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AgentInteractive{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/interactive", token, bytes.NewReader(body))
	if err != nil {
		return AgentInteractive{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var prompt AgentInteractive
	if err := doJSON(request, http.StatusCreated, &prompt); err != nil {
		return AgentInteractive{}, err
	}
	return prompt, nil
}

func AnswerAgentInteractive(endpoint string, token string, promptID string, answer string) (AgentInteractive, error) {
	body, err := json.Marshal(map[string]string{"answer": answer})
	if err != nil {
		return AgentInteractive{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/agent-interactive/"+url.PathEscape(promptID)+"/answer", token, bytes.NewReader(body))
	if err != nil {
		return AgentInteractive{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var prompt AgentInteractive
	if err := doJSON(request, http.StatusOK, &prompt); err != nil {
		return AgentInteractive{}, err
	}
	return prompt, nil
}

func CreateAgentInteractivePrompt(endpoint string, token string, sessionID string, input CreateAgentInteractivePromptInput) (AgentInteractivePrompt, error) {
	return CreateAgentInteractive(endpoint, token, sessionID, input)
}

func AnswerAgentInteractivePrompt(endpoint string, token string, promptID string, input AnswerAgentInteractivePromptInput) (AgentInteractivePrompt, error) {
	return AnswerAgentInteractive(endpoint, token, promptID, input.Answer)
}

func ListAgentRequests(endpoint string, token string, sessionID string) (AgentRequests, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/agent-sessions/"+url.PathEscape(sessionID)+"/requests", token, nil)
	if err != nil {
		return AgentRequests{}, err
	}

	var pending AgentRequests
	if err := doJSON(request, http.StatusOK, &pending); err != nil {
		return AgentRequests{}, err
	}
	return pending, nil
}
