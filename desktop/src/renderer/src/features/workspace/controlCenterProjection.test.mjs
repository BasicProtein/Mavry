import assert from "node:assert/strict";
import test from "node:test";

import { buildControlCenterProjection } from "./controlCenterProjection.mjs";

test("projects pending requests, active sessions, and blocked tasks", () => {
  const projection = buildControlCenterProjection({
    agentTargets: {
      "codex.local": { id: "codex.local", provider: "codex", target: "local", status: "available", label: "Codex CLI" },
      "claude.local": { id: "claude.local", provider: "claude", target: "local", status: "setup_required", label: "Claude CLI" },
    },
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", status: "pending", summary: "Run command", kind: "command" }],
        interactive: [{ id: "interactive_1", status: "pending", question: "Continue?", choices: ["Yes"] }],
      },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "running" },
      agent_session_2: { id: "agent_session_2", workspaceId: "workspace_1", provider: "claude", target: "sonnet", status: "canceled" },
      agent_session_3: { id: "agent_session_3", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
    },
    tasks: [
      { id: "task_1", title: "Blocked task", status: "blocked", agentSessionId: "agent_session_1" },
      { id: "task_2", title: "Finished task", status: "done" },
    ],
    taskRuns: [
      { id: "task_run_1", taskId: "task_3", workspaceId: "workspace_1", status: "running", agentSessionId: "agent_session_1", summary: "Build package" },
      { id: "task_run_2", taskId: "task_4", workspaceId: "workspace_1", status: "failed", agentSessionId: "agent_session_2", summary: "Validate package" },
      { id: "task_run_3", taskId: "task_5", workspaceId: "workspace_1", status: "succeeded", agentSessionId: "agent_session_2" },
    ],
  });

  assert.deepEqual(
    projection.items.map((item) => ({ type: item.type, id: item.id, severity: item.severity, actions: item.actions ?? [] })),
    [
      { type: "approval", id: "approval_1", severity: "needs_input", actions: [{ id: "approve", approvalId: "approval_1", sessionId: "agent_session_1", status: "approved", disabled: false }, { id: "deny", approvalId: "approval_1", sessionId: "agent_session_1", status: "denied", disabled: false }] },
      { type: "interactive", id: "interactive_1", severity: "needs_input", actions: [{ id: "answer", promptId: "interactive_1", sessionId: "agent_session_1", choices: ["Yes"], disabled: false }] },
      { type: "agent_target", id: "claude.local", severity: "setup_required", actions: [] },
      { type: "task", id: "task_1", severity: "blocked", actions: [{ id: "open-task", taskId: "task_1", disabled: false }] },
      { type: "task_run", id: "task_run_2", severity: "blocked", actions: [{ id: "read-task-run-logs", runId: "task_run_2", taskId: "task_4", disabled: false }, { id: "retry-task-run", runId: "task_run_2", taskId: "task_4", disabled: false }] },
      { type: "task_run", id: "task_run_1", severity: "running", actions: [{ id: "read-task-run-logs", runId: "task_run_1", taskId: "task_3", disabled: false }] },
      { type: "agent", id: "agent_session_1", severity: "running", actions: [] },
    ],
  );
  assert.equal(projection.counts.needsInput, 2);
  assert.equal(projection.counts.setupRequired, 1);
  assert.equal(projection.counts.blocked, 2);
  assert.equal(projection.counts.running, 2);
});

test("groups attention items into renderer summaries", () => {
  const projection = buildControlCenterProjection({
    agentTargets: {
      "claude.local": { id: "claude.local", provider: "claude", target: "local", status: "setup_required", label: "Claude CLI" },
    },
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", status: "pending", summary: "Run command", kind: "command" }],
        interactive: [{ id: "interactive_1", status: "pending", question: "Choose path", choices: ["src"] }],
      },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "running" },
      agent_session_2: { id: "agent_session_2", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" },
    },
    tasks: [
      { id: "task_1", title: "Blocked task", status: "blocked", agentSessionId: "agent_session_1" },
    ],
    taskRuns: [
      { id: "task_run_1", taskId: "task_2", workspaceId: "workspace_1", status: "running", agentSessionId: "agent_session_1", summary: "Build package" },
      { id: "task_run_2", taskId: "task_3", workspaceId: "workspace_1", status: "failed", agentSessionId: "agent_session_2", summary: "Validate package" },
    ],
    appFactoryJobs: [
      { id: "job_1", workspaceId: "workspace_1", prompt: "Build app", status: "validation_failed", validationError: "missing manifest" },
    ],
  });

  assert.deepEqual(projection.groups.map((group) => [group.id, group.count, group.itemIds]), [
    ["needs_input", 2, ["approval_1", "interactive_1"]],
    ["blocked", 3, ["task_1", "job_1", "task_run_2"]],
    ["running", 2, ["task_run_1", "agent_session_1"]],
    ["setup_required", 1, ["claude.local"]],
  ]);
  assert.deepEqual(projection.sessionSummaries, [
    {
      sessionId: "agent_session_1",
      title: "codex / local",
      status: "running",
      pendingRequests: 2,
      blockedItems: 1,
      runningItems: 2,
    },
    {
      sessionId: "agent_session_2",
      title: "generic / shell",
      status: "waiting",
      pendingRequests: 0,
      blockedItems: 1,
      runningItems: 0,
    },
  ]);
});


test("includes the latest task run log on task run items", () => {
  const projection = buildControlCenterProjection({
    taskRuns: [
      { id: "run_1", taskId: "task_1", workspaceId: "workspace_1", status: "failed", agentSessionId: "agent_1", summary: "Validate package" },
    ],
    taskRunLogs: {
      run_1: [
        { id: "log_1", runId: "run_1", sequence: 1, level: "info", message: "Started validation" },
        { id: "log_2", runId: "run_1", sequence: 2, level: "error", message: "Manifest file is missing" },
      ],
    },
  });

  assert.deepEqual(projection.items[0].latestLog, {
    id: "log_2",
    sequence: 2,
    level: "error",
    message: "Manifest file is missing",
  });
  assert.equal(projection.items[0].detail, "Manifest file is missing");
});

test("includes failed agent sessions as recoverable blocked items", () => {
  const projection = buildControlCenterProjection({
    agentSessions: {
      session_failed: {
        id: "session_failed",
        workspaceId: "workspace_1",
        provider: "codex",
        target: "local",
        status: "failed",
        statusReason: "provider exited unexpectedly",
      },
      session_running: {
        id: "session_running",
        workspaceId: "workspace_1",
        provider: "generic",
        target: "shell",
        status: "running",
      },
    },
  });

  assert.deepEqual(
    projection.items.map((item) => ({ id: item.id, type: item.type, severity: item.severity, action: item.action })),
    [
      {
        id: "session_failed",
        type: "agent",
        severity: "blocked",
        action: { id: "resume-agent-session", sessionId: "session_failed", disabled: false },
      },
      {
        id: "session_running",
        type: "agent",
        severity: "running",
        action: undefined,
      },
    ],
  );
  assert.deepEqual(projection.groups.map((group) => [group.id, group.itemIds]), [
    ["needs_input", []],
    ["blocked", ["session_failed"]],
    ["running", ["session_running"]],
    ["setup_required", []],
  ]);
  assert.equal(projection.counts.blocked, 1);
  assert.equal(projection.counts.running, 1);
});

test("links pending request attention items to source messages", () => {
  const projection = buildControlCenterProjection({
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", messageId: "assistant_1", status: "pending", summary: "Run command", kind: "command" }],
        interactive: [],
      },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "waiting" },
    },
    agentMessages: {
      agent_session_1: [
        { id: "assistant_1", version: 4, role: "assistant", text: "I need permission to run command." },
      ],
    },
  });

  assert.deepEqual(projection.items[0].source, {
    messageId: "assistant_1",
    version: 4,
    role: "assistant",
    preview: "I need permission to run command.",
  });
  assert.deepEqual(projection.items[0].focus, {
    id: "open-agent-message",
    sessionId: "agent_session_1",
    messageId: "assistant_1",
    version: 4,
    disabled: false,
  });
});

test("projects request actions for control center approval and interactive items", () => {
  const projection = buildControlCenterProjection({
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", messageId: "assistant_1", status: "pending", summary: "Run command", kind: "command" }],
        interactive: [{ id: "prompt_1", messageId: "assistant_2", status: "pending", question: "Continue?", choices: ["yes", "no"] }],
      },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", workspaceId: "workspace_1", provider: "codex", target: "local", status: "waiting" },
    },
  });

  assert.deepEqual(projection.items[0].actions, [
    { id: "approve", approvalId: "approval_1", sessionId: "agent_session_1", status: "approved", disabled: false },
    { id: "deny", approvalId: "approval_1", sessionId: "agent_session_1", status: "denied", disabled: false },
  ]);
  assert.deepEqual(projection.items[1].actions, [
    { id: "answer", promptId: "prompt_1", sessionId: "agent_session_1", choices: ["yes", "no"], disabled: false },
  ]);
});

test("returns an empty projection when nothing needs attention", () => {
  const projection = buildControlCenterProjection({
    agentRequests: {},
    agentTargets: {},
    agentSessions: {},
    tasks: [{ id: "task_1", title: "Done", status: "done" }],
    taskRuns: [{ id: "task_run_1", taskId: "task_1", status: "succeeded" }],
  });

  assert.deepEqual(projection, {
    items: [],
    groups: [
      { id: "needs_input", title: "Needs input", count: 0, itemIds: [] },
      { id: "blocked", title: "Blocked", count: 0, itemIds: [] },
      { id: "running", title: "Running", count: 0, itemIds: [] },
      { id: "setup_required", title: "Setup required", count: 0, itemIds: [] },
    ],
    sessionSummaries: [],
    counts: { needsInput: 0, setupRequired: 0, blocked: 0, running: 0 },
  });
});

test("includes app factory validation failures in blocked attention", () => {
  const projection = buildControlCenterProjection({
    agentRequests: {},
    agentTargets: {},
    agentSessions: {},
    tasks: [],
    taskRuns: [],
    appFactoryJobs: [
      {
        id: "app_factory_job_1",
        workspaceId: "workspace_1",
        prompt: "Build a launcher",
        status: "validation_failed",
        provider: "generic",
        target: "shell",
        agentSessionId: "agent_session_1",
        validationError: "manifest file was not found",
      },
      {
        id: "app_factory_job_2",
        workspaceId: "workspace_1",
        prompt: "Build a chart",
        status: "published",
      },
    ],
  });

  assert.deepEqual(projection.items, [
    {
      id: "app_factory_job_1",
      type: "app_factory_job",
      severity: "blocked",
      title: "Build a launcher",
      detail: "manifest file was not found | generic / shell | agent_session_1",
      actions: [
        { id: "repair-app-factory-job", jobId: "app_factory_job_1", disabled: false },
        { id: "validate-app-factory-job", jobId: "app_factory_job_1", disabled: false },
      ],
    },
  ]);
  assert.equal(projection.counts.blocked, 1);
});
