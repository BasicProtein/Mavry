import assert from "node:assert/strict";
import test from "node:test";

import { createTaskActions } from "./taskActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("loads and mutates workspace tasks", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const actions = createTaskActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      return [
        { id: "task_1", workspaceId: "workspace / 1", title: "Plan", body: "Outline", status: "todo" },
      ];
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/tasks") {
        return { id: "task_2", workspaceId: "workspace / 1", title: "Build", body: "Ship slice", status: "todo" };
      }
      if (request.path === "/tasks/task%20%2F%202/status") {
        return { id: "task / 2", workspaceId: "workspace / 1", title: "Build", body: "Ship slice", status: "in_progress", agentSessionId: "agent_1" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const tasks = await actions.listTasks("workspace / 1");
  const created = await actions.createTask("workspace / 1", { title: "Build", body: "Ship slice" });
  const updated = await actions.updateTaskStatus("task / 2", { workspaceId: "workspace / 1", status: "in_progress", agentSessionId: "agent_1" });

  assert.equal(tasks[0].id, "task_1");
  assert.equal(created.id, "task_2");
  assert.equal(updated.status, "in_progress");
  assert.deepEqual(reads, [
    { path: "/workspaces/workspace%20%2F%201/tasks", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    { path: "/workspaces/workspace%20%2F%201/tasks", method: "POST", body: { title: "Build", body: "Ship slice" } },
    { path: "/tasks/task%20%2F%202/status", method: "POST", body: { status: "in_progress", agentSessionId: "agent_1" } },
  ]);
  assert.deepEqual(
    store.getState().workspaceTasks["workspace / 1"].map((task) => task.id),
    ["task_1", "task_2", "task / 2"],
  );
});

test("loads and mutates task runs and logs", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const actions = createTaskActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/tasks/task%20%2F%201/runs") {
        return [
          { id: "run_1", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "running" },
        ];
      }
      if (request.path === "/task-runs/run%20%2F%201/logs") {
        return [
          { id: "log_1", runId: "run / 1", sequence: 1, level: "info", message: "Started" },
          { id: "log_2", runId: "run / 1", sequence: 2, level: "warn", message: "Needs review" },
        ];
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/tasks/task%20%2F%201/runs") {
        return { id: "run / 1", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "running", summary: "Begin" };
      }
      if (request.path === "/task-runs/run%20%2F%201/logs") {
        return { id: "log_2", runId: "run / 1", sequence: 2, level: "warn", message: "Needs review" };
      }
      if (request.path === "/task-runs/run%20%2F%201/complete") {
        return { id: "run / 1", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "succeeded", summary: "Finished" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const started = await actions.startTaskRun("task / 1", { agentSessionId: "agent_1", summary: "Begin" });
  const runs = await actions.listTaskRuns("task / 1");
  const appended = await actions.appendTaskRunLog("run / 1", { taskId: "task / 1", level: "warn", message: "Needs review" });
  const logs = await actions.listTaskRunLogs("run / 1");
  const completed = await actions.completeTaskRun("run / 1", { taskId: "task / 1", status: "succeeded" });

  assert.equal(started.id, "run / 1");
  assert.equal(runs[0].id, "run_1");
  assert.equal(appended.sequence, 2);
  assert.equal(logs[0].id, "log_1");
  assert.equal(completed.status, "succeeded");
  assert.deepEqual(reads, [
    { path: "/tasks/task%20%2F%201/runs", method: "GET" },
    { path: "/task-runs/run%20%2F%201/logs", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    { path: "/tasks/task%20%2F%201/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Begin" } },
    { path: "/task-runs/run%20%2F%201/logs", method: "POST", body: { level: "warn", message: "Needs review" } },
    { path: "/task-runs/run%20%2F%201/complete", method: "POST", body: { status: "succeeded" } },
  ]);
  assert.deepEqual(
    store.getState().taskRuns["task / 1"].map((run) => `${run.id}:${run.status}`),
    ["run_1:running", "run / 1:succeeded"],
  );
  assert.deepEqual(
    store.getState().taskRunLogs["run / 1"].map((log) => `${log.sequence}:${log.message}`),
    ["1:Started", "2:Needs review"],
  );
});

test("retries failed task runs by closing the failed run and starting a new run", async () => {
  const store = createWorkspaceStore({
    workspaceTasks: {
      workspace_1: [
        { id: "task / 1", workspaceId: "workspace_1", title: "Build", status: "blocked", agentSessionId: "agent_1" },
      ],
    },
    taskRuns: {
      "task / 1": [
        { id: "run / 1", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "failed", summary: "Build" },
      ],
    },
  });
  const writes = [];
  const actions = createTaskActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/task-runs/run%20%2F%201/complete") {
        return { id: "run / 1", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "canceled", summary: "Build" };
      }
      if (request.path === "/tasks/task%20%2F%201/runs") {
        return { id: "run / 2", taskId: "task / 1", workspaceId: "workspace_1", agentSessionId: request.body.agentSessionId, status: "running", summary: request.body.summary };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await actions.retryTaskRun("run / 1");

  assert.equal(result.previousRun.status, "canceled");
  assert.equal(result.run.status, "running");
  assert.deepEqual(writes, [
    { path: "/task-runs/run%20%2F%201/complete", method: "POST", body: { status: "canceled" } },
    { path: "/tasks/task%20%2F%201/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Build" } },
  ]);
  assert.deepEqual(
    store.getState().taskRuns["task / 1"].map((run) => `${run.id}:${run.status}`),
    ["run / 1:canceled", "run / 2:running"],
  );
  assert.equal(store.getState().workspaceTasks.workspace_1[0].status, "in_progress");
});
