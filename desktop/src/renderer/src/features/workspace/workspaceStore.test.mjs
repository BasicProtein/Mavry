import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceStore } from "./workspaceStore.mjs";

test("tracks selected workspace without reading desktop globals", () => {
  const store = createWorkspaceStore();

  assert.equal(store.getState().activeWorkspaceId, null);

  store.setActiveWorkspace("workspace_1");

  assert.equal(store.getState().activeWorkspaceId, "workspace_1");
});

test("stores workspace list and active workbench snapshot", () => {
  const store = createWorkspaceStore();

  store.replaceWorkspaces([
    { id: "workspace_1", name: "Core Project", root: "E:/Project" },
    { id: "workspace_2", name: "Sandbox", root: "E:/Sandbox" },
  ]);
  store.setWorkbenchSnapshot({
    workspaceId: "workspace_1",
    version: 1,
    activeNode: "node_files",
    nodes: [{ id: "node_files", kind: "files", title: "Files" }],
  });

  const state = store.getState();
  assert.equal(state.workspaces.length, 2);
  assert.equal(state.workbenchSnapshots.workspace_1.activeNode, "node_files");
});

test("stores file entries and previews by workspace", () => {
  const store = createWorkspaceStore();

  store.setFileEntries("workspace_1", "", [
    { name: "README.md", path: "README.md", kind: "file", bytes: 12 },
  ]);
  store.setFilePreview("workspace_1", {
    path: "README.md",
    content: "hello",
    bytes: 5,
    truncated: false,
  });

  const state = store.getState();
  assert.equal(state.fileEntries.workspace_1[""][0].name, "README.md");
  assert.equal(state.filePreviews.workspace_1["README.md"].content, "hello");
});

test("tracks business event connection state", () => {
  const store = createWorkspaceStore();

  store.setEventConnection("connected");
  store.recordEventTopic("workspace.changed");

  const state = store.getState();
  assert.equal(state.eventConnection, "connected");
  assert.equal(state.lastEventTopic, "workspace.changed");
});

test("records dirty events as pending sync items", () => {
  const store = createWorkspaceStore();

  store.recordDirtyEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "agent_session_1", version: 4 },
  });
  store.recordDirtyEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "agent_session_1", version: 5 },
  });
  store.recordDirtyEvent({
    topic: "task.changed",
    workspaceId: "workspace_1",
    payload: { taskId: "task_1" },
  });
  store.recordDirtyEvent({
    topic: "task.run.changed",
    workspaceId: "workspace_1",
    payload: { taskId: "task_1", runId: "task_run_1" },
  });
  store.recordDirtyEvent({
    topic: "app.factory.job.changed",
    workspaceId: "workspace_1",
    payload: { jobId: "app_factory_job_1" },
  });
  store.recordDirtyEvent({
    topic: "app.changed",
    workspaceId: "workspace_1",
    payload: { appId: "app_installation_1" },
  });
  store.recordDirtyEvent({
    topic: "workspace.changed",
    workspaceId: "workspace_1",
    payload: { workspaceId: "workspace_1" },
  });
  store.recordDirtyEvent({
    topic: "workbench.changed",
    workspaceId: "workspace_1",
    payload: { workspaceId: "workspace_1" },
  });
  store.recordDirtyEvent({
    topic: "file.changed",
    workspaceId: "workspace_1",
    payload: { path: "notes/today.md", parentPaths: ["notes"], previewPath: "notes/today.md" },
  });
  store.recordDirtyEvent({
    topic: "terminal.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "terminal_1" },
  });

  assert.deepEqual(store.getState().pendingSync, [
    { key: "agent-messages:agent_session_1", kind: "agent-messages", workspaceId: "workspace_1", sessionId: "agent_session_1", afterVersion: 5 },
    { key: "workspace-tasks:workspace_1", kind: "workspace-tasks", workspaceId: "workspace_1" },
    { key: "task-runs:task_1", kind: "task-runs", workspaceId: "workspace_1", taskId: "task_1" },
    { key: "task-run-logs:task_run_1", kind: "task-run-logs", workspaceId: "workspace_1", taskId: "task_1", runId: "task_run_1" },
    { key: "app-factory-jobs:workspace_1", kind: "app-factory-jobs", workspaceId: "workspace_1" },
    { key: "app-factory-job-logs:app_factory_job_1", kind: "app-factory-job-logs", workspaceId: "workspace_1", jobId: "app_factory_job_1" },
    { key: "workspace-apps:workspace_1", kind: "workspace-apps", workspaceId: "workspace_1" },
    { key: "workspaces", kind: "workspaces", workspaceId: "workspace_1" },
    { key: "workbench:workspace_1", kind: "workbench", workspaceId: "workspace_1" },
    { key: "file-entries:workspace_1:notes", kind: "file-entries", workspaceId: "workspace_1", path: "notes" },
    { key: "file-preview:workspace_1:notes/today.md", kind: "file-preview", workspaceId: "workspace_1", path: "notes/today.md" },
    { key: "terminal:terminal_1", kind: "terminal", workspaceId: "workspace_1", sessionId: "terminal_1" },
  ]);
});

test("records agent request changes as a full session refresh", () => {
  const store = createWorkspaceStore();

  store.recordDirtyEvent({
    topic: "agent.request.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "agent_session_1" },
  });

  assert.deepEqual(store.getState().pendingSync, [
    { key: "agent-requests:agent_session_1", kind: "agent-requests", workspaceId: "workspace_1", sessionId: "agent_session_1" },
    { key: "agent-sessions:workspace_1", kind: "agent-sessions", workspaceId: "workspace_1" },
    { key: "agent-messages:agent_session_1", kind: "agent-messages", workspaceId: "workspace_1", sessionId: "agent_session_1", afterVersion: 0 },
  ]);
});

test("clears processed pending sync items", () => {
  const store = createWorkspaceStore();

  store.recordDirtyEvent({ topic: "task.changed", workspaceId: "workspace_1", payload: { taskId: "task_1" } });
  store.recordDirtyEvent({ topic: "task.run.changed", workspaceId: "workspace_1", payload: { taskId: "task_1", runId: "task_run_1" } });
  store.recordDirtyEvent({ topic: "app.factory.job.changed", workspaceId: "workspace_1", payload: { jobId: "app_factory_job_1" } });
  store.recordDirtyEvent({ topic: "app.changed", workspaceId: "workspace_1", payload: { appId: "app_installation_1" } });
  store.recordDirtyEvent({ topic: "workspace.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "workbench.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "file.changed", workspaceId: "workspace_1", payload: { path: "notes/today.md", parentPaths: ["notes"], previewPath: "notes/today.md" } });
  store.recordDirtyEvent({ topic: "terminal.changed", workspaceId: "workspace_1", payload: { sessionId: "terminal_1" } });

  store.clearPendingSync(["workspace-tasks:workspace_1", "task-run-logs:task_run_1", "workspace-apps:workspace_1", "workspaces", "workbench:workspace_1", "file-entries:workspace_1:notes", "terminal:terminal_1"]);

  assert.deepEqual(store.getState().pendingSync, [
    { key: "task-runs:task_1", kind: "task-runs", workspaceId: "workspace_1", taskId: "task_1" },
    { key: "app-factory-jobs:workspace_1", kind: "app-factory-jobs", workspaceId: "workspace_1" },
    { key: "app-factory-job-logs:app_factory_job_1", kind: "app-factory-job-logs", workspaceId: "workspace_1", jobId: "app_factory_job_1" },
    { key: "file-preview:workspace_1:notes/today.md", kind: "file-preview", workspaceId: "workspace_1", path: "notes/today.md" },
  ]);
});

test("applies sync result data and clears the processed item", () => {
  const store = createWorkspaceStore();

  store.setAgentMessages("agent_session_1", [
    { id: "msg_1", sessionId: "agent_session_1", version: 1, role: "user", text: "hello" },
  ]);
  store.recordDirtyEvent({ topic: "agent.session.changed", workspaceId: "workspace_1", payload: {} });
  store.recordDirtyEvent({ topic: "agent.message.changed", workspaceId: "workspace_1", payload: { sessionId: "agent_session_1", version: 2 } });
  store.recordDirtyEvent({ topic: "agent.request.changed", workspaceId: "workspace_1", payload: { sessionId: "agent_session_1" } });
  store.recordDirtyEvent({ topic: "task.changed", workspaceId: "workspace_1", payload: { taskId: "task_1" } });
  store.recordDirtyEvent({ topic: "task.run.changed", workspaceId: "workspace_1", payload: { taskId: "task_1", runId: "task_run_1" } });
  store.recordDirtyEvent({ topic: "app.factory.job.changed", workspaceId: "workspace_1", payload: { jobId: "app_factory_job_1" } });
  store.recordDirtyEvent({ topic: "app.changed", workspaceId: "workspace_1", payload: { appId: "app_installation_1" } });
  store.recordDirtyEvent({ topic: "workspace.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "workbench.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "file.changed", workspaceId: "workspace_1", payload: { path: "notes/today.md", parentPaths: ["notes"], previewPath: "notes/today.md" } });
  store.recordDirtyEvent({ topic: "terminal.changed", workspaceId: "workspace_1", payload: { sessionId: "terminal_1" } });

  const pendingByKey = new Map(store.getState().pendingSync.map((item) => [item.key, item]));
  store.applySyncResult(pendingByKey.get("agent-sessions:workspace_1"), [
    { id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" },
  ]);
  store.applySyncResult(pendingByKey.get("agent-messages:agent_session_1"), [
    { id: "msg_2", sessionId: "agent_session_1", version: 2, role: "assistant", text: "ready" },
  ]);
  store.applySyncResult(pendingByKey.get("agent-requests:agent_session_1"), {
    approvals: [{ id: "approval_1", sessionId: "agent_session_1", status: "pending" }],
    interactive: [{ id: "prompt_1", sessionId: "agent_session_1", status: "pending" }],
  });
  store.applySyncResult(pendingByKey.get("workspace-tasks:workspace_1"), [
    { id: "task_1", workspaceId: "workspace_1", title: "Plan work", status: "in_progress" },
  ]);
  store.applySyncResult(pendingByKey.get("task-runs:task_1"), [
    { id: "task_run_1", taskId: "task_1", workspaceId: "workspace_1", status: "running", agentSessionId: "agent_session_1" },
  ]);
  store.applySyncResult(pendingByKey.get("task-run-logs:task_run_1"), [
    { id: "task_run_log_1", runId: "task_run_1", sequence: 1, level: "info", message: "Started" },
  ]);
  store.applySyncResult(pendingByKey.get("app-factory-jobs:workspace_1"), [
    { id: "app_factory_job_1", workspaceId: "workspace_1", status: "validation_failed", validationError: "manifest file was not found" },
  ]);
  store.applySyncResult(pendingByKey.get("app-factory-job-logs:app_factory_job_1"), [
    { id: "app_factory_log_1", jobId: "app_factory_job_1", sequence: 1, level: "info", message: "Draft created" },
  ]);
  store.applySyncResult(pendingByKey.get("workspace-apps:workspace_1"), [
    { id: "app_installation_1", workspaceId: "workspace_1", status: "running", manifest: { appId: "notes", name: "Notes" } },
  ]);
  store.applySyncResult(pendingByKey.get("workspaces"), [
    { id: "workspace_1", name: "Core Project", root: "E:/Project" },
  ]);
  store.applySyncResult(pendingByKey.get("workbench:workspace_1"), {
    workspaceId: "workspace_1",
    version: 2,
    activeNode: "node_terminal",
    nodes: [{ id: "node_terminal", kind: "terminal", title: "Terminal" }],
  });
  store.applySyncResult(pendingByKey.get("file-entries:workspace_1:notes"), [
    { name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 },
  ]);
  store.applySyncResult(pendingByKey.get("file-preview:workspace_1:notes/today.md"), {
    path: "notes/today.md",
    content: "hello notes",
    bytes: 11,
    truncated: false,
  });
  store.applySyncResult(pendingByKey.get("terminal:terminal_1"), {
    id: "terminal_1",
    workspaceId: "workspace_1",
    columns: 120,
    rows: 40,
    status: "running",
    output: "ok\n",
  });

  const state = store.getState();
  assert.deepEqual(state.pendingSync, []);
  assert.equal(state.agentSessions.agent_session_1.status, "active");
  assert.deepEqual(
    state.agentMessages.agent_session_1.map((message) => message.id),
    ["msg_1", "msg_2"],
  );
  assert.equal(state.agentRequests.agent_session_1.approvals[0].id, "approval_1");
  assert.equal(state.workspaceTasks.workspace_1[0].status, "in_progress");
  assert.equal(state.taskRuns.task_1[0].status, "running");
  assert.equal(state.taskRunLogs.task_run_1[0].message, "Started");
  assert.equal(state.appFactoryJobs.workspace_1[0].status, "validation_failed");
  assert.equal(state.appFactoryJobLogs.app_factory_job_1[0].message, "Draft created");
  assert.equal(state.workspaceApps.workspace_1[0].status, "running");
  assert.equal(state.workspaces[0].name, "Core Project");
  assert.equal(state.workbenchSnapshots.workspace_1.activeNode, "node_terminal");
  assert.equal(state.fileEntries.workspace_1.notes[0].name, "today.md");
  assert.equal(state.filePreviews.workspace_1["notes/today.md"].content, "hello notes");
  assert.equal(state.terminalSessions.terminal_1.output, "ok\n");
});

test("keeps other workspace sessions when applying a session sync result", () => {
  const store = createWorkspaceStore();

  store.setAgentSession({ id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" });
  store.setAgentSession({ id: "agent_session_2", workspaceId: "workspace_2", provider: "claude", target: "local", status: "active" });
  store.recordDirtyEvent({ topic: "agent.session.changed", workspaceId: "workspace_1", payload: {} });

  const syncItem = store.getState().pendingSync[0];
  store.applySyncResult(syncItem, [
    { id: "agent_session_3", workspaceId: "workspace_1", provider: "codex", target: "cloud", status: "active" },
  ]);

  const sessions = store.getState().agentSessions;
  assert.equal(sessions.agent_session_1, undefined);
  assert.equal(sessions.agent_session_2.provider, "claude");
  assert.equal(sessions.agent_session_3.target, "cloud");
});

test("stores terminal sessions by id", () => {
  const store = createWorkspaceStore();

  store.setTerminalSession({
    id: "terminal_1",
    workspaceId: "workspace_1",
    columns: 120,
    rows: 40,
    status: "running",
  });

  const state = store.getState();
  assert.equal(state.terminalSessions.terminal_1.columns, 120);
  assert.equal(state.terminalSessions.terminal_1.status, "running");
});

test("stores agent sessions and messages by id", () => {
  const store = createWorkspaceStore();

  store.setAgentSession({
    id: "agent_session_1",
    workspaceId: "workspace_1",
    provider: "codex",
    target: "local",
    status: "active",
  });
  store.setAgentMessages("agent_session_1", [
    { id: "msg_1", sessionId: "agent_session_1", version: 1, role: "user", text: "hello" },
  ]);

  const state = store.getState();
  assert.equal(state.agentSessions.agent_session_1.status, "active");
  assert.equal(state.agentMessages.agent_session_1[0].text, "hello");
});

test("merges agent message increments by version", () => {
  const store = createWorkspaceStore();

  store.setAgentMessages("agent_session_1", [
    { id: "msg_1", sessionId: "agent_session_1", version: 1, role: "user", text: "hello" },
    { id: "msg_2", sessionId: "agent_session_1", version: 2, role: "assistant", text: "queued" },
  ]);
  store.mergeAgentMessages("agent_session_1", [
    {
      id: "msg_2",
      sessionId: "agent_session_1",
      version: 3,
      role: "assistant",
      text: "queued",
      toolCalls: [{ id: "tool_1", messageId: "msg_2", name: "write_file", status: "completed" }],
    },
  ]);

  const messages = store.getState().agentMessages.agent_session_1;
  assert.deepEqual(
    messages.map((message) => [message.id, message.version]),
    [
      ["msg_1", 1],
      ["msg_2", 3],
    ],
  );
  assert.equal(messages[1].toolCalls[0].name, "write_file");
});

test("stores agent provider targets by id", () => {
  const store = createWorkspaceStore();

  store.setAgentTargets([
    { id: "codex.local", provider: "codex", target: "local", status: "available", label: "Codex CLI" },
    { id: "claude.local", provider: "claude", target: "local", status: "setup_required", label: "Claude CLI" },
  ]);

  const state = store.getState();
  assert.equal(state.agentTargets["codex.local"].status, "available");
  assert.equal(state.agentTargets["claude.local"].label, "Claude CLI");
});

test("stores workspace tasks by workspace id", () => {
  const store = createWorkspaceStore();

  store.setWorkspaceTasks("workspace_1", [
    { id: "task_1", workspaceId: "workspace_1", title: "Plan work", status: "todo" },
    { id: "task_2", workspaceId: "workspace_1", title: "Review blocker", status: "blocked" },
  ]);

  const state = store.getState();
  assert.equal(state.workspaceTasks.workspace_1.length, 2);
  assert.equal(state.workspaceTasks.workspace_1[1].status, "blocked");
});

test("stores task runs and run logs by id", () => {
  const store = createWorkspaceStore();

  store.setTaskRuns("task_1", [
    { id: "task_run_1", taskId: "task_1", workspaceId: "workspace_1", status: "running", agentSessionId: "agent_session_1" },
  ]);
  store.setTaskRunLogs("task_run_1", [
    { id: "task_run_log_1", runId: "task_run_1", sequence: 1, level: "info", message: "Started" },
  ]);

  const state = store.getState();
  assert.equal(state.taskRuns.task_1[0].status, "running");
  assert.equal(state.taskRunLogs.task_run_1[0].message, "Started");
});

test("stores workspace app installations by workspace id", () => {
  const store = createWorkspaceStore();

  store.setWorkspaceApps("workspace_1", [
    { id: "app_1", workspaceId: "workspace_1", status: "running", manifest: { appId: "notes", name: "Notes" } },
    { id: "app_2", workspaceId: "workspace_1", status: "stopped", manifest: { appId: "board", name: "Board" } },
  ]);

  const state = store.getState();
  assert.equal(state.workspaceApps.workspace_1.length, 2);
  assert.equal(state.workspaceApps.workspace_1[0].manifest.name, "Notes");
});

test("stores app logs by installation id", () => {
  const store = createWorkspaceStore();

  store.setAppLogs("app_1", {
    appId: "app_1",
    stdout: "ready\nserved request\n",
    stderr: "warning\n",
    stdoutPath: "E:/Apps/logs/stdout.log",
    stderrPath: "E:/Apps/logs/stderr.log",
  });

  const logs = store.getState().appLogs.app_1;
  assert.equal(logs.stdout, "ready\nserved request\n");
  assert.equal(logs.stderr, "warning\n");
  assert.equal(logs.stdoutPath, "E:/Apps/logs/stdout.log");
});

test("stores app factory jobs by workspace id", () => {
  const store = createWorkspaceStore();

  store.setAppFactoryJobs("workspace_1", [
    { id: "app_factory_job_1", workspaceId: "workspace_1", status: "drafting", prompt: "Build notes" },
    { id: "app_factory_job_2", workspaceId: "workspace_1", status: "validation_failed", validationError: "manifest file was not found" },
  ]);

  const state = store.getState();
  assert.equal(state.appFactoryJobs.workspace_1.length, 2);
  assert.equal(state.appFactoryJobs.workspace_1[1].validationError, "manifest file was not found");
});

test("stores app factory job logs by job id", () => {
  const store = createWorkspaceStore();

  store.setAppFactoryJobLogs("app_factory_job_1", [
    { id: "app_factory_log_1", jobId: "app_factory_job_1", sequence: 1, level: "info", message: "Draft created" },
    { id: "app_factory_log_2", jobId: "app_factory_job_1", sequence: 2, level: "error", message: "manifest file was not found" },
  ]);

  const state = store.getState();
  assert.equal(state.appFactoryJobLogs.app_factory_job_1.length, 2);
  assert.equal(state.appFactoryJobLogs.app_factory_job_1[1].level, "error");
});
