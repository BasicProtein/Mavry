package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAppClientInstallListStartAndStop(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/apps":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","packageDir":"E:/Apps/notes","dataDir":"E:/Mavry/apps/app_installation_1/data","logDir":"E:/Mavry/apps/app_installation_1/logs","runDir":"E:/Mavry/apps/app_installation_1/run","logs":{"stdoutPath":"E:/Mavry/apps/app_installation_1/logs/stdout.log","stderrPath":"E:/Mavry/apps/app_installation_1/logs/stderr.log"},"status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0","permissions":["storage.appData","network.loopback"]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/workspace_1/apps":
			_, _ = w.Write([]byte(`[{"id":"app_installation_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/apps/app_installation_1/start":
			_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"running","runtimeUrl":"http://127.0.0.1:43111","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/apps/app_installation_1/stop":
			_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/apps/app_installation_1/restart":
			_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"running","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/apps/app_installation_1/logs":
			_, _ = w.Write([]byte(`{"appId":"app_installation_1","stdout":"ready\n","stderr":"warning\n","stdoutPath":"E:/Mavry/apps/app_installation_1/logs/stdout.log","stderrPath":"E:/Mavry/apps/app_installation_1/logs/stderr.log"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/apps/app_installation_1":
			_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"uninstalled","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	installed, err := InstallApp(server.URL, "token-value", "workspace_1", InstallAppInput{PackageDir: "E:/Apps/notes"})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}
	if installed.ID != "app_installation_1" || installed.Manifest.Name != "Notes" {
		t.Fatalf("installed app = %#v", installed)
	}
	if installed.DataDir == "" || installed.LogDir == "" || installed.RunDir == "" {
		t.Fatalf("installation dirs are incomplete: %#v", installed)
	}
	if len(installed.Manifest.Permissions) != 2 || installed.Manifest.Permissions[0] != "storage.appData" || installed.Manifest.Permissions[1] != "network.loopback" {
		t.Fatalf("permissions = %#v", installed.Manifest.Permissions)
	}
	if installed.Logs.StdoutPath == "" || installed.Logs.StderrPath == "" {
		t.Fatalf("installation logs are incomplete: %#v", installed.Logs)
	}

	apps, err := ListApps(server.URL, "token-value", "workspace_1")
	if err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps) != 1 {
		t.Fatalf("app count = %d, want 1", len(apps))
	}

	running, err := StartApp(server.URL, "token-value", "app_installation_1")
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	if running.Status != "running" {
		t.Fatalf("status = %q, want running", running.Status)
	}
	if running.RuntimeURL != "http://127.0.0.1:43111" {
		t.Fatalf("runtime url = %q", running.RuntimeURL)
	}

	stopped, err := StopApp(server.URL, "token-value", "app_installation_1")
	if err != nil {
		t.Fatalf("stop app: %v", err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", stopped.Status)
	}

	restarted, err := RestartApp(server.URL, "token-value", "app_installation_1")
	if err != nil {
		t.Fatalf("restart app: %v", err)
	}
	if restarted.Status != "running" {
		t.Fatalf("status = %q, want running", restarted.Status)
	}

	logs, err := GetAppLogs(server.URL, "token-value", "app_installation_1")
	if err != nil {
		t.Fatalf("get app logs: %v", err)
	}
	if logs.Stdout != "ready\n" || logs.Stderr != "warning\n" {
		t.Fatalf("logs = %#v", logs)
	}

	removed, err := UninstallApp(server.URL, "token-value", "app_installation_1")
	if err != nil {
		t.Fatalf("uninstall app: %v", err)
	}
	if removed.Status != "uninstalled" {
		t.Fatalf("status = %q, want uninstalled", removed.Status)
	}
}
