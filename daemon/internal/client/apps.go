package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
)

type AppManifest struct {
	AppID       string   `json:"appId"`
	Version     string   `json:"version"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type AppLogPaths struct {
	StdoutPath string `json:"stdoutPath"`
	StderrPath string `json:"stderrPath"`
}

type AppLogs struct {
	AppID      string `json:"appId"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	StdoutPath string `json:"stdoutPath"`
	StderrPath string `json:"stderrPath"`
}

type AppInstallation struct {
	ID          string      `json:"id"`
	WorkspaceID string      `json:"workspaceId"`
	PackageDir  string      `json:"packageDir"`
	Manifest    AppManifest `json:"manifest"`
	DataDir     string      `json:"dataDir"`
	LogDir      string      `json:"logDir"`
	RunDir      string      `json:"runDir"`
	Logs        AppLogPaths `json:"logs"`
	RuntimeURL  string      `json:"runtimeUrl,omitempty"`
	Status      string      `json:"status"`
}

type InstallAppInput struct {
	PackageDir string `json:"packageDir"`
}

func InstallApp(endpoint string, token string, workspaceID string, input InstallAppInput) (AppInstallation, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AppInstallation{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/apps", token, bytes.NewReader(body))
	if err != nil {
		return AppInstallation{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var installation AppInstallation
	if err := doJSON(request, http.StatusCreated, &installation); err != nil {
		return AppInstallation{}, err
	}
	return installation, nil
}

func ListApps(endpoint string, token string, workspaceID string) ([]AppInstallation, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/apps", token, nil)
	if err != nil {
		return nil, err
	}

	var installations []AppInstallation
	if err := doJSON(request, http.StatusOK, &installations); err != nil {
		return nil, err
	}
	return installations, nil
}

func StartApp(endpoint string, token string, appID string) (AppInstallation, error) {
	return postAppAction(endpoint, token, appID, "start")
}

func StopApp(endpoint string, token string, appID string) (AppInstallation, error) {
	return postAppAction(endpoint, token, appID, "stop")
}

func RestartApp(endpoint string, token string, appID string) (AppInstallation, error) {
	return postAppAction(endpoint, token, appID, "restart")
}

func GetAppLogs(endpoint string, token string, appID string) (AppLogs, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/apps/"+url.PathEscape(appID)+"/logs", token, nil)
	if err != nil {
		return AppLogs{}, err
	}

	var logs AppLogs
	if err := doJSON(request, http.StatusOK, &logs); err != nil {
		return AppLogs{}, err
	}
	return logs, nil
}

func UninstallApp(endpoint string, token string, appID string) (AppInstallation, error) {
	request, err := newRequest(http.MethodDelete, endpoint, "/apps/"+url.PathEscape(appID), token, nil)
	if err != nil {
		return AppInstallation{}, err
	}

	var installation AppInstallation
	if err := doJSON(request, http.StatusOK, &installation); err != nil {
		return AppInstallation{}, err
	}
	return installation, nil
}

func postAppAction(endpoint string, token string, appID string, action string) (AppInstallation, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/apps/"+url.PathEscape(appID)+"/"+action, token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return AppInstallation{}, err
	}

	var installation AppInstallation
	if err := doJSON(request, http.StatusOK, &installation); err != nil {
		return AppInstallation{}, err
	}
	return installation, nil
}
