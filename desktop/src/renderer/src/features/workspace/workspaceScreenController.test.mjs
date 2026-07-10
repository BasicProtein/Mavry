import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceScreenController } from "./workspaceScreenController.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("loads the active workspace screen data", async () => {
  const reads = [];
  const store = createWorkspaceStore();
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      return responseForPath(request.path);
    },
  });

  const screen = await controller.load("workspace_1");

  assert.equal(store.getState().activeWorkspaceId, "workspace_1");
  assert.deepEqual(reads.map((request) => request.path), [
    "/workspaces",
    "/workspaces/workspace_1/workbench",
    "/agent-targets",
    "/workspaces/workspace_1/agent-sessions",
    "/workspaces/workspace_1/tasks",
    "/workspaces/workspace_1/apps",
    "/app-factory/workspaces/workspace_1/jobs",
    "/agent-sessions/agent_session_1/requests",
  ]);
  assert.equal(screen.workspace.name, "Core Project");
  assert.equal(screen.workbench.activePane.kind, "agent");
  assert.equal(screen.controlCenter.counts.needsInput, 1);
  assert.equal(screen.controlCenter.counts.running, 1);
});

test("loads task runs into the control center screen", async () => {
  const reads = [];
  const store = createWorkspaceStore();
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces") {
        return [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }];
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", version: 1, activeNode: "", nodes: [] };
      }
      if (request.path === "/agent-targets") {
        return [];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [];
      }
      if (request.path === "/workspaces/workspace_1/tasks") {
        return [
          { id: "task_active", workspaceId: "workspace_1", title: "Build package", status: "in_progress", agentSessionId: "agent_1" },
          { id: "task_done", workspaceId: "workspace_1", title: "Done", status: "done" },
        ];
      }
      if (request.path === "/tasks/task_active/runs") {
        return [
          { id: "run_active", taskId: "task_active", workspaceId: "workspace_1", status: "running", agentSessionId: "agent_1", summary: "Build package" },
        ];
      }
      if (request.path === "/workspaces/workspace_1/apps") {
        return [];
      }
      if (request.path === "/app-factory/workspaces/workspace_1/jobs") {
        return [];
      }
      throw new Error(`unexpected read ${request.path}`);
    },
  });

  const screen = await controller.load("workspace_1");

  assert.ok(reads.some((request) => request.path === "/tasks/task_active/runs"));
  assert.equal(screen.controlCenter.counts.running, 1);
  assert.deepEqual(
    screen.controlCenter.items.map((item) => `${item.type}:${item.id}:${item.severity}`),
    ["task_run:run_active:running"],
  );
});

test("refreshes pending sync data before rebuilding the screen", async () => {
  const reads = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
    pendingSync: [
      { key: "agent-sessions:workspace_1", kind: "agent-sessions", workspaceId: "workspace_1" },
      { key: "agent-requests:agent_session_1", kind: "agent-requests", workspaceId: "workspace_1", sessionId: "agent_session_1" },
    ],
    agentMessages: {
      agent_session_1: [{ id: "message_1", sessionId: "agent_session_1", version: 1, role: "assistant", text: "Approve command?" }],
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "agent_session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "running" }];
      }
      if (request.path === "/agent-sessions/agent_session_1/requests") {
        return {
          approvals: [{ id: "approval_1", messageId: "message_1", sessionId: "agent_session_1", kind: "command", summary: "Run tests", status: "pending" }],
          interactive: [],
        };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
  });

  const screen = await controller.refresh();

  assert.deepEqual(reads.map((request) => request.path), [
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/agent_session_1/requests",
  ]);
  assert.deepEqual(store.getState().pendingSync, []);
  assert.equal(screen.controlCenter.counts.needsInput, 1);
  assert.equal(screen.controlCenter.counts.running, 1);
});

test("starts a task run from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workspaceTasks: {
      workspace_1: [
        { id: "task_1", workspaceId: "workspace_1", title: "Build package", status: "in_progress", agentSessionId: "agent_1" },
      ],
    },
  });
  const controller = createWorkspaceScreenController({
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
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const result = await controller.startTaskRun("task_1", { agentSessionId: "agent_1", summary: "Build package" });

  assert.equal(result.run.id, "run_1");
  assert.equal(result.screen.controlCenter.counts.running, 1);
  assert.deepEqual(
    result.screen.controlCenter.items.map((item) => `${item.type}:${item.id}:${item.severity}`),
    ["task_run:run_1:running"],
  );
  assert.deepEqual(writes, [
    { path: "/tasks/task_1/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Build package" } },
  ]);
});

test("reads and completes task runs from the screen controller", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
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
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/task-runs/run_1/logs") {
        return [
          { id: "log_1", runId: "run_1", sequence: 1, level: "info", message: "Started" },
        ];
      }
      throw new Error(`unexpected read ${request.path}`);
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
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const logsResult = await controller.readTaskRunLogs("run_1");
  assert.equal(logsResult.logs[0].message, "Started");
  assert.equal(logsResult.screen.controlCenter.items[0].latestLog.message, "Started");

  const completeResult = await controller.completeTaskRun("run_1", { taskId: "task_1", status: "succeeded" });
  assert.equal(completeResult.run.status, "succeeded");
  assert.equal(completeResult.screen.controlCenter.counts.running, 0);
  assert.deepEqual(completeResult.screen.controlCenter.items.map((item) => item.id), []);
  assert.deepEqual(reads, [
    { path: "/task-runs/run_1/logs", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    { path: "/task-runs/run_1/complete", method: "POST", body: { status: "succeeded" } },
  ]);
});

test("retries failed task runs from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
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
  const controller = createWorkspaceScreenController({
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
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const result = await controller.retryTaskRun("run_failed");

  assert.equal(result.previousRun.status, "canceled");
  assert.equal(result.run.status, "running");
  assert.deepEqual(
    result.screen.controlCenter.items.map((item) => `${item.type}:${item.id}:${item.severity}`),
    ["task_run:run_retry:running"],
  );
  assert.deepEqual(writes, [
    { path: "/task-runs/run_failed/complete", method: "POST", body: { status: "canceled" } },
    { path: "/tasks/task_1/runs", method: "POST", body: { agentSessionId: "agent_1", summary: "Build package" } },
  ]);
});

test("creates and updates tasks from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
  });
  const controller = createWorkspaceScreenController({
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
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const created = await controller.createTask({ title: "Review package", body: "Check output" });
  assert.equal(created.task.status, "todo");
  assert.deepEqual(created.screen.controlCenter.items, []);

  const updated = await controller.updateTaskStatus("task_1", { status: "blocked", agentSessionId: "agent_1" });
  assert.equal(updated.task.status, "blocked");
  assert.equal(updated.screen.controlCenter.counts.blocked, 1);
  assert.deepEqual(updated.screen.controlCenter.items.map((item) => `${item.type}:${item.id}:${item.sessionId}`), [
    "task:task_1:agent_1",
  ]);
  assert.deepEqual(writes, [
    { path: "/workspaces/workspace_1/tasks", method: "POST", body: { title: "Review package", body: "Check output" } },
    { path: "/tasks/task_1/status", method: "POST", body: { status: "blocked", agentSessionId: "agent_1" } },
  ]);
});

test("returns an empty screen when no active workspace is available", () => {
  const store = createWorkspaceStore();
  const controller = createWorkspaceScreenController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
  });

  const screen = controller.getScreen();

  assert.equal(screen.workspace, null);
  assert.equal(screen.workbench.activePane, null);
  assert.equal(screen.controlCenter.items.length, 0);
});

test("runs file and workbench pane actions from the screen controller", async () => {
  const writes = [];
  const reads = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "",
        nodes: [],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files?path=src") {
        return [{ name: "index.js", path: "src/index.js", kind: "file", bytes: 42 }];
      }
      if (request.path === "/workspaces/workspace_1/files/preview?path=src%2Findex.js") {
        return { path: "src/index.js", content: "console.log('ok')", bytes: 17, truncated: false };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:00:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let screen = await controller.openFiles({ path: "src", title: "Source" });
  assert.equal(screen.workbench.activePane.kind, "files");
  assert.equal(screen.workbench.activePane.path, "src");
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/index.js"]);
  assert.deepEqual(screen.files.breadcrumbs.map((item) => item.path), ["", "src"]);

  screen = await controller.previewFile("src/index.js");
  assert.equal(screen.workbench.activePane.kind, "files");
  assert.equal(screen.files.activePreview.path, "src/index.js");
  assert.equal(store.getState().filePreviews.workspace_1["src/index.js"].content, "console.log('ok')");

  screen = await controller.openBrowser("preview_1", { title: "Preview", url: "http://127.0.0.1:5173" });
  assert.equal(screen.workbench.activePane.kind, "browser");
  assert.equal(screen.workbench.activePane.url, "http://127.0.0.1:5173");

  screen = await controller.closeNode("browser:preview_1");
  assert.notEqual(screen.workbench.activePane?.id, "browser:preview_1");
  assert.deepEqual(
    reads.map((request) => request.path),
    [
      "/workspaces/workspace_1/files?path=src",
      "/workspaces/workspace_1/files/preview?path=src%2Findex.js",
    ],
  );
  assert.deepEqual(
    writes.map((request) => request.body.activeNode),
    ["node_files", "browser:preview_1", "node_files"],
  );
});

test("runs file mutations from the screen controller and refreshes files", async () => {
  const writes = [];
  const reads = [];
  const listings = [
    [{ name: "draft.md", path: "src/draft.md", kind: "file", bytes: 5 }],
    [
      { name: "draft.md", path: "src/draft.md", kind: "file", bytes: 5 },
      { name: "notes", path: "src/notes", kind: "directory" },
    ],
    [
      { name: "draft.md", path: "src/draft.md", kind: "file", bytes: 5 },
      { name: "copy.md", path: "src/copy.md", kind: "file", bytes: 5 },
      { name: "notes", path: "src/notes", kind: "directory" },
    ],
    [
      { name: "done.md", path: "src/done.md", kind: "file", bytes: 5 },
      { name: "copy.md", path: "src/copy.md", kind: "file", bytes: 5 },
      { name: "notes", path: "src/notes", kind: "directory" },
    ],
    [
      { name: "copy.md", path: "src/copy.md", kind: "file", bytes: 5 },
      { name: "notes", path: "src/notes", kind: "directory" },
    ],
  ];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 3,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "src" } }],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files?path=src") {
        return listings.shift();
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/files/write") {
        return { name: "draft.md", path: request.body.path, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files/directory") {
        return { name: "notes", path: request.body.path, kind: "directory" };
      }
      if (request.path === "/workspaces/workspace_1/files/copy") {
        return { name: "copy.md", path: request.body.toPath, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files/move") {
        return { name: "done.md", path: request.body.toPath, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files?path=src%2Fdone.md") {
        return { name: "done.md", path: "src/done.md", kind: "file", bytes: 5 };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let screen = await controller.writeFile({ path: "src/draft.md", content: "draft" });
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/draft.md"]);

  screen = await controller.createDirectory({ path: "src/notes" });
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/draft.md", "src/notes"]);

  screen = await controller.copyFile({ fromPath: "src/draft.md", toPath: "src/copy.md" });
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/draft.md", "src/copy.md", "src/notes"]);

  screen = await controller.moveFile({ fromPath: "src/draft.md", toPath: "src/done.md" });
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/done.md", "src/copy.md", "src/notes"]);

  screen = await controller.deleteFile("src/done.md");
  assert.deepEqual(screen.files.entries.map((entry) => entry.path), ["src/copy.md", "src/notes"]);
  assert.deepEqual(reads.map((request) => request.path), [
    "/workspaces/workspace_1/files?path=src",
    "/workspaces/workspace_1/files?path=src",
    "/workspaces/workspace_1/files?path=src",
    "/workspaces/workspace_1/files?path=src",
    "/workspaces/workspace_1/files?path=src",
  ]);
  assert.deepEqual(writes.map((request) => request.path), [
    "/workspaces/workspace_1/files/write",
    "/workspaces/workspace_1/files/directory",
    "/workspaces/workspace_1/files/copy",
    "/workspaces/workspace_1/files/move",
    "/workspaces/workspace_1/files?path=src%2Fdone.md",
  ]);
});

test("reloads browser and app panes from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "browser:preview_1",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "browser:preview_1", kind: "browser", title: "Preview", state: { url: "http://127.0.0.1:5173" } },
          { id: "app:app_1", kind: "app", title: "Notes", state: { runtimeUrl: "http://127.0.0.1:48111" } },
        ],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:00:30Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let screen = await controller.reloadBrowser("preview_1", { url: "http://127.0.0.1:5174/today" });
  assert.equal(screen.workbench.activePane.kind, "browser");
  assert.equal(screen.workbench.activePane.url, "http://127.0.0.1:5174/today");

  screen = await controller.reloadApp("app_1", { runtimeUrl: "http://127.0.0.1:48112" });
  assert.equal(screen.workbench.activePane.kind, "app");
  assert.equal(screen.workbench.activePane.runtimeUrl, "http://127.0.0.1:48112");
  assert.deepEqual(writes.map((request) => request.body.activeNode), [
    "browser:preview_1",
    "app:app_1",
  ]);
});

test("runs app primary actions from the screen controller", async () => {
  const writes = [];
  const reads = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
    workspaceApps: {
      workspace_1: [
        {
          id: "app_1",
          workspaceId: "workspace_1",
          status: "stopped",
          manifest: { appId: "notes", name: "Notes", permissions: ["network.loopback"] },
        },
      ],
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/apps/app_1/logs") {
        return {
          appId: "app_1",
          stdout: "ready\n",
          stderr: "warning\n",
          stdoutPath: "E:/Apps/logs/stdout.log",
          stderrPath: "E:/Apps/logs/stderr.log",
        };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/apps/app_1/start") {
        return {
          id: "app_1",
          workspaceId: "workspace_1",
          status: "running",
          runtimeUrl: "http://127.0.0.1:49200",
          manifest: { appId: "notes", name: "Notes", permissions: ["network.loopback"] },
        };
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:01:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const result = await controller.runAppPrimaryAction("app_1");

  assert.equal(result.action, "start");
  assert.equal(result.screen.workbench.activePane.kind, "app");
  assert.equal(result.screen.workbench.activePane.runtimeUrl, "http://127.0.0.1:49200");
  const logsResult = await controller.readAppLogs("app_1");
  assert.equal(logsResult.logs.stdout, "ready\n");
  assert.equal(logsResult.screen.appCenter.items[0].logs.stderrPreview, "warning\n");
  assert.deepEqual(writes.map((request) => request.path), [
    "/apps/app_1/start",
    "/workspaces/workspace_1/workbench",
  ]);
  assert.deepEqual(reads.map((request) => request.path), ["/apps/app_1/logs"]);
});

test("runs agent GUI workflow from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  let sessionStatus = "active";
  let sessionCreated = false;
  let inputSent = false;
  let approvalStatus = "pending";
  let promptStatus = "pending";
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return sessionCreated
          ? [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus }]
          : [];
      }
      if (request.path.startsWith("/agent-sessions/session_1/messages?")) {
        const afterVersion = new URL(`http://local${request.path}`).searchParams.get("afterVersion");
        return agentMessagesAfterVersion(Number(afterVersion), inputSent);
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return {
          approvals: approvalStatus === "pending"
            ? [{ id: "approval_1", messageId: "message_3", sessionId: "session_1", kind: "command", summary: "Run checks", status: approvalStatus }]
            : [],
          interactive: promptStatus === "pending"
            ? [{ id: "prompt_1", messageId: "message_3", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: promptStatus }]
            : [],
        };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        sessionCreated = true;
        return { id: "session_1", workspaceId: "workspace_1", provider: request.body.provider, target: request.body.target, status: sessionStatus };
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:03:00Z", ...request.body };
      }
      if (request.path === "/agent-sessions/session_1/input") {
        inputSent = true;
        sessionStatus = "waiting";
        return [{ id: "message_2", sessionId: "session_1", version: 2, role: "user", text: request.body.text }];
      }
      if (request.path === "/agent-approvals/approval_1/resolve") {
        approvalStatus = request.body.status;
        return { id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run checks", status: approvalStatus };
      }
      if (request.path === "/agent-interactive/prompt_1/answer") {
        promptStatus = "answered";
        sessionStatus = "active";
        return { id: "prompt_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: promptStatus, answer: request.body.answer };
      }
      if (request.path === "/agent-sessions/session_1/cancel") {
        sessionStatus = "canceled";
        return { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus };
      }
      if (request.path === "/agent-sessions/session_1/resume") {
        sessionStatus = "active";
        return { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let result = await controller.createAgentSession({ targetId: "generic.shell" });
  assert.equal(result.view.selected.header.sessionId, "session_1");
  assert.equal(result.screen.workbench.activePane.kind, "agent");

  result = await controller.selectAgentSession("session_1");
  assert.equal(result.screen.workbench.activePane.sessionId, "session_1");

  result = await controller.sendAgentText("session_1", "Run checks");
  assert.equal(result.view.selected.requests.pendingCount, 2);
  assert.equal(result.screen.controlCenter.counts.needsInput, 2);

  result = await controller.resolveAgentApproval("session_1", "approval_1", "approved");
  assert.equal(result.view.selected.requests.pendingCount, 1);

  result = await controller.answerAgentInteractive("session_1", "prompt_1", "yes");
  assert.equal(result.view.selected.requests.pendingCount, 0);
  assert.equal(result.view.selected.header.subtitle, "active");

  result = await controller.cancelAgentSession("session_1");
  assert.equal(result.view.selected.header.subtitle, "canceled");

  result = await controller.resumeAgentSession("session_1");
  assert.equal(result.view.selected.header.subtitle, "active");
  assert.equal(store.getState().workbenchSnapshots.workspace_1.activeNode, "agent-session:session_1");
  assert.deepEqual(
    writes
      .filter((request) => request.path !== "/workspaces/workspace_1/workbench")
      .map((request) => [request.path, request.body]),
    [
      ["/workspaces/workspace_1/agent-sessions", { provider: "generic", target: "shell" }],
      ["/agent-sessions/session_1/input", { text: "Run checks" }],
      ["/agent-approvals/approval_1/resolve", { status: "approved" }],
      ["/agent-interactive/prompt_1/answer", { answer: "yes" }],
      ["/agent-sessions/session_1/cancel", {}],
      ["/agent-sessions/session_1/resume", {}],
    ],
  );
});

test("runs agent conversation row actions from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active", pinned: false },
      session_2: { id: "session_2", workspaceId: "workspace_1", provider: "codex", target: "local", status: "canceled", pinned: true },
    },
    agentMessages: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }],
      session_2: [{ id: "message_2", sessionId: "session_2", version: 1, role: "assistant", text: "Paused" }],
    },
    agentRequests: {
      session_1: { approvals: [], interactive: [] },
      session_2: { approvals: [], interactive: [] },
    },
  });
  const sessionsById = {
    session_1: { ...store.getState().agentSessions.session_1 },
    session_2: { ...store.getState().agentSessions.session_2 },
  };
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      if (request.path === "/agent-targets") {
        return [];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return Object.values(sessionsById).filter((session) => session.status !== "deleted");
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [];
      }
      if (request.path === "/agent-sessions/session_2/messages?afterVersion=1") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      if (request.path === "/agent-sessions/session_2/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/session_1/pin") {
        sessionsById.session_1 = { ...sessionsById.session_1, pinned: true };
        return sessionsById.session_1;
      }
      if (request.path === "/agent-sessions/session_2/hide") {
        sessionsById.session_2 = { ...sessionsById.session_2, status: "hidden" };
        return sessionsById.session_2;
      }
      if (request.path === "/agent-sessions/session_2") {
        sessionsById.session_2 = { ...sessionsById.session_2, status: "deleted" };
        return sessionsById.session_2;
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:04:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let result = await controller.runAgentConversationAction({ id: "pin", sessionId: "session_1" });
  assert.equal(result.view.conversations.items.find((item) => item.id === "session_1").pinned, true);
  assert.equal(result.screen.workbench.activePane.kind, "files");

  result = await controller.runAgentConversationAction({ id: "open_window", sessionId: "session_2" });
  assert.equal(result.view.selected.header.sessionId, "session_2");
  assert.equal(result.screen.workbench.activePane.kind, "agent");
  assert.equal(result.screen.workbench.activePane.sessionId, "session_2");

  result = await controller.runAgentConversationAction({ id: "hide", sessionId: "session_2" });
  assert.equal(result.view.conversations.items.some((item) => item.id === "session_2"), false);
  assert.equal(result.view.selected.header.sessionId, "session_1");

  result = await controller.runAgentConversationAction({ id: "delete", sessionId: "session_2" });
  assert.equal(result.view.conversations.items.some((item) => item.id === "session_2"), false);
  assert.equal(store.getState().agentSessions.session_2.status, "deleted");
  assert.deepEqual(writes.map((request) => [request.path, request.method, request.body]), [
    ["/agent-sessions/session_1/pin", "POST", {}],
    ["/workspaces/workspace_1/workbench", "PUT", {
      version: 2,
      activeNode: "agent-session:session_2",
      nodes: [
        { id: "node_files", kind: "files", title: "Files" },
        { id: "agent-session:session_2", kind: "agent", title: "Agent" },
      ],
    }],
    ["/agent-sessions/session_2/hide", "POST", {}],
    ["/agent-sessions/session_2", "DELETE", {}],
  ]);
});

test("refreshes the active agent pane after a matching workspace event", async () => {
  const reads = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "agent-session:session_1",
        nodes: [
          {
            id: "agent-session:session_1",
            kind: "agent",
            title: "Agent",
            sessionId: "session_1",
            state: { messageId: "message_2", version: 2 },
          },
        ],
      },
    },
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting" },
      ],
    },
    agentRequests: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=2") {
        return [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued" }];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const result = await controller.handleWorkspaceEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "session_1", version: 3 },
  });

  assert.deepEqual(reads.map((request) => request.path), [
    "/agent-targets",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=2",
    "/agent-sessions/session_1/requests",
  ]);
  assert.deepEqual(
    result.view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(result.view.selected.requests.pendingCount, 0);
  assert.equal(result.screen.workbench.activePane.sessionId, "session_1");
  assert.equal(result.screen.controlCenter.counts.needsInput, 0);
});




test("runs control center task actions from the screen controller", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
    workspaceTasks: {
      workspace_1: [
        { id: "task_blocked", workspaceId: "workspace_1", title: "Fix package", status: "blocked", agentSessionId: "agent_1" },
      ],
    },
    taskRuns: {
      task_blocked: [
        { id: "run_failed", taskId: "task_blocked", workspaceId: "workspace_1", agentSessionId: "agent_1", status: "failed", summary: "Fix package" },
      ],
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/task-runs/run_failed/logs") {
        return [
          { id: "log_1", runId: "run_failed", sequence: 1, level: "error", message: "Install failed" },
        ];
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:06:00Z", ...request.body };
      }
      if (request.path === "/task-runs/run_failed/complete") {
        return { id: "run_failed", taskId: "task_blocked", workspaceId: "workspace_1", agentSessionId: "agent_1", status: request.body.status, summary: "Fix package" };
      }
      if (request.path === "/tasks/task_blocked/runs") {
        return { id: "run_retry", taskId: "task_blocked", workspaceId: "workspace_1", agentSessionId: request.body.agentSessionId, status: "running", summary: request.body.summary };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let result = await controller.runControlCenterAction("task_blocked", { id: "open-task" });
  assert.equal(result.action, "open_task");
  assert.equal(result.screen.workbench.activePane.kind, "task");
  assert.equal(result.screen.workbench.activePane.taskId, "task_blocked");

  result = await controller.runControlCenterAction("run_failed", { id: "read-task-run-logs" });
  assert.equal(result.action, "read_logs");
  assert.equal(result.logs[0].message, "Install failed");
  assert.equal(result.screen.controlCenter.items.find((item) => item.id === "run_failed").latestLog.message, "Install failed");

  result = await controller.runControlCenterAction("run_failed", { id: "retry-task-run" });
  assert.equal(result.action, "retry");
  assert.equal(result.run.id, "run_retry");
  assert.deepEqual(result.screen.controlCenter.items.map((item) => `${item.type}:${item.id}:${item.severity}`), [
    "task_run:run_retry:running",
  ]);
  assert.deepEqual(reads, [
    { path: "/task-runs/run_failed/logs", method: "GET" },
  ]);
  assert.deepEqual(writes.map((request) => [request.path, request.method, request.body]), [
    ["/workspaces/workspace_1/workbench", "PUT", {
      version: 2,
      activeNode: "task:task_blocked",
      nodes: [
        { id: "node_files", kind: "files", title: "Files" },
        { id: "task:task_blocked", kind: "task", title: "Fix package" },
      ],
    }],
    ["/task-runs/run_failed/complete", "POST", { status: "canceled" }],
    ["/tasks/task_blocked/runs", "POST", { agentSessionId: "agent_1", summary: "Fix package" }],
  ]);
});
test("runs control center app factory actions from the screen controller", async () => {
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    appFactoryJobs: {
      workspace_1: [
        {
          id: "job_failed",
          workspaceId: "workspace_1",
          prompt: "Build launcher",
          status: "validation_failed",
          agentSessionId: "agent_session_1",
          validationError: "manifest file was not found",
        },
      ],
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/app-factory/jobs/job_failed/repair") {
        return {
          id: "job_failed",
          workspaceId: "workspace_1",
          prompt: "Build launcher",
          status: "drafting",
          agentSessionId: "agent_session_1",
        };
      }
      if (request.path === "/app-factory/jobs/job_failed/validate") {
        return {
          id: "job_failed",
          workspaceId: "workspace_1",
          prompt: "Build launcher",
          status: "validated",
          manifest: { name: "Launcher", version: "0.1.0" },
        };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let result = await controller.runControlCenterAction("job_failed", { id: "repair-app-factory-job" });
  assert.equal(result.action, "repair");
  assert.equal(result.job.status, "drafting");
  assert.equal(result.screen.controlCenter.counts.blocked, 0);
  assert.equal(result.screen.appFactory.items[0].status, "drafting");

  store.setAppFactoryJobs("workspace_1", [
    {
      id: "job_failed",
      workspaceId: "workspace_1",
      prompt: "Build launcher",
      status: "validation_failed",
      validationError: "manifest file was not found",
    },
  ]);
  result = await controller.runControlCenterAction("job_failed", { id: "validate-app-factory-job" });
  assert.equal(result.action, "validate");
  assert.equal(result.job.status, "validated");
  assert.equal(result.screen.controlCenter.counts.blocked, 0);
  assert.equal(result.screen.appFactory.items[0].status, "validated");
  assert.deepEqual(writes.map((request) => [request.path, request.method, request.body]), [
    ["/app-factory/jobs/job_failed/repair", "POST", {}],
    ["/app-factory/jobs/job_failed/validate", "POST", {}],
  ]);
});
test("runs control center agent actions from the screen controller", async () => {
  const writes = [];
  const reads = [];
  let sessionFailedStatus = "failed";
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" },
      session_failed: { id: "session_failed", workspaceId: "workspace_1", provider: "codex", target: "local", status: "failed", statusReason: "provider exited" },
    },
    agentMessages: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "assistant", text: "Approve command?" }],
      session_failed: [{ id: "message_failed_1", sessionId: "session_failed", version: 1, role: "assistant", text: "Provider stopped." }],
    },
    agentRequests: {
      session_1: {
        approvals: [{ id: "approval_1", messageId: "message_1", sessionId: "session_1", kind: "command", summary: "Run command", status: "pending" }],
        interactive: [{ id: "prompt_1", messageId: "message_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: "pending" }],
      },
      session_failed: { approvals: [], interactive: [] },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [
          { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
          { id: "session_failed", workspaceId: "workspace_1", provider: "codex", target: "local", status: sessionFailedStatus, statusReason: "provider exited" },
        ];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [{ id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Continuing." }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=2") {
        return [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Answered." }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=3") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      if (request.path === "/agent-sessions/session_failed/messages?afterVersion=1") {
        return [{ id: "message_failed_2", sessionId: "session_failed", version: 2, role: "assistant", text: "Recovered." }];
      }
      if (request.path === "/agent-sessions/session_failed/messages?afterVersion=2") {
        return [];
      }
      if (request.path === "/agent-sessions/session_failed/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-approvals/approval_1/resolve") {
        return { id: "approval_1", messageId: "message_1", sessionId: "session_1", kind: "command", summary: "Run command", status: request.body.status };
      }
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", messageId: "message_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: "answered", answer: request.body.answer };
      }
      if (request.path === "/agent-sessions/session_failed/resume") {
        sessionFailedStatus = "active";
        return { id: "session_failed", workspaceId: "workspace_1", provider: "codex", target: "local", status: "active" };
      }
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:05:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let result = await controller.runControlCenterAction("approval_1", { id: "approve", status: "approved" });
  assert.equal(result.screen.controlCenter.counts.needsInput, 0);
  assert.equal(result.screen.workbench.activePane.sessionId, "session_1");
  assert.deepEqual(result.screen.workbench.activePane.focus, { messageId: "message_1", version: 1 });

  store.setAgentRequests("session_1", {
    approvals: [],
    interactive: [{ id: "prompt_1", messageId: "message_1", sessionId: "session_1", question: "Continue?", choices: ["yes", "no"], status: "pending" }],
  });
  result = await controller.runControlCenterAction("prompt_1", { id: "answer", answer: "yes" });
  assert.equal(result.screen.controlCenter.counts.needsInput, 0);
  assert.deepEqual(result.screen.workbench.activePane.focus, { messageId: "message_1", version: 1 });

  result = await controller.runControlCenterAction("session_failed", { id: "resume-agent-session" });
  assert.equal(result.screen.workbench.activePane.sessionId, "session_failed");
  assert.deepEqual(result.screen.workbench.activePane.focus, { messageId: "", version: 0 });
  assert.equal(result.screen.controlCenter.counts.blocked, 0);
  assert.deepEqual(writes.map((request) => [request.path, request.body]), [
    ["/agent-approvals/approval_1/resolve", { status: "approved" }],
    ["/workspaces/workspace_1/workbench", {
      version: 2,
      activeNode: "agent-session:session_1",
      nodes: [
        { id: "node_files", kind: "files", title: "Files" },
        { id: "agent-session:session_1", kind: "agent", title: "Agent", state: { messageId: "message_1", version: "1" } },
      ],
    }],
    ["/agent-interactive/prompt_1/answer", { answer: "yes" }],
    ["/workspaces/workspace_1/workbench", {
      version: 3,
      activeNode: "agent-session:session_1",
      nodes: [
        { id: "node_files", kind: "files", title: "Files" },
        { id: "agent-session:session_1", kind: "agent", title: "Agent", state: { messageId: "message_1", version: "1" } },
      ],
    }],
    ["/agent-sessions/session_failed/resume", {}],
    ["/workspaces/workspace_1/workbench", {
      version: 4,
      activeNode: "agent-session:session_failed",
      nodes: [
        { id: "node_files", kind: "files", title: "Files" },
        { id: "agent-session:session_1", kind: "agent", title: "Agent", state: { messageId: "message_1", version: "1" } },
        { id: "agent-session:session_failed", kind: "agent", title: "Agent" },
      ],
    }],
  ]);
});
test("syncs other agent sessions while an agent pane is active", async () => {
  const reads = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "agent-session:session_1",
        nodes: [
          {
            id: "agent-session:session_1",
            kind: "agent",
            title: "Agent",
            state: { messageId: "message_2", version: 2 },
          },
        ],
      },
    },
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
      session_2: { id: "session_2", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Ready" },
      ],
      session_2: [
        { id: "message_3", sessionId: "session_2", version: 1, role: "assistant", text: "Need input" },
      ],
    },
    agentRequests: {
      session_1: { approvals: [], interactive: [] },
      session_2: { approvals: [], interactive: [] },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/session_2/requests") {
        return {
          approvals: [{ id: "approval_2", messageId: "message_3", sessionId: "session_2", kind: "command", summary: "Run checks", status: "pending" }],
          interactive: [],
        };
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [
          { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
          { id: "session_2", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" },
        ];
      }
      if (request.path === "/agent-sessions/session_2/messages?afterVersion=0") {
        return [];
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const result = await controller.handleWorkspaceEvent({
    topic: "agent.request.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "session_2", requestId: "approval_2" },
  });

  assert.deepEqual(reads.map((request) => request.path), [
    "/agent-sessions/session_2/requests",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_2/messages?afterVersion=0",
  ]);
  assert.equal(result.screen.workbench.activePane.sessionId, "session_1");
  assert.equal(result.screen.controlCenter.counts.needsInput, 1);
  assert.equal(store.getState().agentRequests.session_2.approvals[0].id, "approval_2");
}
);


test("opens generated agent files in the files pane", async () => {
  const reads = [];
  const writes = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "agent-session:session_1",
        nodes: [{ id: "agent-session:session_1", kind: "agent", title: "Agent" }],
      },
    },
    agentSessions: {
      session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
    },
    agentMessages: {
      session_1: [
        {
          id: "message_1",
          sessionId: "session_1",
          version: 1,
          role: "assistant",
          text: "Updated files.",
          generatedFiles: [{ id: "file_1", path: "notes/today.md", change: "created", summary: "Daily notes" }],
        },
      ],
    },
    agentRequests: {
      session_1: { approvals: [], interactive: [] },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md") {
        return { path: "notes/today.md", content: "hello notes", bytes: 11, truncated: false };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:06:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const result = await controller.runAgentActivityAction({ id: "open_file", path: "notes/today.md", sessionId: "session_1" });

  assert.equal(result.action, "open_file");
  assert.equal(result.screen.workbench.activePane.kind, "files");
  assert.equal(result.screen.workbench.activePane.path, "notes");
  assert.equal(result.screen.files.activePreview.path, "notes/today.md");
  assert.equal(store.getState().filePreviews.workspace_1["notes/today.md"].content, "hello notes");
  assert.deepEqual(reads.map((request) => request.path), [
    "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md",
  ]);
  assert.deepEqual(writes.map((request) => [request.path, request.body]), [
    ["/workspaces/workspace_1/workbench", {
      version: 2,
      activeNode: "node_files",
      nodes: [
        { id: "agent-session:session_1", kind: "agent", title: "Agent" },
        { id: "node_files", kind: "files", title: "Files", state: { path: "notes" } },
      ],
    }],
  ]);
});

test("opens agent terminal activities in the terminal pane", async () => {
  const writes = [];
  const sockets = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace_1",
    workspaces: [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "agent-session:session_1",
        nodes: [
          { id: "agent-session:session_1", kind: "agent", title: "Agent" },
          { id: "terminal:terminal_1", kind: "terminal", title: "Shell" },
        ],
      },
    },
    terminalSessions: {
      terminal_1: {
        id: "terminal_1",
        workspaceId: "workspace_1",
        cwd: "E:/Project",
        columns: 100,
        rows: 30,
        status: "running",
        output: "ready\n",
        transcript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token value" },
    WebSocketImpl: fakeWebSocketClass(sockets),
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:07:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  const result = await controller.runAgentActivityAction({ id: "open_terminal", terminalId: "terminal_1", sessionId: "session_1" });

  assert.equal(result.action, "open_terminal");
  assert.equal(result.screen.workbench.activePane.kind, "terminal");
  assert.equal(result.screen.workbench.activePane.terminalId, "terminal_1");
  assert.equal(result.screen.workbench.activePane.output, "ready\n");
  assert.equal(sockets[0].url, "ws://127.0.0.1:49152/terminals/terminal_1/stream?token=token%20value");
  assert.deepEqual(writes.map((request) => [request.path, request.body]), [
    ["/workspaces/workspace_1/workbench", {
      version: 2,
      activeNode: "terminal:terminal_1",
      nodes: [
        { id: "agent-session:session_1", kind: "agent", title: "Agent" },
        { id: "terminal:terminal_1", kind: "terminal", title: "Shell" },
      ],
    }],
  ]);
});

test("runs terminal pane operations from the screen controller", async () => {
  const writes = [];
  const sockets = [];
  const store = createWorkspaceStore({
    activeWorkspaceId: "workspace / 1",
    workspaces: [{ id: "workspace / 1", name: "Core Project", root: "E:/Project" }],
    workbenchSnapshots: {
      "workspace / 1": {
        workspaceId: "workspace / 1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  const controller = createWorkspaceScreenController({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token value" },
    WebSocketImpl: fakeWebSocketClass(sockets),
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/terminals") {
        return {
          id: "terminal / 1",
          workspaceId: "workspace / 1",
          cwd: "E:/Project",
          columns: 100,
          rows: 30,
          status: "running",
          output: "",
          transcript: [],
        };
      }
      if (request.path === "/workspaces/workspace%20%2F%201/workbench") {
        return { workspaceId: "workspace / 1", updatedAt: "2026-07-09T00:02:00Z", ...request.body };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });

  let screen = await controller.openTerminal({ cwd: "E:/Project", columns: 100, rows: 30, title: "Shell" });
  assert.equal(screen.workbench.activePane.kind, "terminal");
  assert.equal(screen.workbench.activePane.terminalId, "terminal / 1");
  assert.equal(sockets[0].url, "ws://127.0.0.1:49152/terminals/terminal%20%2F%201/stream?token=token%20value");

  screen = controller.attachTerminal();
  assert.equal(screen.workbench.activePane.kind, "terminal");

  controller.sendTerminalInput("terminal / 1", "pwd\n");
  controller.resizeTerminal("terminal / 1", { columns: 120, rows: 40 });
  controller.requestTerminalSnapshot("terminal / 1");
  await sockets[0].message({ type: "output", sessionId: "terminal / 1", direction: "output", sequence: 1, data: "ok\n" });
  screen = controller.getScreen();
  assert.equal(screen.workbench.activePane.output, "ok\n");

  screen = await controller.closeTerminal("terminal / 1");
  assert.notEqual(screen.workbench.activePane?.id, "terminal:terminal%20%2F%201");
  assert.deepEqual(sockets[0].sentFrames, [
    { type: "input", data: "pwd\n" },
    { type: "resize", columns: 120, rows: 40 },
    { type: "snapshot" },
    { type: "close" },
  ]);
  assert.equal(sockets[0].closed, true);
  assert.deepEqual(writes.map((request) => request.path), [
    "/workspaces/workspace%20%2F%201/terminals",
    "/workspaces/workspace%20%2F%201/workbench",
    "/workspaces/workspace%20%2F%201/workbench",
  ]);
});

function responseForPath(path) {
  switch (path) {
    case "/workspaces":
      return [{ id: "workspace_1", name: "Core Project", root: "E:/Project" }];
    case "/workspaces/workspace_1/workbench":
      return {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "agent-session:agent_session_1",
        nodes: [{ id: "agent-session:agent_session_1", kind: "agent", title: "Agent" }],
      };
    case "/agent-targets":
      return [{ id: "generic.shell", provider: "generic", target: "shell", status: "available", label: "Shell" }];
    case "/workspaces/workspace_1/agent-sessions":
      return [{ id: "agent_session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "running" }];
    case "/agent-sessions/agent_session_1/requests":
      return {
        approvals: [{ id: "approval_1", sessionId: "agent_session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      };
    case "/workspaces/workspace_1/tasks":
      return [{ id: "task_1", workspaceId: "workspace_1", title: "Review app", status: "todo" }];
    case "/workspaces/workspace_1/apps":
      return [{ id: "app_1", workspaceId: "workspace_1", status: "running", manifest: { appId: "notes", name: "Notes" } }];
    case "/app-factory/workspaces/workspace_1/jobs":
      return [{ id: "job_1", workspaceId: "workspace_1", status: "published", prompt: "Build notes" }];
    default:
      throw new Error(`unexpected read ${path}`);
  }
}

function agentMessagesAfterVersion(afterVersion, inputSent) {
  const messages = [
    { id: "message_1", sessionId: "session_1", version: 1, role: "assistant", text: "Ready" },
  ];
  if (inputSent) {
    messages.push(
      { id: "message_2", sessionId: "session_1", version: 2, role: "user", text: "Run checks" },
      { id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Need input" },
    );
  }
  return messages.filter((message) => message.version > afterVersion);
}

function fakeWebSocketClass(sockets) {
  return class FakeWebSocket {
    constructor(url) {
      this.url = url;
      this.closed = false;
      this.sentFrames = [];
      sockets.push(this);
    }

    send(payload) {
      this.sentFrames.push(JSON.parse(payload));
    }

    close() {
      this.closed = true;
      this.onclose?.();
    }

    async message(frame) {
      await this.onmessage?.({ data: JSON.stringify(frame) });
    }
  };
}
