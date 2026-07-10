package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
)

type TerminalSession struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspaceId"`
	CWD         string          `json:"cwd"`
	Columns     int             `json:"columns"`
	Rows        int             `json:"rows"`
	Status      string          `json:"status"`
	Output      string          `json:"output,omitempty"`
	Transcript  []TerminalEntry `json:"transcript,omitempty"`
}

type TerminalEntry struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Sequence  int64  `json:"sequence"`
	Direction string `json:"direction"`
	Data      string `json:"data"`
}

type CreateTerminalInput struct {
	CWD     string `json:"cwd,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

func CreateTerminal(endpoint string, token string, workspaceID string, input CreateTerminalInput) (TerminalSession, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return TerminalSession{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/terminals", token, bytes.NewReader(body))
	if err != nil {
		return TerminalSession{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var session TerminalSession
	if err := doJSON(request, http.StatusCreated, &session); err != nil {
		return TerminalSession{}, err
	}
	return session, nil
}

func GetTerminal(endpoint string, token string, sessionID string) (TerminalSession, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/terminals/"+url.PathEscape(sessionID), token, nil)
	if err != nil {
		return TerminalSession{}, err
	}

	var session TerminalSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return TerminalSession{}, err
	}
	return session, nil
}

func ResizeTerminal(endpoint string, token string, sessionID string, columns int, rows int) (TerminalSession, error) {
	body, err := json.Marshal(map[string]int{"columns": columns, "rows": rows})
	if err != nil {
		return TerminalSession{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/terminals/"+url.PathEscape(sessionID)+"/resize", token, bytes.NewReader(body))
	if err != nil {
		return TerminalSession{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var session TerminalSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return TerminalSession{}, err
	}
	return session, nil
}

func SendTerminalInput(endpoint string, token string, sessionID string, data string) (TerminalEntry, error) {
	return postTerminalData(endpoint, token, "/terminals/"+url.PathEscape(sessionID)+"/input", data)
}

func AppendTerminalOutput(endpoint string, token string, sessionID string, data string) (TerminalEntry, error) {
	return postTerminalData(endpoint, token, "/terminals/"+url.PathEscape(sessionID)+"/output", data)
}

func CloseTerminal(endpoint string, token string, sessionID string) (TerminalSession, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/terminals/"+url.PathEscape(sessionID)+"/close", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return TerminalSession{}, err
	}

	var session TerminalSession
	if err := doJSON(request, http.StatusOK, &session); err != nil {
		return TerminalSession{}, err
	}
	return session, nil
}

func postTerminalData(endpoint string, token string, route string, data string) (TerminalEntry, error) {
	body, err := json.Marshal(map[string]string{"data": data})
	if err != nil {
		return TerminalEntry{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, route, token, bytes.NewReader(body))
	if err != nil {
		return TerminalEntry{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var entry TerminalEntry
	if err := doJSON(request, http.StatusCreated, &entry); err != nil {
		return TerminalEntry{}, err
	}
	return entry, nil
}
