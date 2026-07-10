import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceEventStreamClient } from "./workspaceEventStreamClient.mjs";

test("opens the daemon event stream with bearer token and subscribes on open", () => {
  const sockets = [];
  const handled = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "http://127.0.0.1:49152/",
    token: "token-value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async (frame) => handled.push(frame),
  });

  const connection = client.connect({ topics: ["task.changed"], afterCursor: 7 });
  const socket = sockets[0];

  assert.equal(socket.url, "ws://127.0.0.1:49152/events/ws?token=token-value");
  socket.open();

  assert.deepEqual(socket.sentFrames, [{ type: "subscribe", topics: ["task.changed"], afterCursor: 7 }]);
  assert.equal(connection.socket, socket);
  assert.deepEqual(handled, []);
});

test("converts https daemon endpoints to secure event stream URLs", () => {
  const sockets = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "https://127.0.0.1:49152",
    token: "token value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async () => {},
  });

  client.connect();

  assert.equal(sockets[0].url, "wss://127.0.0.1:49152/events/ws?token=token%20value");
});

test("passes parsed server frames to the consumer", async () => {
  const sockets = [];
  const handled = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async (frame) => handled.push(frame),
  });

  client.connect();
  await sockets[0].message(JSON.stringify({ type: "ready" }));
  await sockets[0].message(JSON.stringify({ type: "event", event: { topic: "task.changed", workspaceId: "workspace_1", payload: {} } }));

  assert.deepEqual(handled, [
    { type: "ready" },
    { type: "event", event: { topic: "task.changed", workspaceId: "workspace_1", payload: {} } },
  ]);
});

test("reports stream errors and closes through lifecycle hooks", () => {
  const sockets = [];
  const states = [];
  const errors = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async () => {},
    onError: (error) => errors.push(error.message),
    onStatusChange: (status) => states.push(status),
  });

  const connection = client.connect();
  sockets[0].fail(new Error("socket failed"));
  sockets[0].finish();

  assert.deepEqual(errors, ["socket failed"]);
  assert.deepEqual(states, ["connecting", "error", "closed"]);
  assert.equal(connection.socket, sockets[0]);
});

test("reports invalid event frames through the error hook", async () => {
  const sockets = [];
  const errors = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async () => {},
    onError: (error) => errors.push(error.message),
  });

  client.connect();
  await sockets[0].message("{bad json");

  assert.deepEqual(errors, ["event stream frame was not valid JSON"]);
});

test("closes the active event stream connection", () => {
  const sockets = [];
  const client = createWorkspaceEventStreamClient({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    WebSocketImpl: fakeWebSocketClass(sockets),
    handleFrame: async () => {},
  });

  const connection = client.connect();
  connection.close();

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
    }

    open() {
      this.onopen?.();
    }

    fail(error) {
      this.onerror?.(error);
    }

    finish() {
      this.onclose?.();
    }

    async message(data) {
      await this.onmessage?.({ data });
    }
  };
}
