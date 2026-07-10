import assert from "node:assert/strict";
import test from "node:test";

import { createTerminalPaneController } from "./terminalPaneController.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("opens a terminal pane, creates its workbench node, and connects the stream", async () => {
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
  const sockets = [];
  const controller = createTerminalPaneController({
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
        };
      }
      if (request.path === "/workspaces/workspace%20%2F%201/workbench") {
        return { workspaceId: "workspace / 1", updatedAt: "2026-07-08T00:05:00Z", ...request.body };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const pane = await controller.openTerminal("workspace / 1", {
    cwd: "E:/Project",
    columns: 100,
    rows: 30,
    title: "Shell",
  });

  assert.equal(sockets[0].url, "ws://127.0.0.1:49152/terminals/terminal%20%2F%201/stream?token=token%20value");
  assert.deepEqual(
    writes.map((request) => [request.path, request.method]),
    [
      ["/workspaces/workspace%20%2F%201/terminals", "POST"],
      ["/workspaces/workspace%20%2F%201/workbench", "PUT"],
    ],
  );
  assert.equal(store.getState().workbenchSnapshots["workspace / 1"].activeNode, "terminal:terminal%20%2F%201");
  assert.equal(pane.session.id, "terminal / 1");
  assert.equal(pane.connectionStatus, "connecting");
});

test("attaches the active terminal node and routes pane commands through the stream", async () => {
  const store = createWorkspaceStore({
    terminalSessions: {
      "terminal / 1": {
        id: "terminal / 1",
        workspaceId: "workspace / 1",
        columns: 80,
        rows: 24,
        status: "running",
        output: "",
        transcript: [],
      },
    },
    workbenchSnapshots: {
      "workspace / 1": {
        workspaceId: "workspace / 1",
        version: 2,
        activeNode: "terminal:terminal%20%2F%201",
        nodes: [{ id: "terminal:terminal%20%2F%201", kind: "terminal", title: "Shell" }],
      },
    },
  });
  const sockets = [];
  const controller = createTerminalPaneController({
    store,
    backendConfig: { endpoint: "https://127.0.0.1:49152", token: "token-value" },
    WebSocketImpl: fakeWebSocketClass(sockets),
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const pane = controller.attachActiveTerminal("workspace / 1");
  const secondAttach = controller.attachTerminal("terminal / 1");
  controller.sendInput("terminal / 1", "pwd\n");
  controller.resize("terminal / 1", { columns: 120, rows: 40 });
  controller.requestSnapshot("terminal / 1");
  await sockets[0].message({
    type: "snapshot",
    sessionId: "terminal / 1",
    status: "running",
    columns: 80,
    rows: 24,
    output: "ready\n",
    transcript: [{ sessionId: "terminal / 1", sequence: 1, direction: "output", data: "ready\n" }],
  });
  await sockets[0].message({ type: "output", sessionId: "terminal / 1", direction: "output", sequence: 2, data: "ok\n" });

  const projected = controller.getPane("terminal / 1");
  controller.closeTerminal("terminal / 1");

  assert.equal(pane.session.id, "terminal / 1");
  assert.equal(secondAttach.session.id, "terminal / 1");
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].url, "wss://127.0.0.1:49152/terminals/terminal%20%2F%201/stream?token=token-value");
  assert.deepEqual(sockets[0].sentFrames, [
    { type: "input", data: "pwd\n" },
    { type: "resize", columns: 120, rows: 40 },
    { type: "snapshot" },
    { type: "close" },
  ]);
  assert.equal(projected.output, "ready\nok\n");
  assert.deepEqual(
    projected.transcript.map((entry) => [entry.sequence, entry.direction, entry.data]),
    [
      [1, "output", "ready\n"],
      [2, "output", "ok\n"],
    ],
  );
  assert.equal(sockets[0].closed, true);
  assert.equal(controller.getPane("terminal / 1").connectionStatus, "closed");
});

test("closes terminal panes and removes their workbench node", async () => {
  const store = createWorkspaceStore({
    terminalSessions: {
      "terminal / 1": {
        id: "terminal / 1",
        workspaceId: "workspace / 1",
        columns: 80,
        rows: 24,
        status: "running",
      },
    },
    workbenchSnapshots: {
      "workspace / 1": {
        workspaceId: "workspace / 1",
        version: 4,
        activeNode: "terminal:terminal%20%2F%201",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          { id: "terminal:terminal%20%2F%201", kind: "terminal", title: "Shell" },
        ],
      },
    },
  });
  const writes = [];
  const sockets = [];
  const controller = createTerminalPaneController({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    WebSocketImpl: fakeWebSocketClass(sockets),
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/workbench") {
        return { workspaceId: "workspace / 1", updatedAt: "2026-07-08T00:05:30Z", ...request.body };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  controller.attachActiveTerminal("workspace / 1");
  const pane = await controller.closeTerminal("workspace / 1", "terminal / 1");

  assert.deepEqual(sockets[0].sentFrames, [{ type: "close" }]);
  assert.equal(sockets[0].closed, true);
  assert.equal(pane.connectionStatus, "closed");
  assert.equal(store.getState().workbenchSnapshots["workspace / 1"].activeNode, "node_files");
  assert.deepEqual(
    store.getState().workbenchSnapshots["workspace / 1"].nodes.map((node) => node.id),
    ["node_files"],
  );
  assert.deepEqual(writes.map((request) => request.path), ["/workspaces/workspace%20%2F%201/workbench"]);
});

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
