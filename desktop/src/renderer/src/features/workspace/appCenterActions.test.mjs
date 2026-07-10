import assert from "node:assert/strict";
import test from "node:test";

import { createAppCenterActions } from "./appCenterActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("installs and updates workspace app installations", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const actions = createAppCenterActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      return {
        id: "app_installation_1",
        workspaceId: "workspace_1",
        packageDir: "E:/Apps/notes",
        status: "stopped",
        manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
      };
    },
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
  });

  const installation = await actions.installApp("workspace_1", { packageDir: "E:/Apps/notes" });

  assert.equal(installation.id, "app_installation_1");
  assert.deepEqual(calls, [
    {
      path: "/workspaces/workspace_1/apps",
      method: "POST",
      body: { packageDir: "E:/Apps/notes" },
    },
  ]);
  assert.equal(store.getState().workspaceApps.workspace_1[0].manifest.name, "Notes");
});

test("runs app lifecycle actions and refreshes app state", async () => {
  const store = createWorkspaceStore({
    workspaceApps: {
      workspace_1: [
        {
          id: "app_installation_1",
          workspaceId: "workspace_1",
          packageDir: "E:/Apps/notes",
          status: "stopped",
          manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
        },
      ],
    },
  });
  const calls = [];
  const responses = {
    "/apps/app_installation_1/start": {
      id: "app_installation_1",
      workspaceId: "workspace_1",
      packageDir: "E:/Apps/notes",
      status: "running",
      runtimeUrl: "http://127.0.0.1:48111",
      manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
    },
    "/apps/app_installation_1/stop": {
      id: "app_installation_1",
      workspaceId: "workspace_1",
      packageDir: "E:/Apps/notes",
      status: "stopped",
      manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
    },
    "/apps/app_installation_1/restart": {
      id: "app_installation_1",
      workspaceId: "workspace_1",
      packageDir: "E:/Apps/notes",
      status: "running",
      runtimeUrl: "http://127.0.0.1:48112",
      manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
    },
    "/apps/app_installation_1": {
      id: "app_installation_1",
      workspaceId: "workspace_1",
      packageDir: "E:/Apps/notes",
      status: "uninstalled",
      manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
    },
  };
  const actions = createAppCenterActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      return responses[request.path];
    },
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
  });

  await actions.startApp("app_installation_1");
  await actions.stopApp("app_installation_1");
  await actions.restartApp("app_installation_1");
  await actions.uninstallApp("app_installation_1");

  assert.deepEqual(
    calls.map((call) => ({ path: call.path, method: call.method, body: call.body })),
    [
      { path: "/apps/app_installation_1/start", method: "POST", body: {} },
      { path: "/apps/app_installation_1/stop", method: "POST", body: {} },
      { path: "/apps/app_installation_1/restart", method: "POST", body: {} },
      { path: "/apps/app_installation_1", method: "DELETE", body: {} },
    ],
  );
  assert.equal(store.getState().workspaceApps.workspace_1[0].status, "uninstalled");
});

test("reads app logs without mutating workspace app state", async () => {
  const store = createWorkspaceStore({
    workspaceApps: {
      workspace_1: [{ id: "app_installation_1", workspaceId: "workspace_1", status: "running", manifest: { name: "Notes" } }],
    },
  });
  const calls = [];
  const actions = createAppCenterActions({
    store,
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
    readJson: async (request) => {
      calls.push(request);
      return {
        appId: "app_installation_1",
        stdout: "ready",
        stderr: "",
        stdoutPath: "E:/Apps/logs/stdout.log",
        stderrPath: "E:/Apps/logs/stderr.log",
      };
    },
  });

  const logs = await actions.readLogs("app_installation_1");

  assert.equal(logs.stdout, "ready");
  assert.deepEqual(calls, [{ path: "/apps/app_installation_1/logs", method: "GET" }]);
  assert.equal(store.getState().workspaceApps.workspace_1[0].status, "running");
  assert.equal(store.getState().appLogs.app_installation_1.stdout, "ready");
});
