import assert from "node:assert/strict";
import test from "node:test";

import { createControlCenterController } from "./controlCenterController.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("loads workspace activity before building the control center projection", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const responses = {
    "/agent-targets": [
      { id: "generic.shell", provider: "generic", target: "shell", status: "available", label: "Shell" },
      { id: "cloud.target", provider: "cloud", target: "remote", status: "setup_required", label: "Cloud" },
    ],
    "/workspaces/workspace%20%2F%201/agent-sessions": [
      { id: "agent_active", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "active" },
      { id: "agent_waiting", workspaceId: "workspace / 1", provider: "cloud", target: "remote", status: "waiting" },
      { id: "agent_running", workspaceId: "workspace / 1", provider: "codex", target: "local", status: "running" },
      { id: "agent_hidden", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "hidden" },
    ],
    "/agent-sessions/agent_active/requests": {
      approvals: [{ id: "approval_1", sessionId: "agent_active", kind: "command", summary: "Run command", status: "pending" }],
      interactive: [],
    },
    "/agent-sessions/agent_waiting/requests": {
      approvals: [],
      interactive: [{ id: "prompt_1", sessionId: "agent_waiting", question: "Continue?", choices: ["yes"], status: "pending" }],
    },
    "/agent-sessions/agent_running/requests": {
      approvals: [],
      interactive: [],
    },
    "/workspaces/workspace%20%2F%201/tasks": [
      { id: "task_blocked", workspaceId: "workspace / 1", title: "Review blocker", status: "blocked", agentSessionId: "agent_waiting" },
      { id: "task_active", workspaceId: "workspace / 1", title: "Build package", status: "in_progress", agentSessionId: "agent_active" },
      { id: "task_done", workspaceId: "workspace / 1", title: "Done", status: "done" },
    ],
    "/tasks/task_blocked/runs": [
      { id: "run_failed", taskId: "task_blocked", workspaceId: "workspace / 1", status: "failed", summary: "Validate" },
    ],
    "/task-runs/run_failed/logs": [
      { id: "log_failed", runId: "run_failed", sequence: 1, level: "error", message: "Validation failed" },
    ],
    "/tasks/task_active/runs": [
      { id: "run_running", taskId: "task_active", workspaceId: "workspace / 1", status: "running", summary: "Build" },
    ],
    "/task-runs/run_running/logs": [
      { id: "log_running", runId: "run_running", sequence: 1, level: "info", message: "Build started" },
    ],
    "/workspaces/workspace%20%2F%201/app-factory/jobs": [
      { id: "job_failed", workspaceId: "workspace / 1", status: "validation_failed", prompt: "Build notes", validationError: "manifest file was not found" },
    ],
  };
  const controller = createControlCenterController({
    store,
    readJson: async (request) => {
      reads.push(request);
      const response = responses[request.path];
      if (response === undefined) {
        throw new Error(`unexpected read: ${request.path}`);
      }
      return response;
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const projection = await controller.load("workspace / 1");

  assert.deepEqual(reads, [
    { path: "/agent-targets", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/tasks", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/app-factory/jobs", method: "GET" },
    { path: "/agent-sessions/agent_active/requests", method: "GET" },
    { path: "/agent-sessions/agent_waiting/requests", method: "GET" },
    { path: "/agent-sessions/agent_running/requests", method: "GET" },
    { path: "/tasks/task_blocked/runs", method: "GET" },
    { path: "/tasks/task_active/runs", method: "GET" },
    { path: "/task-runs/run_failed/logs", method: "GET" },
    { path: "/task-runs/run_running/logs", method: "GET" },
  ]);
  assert.deepEqual(projection.counts, {
    needsInput: 2,
    setupRequired: 1,
    blocked: 3,
    running: 2,
  });
  assert.deepEqual(
    projection.items.map((item) => `${item.type}:${item.id}:${item.severity}`),
    [
      "approval:approval_1:needs_input",
      "interactive:prompt_1:needs_input",
      "agent_target:cloud.target:setup_required",
      "task:task_blocked:blocked",
      "app_factory_job:job_failed:blocked",
      "task_run:run_failed:blocked",
      "task_run:run_running:running",
      "agent:agent_running:running",
    ],
  );
  assert.equal(projection.items.find((item) => item.id === "run_failed").latestLog.message, "Validation failed");
  assert.equal(projection.items.find((item) => item.id === "run_running").latestLog.message, "Build started");
});


test("focuses a pending request by opening the agent message context", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      agent_1: { id: "agent_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "waiting" },
    },
    agentRequests: {
      agent_1: {
        approvals: [{ id: "approval_1", messageId: "assistant_1", sessionId: "agent_1", kind: "command", summary: "Run command", status: "pending" }],
        interactive: [],
      },
    },
    agentMessages: {
      agent_1: [{ id: "assistant_1", version: 7, role: "assistant", text: "Approve command?" }],
    },
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "",
        nodes: [],
      },
    },
  });
  const writes = [];
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:02:20Z", ...request.body };
    },
  });

  const snapshot = await controller.focusItem("workspace_1", "approval_1");

  assert.equal(snapshot.activeNode, "agent-session:agent_1");
  assert.deepEqual(snapshot.nodes[0].state, {
    messageId: "assistant_1",
    version: "7",
  });
  assert.equal(writes[0].path, "/workspaces/workspace_1/workbench");
});

test("resumes a failed agent session from the control center", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    agentSessions: {
      session_failed: {
        id: "session_failed",
        workspaceId: "workspace_1",
        provider: "codex",
        target: "local",
        status: "failed",
        statusReason: "provider exited unexpectedly",
      },
    },
    agentMessages: {
      session_failed: [{ id: "message_1", sessionId: "session_failed", version: 1, role: "assistant", text: "The provider stopped." }],
    },
    agentRequests: {
      session_failed: { approvals: [], interactive: [] },
    },
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "",
        nodes: [],
      },
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/session_failed/messages?afterVersion=1") {
        return [{ id: "message_2", sessionId: "session_failed", version: 2, role: "assistant", text: "Recovered and ready." }];
      }
      if (request.path === "/agent-sessions/session_failed/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/session_failed/resume") {
        return {
          id: "session_failed",
          workspaceId: "workspace_1",
          provider: "codex",
          target: "local",
          status: "active",
        };
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:04:00Z", ...request.body };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.resumeAgentSession("workspace_1", "session_failed");

  assert.equal(result.session.status, "active");
  assert.equal(result.snapshot.activeNode, "agent-session:session_failed");
  assert.deepEqual(result.projection.items, []);
  assert.deepEqual(store.getState().agentMessages.session_failed.map((message) => message.id), ["message_1", "message_2"]);
  assert.deepEqual(writes.map((request) => [request.path, request.method, request.body]), [
    ["/agent-sessions/session_failed/resume", "POST", {}],
    [
      "/workspaces/workspace_1/workbench",
      "PUT",
      {
        version: 2,
        activeNode: "agent-session:session_failed",
        nodes: [{ id: "agent-session:session_failed", kind: "agent", title: "codex / local" }],
      },
    ],
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/session_failed/messages?afterVersion=1", method: "GET" },
    { path: "/agent-sessions/session_failed/requests", method: "GET" },
  ]);
});

test("resolves approval requests from the control center", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "waiting" },
    },
    agentRequests: {
      session_1: {
        approvals: [{ id: "approval_1", messageId: "message_1", sessionId: "session_1", kind: "command", summary: "Run command", status: "pending" }],
        interactive: [],
      },
    },
    agentMessages: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "assistant", text: "Approve command?" }],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [{ id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Continuing." }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" }];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-approvals/approval_1/resolve") {
        return { id: "approval_1", messageId: "message_1", sessionId: "session_1", kind: "command", summary: "Run command", status: request.body.status };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.resolveApproval("workspace_1", "session_1", "approval_1", "approved");

  assert.equal(result.approval.status, "approved");
  assert.equal(result.projection.counts.needsInput, 0);
  assert.deepEqual(result.projection.items, []);
  assert.deepEqual(writes, [
    { path: "/agent-approvals/approval_1/resolve", method: "POST", body: { status: "approved" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/session_1/messages?afterVersion=1", method: "GET" },
    { path: "/workspaces/workspace_1/agent-sessions", method: "GET" },
    { path: "/agent-sessions/session_1/requests", method: "GET" },
  ]);
});

test("answers interactive prompts from the control center", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "waiting" },
    },
    agentRequests: {
      session_1: {
        approvals: [],
        interactive: [{ id: "prompt_1", messageId: "message_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: "pending" }],
      },
    },
    agentMessages: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "assistant", text: "Continue?" }],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [{ id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Continuing." }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" }];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", messageId: "message_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: "answered", answer: request.body.answer };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.answerInteractive("workspace_1", "session_1", "prompt_1", "yes");

  assert.equal(result.prompt.status, "answered");
  assert.equal(result.projection.counts.needsInput, 0);
  assert.deepEqual(result.projection.items, []);
  assert.deepEqual(writes, [
    { path: "/agent-interactive/prompt_1/answer", method: "POST", body: { answer: "yes" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/session_1/messages?afterVersion=1", method: "GET" },
    { path: "/workspaces/workspace_1/agent-sessions", method: "GET" },
    { path: "/agent-sessions/session_1/requests", method: "GET" },
  ]);
});

test("starts a task run and refreshes the control center projection", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    workspaceTasks: {
      workspace_1: [
        { id: "task_1", workspaceId: "workspace_1", title: "Build package", status: "in_progress", agentSessionId: "agent_1" },
      ],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/tasks/task_1/runs") {
        return {
          id: "run_1",
          taskId: "task_1",
          workspaceId: "workspace_1",
          agentSessionId: request.body.agentSessionId,
          status: "running",
          summary: request.body.summary,
        };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.startTaskRun("workspace_1", "task_1", { agentSessionId: "agent_1", summary: "Build package" });

  assert.equal(result.run.id, "run_1");
  assert.equal(result.projection.counts.running, 1);
  assert.deepEqual(result.projection.items.map((item) => `${item.type}:${item.id}:${item.severity}`), ["task_run:run_1:running"]);
  assert.deepEqual(writes, [
    { path: "/tasks/task_1/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Build package" } },
  ]);
});

test("completes a task run and refreshes the control center projection", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    workspaceTasks: {
      workspace_1: [
        { id: "task_1", workspaceId: "workspace_1", title: "Build package", status: "in_progress", agentSessionId: "agent_1" },
      ],
    },
    taskRuns: {
      task_1: [
        { id: "run_1", taskId: "task_1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "running", summary: "Build package" },
      ],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/task-runs/run_1/complete") {
        return {
          id: "run_1",
          taskId: "task_1",
          workspaceId: "workspace_1",
          agentSessionId: "agent_1",
          status: request.body.status,
          summary: "Build package",
        };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.completeTaskRun("workspace_1", "run_1", { taskId: "task_1", status: "succeeded" });

  assert.equal(result.run.status, "succeeded");
  assert.equal(result.projection.counts.running, 0);
  assert.deepEqual(result.projection.items.map((item) => item.id), []);
  assert.deepEqual(writes, [
    { path: "/task-runs/run_1/complete", method: "POST", body: { status: "succeeded" } },
  ]);
});

test("retries a failed task run and refreshes the control center projection", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    workspaceTasks: {
      workspace_1: [
        { id: "task_1", workspaceId: "workspace_1", title: "Build package", status: "blocked", agentSessionId: "agent_1" },
      ],
    },
    taskRuns: {
      task_1: [
        { id: "run_failed", taskId: "task_1", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "failed", summary: "Build package" },
      ],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/task-runs/run_failed/complete") {
        return {
          id: "run_failed",
          taskId: "task_1",
          workspaceId: "workspace_1",
          agentSessionId: "agent_1",
          status: request.body.status,
          summary: "Build package",
        };
      }
      if (request.path === "/tasks/task_1/runs") {
        return {
          id: "run_retry",
          taskId: "task_1",
          workspaceId: "workspace_1",
          agentSessionId: request.body.agentSessionId,
          status: "running",
          summary: request.body.summary,
        };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const result = await controller.retryTaskRun("workspace_1", "run_failed");

  assert.equal(result.previousRun.status, "canceled");
  assert.equal(result.run.id, "run_retry");
  assert.equal(result.projection.counts.blocked, 0);
  assert.equal(result.projection.counts.running, 1);
  assert.deepEqual(
    result.projection.items.map((item) => `${item.type}:${item.id}:${item.severity}`),
    ["task_run:run_retry:running"],
  );
  assert.deepEqual(writes, [
    { path: "/task-runs/run_failed/complete", method: "POST", body: { status: "canceled" } },
    { path: "/tasks/task_1/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Build package" } },
  ]);
});

test("creates and updates tasks from the control center controller", async () => {
  const writes = [];
  const store = createWorkspaceStore();
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/tasks") {
        return {
          id: "task_1",
          workspaceId: "workspace_1",
          title: request.body.title,
          body: request.body.body,
          status: "todo",
        };
      }
      if (request.path === "/tasks/task_1/status") {
        return {
          id: "task_1",
          workspaceId: "workspace_1",
          title: "Review package",
          body: "Check output",
          status: request.body.status,
          agentSessionId: request.body.agentSessionId,
        };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const created = await controller.createTask("workspace_1", { title: "Review package", body: "Check output" });
  assert.equal(created.task.status, "todo");
  assert.deepEqual(created.projection.items, []);

  const updated = await controller.updateTaskStatus("workspace_1", "task_1", { status: "blocked", agentSessionId: "agent_1" });
  assert.equal(updated.task.agentSessionId, "agent_1");
  assert.equal(updated.projection.counts.blocked, 1);
  assert.deepEqual(updated.projection.items.map((item) => `${item.type}:${item.id}:${item.sessionId}`), [
    "task:task_1:agent_1",
  ]);
  assert.deepEqual(writes, [
    { path: "/workspaces/workspace_1/tasks", method: "POST", body: { title: "Review package", body: "Check output" } },
    { path: "/tasks/task_1/status", method: "POST", body: { status: "blocked", agentSessionId: "agent_1" } },
  ]);
});

test("builds a projection from the current workspace state", () => {
  const store = createWorkspaceStore({
    agentTargets: {
      "cloud.target": { id: "cloud.target", provider: "cloud", target: "remote", status: "setup_required", label: "Cloud" },
    },
    agentSessions: {
      agent_1: { id: "agent_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "running" },
      agent_2: { id: "agent_2", workspaceId: "workspace_2", provider: "generic", target: "shell", status: "active" },
      agent_3: { id: "agent_3", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" },
    },
    agentRequests: {
      agent_1: {
        approvals: [{ id: "approval_1", messageId: "assistant_1", sessionId: "agent_1", kind: "command", summary: "Run command", status: "pending" }],
        interactive: [],
      },
      agent_2: {
        approvals: [{ id: "approval_2", sessionId: "agent_2", kind: "command", summary: "Other", status: "pending" }],
        interactive: [],
      },
    },
    agentMessages: {
      agent_1: [{ id: "assistant_1", version: 3, role: "assistant", text: "Please approve command." }],
    },
    workspaceTasks: {
      workspace_1: [{ id: "task_1", workspaceId: "workspace_1", title: "Blocked", status: "blocked" }],
      workspace_2: [{ id: "task_2", workspaceId: "workspace_2", title: "Other", status: "blocked" }],
    },
    taskRuns: {
      task_1: [{ id: "run_1", taskId: "task_1", workspaceId: "workspace_1", status: "running" }],
      task_2: [{ id: "run_2", taskId: "task_2", workspaceId: "workspace_2", status: "running" }],
    },
    appFactoryJobs: {
      workspace_1: [{ id: "job_1", workspaceId: "workspace_1", status: "validation_failed", prompt: "Build notes" }],
      workspace_2: [{ id: "job_2", workspaceId: "workspace_2", status: "validation_failed", prompt: "Other" }],
    },
  });
  const controller = createControlCenterController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const projection = controller.getProjection("workspace_1");

  assert.deepEqual(
    projection.items.map((item) => item.id),
    ["approval_1", "cloud.target", "task_1", "job_1", "run_1", "agent_1"],
  );
  assert.equal(projection.items[0].source.preview, "Please approve command.");
});
