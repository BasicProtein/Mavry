package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mavry/mavry/daemon/internal/bootstrap"
)

func TestRunAppFactoryCommands(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/app-factory/jobs":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read create body: %v", err)
			}
			if !strings.Contains(string(body), `"provider":"generic"`) || !strings.Contains(string(body), `"target":"shell"`) {
				t.Fatalf("create body = %s", string(body))
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","prompt":"Build notes","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"drafting"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/workspace_1/app-factory/jobs":
			_, _ = w.Write([]byte(`[{"id":"job_1","workspaceId":"workspace_1","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"drafting"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/validate":
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"validated"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/publish":
			_, _ = w.Write([]byte(`{"job":{"id":"job_1","workspaceId":"workspace_1","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"published","installationId":"app_1"},"installation":{"id":"app_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/rollback":
			_, _ = w.Write([]byte(`{"job":{"id":"job_1","workspaceId":"workspace_1","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"rolled_back","installationId":"app_1"},"installation":{"id":"app_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/repair":
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","provider":"generic","target":"shell","draftDir":"E:/Drafts/job_1","status":"validation_failed","agentSessionId":"agent_session_1","validationError":"manifest file was not found"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/app-factory/jobs/job_1/logs":
			_, _ = w.Write([]byte(`[{"id":"app_factory_log_1","jobId":"job_1","sequence":1,"level":"info","message":"Draft created","createdAt":"2026-07-08T10:00:00Z"}]`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runAppFactory(info, []string{"create", "workspace_1", "--provider", "generic", "--target", "shell", "Build", "notes"})
		runAppFactory(info, []string{"list", "workspace_1"})
		runAppFactory(info, []string{"validate", "job_1"})
		runAppFactory(info, []string{"publish", "job_1"})
		runAppFactory(info, []string{"rollback", "job_1"})
		runAppFactory(info, []string{"repair", "job_1"})
		runAppFactory(info, []string{"logs", "job_1"})
	})

	for _, want := range []string{
		"job_1\tworkspace_1\tdrafting\tgeneric\tshell\tE:/Drafts/job_1",
		"job_1\tworkspace_1\tvalidated\tgeneric\tshell\tE:/Drafts/job_1",
		"job_1\tworkspace_1\tpublished\tgeneric\tshell\tE:/Drafts/job_1\tapp_1",
		"job_1\tworkspace_1\trolled_back\tgeneric\tshell\tE:/Drafts/job_1\tapp_1",
		"job_1\tworkspace_1\tvalidation_failed\tgeneric\tshell\tE:/Drafts/job_1",
		"app_1\tworkspace_1\tstopped\tnotes\tNotes",
		"app_factory_log_1\tjob_1\t1\tinfo\tDraft created",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunGitPatchCommands(t *testing.T) {
	patchFile := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(patchFile, []byte("diff --git a/notes.txt b/notes.txt\n"), 0o600); err != nil {
		t.Fatalf("write patch: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/git-patches/apply":
			_, _ = w.Write([]byte(`{"status":"applied","root":"E:/Repo","filesChanged":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/git-patches/revert":
			_, _ = w.Write([]byte(`{"status":"reverted","root":"E:/Repo","filesChanged":1}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runGitPatch(info, []string{"apply", "E:/Repo", patchFile})
		runGitPatch(info, []string{"revert", "E:/Repo", patchFile})
	})

	for _, want := range []string{
		"applied\tE:/Repo\t1",
		"reverted\tE:/Repo\t1",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunFileDirectoryAndCopyCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = true
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/directory":
			_, _ = w.Write([]byte(`{"name":"archive","path":"archive","kind":"directory","bytes":0}`))
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/copy":
			_, _ = w.Write([]byte(`{"name":"today-copy.md","path":"archive/today-copy.md","kind":"file","bytes":11}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runFiles(info, []string{"mkdir", "workspace_1", "archive"})
		runFiles(info, []string{"copy", "workspace_1", "notes/today.md", "archive/today-copy.md"})
	})

	for _, route := range []string{
		"POST /workspaces/workspace_1/files/directory",
		"POST /workspaces/workspace_1/files/copy",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{
		"directory\tarchive\t0",
		"file\tarchive/today-copy.md\t11",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunTerminalTranscriptCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = true
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/input":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"entry_1","sessionId":"terminal_1","sequence":1,"direction":"input","data":"go test ./..."}`))
		case r.Method == http.MethodPost && r.URL.Path == "/terminals/terminal_1/output":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"entry_2","sessionId":"terminal_1","sequence":2,"direction":"output","data":"ok\n"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/terminals/terminal_1":
			_, _ = w.Write([]byte(`{"id":"terminal_1","workspaceId":"workspace_1","columns":80,"rows":24,"status":"running","output":"ok\n","transcript":[{"id":"entry_1","sessionId":"terminal_1","sequence":1,"direction":"input","data":"go test ./..."},{"id":"entry_2","sessionId":"terminal_1","sequence":2,"direction":"output","data":"ok\n"}]}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runTerminal(info, []string{"input", "terminal_1", "go", "test", "./..."})
		runTerminal(info, []string{"output", "terminal_1", "ok\n"})
		runTerminal(info, []string{"snapshot", "terminal_1"})
	})

	for _, route := range []string{
		"POST /terminals/terminal_1/input",
		"POST /terminals/terminal_1/output",
		"GET /terminals/terminal_1",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{
		"entry_1\tterminal_1\t1\tinput\tgo test ./...",
		"entry_2\tterminal_1\t2\toutput\tok",
		"terminal_1\tworkspace_1\t80\t24\trunning",
		"output\tok",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunTaskRunCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = true
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/tasks/task_1/runs":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","agentSessionId":"agent_session_1","status":"running","summary":"Start work"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/tasks/task_1/runs":
			_, _ = w.Write([]byte(`[{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","agentSessionId":"agent_session_1","status":"succeeded"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/task-runs/task_run_1/logs":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"task_run_log_1","runId":"task_run_1","sequence":1,"level":"info","message":"Started"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/task-runs/task_run_1/logs":
			_, _ = w.Write([]byte(`[{"id":"task_run_log_1","runId":"task_run_1","sequence":1,"level":"info","message":"Started"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/task-runs/task_run_1/complete":
			_, _ = w.Write([]byte(`{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","status":"succeeded"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runTask(info, []string{"run", "task_1", "agent_session_1", "Start", "work"})
		runTask(info, []string{"runs", "task_1"})
		runTask(info, []string{"log", "task_run_1", "info", "Started"})
		runTask(info, []string{"logs", "task_run_1"})
		runTask(info, []string{"complete", "task_run_1", "succeeded"})
	})

	for _, route := range []string{
		"POST /tasks/task_1/runs",
		"GET /tasks/task_1/runs",
		"POST /task-runs/task_run_1/logs",
		"GET /task-runs/task_run_1/logs",
		"POST /task-runs/task_run_1/complete",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{
		"task_run_1\ttask_1\tworkspace_1\trunning\tagent_session_1\tStart work",
		"task_run_1\ttask_1\tworkspace_1\tsucceeded\tagent_session_1",
		"task_run_log_1\ttask_run_1\t1\tinfo\tStarted",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunAgentTargetsCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/agent-targets" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":"codex.local","provider":"codex","target":"local","label":"Codex CLI","status":"available","command":"codex","commandPath":"C:/Tools/codex.exe"}]`))
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runAgent(info, []string{"targets"})
	})

	want := "codex.local\tcodex\tlocal\tavailable\tCodex CLI"
	if !strings.Contains(output, want) {
		t.Fatalf("output = %q, missing %q", output, want)
	}
}

func TestRunAgentResumeCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/agent-sessions/agent_session_1/resume" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"generic","target":"shell","status":"active"}`))
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runAgent(info, []string{"resume", "agent_session_1"})
	})

	want := "agent_session_1\tworkspace_1\tgeneric\tshell\tactive"
	if !strings.Contains(output, want) {
		t.Fatalf("output = %q, missing %q", output, want)
	}
}

func TestRunAgentSessionManagementCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = true
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/pin":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"generic","target":"shell","status":"active","pinned":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/unpin":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"generic","target":"shell","status":"active","pinned":false}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/hide":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"generic","target":"shell","status":"hidden"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/agent-sessions/agent_session_1":
			_, _ = w.Write([]byte(`{"id":"agent_session_1","workspaceId":"workspace_1","provider":"generic","target":"shell","status":"deleted"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runAgent(info, []string{"pin", "agent_session_1"})
		runAgent(info, []string{"unpin", "agent_session_1"})
		runAgent(info, []string{"hide", "agent_session_1"})
		runAgent(info, []string{"delete", "agent_session_1"})
	})

	for _, route := range []string{
		"POST /agent-sessions/agent_session_1/pin",
		"POST /agent-sessions/agent_session_1/unpin",
		"POST /agent-sessions/agent_session_1/hide",
		"DELETE /agent-sessions/agent_session_1",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{"active", "hidden", "deleted"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunAgentActivityCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = true
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/tool-calls":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"tool_1","sessionId":"agent_session_1","messageId":"msg_1","name":"write_file","status":"completed","summary":"Wrote notes.md"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/agent-sessions/agent_session_1/generated-files":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"file_1","sessionId":"agent_session_1","messageId":"msg_1","path":"notes.md","change":"created","summary":"Project notes"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runAgent(info, []string{"tool-call", "agent_session_1", "msg_1", "write_file", "completed", "Wrote", "notes.md"})
		runAgent(info, []string{"generated-file", "agent_session_1", "msg_1", "notes.md", "created", "Project", "notes"})
	})

	for _, route := range []string{
		"POST /agent-sessions/agent_session_1/tool-calls",
		"POST /agent-sessions/agent_session_1/generated-files",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{
		"tool_1\tagent_session_1\tmsg_1\twrite_file\tcompleted\tWrote notes.md",
		"file_1\tagent_session_1\tmsg_1\tnotes.md\tcreated\tProject notes",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunStoreMigrationsCommand(t *testing.T) {
	output := formatStoreMigrations()

	for _, want := range []string{
		"-- 1 core durable state",
		"CREATE TABLE IF NOT EXISTS schema_migrations",
		"CREATE TABLE IF NOT EXISTS workspaces",
		"CREATE INDEX IF NOT EXISTS idx_agent_messages_session_version",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestStoreCommandDoesNotNeedListenerInfo(t *testing.T) {
	if commandNeedsListenerInfo("store") {
		t.Fatal("store command should not need listener info")
	}
	if !commandNeedsListenerInfo("health") {
		t.Fatal("health command should need listener info")
	}
}

func TestRunAppUninstallCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/apps/app_installation_1" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"uninstalled","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runApp(info, []string{"uninstall", "app_installation_1"})
	})

	want := "app_installation_1\tworkspace_1\tuninstalled\tnotes\tNotes"
	if !strings.Contains(output, want) {
		t.Fatalf("output = %q, missing %q", output, want)
	}
}

func TestRunAppRestartCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/apps/app_installation_1/restart" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"app_installation_1","workspaceId":"workspace_1","status":"running","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runApp(info, []string{"restart", "app_installation_1"})
	})

	want := "app_installation_1\tworkspace_1\trunning\tnotes\tNotes"
	if !strings.Contains(output, want) {
		t.Fatalf("output = %q, missing %q", output, want)
	}
}

func TestRunAppLogsCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/apps/app_installation_1/logs" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"appId":"app_installation_1","stdout":"ready\n","stderr":"warning\n","stdoutPath":"E:/Mavry/apps/app_installation_1/logs/stdout.log","stderrPath":"E:/Mavry/apps/app_installation_1/logs/stderr.log"}`))
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runApp(info, []string{"logs", "app_installation_1"})
	})

	for _, want := range []string{"stdout\tready", "stderr\twarning"} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	oldStdout := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = oldStdout
	}()

	fn()

	if err := writer.Close(); err != nil {
		t.Fatalf("close stdout pipe: %v", err)
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read stdout pipe: %v", err)
	}
	return string(content)
}

func TestRunWorkspaceWorkbenchCommands(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.EscapedPath()] = true
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":1,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"}]}`))
		case r.Method == http.MethodPut && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			content, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read save body: %v", err)
			}
			body := string(content)
			for _, want := range []string{`"activeNode":"terminal:terminal_1"`, `"kind":"terminal"`, `"title":"Shell"`} {
				if !strings.Contains(body, want) {
					t.Fatalf("save body = %s, missing %s", body, want)
				}
			}
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":2,"activeNode":"terminal:terminal_1","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"terminal:terminal_1","kind":"terminal","title":"Shell"}]}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runWorkspace(info, []string{"workbench", "workspace / 1"})
		runWorkspace(info, []string{"open-node", "workspace / 1", "terminal", "terminal_1", "Shell"})
	})

	for _, route := range []string{
		"GET /workspaces/workspace%20%2F%201/workbench",
		"PUT /workspaces/workspace%20%2F%201/workbench",
	} {
		if !seen[route] {
			t.Fatalf("missing route %s", route)
		}
	}
	for _, want := range []string{
		"workspace / 1\t1\tnode_files",
		"node_files\tfiles\tFiles",
		"workspace / 1\t2\tterminal:terminal_1",
		"terminal:terminal_1\tterminal\tShell",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunWorkspaceOpenAppCommand(t *testing.T) {
	putSeen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":7,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"}]}`))
		case r.Method == http.MethodPut && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			putSeen = true
			content, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read save body: %v", err)
			}
			body := string(content)
			for _, want := range []string{
				`"version":8`,
				`"activeNode":"app:app%20%2F%201"`,
				`"id":"app:app%20%2F%201"`,
				`"kind":"app"`,
				`"title":"Notes Board"`,
				`"state":{"runtimeUrl":"http://127.0.0.1:49200"}`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("save body = %s, missing %s", body, want)
				}
			}
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":8,"activeNode":"app:app%20%2F%201","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"app:app%20%2F%201","kind":"app","title":"Notes Board","state":{"runtimeUrl":"http://127.0.0.1:49200"}}]}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runWorkspace(info, []string{"open-app", "workspace / 1", "app / 1", "http://127.0.0.1:49200", "Notes", "Board"})
	})

	if !putSeen {
		t.Fatal("missing workbench save")
	}
	for _, want := range []string{
		"workspace / 1\t8\tapp:app%20%2F%201",
		"app:app%20%2F%201\tapp\tNotes Board",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}

func TestRunWorkspaceWorkbenchNodeLifecycleCommands(t *testing.T) {
	putCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench" && putCount == 0:
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":4,"activeNode":"terminal:terminal_1","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"terminal:terminal_1","kind":"terminal","title":"Shell"},{"id":"task:task_1","kind":"task","title":"Task"}]}`))
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench" && putCount == 1:
			_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":5,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"task:task_1","kind":"task","title":"Task","state":{"source":"task-list"}}]}`))
		case r.Method == http.MethodPut && r.URL.EscapedPath() == "/workspaces/workspace%20%2F%201/workbench":
			content, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read save body: %v", err)
			}
			body := string(content)
			putCount++
			if putCount == 1 {
				for _, want := range []string{`"version":5`, `"activeNode":"node_files"`, `"id":"task:task_1"`} {
					if !strings.Contains(body, want) {
						t.Fatalf("close body = %s, missing %s", body, want)
					}
				}
				if strings.Contains(body, `"terminal:terminal_1"`) {
					t.Fatalf("close body kept closed node: %s", body)
				}
				_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":5,"activeNode":"node_files","nodes":[{"id":"node_files","kind":"files","title":"Files"},{"id":"task:task_1","kind":"task","title":"Task"}]}`))
				return
			}
			if putCount == 2 {
				taskIndex := strings.Index(body, `"id":"task:task_1"`)
				filesIndex := strings.Index(body, `"id":"node_files"`)
				if taskIndex == -1 || filesIndex == -1 || taskIndex > filesIndex {
					t.Fatalf("move body did not put task before files: %s", body)
				}
				for _, want := range []string{`"version":6`, `"activeNode":"node_files"`} {
					if !strings.Contains(body, want) {
						t.Fatalf("move body = %s, missing %s", body, want)
					}
				}
				if !strings.Contains(body, `"state":{"source":"task-list"}`) {
					t.Fatalf("move body lost node state: %s", body)
				}
				_, _ = w.Write([]byte(`{"workspaceId":"workspace / 1","version":6,"activeNode":"node_files","nodes":[{"id":"task:task_1","kind":"task","title":"Task"},{"id":"node_files","kind":"files","title":"Files"}]}`))
				return
			}
			t.Fatalf("unexpected save body %s", body)
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.EscapedPath())
		}
	}))
	defer server.Close()

	info := bootstrap.ListenerInfo{Endpoint: server.URL, Token: "token-value"}
	output := captureStdout(t, func() {
		runWorkspace(info, []string{"close-node", "workspace / 1", "terminal:terminal_1"})
		runWorkspace(info, []string{"move-node", "workspace / 1", "task:task_1", "0"})
	})

	for _, want := range []string{
		"workspace / 1\t5\tnode_files",
		"task:task_1\ttask\tTask",
		"workspace / 1\t6\tnode_files",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output = %q, missing %q", output, want)
		}
	}
}
