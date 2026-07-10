import assert from "node:assert/strict";
import test from "node:test";

import { createTerminalStreamClient } from "./terminalStreamClient.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("opens a terminal stream with tokenized daemon WebSocket URL", () => {
  const sockets = [];
  const store = createWorkspaceStore();
  const client = createTerminalStreamClient({
    endpoint: "http://127.0.0.1:49152/",
    token: "token value",
    store,
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  const connection = client.connect("terminal / 1");
  sockets[0].open();

  assert.equal(sockets[0].url, "ws://127.0.0.1:49152/terminals/terminal%20%2F%201/stream?token=token%20value");
  assert.equal(connection.socket, sockets[0]);
});

test("sends terminal input, resize, snapshot, and close frames", () => {
  const sockets = [];
  const client = createTerminalStreamClient({
    endpoint: "https://127.0.0.1:49152",
    token: "token-value",
    store: createWorkspaceStore(),
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  const connection = client.connect("terminal_1");
  connection.sendInput("pwd\n");
  connection.resize({ columns: 120, rows: 40 });
  connection.requestSnapshot();
  connection.closeTerminal();

  assert.equal(sockets[0].url, "wss://127.0.0.1:49152/terminals/terminal_1/stream?token=token-value");
  assert.deepEqual(sockets[0].sentFrames, [
    { type: "input", data: "pwd\n" },
    { type: "resize", columns: 120, rows: 40 },
    { type: "snapshot" },
    { type: "close" },
  ]);
});

test("applies terminal stream frames to the workspace store", async () => {
  const sockets = [];
  const store = createWorkspaceStore();
  const client = createTerminalStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    store,
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  client.connect("terminal_1");
  await sockets[0].message({
    type: "snapshot",
    sessionId: "terminal_1",
    status: "running",
    columns: 80,
    rows: 24,
    output: "ready\n",
    transcript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
  });
  await sockets[0].message({ type: "input", sessionId: "terminal_1", direction: "input", data: "pwd\n", sequence: 2 });
  await sockets[0].message({ type: "output", sessionId: "terminal_1", direction: "output", data: "ok\n", sequence: 3 });
  await sockets[0].message({ type: "resize", sessionId: "terminal_1", status: "running", columns: 120, rows: 40 });
  await sockets[0].message({ type: "exit", sessionId: "terminal_1", status: "closed", columns: 120, rows: 40 });

  const session = store.getState().terminalSessions.terminal_1;
  assert.equal(session.status, "closed");
  assert.equal(session.columns, 120);
  assert.equal(session.rows, 40);
  assert.equal(session.output, "ready\npwd\nok\n");
  assert.deepEqual(
    session.transcript.map((entry) => [entry.sequence, entry.direction, entry.data]),
    [
      [1, "output", "ready\n"],
      [2, "input", "pwd\n"],
      [3, "output", "ok\n"],
    ],
  );
});

test("echoes terminal input frames into pane output", async () => {
  const store = createWorkspaceStore();
  const sockets = [];
  const client = createTerminalStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token",
    store,
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  client.connect("terminal_1");
  await sockets[0].message({ type: "input", sessionId: "terminal_1", direction: "input", sequence: 1, data: "pwd\n" });
  await sockets[0].message({ type: "output", sessionId: "terminal_1", direction: "output", sequence: 2, data: "E:/Project\n" });

  const session = store.getState().terminalSessions.terminal_1;
  assert.equal(session.output, "pwd\nE:/Project\n");
  assert.deepEqual(
    session.transcript.map((entry) => [entry.sequence, entry.direction, entry.data]),
    [
      [1, "input", "pwd\n"],
      [2, "output", "E:/Project\n"],
    ],
  );
});

test("reports terminal stream errors and invalid frames", async () => {
  const sockets = [];
  const errors = [];
  const states = [];
  const client = createTerminalStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    store: createWorkspaceStore(),
    WebSocketImpl: fakeWebSocketClass(sockets),
    onError: (error) => errors.push(error.message),
    onStatusChange: (status) => states.push(status),
  });

  const connection = client.connect("terminal_1");
  await sockets[0].message("{bad json");
  await sockets[0].message({ type: "error", code: "terminal_failed", message: "terminal failed" });
  sockets[0].fail(new Error("socket failed"));
  connection.close();

  assert.deepEqual(errors, [
    "terminal stream frame was not valid JSON",
    "terminal failed",
    "socket failed",
  ]);
  assert.deepEqual(states, ["connecting", "error", "closed"]);
  assert.equal(sockets[0].closed, true);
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

    open() {
      this.onopen?.();
    }

    fail(error) {
      this.onerror?.(error);
    }

    async message(frame) {
      const data = typeof frame === "string" ? frame : JSON.stringify(frame);
      await this.onmessage?.({ data });
    }
  };
}
