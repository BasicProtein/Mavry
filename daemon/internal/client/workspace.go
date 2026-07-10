package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Root string `json:"root"`
}

type CreateWorkspaceInput struct {
	Name string `json:"name"`
	Root string `json:"root"`
}

type WorkbenchSnapshot struct {
	WorkspaceID string          `json:"workspaceId"`
	Version     int             `json:"version"`
	ActiveNode  string          `json:"activeNode"`
	Nodes       []WorkbenchNode `json:"nodes"`
}

type WorkbenchNode struct {
	ID    string            `json:"id"`
	Kind  string            `json:"kind"`
	Title string            `json:"title"`
	State map[string]string `json:"state,omitempty"`
}

func CreateWorkspace(endpoint string, token string, input CreateWorkspaceInput) (Workspace, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return Workspace{}, err
	}

	request, err := newRequest(http.MethodPost, endpoint, "/workspaces", token, bytes.NewReader(body))
	if err != nil {
		return Workspace{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var workspace Workspace
	if err := doJSON(request, http.StatusCreated, &workspace); err != nil {
		return Workspace{}, err
	}

	return workspace, nil
}

func ListWorkspaces(endpoint string, token string) ([]Workspace, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces", token, nil)
	if err != nil {
		return nil, err
	}

	var workspaces []Workspace
	if err := doJSON(request, http.StatusOK, &workspaces); err != nil {
		return nil, err
	}

	return workspaces, nil
}

func GetWorkbenchSnapshot(endpoint string, token string, workspaceID string) (WorkbenchSnapshot, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/workbench", token, nil)
	if err != nil {
		return WorkbenchSnapshot{}, err
	}

	var snapshot WorkbenchSnapshot
	if err := doJSON(request, http.StatusOK, &snapshot); err != nil {
		return WorkbenchSnapshot{}, err
	}
	return snapshot, nil
}

func SaveWorkbenchSnapshot(endpoint string, token string, workspaceID string, snapshot WorkbenchSnapshot) (WorkbenchSnapshot, error) {
	body, err := json.Marshal(snapshot)
	if err != nil {
		return WorkbenchSnapshot{}, err
	}
	request, err := newRequest(http.MethodPut, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/workbench", token, bytes.NewReader(body))
	if err != nil {
		return WorkbenchSnapshot{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var saved WorkbenchSnapshot
	if err := doJSON(request, http.StatusOK, &saved); err != nil {
		return WorkbenchSnapshot{}, err
	}
	return saved, nil
}

func newRequest(method string, endpoint string, route string, token string, body *bytes.Reader) (*http.Request, error) {
	var requestBody io.Reader
	if body != nil {
		requestBody = body
	}
	request, err := http.NewRequest(method, strings.TrimRight(endpoint, "/")+route, requestBody)
	if err != nil {
		return nil, err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return request, nil
}

func doJSON(request *http.Request, expectedStatus int, output any) error {
	httpClient := &http.Client{Timeout: 5 * time.Second}
	response, err := httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != expectedStatus {
		return fmt.Errorf("request failed with status %d", response.StatusCode)
	}

	return json.NewDecoder(response.Body).Decode(output)
}
