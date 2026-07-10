import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceStore } from "./workspaceStore.mjs";
import { createWorkspaceLiveSync } from "./workspaceLiveSync.mjs";

test("connects the event stream and reconciles dirty workspace data", async () => {
  const sockets = [];
  const reads = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152/", token: "token-value" },
    fetchImpl: fakeFetch(reads, {
      "/workspaces/workspace_1/tasks": [{ id: "task_1", title: "Review plan", status: "todo" }],
    }),
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  liveSync.connect({ topics: ["task.changed"] });
  sockets[0].open();
  await sockets[0].message(JSON.stringify({ type: "event", event: { topic: "task.changed", workspaceId: "workspace_1", payload: {} } }));

  assert.equal(sockets[0].url, "ws://127.0.0.1:49152/events/ws?token=token-value");
  assert.deepEqual(sockets[0].sentFrames, [{ type: "subscribe", topics: ["task.changed"] }]);
  assert.deepEqual(reads, [
    {
      url: "http://127.0.0.1:49152/workspaces/workspace_1/tasks",
      headers: { Accept: "application/json", Authorization: "Bearer token-value" },
    },
  ]);
  assert.deepEqual(store.getState().workspaceTasks.workspace_1, [{ id: "task_1", title: "Review plan", status: "todo" }]);
  assert.deepEqual(store.getState().pendingSync, []);
});

test("runs an immediate reconciliation for pending sync items", async () => {
  const reads = [];
  const store = createWorkspaceStore({
    pendingSync: [{ key: "agent-messages:session_1", kind: "agent-messages", workspaceId: "workspace_1", sessionId: "session_1", afterVersion: 4 }],
  });
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch(reads, {
      "/agent-sessions/session_1/messages?afterVersion=4": [{ id: "message_5", role: "assistant", version: 5, content: "Ready" }],
    }),
    WebSocketImpl: fakeWebSocketClass([]),
  });

  const result = await liveSync.syncNow();

  assert.deepEqual(result, { applied: ["agent-messages:session_1"], failed: [] });
  assert.deepEqual(reads.map((read) => read.url), ["http://127.0.0.1:49152/agent-sessions/session_1/messages?afterVersion=4"]);
  assert.deepEqual(
    store.getState().agentMessages.session_1.map(({ id, role, version, content }) => ({ id, role, version, content })),
    [{ id: "message_5", role: "assistant", version: 5, content: "Ready" }],
  );
  assert.deepEqual(store.getState().pendingSync, []);
});

test("marks the stream as errored when incoming frames cannot be decoded", async () => {
  const sockets = [];
  const errors = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch([], {}),
    WebSocketImpl: fakeWebSocketClass(sockets),
    onError: (error) => errors.push(error.message),
  });

  liveSync.connect();
  await sockets[0].message("{bad json");

  assert.deepEqual(errors, ["event stream frame was not valid JSON"]);
  assert.equal(store.getState().eventConnection, "error");
});

test("tracks event stream lifecycle in the workspace store", async () => {
  const sockets = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch([], {}),
    WebSocketImpl: fakeWebSocketClass(sockets),
  });

  const connection = liveSync.connect();

  assert.equal(store.getState().eventConnection, "connecting");
  sockets[0].open();
  assert.equal(store.getState().eventConnection, "connecting");
  await sockets[0].message(JSON.stringify({ type: "ready" }));
  assert.equal(store.getState().eventConnection, "connected");
  sockets[0].fail(new Error("socket failed"));
  assert.equal(store.getState().eventConnection, "error");
  connection.close();
  sockets[0].finish();
  assert.equal(store.getState().eventConnection, "closed");
});

test("schedules a reconnect after an unexpected close", () => {
  const sockets = [];
  const scheduled = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch([], {}),
    WebSocketImpl: fakeWebSocketClass(sockets),
    scheduler: fakeScheduler(scheduled),
    reconnectDelayMs: 25,
  });

  liveSync.connect({ topics: ["task.changed"] });
  sockets[0].open();
  sockets[0].finish();

  assert.equal(scheduled.length, 1);
  assert.equal(scheduled[0].delayMs, 25);
  assert.equal(store.getState().eventConnection, "reconnecting");

  scheduled[0].run();
  assert.equal(sockets.length, 2);
  sockets[1].open();
  assert.deepEqual(sockets[1].sentFrames, [{ type: "subscribe", topics: ["task.changed"] }]);
});

test("reconciles pending sync items when a reconnect becomes ready", async () => {
  const sockets = [];
  const scheduled = [];
  const reads = [];
  const store = createWorkspaceStore({
    pendingSync: [{ key: "workspace-tasks:workspace_1", kind: "workspace-tasks", workspaceId: "workspace_1" }],
  });
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch(reads, {
      "/workspaces/workspace_1/tasks": [{ id: "task_1", workspaceId: "workspace_1", title: "Recover updates", status: "in_progress" }],
    }),
    WebSocketImpl: fakeWebSocketClass(sockets),
    scheduler: fakeScheduler(scheduled),
  });

  liveSync.connect({ topics: ["task.changed"] });
  sockets[0].finish();
  scheduled[0].run();
  await sockets[1].message(JSON.stringify({ type: "ready" }));

  assert.deepEqual(reads.map((read) => read.url), ["http://127.0.0.1:49152/workspaces/workspace_1/tasks"]);
  assert.equal(store.getState().eventConnection, "connected");
  assert.deepEqual(store.getState().workspaceTasks.workspace_1, [{ id: "task_1", workspaceId: "workspace_1", title: "Recover updates", status: "in_progress" }]);
  assert.deepEqual(store.getState().pendingSync, []);
});

test("reconnects when the stream reports a gap", async () => {
  const sockets = [];
  const scheduled = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch([], {}),
    WebSocketImpl: fakeWebSocketClass(sockets),
    scheduler: fakeScheduler(scheduled),
    reconnectDelayMs: 30,
  });

  liveSync.connect({ topics: ["agent.message.changed"], afterCursor: 12 });
  await sockets[0].message(JSON.stringify({ type: "ready" }));
  await sockets[0].message(JSON.stringify({ type: "gap", afterCursor: 12, latestCursor: 18 }));

  assert.equal(sockets[0].closed, true);
  assert.equal(scheduled.length, 1);
  assert.equal(scheduled[0].delayMs, 30);
  assert.equal(store.getState().eventConnection, "reconnecting");

  scheduled[0].run();
  sockets[1].open();

  assert.deepEqual(sockets[1].sentFrames, [{ type: "subscribe", topics: ["agent.message.changed"], afterCursor: 12 }]);
});

test("uses the latest event cursor when reconnecting", async () => {
  const sockets = [];
  const scheduled = [];
  const reads = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch(reads, {
      "/workspaces/workspace_1/tasks": [],
    }),
    WebSocketImpl: fakeWebSocketClass(sockets),
    scheduler: fakeScheduler(scheduled),
  });

  liveSync.connect({ topics: ["task.changed"], afterCursor: 12 });
  await sockets[0].message(JSON.stringify({
    type: "event",
    event: {
      schemaVersion: "mavry.event.v1",
      topic: "task.changed",
      eventId: "event_20",
      cursor: 20,
      workspaceId: "workspace_1",
      occurredAt: "2026-07-08T00:00:00.000Z",
      payload: {},
    },
  }));
  sockets[0].finish();
  scheduled[0].run();
  sockets[1].open();

  assert.deepEqual(sockets[1].sentFrames, [{ type: "subscribe", topics: ["task.changed"], afterCursor: 20 }]);
});

test("does not reconnect after a manual close", () => {
  const sockets = [];
  const scheduled = [];
  const store = createWorkspaceStore();
  const liveSync = createWorkspaceLiveSync({
    store,
    backendConfig: { endpoint: "http://127.0.0.1:49152", token: "token-value" },
    fetchImpl: fakeFetch([], {}),
    WebSocketImpl: fakeWebSocketClass(sockets),
    scheduler: fakeScheduler(scheduled),
  });

  const connection = liveSync.connect();
  connection.close();
  sockets[0].finish();

  assert.deepEqual(scheduled, []);
  assert.equal(store.getState().eventConnection, "closed");
});

function fakeFetch(reads, responsesByPath) {
  return async function fetchImpl(url, options) {
    reads.push({ url, headers: options.headers });
    const path = new URL(url).pathname + new URL(url).search;
    const body = responsesByPath[path] ?? [];
    return {
      ok: true,
      status: 200,
      async json() {
        return body;
      },
    };
  };
}

function fakeScheduler(scheduled) {
  return function schedule(callback, delayMs) {
    const task = {
      delayMs,
      canceled: false,
      run() {
        if (!task.canceled) {
          callback();
        }
      },
    };
    scheduled.push(task);
    return () => {
      task.canceled = true;
    };
  };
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
