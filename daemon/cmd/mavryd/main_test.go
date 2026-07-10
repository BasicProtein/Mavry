package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	"github.com/mavry/mavry/daemon/internal/appfactory"
	"github.com/mavry/mavry/daemon/internal/apps"
	"github.com/mavry/mavry/daemon/internal/tasks"
	"github.com/mavry/mavry/daemon/internal/terminal"
	"github.com/mavry/mavry/daemon/internal/workbench"
	"github.com/mavry/mavry/daemon/internal/workspace"
)

func TestBuildConfigUsesSQLiteStoresWhenDatabasePathIsSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	config, cleanup, err := buildConfig(testEnv(map[string]string{
		"MAVRYD_ADDR":    "127.0.0.1:0",
		"MAVRYD_TOKEN":   "token-value",
		"MAVRYD_DB_PATH": path,
	}))
	if err != nil {
		t.Fatalf("build config: %v", err)
	}
	defer cleanup()

	if config.Addr != "127.0.0.1:0" || config.Token != "token-value" {
		t.Fatalf("config = %#v", config)
	}
	if config.AgentService == nil {
		t.Fatal("agent service was not configured")
	}
	if config.WorkspaceService == nil {
		t.Fatal("workspace service was not configured")
	}
	if config.WorkbenchService == nil {
		t.Fatal("workbench service was not configured")
	}
	if config.TaskService == nil {
		t.Fatal("task service was not configured")
	}
	if config.TerminalService == nil {
		t.Fatal("terminal service was not configured")
	}
	if config.AppService == nil {
		t.Fatal("app service was not configured")
	}
	if config.AppFactoryService == nil {
		t.Fatal("app factory service was not configured")
	}
	session, err := config.AgentService.CreateSession(agent.CreateSessionInput{
		WorkspaceID: "workspace_1",
		Provider:    "generic",
		Target:      "shell",
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	workspaceRoot := t.TempDir()
	createdWorkspace, err := config.WorkspaceService.Create(workspace.CreateInput{
		Name: "Core Project",
		Root: workspaceRoot,
		Now:  time.Unix(3_000, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	err = config.WorkbenchService.Save(workbench.Snapshot{
		WorkspaceID: createdWorkspace.ID,
		Version:     2,
		ActiveNode:  "node_files",
		Nodes:       []workbench.Node{{ID: "node_files", Kind: "files", Title: "Files"}},
		UpdatedAt:   time.Unix(3_100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("save workbench snapshot: %v", err)
	}
	createdTask, err := config.TaskService.Create(tasks.CreateInput{
		WorkspaceID: createdWorkspace.ID,
		Title:       "Wire task store",
		Body:        "Persist task status.",
		Now:         time.Unix(3_200, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	updatedTask, err := config.TaskService.UpdateStatus(tasks.UpdateStatusInput{
		ID:             createdTask.ID,
		Status:         "in_progress",
		AgentSessionID: session.ID,
		Now:            time.Unix(3_300, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("update task: %v", err)
	}
	createdTerminal, err := config.TerminalService.Create(terminal.CreateInput{
		WorkspaceID: createdWorkspace.ID,
		Root:        workspaceRoot,
		CWD:         workspaceRoot,
		Columns:     100,
		Rows:        30,
		Now:         time.Unix(3_400, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create terminal: %v", err)
	}
	closedTerminal, err := config.TerminalService.Close(createdTerminal.ID, time.Unix(3_500, 0).UTC())
	if err != nil {
		t.Fatalf("close terminal: %v", err)
	}
	packageDir := createAppPackageForTest(t)
	installedApp, err := config.AppService.Install(apps.InstallInput{
		WorkspaceID: createdWorkspace.ID,
		PackageDir:  packageDir,
		Now:         time.Unix(3_600, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}
	factoryJob, err := config.AppFactoryService.Create(appfactory.CreateInput{
		WorkspaceID: createdWorkspace.ID,
		Prompt:      "Build notes",
		Now:         time.Unix(3_700, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create app factory job: %v", err)
	}

	reopened, cleanupReopened, err := buildConfig(testEnv(map[string]string{
		"MAVRYD_DB_PATH": path,
	}))
	if err != nil {
		t.Fatalf("reopen config: %v", err)
	}
	defer cleanupReopened()

	sessions, err := reopened.AgentService.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != session.ID {
		t.Fatalf("sessions = %#v", sessions)
	}
	workspaces, err := reopened.WorkspaceService.List()
	if err != nil {
		t.Fatalf("list workspaces: %v", err)
	}
	if len(workspaces) != 1 || workspaces[0].ID != createdWorkspace.ID {
		t.Fatalf("workspaces = %#v", workspaces)
	}
	snapshot, err := reopened.WorkbenchService.Load(createdWorkspace.ID)
	if err != nil {
		t.Fatalf("load workbench snapshot: %v", err)
	}
	if snapshot.Version != 2 || snapshot.ActiveNode != "node_files" || len(snapshot.Nodes) != 1 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	listedTasks, err := reopened.TaskService.List(createdWorkspace.ID)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(listedTasks) != 1 || listedTasks[0].ID != updatedTask.ID {
		t.Fatalf("tasks = %#v", listedTasks)
	}
	if listedTasks[0].Status != "in_progress" || listedTasks[0].AgentSessionID != session.ID {
		t.Fatalf("task = %#v", listedTasks[0])
	}
	terminalSnapshot, err := reopened.TerminalService.Snapshot(closedTerminal.ID)
	if err != nil {
		t.Fatalf("terminal snapshot: %v", err)
	}
	if terminalSnapshot.Status != "closed" || terminalSnapshot.Columns != 100 || terminalSnapshot.Rows != 30 {
		t.Fatalf("terminal snapshot = %#v", terminalSnapshot)
	}
	if terminalSnapshot.ClosedAt == nil || !terminalSnapshot.ClosedAt.Equal(*closedTerminal.ClosedAt) {
		t.Fatalf("terminal closed at = %#v, want %#v", terminalSnapshot.ClosedAt, closedTerminal.ClosedAt)
	}
	installations, err := reopened.AppService.List(createdWorkspace.ID)
	if err != nil {
		t.Fatalf("list app installations: %v", err)
	}
	if len(installations) != 1 || installations[0].ID != installedApp.ID {
		t.Fatalf("app installations = %#v", installations)
	}
	if installations[0].Manifest.AppID != "notes" || installations[0].Logs.StdoutPath == "" {
		t.Fatalf("app installation = %#v", installations[0])
	}
	factoryJobs, err := reopened.AppFactoryService.List(createdWorkspace.ID)
	if err != nil {
		t.Fatalf("list app factory jobs: %v", err)
	}
	if len(factoryJobs) != 1 || factoryJobs[0].ID != factoryJob.ID {
		t.Fatalf("app factory jobs = %#v", factoryJobs)
	}
	if factoryJobs[0].Prompt != "Build notes" || factoryJobs[0].DraftDir == "" {
		t.Fatalf("app factory job = %#v", factoryJobs[0])
	}
}

func TestBuildConfigKeepsMemoryAgentStoreWhenDatabasePathIsUnset(t *testing.T) {
	config, cleanup, err := buildConfig(testEnv(map[string]string{}))
	if err != nil {
		t.Fatalf("build config: %v", err)
	}
	defer cleanup()

	if config.AgentService != nil {
		t.Fatal("agent service should be left unset without a database path")
	}
}

func testEnv(values map[string]string) envLookup {
	return func(key string) string {
		return values[key]
	}
}

func createAppPackageForTest(t *testing.T) string {
	t.Helper()
	packageDir := t.TempDir()
	manifest := `{
		"schemaVersion":"mavry.app.v1",
		"appId":"notes",
		"version":"0.1.0",
		"name":"Notes",
		"runtime":{"kind":"custom","bootstrap":"start.sh"}
	}`
	if err := os.WriteFile(filepath.Join(packageDir, "mavry.app.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write app manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "start.sh"), []byte("echo ready"), 0o600); err != nil {
		t.Fatalf("write app bootstrap: %v", err)
	}
	return packageDir
}
