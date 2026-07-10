import assert from "node:assert/strict";
import test from "node:test";

import { createWorkbenchActions } from "./workbenchActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("loads and saves workspace workbench snapshots", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      return {
        workspaceId: "workspace / 1",
        version: 1,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
        updatedAt: "2026-07-08T00:00:00Z",
      };
    },
    writeJson: async (request) => {
      writes.push(request);
      return {
        workspaceId: "workspace / 1",
        version: 2,
        activeNode: "node_terminal",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "node_terminal", kind: "terminal", title: "Terminal" },
        ],
        updatedAt: "2026-07-08T00:01:00Z",
      };
    },
  });

  const loaded = await actions.loadSnapshot("workspace / 1");
  const saved = await actions.saveSnapshot("workspace / 1", {
    version: 2,
    activeNode: "node_terminal",
    nodes: [
      { id: "node_files", kind: "files", title: "Files" },
      { id: "node_terminal", kind: "terminal", title: "Terminal" },
    ],
  });

  assert.equal(loaded.activeNode, "node_files");
  assert.equal(saved.activeNode, "node_terminal");
  assert.deepEqual(reads, [
    { path: "/workspaces/workspace%20%2F%201/workbench", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    {
      path: "/workspaces/workspace%20%2F%201/workbench",
      method: "PUT",
      body: {
        version: 2,
        activeNode: "node_terminal",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "node_terminal", kind: "terminal", title: "Terminal" },
        ],
      },
    },
  ]);
  assert.equal(store.getState().workbenchSnapshots["workspace / 1"].activeNode, "node_terminal");
});

test("opens common workbench nodes without duplicating existing nodes", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      "workspace / 1": {
        workspaceId: "workspace / 1",
        version: 3,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace / 1", updatedAt: "2026-07-08T00:02:00Z", ...request.body };
    },
  });

  await actions.openFiles("workspace / 1", { title: "Project Files", path: "apps/notes" });
  await actions.openTerminal("workspace / 1", "terminal / 1", { title: "Shell" });
  await actions.openAgentSession("workspace / 1", "agent / 1", { title: "Agent" });
  await actions.openTask("workspace / 1", "task / 1", { title: "Task" });
  await actions.openFiles("workspace / 1", { title: "Project Files" });

  assert.deepEqual(
    writes.map((request) => request.path),
    [
      "/workspaces/workspace%20%2F%201/workbench",
      "/workspaces/workspace%20%2F%201/workbench",
      "/workspaces/workspace%20%2F%201/workbench",
      "/workspaces/workspace%20%2F%201/workbench",
      "/workspaces/workspace%20%2F%201/workbench",
    ],
  );
  assert.deepEqual(
    store.getState().workbenchSnapshots["workspace / 1"].nodes.map((node) => `${node.id}:${node.kind}:${node.title}`),
    [
      "node_files:files:Project Files",
      "terminal:terminal%20%2F%201:terminal:Shell",
      "agent-session:agent%20%2F%201:agent:Agent",
      "task:task%20%2F%201:task:Task",
    ],
  );
  assert.deepEqual(writes[0].body.nodes[0].state, { path: "apps/notes" });
  assert.equal(store.getState().workbenchSnapshots["workspace / 1"].activeNode, "node_files");
  assert.equal(writes.at(-1).body.nodes.length, 4);
});


test("opens agent sessions with focused message state", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:02:10Z", ...request.body };
    },
  });

  await actions.openAgentSession("workspace_1", "agent_session_1", {
    title: "Agent",
    messageId: "assistant_1",
    version: 4,
  });

  assert.deepEqual(writes[0].body.nodes[1].state, {
    messageId: "assistant_1",
    version: "4",
  });
});

test("opens workspace apps as workbench nodes", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:02:30Z", ...request.body };
    },
  });

  const opened = await actions.openApp("workspace_1", "app / 1", { title: "Notes", runtimeUrl: "http://127.0.0.1:48111" });
  await actions.openApp("workspace_1", "app / 1", { title: "Notes", runtimeUrl: "http://127.0.0.1:48111" });

  assert.equal(opened.activeNode, "app:app%20%2F%201");
  assert.deepEqual(
    writes.at(-1).body.nodes.map((node) => `${node.id}:${node.kind}:${node.title}`),
    ["node_files:files:Files", "app:app%20%2F%201:app:Notes"],
  );
  assert.deepEqual(writes.at(-1).body.nodes[1].state, { runtimeUrl: "http://127.0.0.1:48111" });
  assert.equal(store.getState().workbenchSnapshots.workspace_1.activeNode, "app:app%20%2F%201");
});

test("opens loopback browser previews as workbench nodes", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:02:45Z", ...request.body };
    },
  });

  await actions.openBrowser("workspace_1", "preview / 1", { title: "Preview", url: "http://127.0.0.1:5173" });
  await actions.openBrowser("workspace_1", "preview / 1", { title: "Preview", url: "http://127.0.0.1:5173" });

  assert.deepEqual(
    writes.at(-1).body.nodes.map((node) => `${node.id}:${node.kind}:${node.title}`),
    ["node_files:files:Files", "browser:preview%20%2F%201:browser:Preview"],
  );
  assert.deepEqual(writes.at(-1).body.nodes[1].state, { url: "http://127.0.0.1:5173" });
  assert.equal(store.getState().workbenchSnapshots.workspace_1.activeNode, "browser:preview%20%2F%201");
});

test("reloads browser and app nodes without duplicating them", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 3,
        activeNode: "node_files",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "browser:preview_1", kind: "browser", title: "Preview", state: { url: "http://127.0.0.1:5173" } },
          { id: "app:app_1", kind: "app", title: "Notes", state: { runtimeUrl: "http://127.0.0.1:48111" } },
        ],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:02:50Z", ...request.body };
    },
  });

  const browser = await actions.reloadBrowser("workspace_1", "preview_1", { url: "http://127.0.0.1:5174/today" });
  const app = await actions.reloadApp("workspace_1", "app_1", { runtimeUrl: "http://127.0.0.1:48112" });

  assert.equal(browser.activeNode, "browser:preview_1");
  assert.equal(app.activeNode, "app:app_1");
  assert.deepEqual(writes.map((request) => request.body.nodes.length), [3, 3]);
  assert.deepEqual(
    writes.at(-1).body.nodes.map((node) => [node.id, node.state ?? {}]),
    [
      ["node_files", {}],
      ["browser:preview_1", { url: "http://127.0.0.1:5174/today" }],
      ["app:app_1", { runtimeUrl: "http://127.0.0.1:48112" }],
    ],
  );
});

test("rejects non-loopback app and browser workbench URLs before saving", async () => {
  const store = createWorkspaceStore();
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  await assert.rejects(
    () => actions.openBrowser("workspace_1", "external", { url: "https://example.com" }),
    /loopback/,
  );
  await assert.rejects(
    () => actions.openApp("workspace_1", "external", { runtimeUrl: "https://example.com" }),
    /loopback/,
  );
});

test("rejects unsafe saved browser and app node state before writing", async () => {
  const store = createWorkspaceStore();
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  await assert.rejects(
    () => actions.saveSnapshot("workspace_1", {
      version: 1,
      activeNode: "browser:external",
      nodes: [
        {
          id: "browser:external",
          kind: "browser",
          title: "External",
          state: { url: "https://example.com" },
        },
      ],
    }),
    /loopback/,
  );

  await assert.rejects(
    () => actions.saveSnapshot("workspace_1", {
      version: 1,
      activeNode: "app:external",
      nodes: [
        {
          id: "app:external",
          kind: "app",
          title: "External",
          state: { runtimeUrl: "ftp://127.0.0.1:49100" },
        },
      ],
    }),
    /http or https/,
  );

  await assert.rejects(
    () => actions.saveSnapshot("workspace_1", {
      version: 1,
      activeNode: "node_files",
      nodes: [
        {
          id: "node_files",
          kind: "files",
          title: "Files",
          state: Object.fromEntries(Array.from({ length: 17 }, (_, index) => [`k${index}`, "v"])),
        },
      ],
    }),
    /too many entries/,
  );
});

test("closes workbench nodes and selects a remaining node", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "terminal:terminal_1",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "terminal:terminal_1", kind: "terminal", title: "Shell" },
          { id: "task:task_1", kind: "task", title: "Task" },
        ],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:03:00Z", ...request.body };
    },
  });

  const closedActive = await actions.closeNode("workspace_1", "terminal:terminal_1");
  const closedMissing = await actions.closeNode("workspace_1", "missing_node");
  const closedLast = await actions.closeNode("workspace_1", "task:task_1");
  const closedAll = await actions.closeNode("workspace_1", "node_files");

  assert.equal(closedActive.activeNode, "node_files");
  assert.equal(closedMissing.activeNode, "node_files");
  assert.equal(closedLast.activeNode, "node_files");
  assert.equal(closedAll.activeNode, "");
  assert.deepEqual(
    store.getState().workbenchSnapshots.workspace_1.nodes.map((node) => node.id),
    [],
  );
  assert.deepEqual(
    writes.map((request) => request.body.activeNode),
    ["node_files", "node_files", "node_files", ""],
  );
  assert.deepEqual(
    writes.at(-1).body.nodes,
    [],
  );
});

test("closes workspace app nodes by app id", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 5,
        activeNode: "app:app%20%2F%201",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "app:app%20%2F%201", kind: "app", title: "Notes", state: { runtimeUrl: "http://127.0.0.1:48111" } },
          { id: "browser:preview_1", kind: "browser", title: "Preview", state: { url: "http://127.0.0.1:5173" } },
        ],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:03:30Z", ...request.body };
    },
  });

  const closed = await actions.closeApp("workspace_1", "app / 1");
  const closedMissing = await actions.closeApp("workspace_1", "missing");

  assert.deepEqual(
    closed.nodes.map((node) => node.id),
    ["node_files", "browser:preview_1"],
  );
  assert.equal(closed.activeNode, "node_files");
  assert.deepEqual(
    closedMissing.nodes.map((node) => node.id),
    ["node_files", "browser:preview_1"],
  );
  assert.deepEqual(
    writes.map((request) => request.body.version),
    [6, 7],
  );
});

test("closes workspace terminal nodes by terminal id", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 6,
        activeNode: "terminal:terminal%20%2F%201",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "terminal:terminal%20%2F%201", kind: "terminal", title: "Shell" },
          { id: "app:app_1", kind: "app", title: "Notes", state: { runtimeUrl: "http://127.0.0.1:48111" } },
        ],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:03:45Z", ...request.body };
    },
  });

  const closed = await actions.closeTerminal("workspace_1", "terminal / 1");

  assert.deepEqual(
    closed.nodes.map((node) => node.id),
    ["node_files", "app:app_1"],
  );
  assert.equal(closed.activeNode, "node_files");
  assert.deepEqual(writes[0].body.nodes.map((node) => node.kind), ["files", "app"]);
});

test("moves workbench nodes while preserving the active node", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 7,
        activeNode: "task:task_1",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "terminal:terminal_1", kind: "terminal", title: "Shell" },
          { id: "task:task_1", kind: "task", title: "Task" },
        ],
      },
    },
  });
  const writes = [];
  const actions = createWorkbenchActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:04:00Z", ...request.body };
    },
  });

  const movedToFront = await actions.moveNode("workspace_1", "task:task_1", 0);
  const movedToEnd = await actions.moveNode("workspace_1", "node_files", 99);

  assert.deepEqual(
    movedToFront.nodes.map((node) => node.id),
    ["task:task_1", "node_files", "terminal:terminal_1"],
  );
  assert.deepEqual(
    movedToEnd.nodes.map((node) => node.id),
    ["task:task_1", "terminal:terminal_1", "node_files"],
  );
  assert.equal(movedToEnd.activeNode, "task:task_1");
  assert.deepEqual(
    writes.map((request) => request.body.version),
    [8, 9],
  );
  assert.deepEqual(
    writes.at(-1).body.nodes.map((node) => node.id),
    ["task:task_1", "terminal:terminal_1", "node_files"],
  );
});
