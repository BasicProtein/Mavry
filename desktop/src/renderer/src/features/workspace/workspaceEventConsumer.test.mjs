import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceStore } from "./workspaceStore.mjs";
import { createWorkspaceEventConsumer } from "./workspaceEventConsumer.mjs";

test("marks the event stream connected when a ready frame arrives", async () => {
  const store = createWorkspaceStore();
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => ({ applied: [], failed: [] }),
  });

  const result = await consumer.handleFrame({ type: "ready" });

  assert.deepEqual(result, { synced: false, reason: "ready" });
  assert.equal(store.getState().eventConnection, "connected");
});

test("records dirty event frames and runs workspace sync", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => {
      calls.push(store.getState().pendingSync.map((item) => item.key));
      return { applied: ["workspace-tasks:workspace_1"], failed: [] };
    },
  });

  const result = await consumer.handleFrame({
    type: "event",
    event: {
      topic: "task.changed",
      workspaceId: "workspace_1",
      payload: { taskId: "task_1" },
    },
  });

  assert.deepEqual(calls, [["workspace-tasks:workspace_1"]]);
  assert.deepEqual(result, {
    synced: true,
    result: { applied: ["workspace-tasks:workspace_1"], failed: [] },
  });
  assert.equal(store.getState().lastEventTopic, "task.changed");
});

test("runs sync when an event updates an existing pending item", async () => {
  const store = createWorkspaceStore();
  store.recordDirtyEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "agent_session_1", version: 2 },
  });
  const calls = [];
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => {
      calls.push(store.getState().pendingSync[0].afterVersion);
      return { applied: [], failed: [] };
    },
  });

  const result = await consumer.handleFrame({
    type: "event",
    event: {
      topic: "agent.message.changed",
      workspaceId: "workspace_1",
      payload: { sessionId: "agent_session_1", version: 5 },
    },
  });

  assert.deepEqual(calls, [5]);
  assert.deepEqual(result, {
    synced: true,
    result: { applied: [], failed: [] },
  });
});

test("does not run sync when an event frame has no dirty mapping", async () => {
  const store = createWorkspaceStore();
  let syncCount = 0;
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => {
      syncCount += 1;
      return { applied: [], failed: [] };
    },
  });

  const result = await consumer.handleFrame({
    type: "event",
    event: {
      topic: "workspace.ignored",
      workspaceId: "workspace_1",
      payload: {},
    },
  });

  assert.deepEqual(result, { synced: false, reason: "no_pending_sync" });
  assert.equal(syncCount, 0);
  assert.equal(store.getState().lastEventTopic, "workspace.ignored");
});

test("marks reconnect needed when the stream reports a gap", async () => {
  const store = createWorkspaceStore();
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => ({ applied: [], failed: [] }),
  });

  const result = await consumer.handleFrame({ type: "gap", afterCursor: 2, latestCursor: 7 });

  assert.deepEqual(result, { synced: false, reason: "gap" });
  assert.equal(store.getState().eventConnection, "reconnect_required");
});

test("records stream errors without running sync", async () => {
  const store = createWorkspaceStore();
  let syncCount = 0;
  const consumer = createWorkspaceEventConsumer({
    store,
    syncWorkspace: async () => {
      syncCount += 1;
      return { applied: [], failed: [] };
    },
  });

  const result = await consumer.handleFrame({ type: "error", message: "bad cursor" });

  assert.deepEqual(result, { synced: false, reason: "error" });
  assert.equal(syncCount, 0);
  assert.equal(store.getState().eventConnection, "error");
});
