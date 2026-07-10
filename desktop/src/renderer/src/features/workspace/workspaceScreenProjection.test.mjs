import assert from "node:assert/strict";
import test from "node:test";

import { buildWorkspaceScreenProjection } from "./workspaceScreenProjection.mjs";

test("projects the active workspace screen from store state", () => {
  const state = {
    activeWorkspaceId: "workspace_1",
    eventConnection: "connected",
    lastEventTopic: "agent.request.changed",
    pendingSync: [
      { key: "agent-requests:agent_session_1", kind: "agent-requests", workspaceId: "workspace_1" },
      { key: "workspace-apps:workspace_2", kind: "workspace-apps", workspaceId: "workspace_2" },
    ],
    workspaces: [
      { id: "workspace_1", name: "Core Project", root: "E:/Project" },
      { id: "workspace_2", name: "Sandbox", root: "E:/Sandbox" },
    ],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 3,
        activeNode: "agent-session:agent_session_1",
        nodes: [
          { id: "node_files", kind: "files", title: "Files", state: { path: "src" } },
          {
            id: "agent-session:agent_session_1",
            kind: "agent",
            title: "Agent",
            state: { messageId: "message_2", version: "2" },
          },
        ],
      },
    },
    agentTargets: {
      "codex.local": { id: "codex.local", provider: "codex", target: "local", status: "setup_required", label: "Codex CLI" },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "running" },
      agent_session_2: { id: "agent_session_2", workspaceId: "workspace_2", provider: "generic", target: "shell", status: "active" },
      agent_session_3: { id: "agent_session_3", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" },
    },
    agentMessages: {
      agent_session_1: [
        { id: "message_2", sessionId: "agent_session_1", version: 2, role: "assistant", text: "Approve command?" },
      ],
    },
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", messageId: "message_2", status: "pending", summary: "Run tests", kind: "command" }],
        interactive: [],
      },
    },
    workspaceTasks: {
      workspace_1: [{ id: "task_1", workspaceId: "workspace_1", title: "Blocked task", status: "blocked" }],
      workspace_2: [{ id: "task_2", workspaceId: "workspace_2", title: "Other task", status: "blocked" }],
    },
    taskRuns: {
      task_1: [{ id: "task_run_1", taskId: "task_1", workspaceId: "workspace_1", status: "running", summary: "Build app" }],
      task_2: [{ id: "task_run_2", taskId: "task_2", workspaceId: "workspace_2", status: "running", summary: "Other run" }],
    },
    appFactoryJobs: {
      workspace_1: [{ id: "job_1", workspaceId: "workspace_1", status: "validation_failed", prompt: "Build notes", validationError: "manifest file was not found" }],
      workspace_2: [{ id: "job_2", workspaceId: "workspace_2", status: "validation_failed", prompt: "Other job", validationError: "failed" }],
    },
    workspaceApps: {
      workspace_1: [
        {
          id: "app_1",
          workspaceId: "workspace_1",
          status: "running",
          runtimeUrl: "http://127.0.0.1:43111",
          manifest: { appId: "notes", name: "Notes", version: "0.1.0", permissions: ["network.loopback"] },
        },
      ],
    },
    appLogs: {
      app_1: {
        appId: "app_1",
        stdout: "ready\n",
        stderr: "",
        stdoutPath: "E:/Apps/logs/stdout.log",
        stderrPath: "E:/Apps/logs/stderr.log",
      },
    },
  };

  const projection = buildWorkspaceScreenProjection(state);

  assert.deepEqual(projection.workspace, {
    id: "workspace_1",
    name: "Core Project",
    root: "E:/Project",
  });
  assert.deepEqual(projection.connection, {
    status: "connected",
    lastTopic: "agent.request.changed",
    pendingCount: 1,
  });
  assert.equal(projection.workbench.activePane.kind, "agent");
  assert.equal(projection.workbench.activePane.pendingRequestCount, 1);
  assert.deepEqual(projection.workbench.tabs.map((tab) => [tab.id, tab.active]), [
    ["node_files", false],
    ["agent-session:agent_session_1", true],
  ]);
  assert.equal(projection.controlCenter.counts.needsInput, 1);
  assert.equal(projection.appCenter.counts.running, 1);
  assert.equal(projection.appCenter.items[0].logs.stdoutPreview, "ready\n");
  assert.equal(projection.controlCenter.counts.blocked, 2);
  assert.equal(projection.controlCenter.counts.running, 2);
  assert.deepEqual(
    projection.controlCenter.items.map((item) => item.id),
    ["approval_1", "codex.local", "task_1", "job_1", "task_run_1", "agent_session_1"],
  );
});

test("projects an empty workspace screen when no workspace is active", () => {
  const projection = buildWorkspaceScreenProjection({
    activeWorkspaceId: "",
    workspaces: [{ id: "workspace_1", name: "Core Project" }],
    eventConnection: "idle",
    pendingSync: [{ key: "workspaces", kind: "workspaces" }],
  });

  assert.deepEqual(projection.workspace, null);
  assert.deepEqual(projection.connection, {
    status: "idle",
    lastTopic: "",
    pendingCount: 1,
  });
  assert.deepEqual(projection.workbench.tabs, []);
  assert.equal(projection.workbench.activePane, null);
  assert.deepEqual(projection.controlCenter, {
    items: [],
    counts: { needsInput: 0, setupRequired: 0, blocked: 0, running: 0 },
  });
});

test("projects active files pane data from the workspace state", () => {
  const projection = buildWorkspaceScreenProjection({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "notes/archive" } }],
      },
    },
    fileEntries: {
      workspace_1: {
        "notes/archive": [
          { name: "week-01.md", path: "notes/archive/week-01.md", kind: "file", bytes: 12 },
          { name: "images", path: "notes/archive/images", kind: "directory" },
        ],
      },
    },
    filePreviews: {
      workspace_1: {
        "notes/archive/week-01.md": {
          path: "notes/archive/week-01.md",
          content: "weekly notes",
          bytes: 12,
          truncated: false,
        },
      },
    },
  });

  assert.equal(projection.workbench.activePane.kind, "files");
  assert.deepEqual(projection.files, {
    workspaceId: "workspace_1",
    currentPath: "notes/archive",
    parentPath: "notes",
    breadcrumbs: [
      { label: "Files", path: "" },
      { label: "notes", path: "notes" },
      { label: "archive", path: "notes/archive" },
    ],
    entries: [
      { name: "week-01.md", path: "notes/archive/week-01.md", kind: "file", bytes: 12 },
      { name: "images", path: "notes/archive/images", kind: "directory" },
    ],
    activePreview: {
      path: "notes/archive/week-01.md",
      content: "weekly notes",
      bytes: 12,
      truncated: false,
    },
  });
});
