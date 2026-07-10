import assert from "node:assert/strict";
import test from "node:test";

import { buildWorkspaceSyncRequests } from "./workspaceSyncPlanner.mjs";

test("plans HTTP reads for pending workspace sync items", () => {
  const requests = buildWorkspaceSyncRequests([
    { key: "agent-sessions:workspace_1", kind: "agent-sessions", workspaceId: "workspace_1" },
    { key: "workspaces", kind: "workspaces", workspaceId: "workspace_1" },
    { key: "agent-messages:agent_session_1", kind: "agent-messages", sessionId: "agent_session_1", afterVersion: 7 },
    { key: "agent-requests:agent_session_1", kind: "agent-requests", sessionId: "agent_session_1" },
    { key: "workspace-tasks:workspace_1", kind: "workspace-tasks", workspaceId: "workspace_1" },
    { key: "task-runs:task_1", kind: "task-runs", taskId: "task_1" },
    { key: "task-run-logs:task_run_1", kind: "task-run-logs", runId: "task_run_1" },
    { key: "app-factory-jobs:workspace_1", kind: "app-factory-jobs", workspaceId: "workspace_1" },
    { key: "app-factory-job-logs:app_factory_job_1", kind: "app-factory-job-logs", jobId: "app_factory_job_1" },
    { key: "workspace-apps:workspace_1", kind: "workspace-apps", workspaceId: "workspace_1" },
    { key: "workbench:workspace_1", kind: "workbench", workspaceId: "workspace_1" },
    { key: "file-entries:workspace_1:notes", kind: "file-entries", workspaceId: "workspace_1", path: "notes" },
    { key: "file-preview:workspace_1:notes/today.md", kind: "file-preview", workspaceId: "workspace_1", path: "notes/today.md" },
    { key: "terminal:terminal_1", kind: "terminal", workspaceId: "workspace_1", sessionId: "terminal_1" },
  ]);

  assert.deepEqual(requests, [
    {
      key: "agent-sessions:workspace_1",
      method: "GET",
      path: "/workspaces/workspace_1/agent-sessions",
      syncItem: { key: "agent-sessions:workspace_1", kind: "agent-sessions", workspaceId: "workspace_1" },
    },
    {
      key: "workspaces",
      method: "GET",
      path: "/workspaces",
      syncItem: { key: "workspaces", kind: "workspaces", workspaceId: "workspace_1" },
    },
    {
      key: "agent-messages:agent_session_1",
      method: "GET",
      path: "/agent-sessions/agent_session_1/messages?afterVersion=7",
      syncItem: { key: "agent-messages:agent_session_1", kind: "agent-messages", sessionId: "agent_session_1", afterVersion: 7 },
    },
    {
      key: "agent-requests:agent_session_1",
      method: "GET",
      path: "/agent-sessions/agent_session_1/requests",
      syncItem: { key: "agent-requests:agent_session_1", kind: "agent-requests", sessionId: "agent_session_1" },
    },
    {
      key: "workspace-tasks:workspace_1",
      method: "GET",
      path: "/workspaces/workspace_1/tasks",
      syncItem: { key: "workspace-tasks:workspace_1", kind: "workspace-tasks", workspaceId: "workspace_1" },
    },
    {
      key: "task-runs:task_1",
      method: "GET",
      path: "/tasks/task_1/runs",
      syncItem: { key: "task-runs:task_1", kind: "task-runs", taskId: "task_1" },
    },
    {
      key: "task-run-logs:task_run_1",
      method: "GET",
      path: "/task-runs/task_run_1/logs",
      syncItem: { key: "task-run-logs:task_run_1", kind: "task-run-logs", runId: "task_run_1" },
    },
    {
      key: "app-factory-jobs:workspace_1",
      method: "GET",
      path: "/workspaces/workspace_1/app-factory/jobs",
      syncItem: { key: "app-factory-jobs:workspace_1", kind: "app-factory-jobs", workspaceId: "workspace_1" },
    },
    {
      key: "app-factory-job-logs:app_factory_job_1",
      method: "GET",
      path: "/app-factory/jobs/app_factory_job_1/logs",
      syncItem: { key: "app-factory-job-logs:app_factory_job_1", kind: "app-factory-job-logs", jobId: "app_factory_job_1" },
    },
    {
      key: "workspace-apps:workspace_1",
      method: "GET",
      path: "/workspaces/workspace_1/apps",
      syncItem: { key: "workspace-apps:workspace_1", kind: "workspace-apps", workspaceId: "workspace_1" },
    },
    {
      key: "workbench:workspace_1",
      method: "GET",
      path: "/workspaces/workspace_1/workbench",
      syncItem: { key: "workbench:workspace_1", kind: "workbench", workspaceId: "workspace_1" },
    },
    {
      key: "file-entries:workspace_1:notes",
      method: "GET",
      path: "/workspaces/workspace_1/files?path=notes",
      syncItem: { key: "file-entries:workspace_1:notes", kind: "file-entries", workspaceId: "workspace_1", path: "notes" },
    },
    {
      key: "file-preview:workspace_1:notes/today.md",
      method: "GET",
      path: "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md",
      syncItem: { key: "file-preview:workspace_1:notes/today.md", kind: "file-preview", workspaceId: "workspace_1", path: "notes/today.md" },
    },
    {
      key: "terminal:terminal_1",
      method: "GET",
      path: "/terminals/terminal_1",
      syncItem: { key: "terminal:terminal_1", kind: "terminal", workspaceId: "workspace_1", sessionId: "terminal_1" },
    },
  ]);
});

test("encodes path and query values in planned sync requests", () => {
  const requests = buildWorkspaceSyncRequests([
    { key: "agent-sessions:workspace / 1", kind: "agent-sessions", workspaceId: "workspace / 1" },
    { key: "agent-messages:session / 1", kind: "agent-messages", sessionId: "session / 1", afterVersion: "12" },
    { key: "workbench:workspace / 1", kind: "workbench", workspaceId: "workspace / 1" },
    { key: "file-entries:workspace / 1:notes / today", kind: "file-entries", workspaceId: "workspace / 1", path: "notes / today" },
    { key: "file-preview:workspace / 1:notes/today.md", kind: "file-preview", workspaceId: "workspace / 1", path: "notes/today.md" },
    { key: "app-factory-job-logs:job / 1", kind: "app-factory-job-logs", jobId: "job / 1" },
    { key: "terminal:terminal / 1", kind: "terminal", workspaceId: "workspace / 1", sessionId: "terminal / 1" },
  ]);

  assert.equal(requests[0].path, "/workspaces/workspace%20%2F%201/agent-sessions");
  assert.equal(requests[1].path, "/agent-sessions/session%20%2F%201/messages?afterVersion=12");
  assert.equal(requests[2].path, "/workspaces/workspace%20%2F%201/workbench");
  assert.equal(requests[3].path, "/workspaces/workspace%20%2F%201/files?path=notes%20%2F%20today");
  assert.equal(requests[4].path, "/workspaces/workspace%20%2F%201/files/preview?path=notes%2Ftoday.md");
  assert.equal(requests[5].path, "/app-factory/jobs/job%20%2F%201/logs");
  assert.equal(requests[6].path, "/terminals/terminal%20%2F%201");
});

test("uses a zero cursor for invalid message versions", () => {
  const requests = buildWorkspaceSyncRequests([
    { key: "agent-messages:agent_session_1", kind: "agent-messages", sessionId: "agent_session_1", afterVersion: "latest" },
  ]);

  assert.equal(requests[0].path, "/agent-sessions/agent_session_1/messages?afterVersion=0");
});

test("skips sync items that cannot produce a durable read", () => {
  const requests = buildWorkspaceSyncRequests([
    { key: "missing-workspace", kind: "workspace-tasks" },
    { key: "missing-factory-workspace", kind: "app-factory-jobs" },
    { key: "missing-factory-job", kind: "app-factory-job-logs" },
    { key: "missing-app-workspace", kind: "workspace-apps" },
    { key: "missing-workbench-workspace", kind: "workbench" },
    { key: "missing-file-entries-workspace", kind: "file-entries", path: "notes" },
    { key: "missing-file-entries-path", kind: "file-entries", workspaceId: "workspace_1" },
    { key: "missing-file-preview-workspace", kind: "file-preview", path: "notes/today.md" },
    { key: "missing-file-preview-path", kind: "file-preview", workspaceId: "workspace_1" },
    { key: "missing-terminal-session", kind: "terminal", workspaceId: "workspace_1" },
    { key: "all-workspaces", kind: "workspaces" },
    { key: "missing-session", kind: "agent-messages", afterVersion: 2 },
    { key: "unknown", kind: "workspace-summary", workspaceId: "workspace_1" },
  ]);

  assert.deepEqual(requests, [
    {
      key: "all-workspaces",
      method: "GET",
      path: "/workspaces",
      syncItem: { key: "all-workspaces", kind: "workspaces" },
    },
  ]);
});
