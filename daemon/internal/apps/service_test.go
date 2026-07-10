package apps

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInstallAppValidatesManifestAndStoresInstallation(t *testing.T) {
	packageDir := t.TempDir()
	appRoot := t.TempDir()
	manifestPath := filepath.Join(packageDir, "mavry.app.json")
	writeManifest(t, manifestPath, `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"description":"Local notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh","healthcheckPath":"/healthz"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: appRoot})

	installed, err := service.Install(InstallInput{
		WorkspaceID: "workspace_1",
		PackageDir:  packageDir,
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	if installed.ID == "" {
		t.Fatal("installation id is empty")
	}
	if installed.WorkspaceID != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", installed.WorkspaceID)
	}
	if installed.Manifest.AppID != "notes" || installed.Manifest.Name != "Notes" {
		t.Fatalf("manifest = %#v", installed.Manifest)
	}
	if installed.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", installed.Status)
	}
	if !filepath.IsAbs(installed.PackageDir) {
		t.Fatalf("package dir = %q, want absolute path", installed.PackageDir)
	}
	for name, path := range map[string]string{
		"data": installed.DataDir,
		"log":  installed.LogDir,
		"run":  installed.RunDir,
	} {
		if !filepath.IsAbs(path) {
			t.Fatalf("%s dir = %q, want absolute path", name, path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s dir was not created: %v", name, err)
		}
	}
	if installed.Logs.StdoutPath != filepath.Join(installed.LogDir, "stdout.log") {
		t.Fatalf("stdout log = %q, want under log dir", installed.Logs.StdoutPath)
	}
	if installed.Logs.StderrPath != filepath.Join(installed.LogDir, "stderr.log") {
		t.Fatalf("stderr log = %q, want under log dir", installed.Logs.StderrPath)
	}
	if _, err := os.Stat(installed.Logs.StdoutPath); err != nil {
		t.Fatalf("stdout log was not created: %v", err)
	}
	if _, err := os.Stat(installed.Logs.StderrPath); err != nil {
		t.Fatalf("stderr log was not created: %v", err)
	}
}

func TestInstallAppRejectsIncompleteManifest(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{"schemaVersion":"mavry.app.v1","appId":"notes"}`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for incomplete manifest")
	}
}

func TestInstallAppRejectsUnknownManifestFields(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"},
		"unexpected":"value"
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for unknown manifest field")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("error = %q, want unknown field details", err.Error())
	}
}

func TestInstallAppStoresDeclaredPermissions(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"permissions":["storage.appData","network.loopback"],
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore()})

	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	if strings.Join(installed.Manifest.Permissions, ",") != "storage.appData,network.loopback" {
		t.Fatalf("permissions = %#v", installed.Manifest.Permissions)
	}
}

func TestInstallAppRejectsUnknownPermissions(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"permissions":["host.daemonToken"],
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for unknown permission")
	}
	if !strings.Contains(err.Error(), "permission") {
		t.Fatalf("error = %q, want permission details", err.Error())
	}
}

func TestInstallAppRejectsTrailingManifestData(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	} {"appId":"other"}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for trailing manifest data")
	}
	if !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("error = %q, want single JSON object details", err.Error())
	}
}

func TestInstallAppRejectsMissingBootstrapFile(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for missing bootstrap file")
	}
	if !strings.Contains(err.Error(), "bootstrap") {
		t.Fatalf("error = %q, want bootstrap details", err.Error())
	}
}

func TestInstallAppRejectsBootstrapOutsidePackage(t *testing.T) {
	root := t.TempDir()
	packageDir := filepath.Join(root, "package")
	if err := os.MkdirAll(packageDir, 0o700); err != nil {
		t.Fatalf("create package dir: %v", err)
	}
	writeManifest(t, filepath.Join(root, "outside.ps1"), `Write-Output "outside"`)
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File ../outside.ps1"}
	}`)
	service := NewService(Config{Store: NewMemoryStore()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err == nil {
		t.Fatal("expected error for bootstrap outside package")
	}
	if !strings.Contains(err.Error(), "inside app package") {
		t.Fatalf("error = %q, want package boundary details", err.Error())
	}
}

func TestProbePackageStartsAndRemovesTemporaryInstallation(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "probe ready"; Start-Sleep -Seconds 30`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})

	manifest, err := service.ProbePackage(ProbeInput{
		WorkspaceID: "workspace_1",
		PackageDir:  packageDir,
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("probe package: %v", err)
	}
	if manifest.AppID != "notes" {
		t.Fatalf("manifest = %#v", manifest)
	}
	installations, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(installations) != 0 {
		t.Fatalf("installations = %#v, want none", installations)
	}
}

func TestListStartAndStopApps(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "app ready"; Start-Sleep -Seconds 30`)
	service := NewService(Config{Store: NewMemoryStore()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	if running.Status != "running" {
		t.Fatalf("status = %q, want running", running.Status)
	}

	listed, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != installed.ID {
		t.Fatalf("listed apps = %#v", listed)
	}

	stopped, err := service.Stop(installed.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("stop app: %v", err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", stopped.Status)
	}
}

func TestStartAppRunsBootstrapAndStopEndsProcess(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "app ready"; Write-Error "app warning"; Start-Sleep -Seconds 30`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	if running.Status != "running" {
		t.Fatalf("status = %q, want running", running.Status)
	}

	waitForLogText(t, running.Logs.StdoutPath, "app ready")
	waitForLogText(t, running.Logs.StderrPath, "app warning")

	stopped, err := service.Stop(installed.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("stop app: %v", err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", stopped.Status)
	}
}

func TestStartAppDoesNotPassDaemonEnvironment(t *testing.T) {
	t.Setenv("MAVRYD_TOKEN", "daemon-token")
	t.Setenv("MAVRYD_LISTENER_INFO", "daemon-listener.json")
	t.Setenv("MAVRY_LISTENER_INFO", "cli-listener.json")
	t.Setenv("MAVRY_APP_RUN_DIR", "outer-run")
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Write-Output "MAVRYD_TOKEN=$env:MAVRYD_TOKEN"
Write-Output "MAVRYD_LISTENER_INFO=$env:MAVRYD_LISTENER_INFO"
Write-Output "MAVRY_LISTENER_INFO=$env:MAVRY_LISTENER_INFO"
Write-Output "MAVRY_APP_DATA_DIR=$env:MAVRY_APP_DATA_DIR"
Write-Output "MAVRY_APP_LOG_DIR=$env:MAVRY_APP_LOG_DIR"
Write-Output "MAVRY_APP_RUN_DIR=$env:MAVRY_APP_RUN_DIR"
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	defer func() {
		_, _ = service.Stop(installed.ID, time.Unix(300, 0).UTC())
	}()
	waitForLogText(t, running.Logs.StdoutPath, "MAVRY_APP_RUN_DIR="+running.RunDir)
	content, err := os.ReadFile(running.Logs.StdoutPath)
	if err != nil {
		t.Fatalf("read stdout log: %v", err)
	}
	output := string(content)
	if strings.Contains(output, "daemon-token") || strings.Contains(output, "daemon-listener.json") || strings.Contains(output, "cli-listener.json") || strings.Contains(output, "outer-run") {
		t.Fatalf("app process received host-only environment values: %q", output)
	}
	for _, expected := range []string{
		"MAVRY_APP_DATA_DIR=" + running.DataDir,
		"MAVRY_APP_LOG_DIR=" + running.LogDir,
		"MAVRY_APP_RUN_DIR=" + running.RunDir,
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("stdout missing %q; content = %q", expected, output)
		}
	}
}

func TestExitedAppProcessUpdatesStoredStatus(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "short run complete"`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	waitForLogText(t, running.Logs.StdoutPath, "short run complete")
	waitForAppStatus(t, service, "workspace_1", running.ID, "stopped")

	listed, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(listed) != 1 || listed[0].Status != "stopped" {
		t.Fatalf("listed app = %#v, want stopped after process exit", listed)
	}
}

func TestAppRuntimeEnvFiltersHostOnlyValues(t *testing.T) {
	env := appRuntimeEnv([]string{
		"PATH=/bin",
		"MAVRYD_TOKEN=daemon-token",
		"MAVRYD_LISTENER_INFO=daemon-listener.json",
		"MAVRY_LISTENER_INFO=cli-listener.json",
		"MAVRY_APP_RUN_DIR=outer-run",
		"HOME=/home/mavry",
	}, Installation{
		DataDir: "/apps/app_1/data",
		LogDir:  "/apps/app_1/logs",
		RunDir:  "/apps/app_1/run",
	})
	joined := strings.Join(env, "\n")
	for _, blocked := range []string{"daemon-token", "daemon-listener.json", "cli-listener.json", "outer-run"} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("runtime env included host-only value %q in %#v", blocked, env)
		}
	}
	for _, expected := range []string{
		"PATH=/bin",
		"HOME=/home/mavry",
		"MAVRY_APP_DATA_DIR=/apps/app_1/data",
		"MAVRY_APP_LOG_DIR=/apps/app_1/logs",
		"MAVRY_APP_RUN_DIR=/apps/app_1/run",
	} {
		if !containsEnvEntry(env, expected) {
			t.Fatalf("runtime env missing %q in %#v", expected, env)
		}
	}
}

func TestStartAppReadsRuntimeURLFromRunDirectory(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"permissions":["network.loopback"],
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value "http://127.0.0.1:43111"
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	if running.RuntimeURL != "http://127.0.0.1:43111" {
		t.Fatalf("runtime url = %q, want loopback url", running.RuntimeURL)
	}

	if _, err := service.Stop(installed.ID, time.Unix(300, 0).UTC()); err != nil {
		t.Fatalf("stop app: %v", err)
	}
}

func TestStartAppRequiresLoopbackPermissionForRuntimeURL(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value "http://127.0.0.1:43112"
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	_, err = service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected error for missing loopback permission")
	}
	if !strings.Contains(err.Error(), "network.loopback") {
		t.Fatalf("error = %q, want loopback permission details", err.Error())
	}
	stored, ok, getErr := service.store.Get(installed.ID)
	if getErr != nil {
		t.Fatalf("get installation: %v", getErr)
	}
	if !ok {
		t.Fatal("installation was not found")
	}
	if stored.RuntimeURL != "" || stored.Status != "stopped" {
		t.Fatalf("stored app = %#v, want stopped without runtime url", stored)
	}
}

func TestReadRuntimeURLWaitsForNonEmptyURLFile(t *testing.T) {
	runDir := t.TempDir()
	urlPath := filepath.Join(runDir, "app.url")
	if err := os.WriteFile(urlPath, []byte(""), 0o600); err != nil {
		t.Fatalf("write empty runtime url file: %v", err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = os.WriteFile(urlPath, []byte("http://127.0.0.1:43115"), 0o600)
	}()
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})

	runtimeURL, err := service.readRuntimeURL(Installation{
		RunDir: runDir,
		Manifest: Manifest{
			Permissions: []string{"network.loopback"},
			Runtime:     RuntimeManifest{URLFile: "app.url"},
		},
	})
	if err != nil {
		t.Fatalf("read runtime url: %v", err)
	}
	if runtimeURL != "http://127.0.0.1:43115" {
		t.Fatalf("runtime url = %q, want delayed loopback url", runtimeURL)
	}
}

func TestInstallAppRejectsRuntimeURLFileOutsideRunDirectory(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"../app.url"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "ready"`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err == nil {
		t.Fatal("expected error for runtime url file outside run directory")
	}
	if !strings.Contains(err.Error(), "run directory") {
		t.Fatalf("error = %q, want run directory details", err.Error())
	}
}

func TestInstallAppRejectsAbsoluteRuntimeURLFile(t *testing.T) {
	packageDir := t.TempDir()
	urlFile := filepath.Join(packageDir, "app.url")
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":`+strconv.Quote(urlFile)+`}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `Write-Output "ready"`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})

	_, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err == nil {
		t.Fatal("expected error for absolute runtime url file")
	}
	if !strings.Contains(err.Error(), "relative") {
		t.Fatalf("error = %q, want relative path details", err.Error())
	}
}

func TestStartAppWaitsForHealthcheckPath(t *testing.T) {
	packageDir := t.TempDir()
	requestCount := 0
	runtimeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount += 1
		if r.URL.Path == "/healthz" && requestCount >= 2 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer runtimeServer.Close()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"permissions":["network.loopback"],
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url","healthcheckPath":"/healthz"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value `+strconv.Quote(runtimeServer.URL)+`
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	if running.RuntimeURL != runtimeServer.URL {
		t.Fatalf("runtime url = %q, want loopback url", running.RuntimeURL)
	}

	if _, err := service.Stop(installed.ID, time.Unix(300, 0).UTC()); err != nil {
		t.Fatalf("stop app: %v", err)
	}
}

func TestStartAppRejectsUnhealthyHealthcheckPath(t *testing.T) {
	packageDir := t.TempDir()
	runtimeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer runtimeServer.Close()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"permissions":["network.loopback"],
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url","healthcheckPath":"/healthz"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value `+strconv.Quote(runtimeServer.URL)+`
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	_, err = service.Start(installed.ID, time.Unix(200, 0).UTC())
	_, _ = service.Stop(installed.ID, time.Unix(250, 0).UTC())
	if err == nil {
		t.Fatal("expected error for unhealthy healthcheck path")
	}
	if !strings.Contains(err.Error(), "healthcheck") {
		t.Fatalf("error = %q, want healthcheck details", err.Error())
	}
}

func TestStartAppRejectsExternalRuntimeURL(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value "https://example.com"
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	_, err = service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected error for external runtime url")
	}
	if !strings.Contains(err.Error(), "runtime url") {
		t.Fatalf("error = %q, want runtime url details", err.Error())
	}
}

func TestRestartAppStartsFreshProcess(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "bootstrap.ps1"), `
$path = Join-Path $env:MAVRY_APP_RUN_DIR "starts.txt"
$count = 0
if (Test-Path $path) {
	$count = [int](Get-Content -Path $path -Raw)
}
$count += 1
Set-Content -Path $path -Value $count
Write-Output "started $count"
Start-Sleep -Seconds 30
`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	running, err := service.Start(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	waitForLogText(t, running.Logs.StdoutPath, "started 1")

	restarted, err := service.Restart(installed.ID, time.Unix(400, 0).UTC())
	if err != nil {
		t.Fatalf("restart app: %v", err)
	}
	if restarted.Status != "running" {
		t.Fatalf("status = %q, want running", restarted.Status)
	}
	if !restarted.UpdatedAt.Equal(time.Unix(400, 0).UTC()) {
		t.Fatalf("updated at = %s, want restart time", restarted.UpdatedAt)
	}
	waitForLogText(t, restarted.Logs.StdoutPath, "started 2")

	stopped, err := service.Stop(installed.ID, time.Unix(500, 0).UTC())
	if err != nil {
		t.Fatalf("stop app: %v", err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", stopped.Status)
	}
}

func TestReadLogsReturnsStdoutAndStderr(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore(), AppRoot: t.TempDir()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}
	if err := os.WriteFile(installed.Logs.StdoutPath, []byte("ready\nserved request\n"), 0o600); err != nil {
		t.Fatalf("write stdout log: %v", err)
	}
	if err := os.WriteFile(installed.Logs.StderrPath, []byte("warning\n"), 0o600); err != nil {
		t.Fatalf("write stderr log: %v", err)
	}

	logs, err := service.ReadLogs(installed.ID)
	if err != nil {
		t.Fatalf("read logs: %v", err)
	}
	if logs.Stdout != "ready\nserved request\n" {
		t.Fatalf("stdout = %q", logs.Stdout)
	}
	if logs.Stderr != "warning\n" {
		t.Fatalf("stderr = %q", logs.Stderr)
	}
	if logs.StdoutPath != installed.Logs.StdoutPath || logs.StderrPath != installed.Logs.StderrPath {
		t.Fatalf("log paths = %#v, want %#v", logs, installed.Logs)
	}
}

func TestUninstallAppRemovesInstallation(t *testing.T) {
	packageDir := t.TempDir()
	writeManifest(t, filepath.Join(packageDir, "mavry.app.json"), `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`)
	writeManifest(t, filepath.Join(packageDir, "start.sh"), `echo ready`)
	service := NewService(Config{Store: NewMemoryStore()})
	installed, err := service.Install(InstallInput{WorkspaceID: "workspace_1", PackageDir: packageDir, Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}

	removed, err := service.Uninstall(installed.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("uninstall app: %v", err)
	}
	if removed.Status != "uninstalled" {
		t.Fatalf("status = %q, want uninstalled", removed.Status)
	}

	listed, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("listed apps = %#v, want none", listed)
	}
}

func writeManifest(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

func waitForLogText(t *testing.T, path string, text string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		content, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(content), text) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	content, _ := os.ReadFile(path)
	t.Fatalf("log %s did not contain %q; content = %q", path, text, string(content))
}

func waitForAppStatus(t *testing.T, service *Service, workspaceID string, appID string, status string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		apps, err := service.List(workspaceID)
		if err != nil {
			t.Fatalf("list apps while waiting for status: %v", err)
		}
		for _, app := range apps {
			if app.ID == appID && app.Status == status {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	apps, _ := service.List(workspaceID)
	t.Fatalf("app %s did not reach status %q; apps = %#v", appID, status, apps)
}

func containsEnvEntry(env []string, entry string) bool {
	for _, candidate := range env {
		if candidate == entry {
			return true
		}
	}
	return false
}
