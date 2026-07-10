package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
)

type FileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Bytes int64  `json:"bytes"`
}

type FilePreview struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Bytes     int64  `json:"bytes"`
	Truncated bool   `json:"truncated"`
}

type FileSearchResult struct {
	Path  string `json:"path"`
	Score int    `json:"score"`
}

func ListFiles(endpoint string, token string, workspaceID string, logicalPath string) ([]FileEntry, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files?path="+url.QueryEscape(logicalPath), token, nil)
	if err != nil {
		return nil, err
	}

	var entries []FileEntry
	if err := doJSON(request, http.StatusOK, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func PreviewFile(endpoint string, token string, workspaceID string, logicalPath string) (FilePreview, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/preview?path="+url.QueryEscape(logicalPath), token, nil)
	if err != nil {
		return FilePreview{}, err
	}

	var preview FilePreview
	if err := doJSON(request, http.StatusOK, &preview); err != nil {
		return FilePreview{}, err
	}
	return preview, nil
}

func SearchFiles(endpoint string, token string, workspaceID string, query string) ([]FileSearchResult, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/search?q="+url.QueryEscape(query), token, nil)
	if err != nil {
		return nil, err
	}

	var results []FileSearchResult
	if err := doJSON(request, http.StatusOK, &results); err != nil {
		return nil, err
	}
	return results, nil
}

func WriteFile(endpoint string, token string, workspaceID string, logicalPath string, content string) (FileEntry, error) {
	body, err := json.Marshal(map[string]string{"path": logicalPath, "content": content})
	if err != nil {
		return FileEntry{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/write", token, bytes.NewReader(body))
	if err != nil {
		return FileEntry{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var entry FileEntry
	if err := doJSON(request, http.StatusOK, &entry); err != nil {
		return FileEntry{}, err
	}
	return entry, nil
}

func CreateDirectory(endpoint string, token string, workspaceID string, logicalPath string) (FileEntry, error) {
	body, err := json.Marshal(map[string]string{"path": logicalPath})
	if err != nil {
		return FileEntry{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/directory", token, bytes.NewReader(body))
	if err != nil {
		return FileEntry{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var entry FileEntry
	if err := doJSON(request, http.StatusOK, &entry); err != nil {
		return FileEntry{}, err
	}
	return entry, nil
}

func CopyFile(endpoint string, token string, workspaceID string, fromPath string, toPath string) (FileEntry, error) {
	body, err := json.Marshal(map[string]string{"fromPath": fromPath, "toPath": toPath})
	if err != nil {
		return FileEntry{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/copy", token, bytes.NewReader(body))
	if err != nil {
		return FileEntry{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var entry FileEntry
	if err := doJSON(request, http.StatusOK, &entry); err != nil {
		return FileEntry{}, err
	}
	return entry, nil
}

func MoveFile(endpoint string, token string, workspaceID string, fromPath string, toPath string) (FileEntry, error) {
	body, err := json.Marshal(map[string]string{"fromPath": fromPath, "toPath": toPath})
	if err != nil {
		return FileEntry{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files/move", token, bytes.NewReader(body))
	if err != nil {
		return FileEntry{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var entry FileEntry
	if err := doJSON(request, http.StatusOK, &entry); err != nil {
		return FileEntry{}, err
	}
	return entry, nil
}

func DeleteFile(endpoint string, token string, workspaceID string, logicalPath string) (FileEntry, error) {
	request, err := newRequest(http.MethodDelete, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/files?path="+url.QueryEscape(logicalPath), token, nil)
	if err != nil {
		return FileEntry{}, err
	}

	var entry FileEntry
	if err := doJSON(request, http.StatusOK, &entry); err != nil {
		return FileEntry{}, err
	}
	return entry, nil
}
