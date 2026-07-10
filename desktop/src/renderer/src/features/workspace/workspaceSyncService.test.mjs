import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceStore } from "./workspaceStore.mjs";
import { runWorkspaceSync } from "./workspaceSyncService.mjs";

test("reads planned sync requests and applies results to the workspace store", async () => {
  const store = createWorkspaceStore();
  store.recordDirtyEvent({ topic: "agent.message.changed", workspaceId: "workspace_1", payload: { sessionId: "agent_session_1", version: 3 } });
  store.recordDirtyEvent({ topic: "task.changed", workspaceId: "workspace_1", payload: { taskId: "task_1" } });
  store.recordDirtyEvent({ topic: "app.changed", workspaceId: "workspace_1", payload: { appId: "app_installation_1" } });
  store.recordDirtyEvent({ topic: "app.factory.job.changed", workspaceId: "workspace_1", payload: { jobId: "app_factory_job_1" } });
  store.recordDirtyEvent({ topic: "workspace.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "workbench.changed", workspaceId: "workspace_1", payload: { workspaceId: "workspace_1" } });
  store.recordDirtyEvent({ topic: "file.changed", workspaceId: "workspace_1", payload: { path: "notes/today.md", parentPaths: ["notes"], previewPath: "notes/today.md" } });
  store.recordDirtyEvent({ topic: "terminal.changed", workspaceId: "workspace_1", payload: { sessionId: "terminal_1" } });

  const calls = [];
  const result = await runWorkspaceSync({
    store,
    readJson: async (request) => {
      calls.push(request.path);
      if (request.path === "/agent-sessions/agent_session_1/messages?afterVersion=3") {
        return [{ id: "msg_3", sessionId: "agent_session_1", version: 3, role: "assistant", text: "ready" }];
      }
      if (request.path === "/workspaces/workspace_1/tasks") {
        return [{ id: "task_1", workspaceId: "workspace_1", title: "Plan work", status: "in_progress" }];
      }
      if (request.path === "/workspaces/workspace_1/apps") {
        return [{ id: "app_installation_1", workspaceId: "workspace_1", status: "running", manifest: { appId: "notes", name: "Notes" } }];
      }
      if (request.path === "/workspaces/workspace_1/app-factory/jobs") {
        return [{ id: "app_factory_job_1", workspaceId: "workspace_1", status: "validation_failed", validationError: "manifest file was not found" }];
      }
      if (request.path === "/app-factory/jobs/app_factory_job_1/logs") {
        return [{ id: "app_factory_log_1", jobId: "app_factory_job_1", sequence: 1, level: "error", message: "manifest file was not found" }];
      }
      if (request.path === "/workspaces") {
        return [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }];
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return {
          workspaceId: "workspace_1",
          version: 2,
          activeNode: "node_terminal",
          nodes: [{ id: "node_terminal", kind: "terminal", title: "Terminal" }],
        };
      }
      if (request.path === "/workspaces/workspace_1/files?path=notes") {
        return [{ name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 }];
      }
      if (request.path === "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md") {
        return { path: "notes/today.md", content: "hello notes", bytes: 11, truncated: false };
      }
      if (request.path === "/terminals/terminal_1") {
        return { id: "terminal_1", workspaceId: "workspace_1", columns: 120, rows: 40, status: "running", output: "ok\n" };
      }
      throw new Error(`unexpected request ${request.path}`);
    },
  });

  assert.deepEqual(calls, [
    "/agent-sessions/agent_session_1/messages?afterVersion=3",
    "/workspaces/workspace_1/tasks",
    "/workspaces/workspace_1/apps",
    "/workspaces/workspace_1/app-factory/jobs",
    "/app-factory/jobs/app_factory_job_1/logs",
    "/workspaces",
    "/workspaces/workspace_1/workbench",
    "/workspaces/workspace_1/files?path=notes",
    "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md",
    "/terminals/terminal_1",
  ]);
  assert.deepEqual(result, {
    applied: ["agent-messages:agent_session_1", "workspace-tasks:workspace_1", "workspace-apps:workspace_1", "app-factory-jobs:workspace_1", "app-factory-job-logs:app_factory_job_1", "workspaces", "workbench:workspace_1", "file-entries:workspace_1:notes", "file-preview:workspace_1:notes/today.md", "terminal:terminal_1"],
    failed: [],
  });
  assert.deepEqual(store.getState().pendingSync, []);
  assert.equal(store.getState().agentMessages.agent_session_1[0].text, "ready");
  assert.equal(store.getState().workspaceTasks.workspace_1[0].status, "in_progress");
  assert.equal(store.getState().workspaceApps.workspace_1[0].status, "running");
  assert.equal(store.getState().appFactoryJobs.workspace_1[0].validationError, "manifest file was not found");
  assert.equal(store.getState().appFactoryJobLogs.app_factory_job_1[0].level, "error");
  assert.equal(store.getState().workspaces[0].name, "Core Project");
  assert.equal(store.getState().workbenchSnapshots.workspace_1.activeNode, "node_terminal");
  assert.equal(store.getState().fileEntries.workspace_1.notes[0].name, "today.md");
  assert.equal(store.getState().filePreviews.workspace_1["notes/today.md"].content, "hello notes");
  assert.equal(store.getState().terminalSessions.terminal_1.output, "ok\n");
});

test("keeps failed sync items pending and continues applying later results", async () => {
  const store = createWorkspaceStore();
  store.recordDirtyEvent({ topic: "agent.request.changed", workspaceId: "workspace_1", payload: { sessionId: "agent_session_1" } });
  store.recordDirtyEvent({ topic: "task.run.changed", workspaceId: "workspace_1", payload: { taskId: "task_1", runId: "task_run_1" } });

  const result = await runWorkspaceSync({
    store,
    readJson: async (request) => {
      if (request.key === "agent-requests:agent_session_1") {
        throw new Error("network unavailable");
      }
      if (request.key === "agent-sessions:workspace_1") {
        return [{ id: "agent_session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }];
      }
      if (request.key === "agent-messages:agent_session_1") {
        return [];
      }
      if (request.key === "task-runs:task_1") {
        return [{ id: "task_run_1", taskId: "task_1", workspaceId: "workspace_1", status: "running" }];
      }
      if (request.key === "task-run-logs:task_run_1") {
        return [{ id: "task_run_log_1", runId: "task_run_1", sequence: 1, level: "info", message: "Started" }];
      }
      throw new Error(`unexpected request ${request.key}`);
    },
  });

  assert.deepEqual(result.applied, ["agent-sessions:workspace_1", "agent-messages:agent_session_1", "task-runs:task_1", "task-run-logs:task_run_1"]);
  assert.equal(result.failed.length, 1);
  assert.equal(result.failed[0].key, "agent-requests:agent_session_1");
  assert.equal(result.failed[0].message, "network unavailable");
  assert.deepEqual(store.getState().pendingSync, [
    { key: "agent-requests:agent_session_1", kind: "agent-requests", workspaceId: "workspace_1", sessionId: "agent_session_1" },
  ]);
  assert.equal(store.getState().agentSessions.agent_session_1.status, "waiting");
  assert.equal(store.getState().taskRuns.task_1[0].status, "running");
  assert.equal(store.getState().taskRunLogs.task_run_1[0].message, "Started");
});

test("returns an empty result when no sync work is pending", async () => {
  const store = createWorkspaceStore();
  let readCount = 0;

  const result = await runWorkspaceSync({
    store,
    readJson: async () => {
      readCount += 1;
      return [];
    },
  });

  assert.deepEqual(result, { applied: [], failed: [] });
  assert.equal(readCount, 0);
});
