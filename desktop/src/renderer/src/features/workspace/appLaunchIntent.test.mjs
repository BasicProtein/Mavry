import assert from "node:assert/strict";
import test from "node:test";

import { openLaunchIntent, runAppPrimaryAction } from "./appLaunchIntent.mjs";

test("opens app launch intents through workbench actions", async () => {
  const calls = [];
  const result = await openLaunchIntent({
    workspaceId: "workspace_1",
    intent: {
      kind: "app",
      appId: "app / 1",
      title: "Notes Board",
      runtimeUrl: "http://127.0.0.1:49100",
    },
    workbenchActions: {
      openApp: async (workspaceId, appId, options) => {
        calls.push({ workspaceId, appId, options });
        return { activeNode: "app:app%20%2F%201" };
      },
    },
  });

  assert.deepEqual(calls, [
    {
      workspaceId: "workspace_1",
      appId: "app / 1",
      options: { title: "Notes Board", runtimeUrl: "http://127.0.0.1:49100" },
    },
  ]);
  assert.deepEqual(result, { opened: true, snapshot: { activeNode: "app:app%20%2F%201" } });
});

test("ignores launch intents that cannot open a workbench node", async () => {
  const workbenchActions = {
    openApp: async () => {
      throw new Error("openApp should not be called");
    },
  };

  assert.deepEqual(await openLaunchIntent({ workspaceId: "workspace_1", intent: null, workbenchActions }), { opened: false });
  assert.deepEqual(
    await openLaunchIntent({
      workspaceId: "workspace_1",
      intent: { kind: "app", appId: "app_1", title: "Notes" },
      workbenchActions,
    }),
    { opened: false },
  );
  assert.deepEqual(
    await openLaunchIntent({
      workspaceId: "workspace_1",
      intent: { kind: "file", appId: "app_1", title: "Notes", runtimeUrl: "http://127.0.0.1:49100" },
      workbenchActions,
    }),
    { opened: false },
  );
});

test("runs primary app actions by opening active apps", async () => {
  const calls = [];
  const result = await runAppPrimaryAction({
    workspaceId: "workspace_1",
    app: {
      id: "app_1",
      status: "running",
      runtimeUrl: "http://127.0.0.1:49100",
      manifest: { name: "Notes", permissions: ["network.loopback"] },
    },
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async () => {
        throw new Error("stopApp should not be called");
      },
    },
    workbenchActions: {
      openApp: async (workspaceId, appId, options) => {
        calls.push({ workspaceId, appId, options });
        return { activeNode: "app:app_1" };
      },
    },
  });

  assert.deepEqual(calls, [
    {
      workspaceId: "workspace_1",
      appId: "app_1",
      options: { title: "Notes", runtimeUrl: "http://127.0.0.1:49100" },
    },
  ]);
  assert.deepEqual(result, { action: "open", opened: true, snapshot: { activeNode: "app:app_1" } });
});

test("does not open active apps without loopback permission", async () => {
  const calls = [];
  const result = await runAppPrimaryAction({
    workspaceId: "workspace_1",
    app: {
      id: "app_1",
      status: "running",
      runtimeUrl: "http://127.0.0.1:49100",
      manifest: { name: "Notes", permissions: [] },
    },
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async (appId) => {
        calls.push({ kind: "stop", appId });
        return { id: appId, status: "stopped", manifest: { name: "Notes", permissions: [] } };
      },
    },
    workbenchActions: {
      openApp: async () => {
        throw new Error("openApp should not be called");
      },
    },
  });

  assert.deepEqual(calls, [{ kind: "stop", appId: "app_1" }]);
  assert.deepEqual(result, {
    action: "stop",
    app: { id: "app_1", status: "stopped", manifest: { name: "Notes", permissions: [] } },
    opened: false,
  });
});

test("runs primary app actions by starting inactive apps before opening them", async () => {
  const calls = [];
  const result = await runAppPrimaryAction({
    workspaceId: "workspace_1",
    app: {
      id: "app_1",
      status: "stopped",
      manifest: { name: "Notes" },
    },
    appActions: {
      startApp: async (appId) => {
        calls.push({ kind: "start", appId });
        return {
          id: appId,
          status: "running",
          runtimeUrl: "http://127.0.0.1:49101",
          manifest: { name: "Notes", permissions: ["network.loopback"] },
        };
      },
      stopApp: async () => {
        throw new Error("stopApp should not be called");
      },
    },
    workbenchActions: {
      openApp: async (workspaceId, appId, options) => {
        calls.push({ kind: "open", workspaceId, appId, options });
        return { activeNode: "app:app_1" };
      },
    },
  });

  assert.deepEqual(calls, [
    { kind: "start", appId: "app_1" },
    {
      kind: "open",
      workspaceId: "workspace_1",
      appId: "app_1",
      options: { title: "Notes", runtimeUrl: "http://127.0.0.1:49101" },
    },
  ]);
  assert.equal(result.action, "start");
  assert.equal(result.opened, true);
  assert.equal(result.app.runtimeUrl, "http://127.0.0.1:49101");
  assert.deepEqual(result.snapshot, { activeNode: "app:app_1" });
});

test("runs primary app actions by stopping active apps without a launch URL", async () => {
  const calls = [];
  const result = await runAppPrimaryAction({
    workspaceId: "workspace_1",
    app: {
      id: "app_1",
      status: "running",
      manifest: { name: "Notes" },
    },
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async (appId) => {
        calls.push({ kind: "stop", appId });
        return {
          id: appId,
          status: "stopped",
          manifest: { name: "Notes" },
        };
      },
    },
    workbenchActions: {
      openApp: async () => {
        throw new Error("openApp should not be called");
      },
    },
  });

  assert.deepEqual(calls, [{ kind: "stop", appId: "app_1" }]);
  assert.deepEqual(result, {
    action: "stop",
    app: {
      id: "app_1",
      status: "stopped",
      manifest: { name: "Notes" },
    },
    opened: false,
  });
});

test("runs primary app actions by stopping active apps and closing their workbench node", async () => {
  const calls = [];
  const result = await runAppPrimaryAction({
    workspaceId: "workspace_1",
    app: {
      id: "app_1",
      status: "running",
      runtimeUrl: "http://127.0.0.1:49100",
      manifest: { name: "Notes" },
    },
    action: "stop",
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async (appId) => {
        calls.push({ kind: "stop", appId });
        return {
          id: appId,
          status: "stopped",
          manifest: { name: "Notes" },
        };
      },
    },
    workbenchActions: {
      openApp: async () => {
        throw new Error("openApp should not be called");
      },
      closeApp: async (workspaceId, appId) => {
        calls.push({ kind: "close", workspaceId, appId });
        return { activeNode: "node_files" };
      },
    },
  });

  assert.deepEqual(calls, [
    { kind: "stop", appId: "app_1" },
    { kind: "close", workspaceId: "workspace_1", appId: "app_1" },
  ]);
  assert.deepEqual(result, {
    action: "stop",
    app: {
      id: "app_1",
      status: "stopped",
      manifest: { name: "Notes" },
    },
    opened: false,
    snapshot: { activeNode: "node_files" },
  });
});
