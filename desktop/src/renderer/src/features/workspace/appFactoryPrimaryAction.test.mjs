import assert from "node:assert/strict";
import test from "node:test";

import { runAppFactoryPrimaryAction, runAppFactorySecondaryAction } from "./appFactoryPrimaryAction.mjs";

test("opens published app factory jobs through the installed app primary action", async () => {
  const calls = [];
  const result = await runAppFactoryPrimaryAction({
    workspaceId: "workspace_1",
    item: {
      id: "job_1",
      primaryAction: "open_app",
      installationId: "app_installation_1",
    },
    installations: [
      {
        id: "app_installation_1",
        workspaceId: "workspace_1",
        status: "running",
        runtimeUrl: "http://127.0.0.1:49200",
        manifest: { name: "Notes", permissions: ["network.loopback"] },
      },
    ],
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
        return { activeNode: "app:app_installation_1" };
      },
    },
  });

  assert.deepEqual(calls, [
    {
      workspaceId: "workspace_1",
      appId: "app_installation_1",
      options: { title: "Notes", runtimeUrl: "http://127.0.0.1:49200" },
    },
  ]);
  assert.deepEqual(result, {
    action: "open_app",
    appResult: { action: "open", opened: true, snapshot: { activeNode: "app:app_installation_1" } },
  });
});

test("reports missing app installations for factory open actions", async () => {
  const result = await runAppFactoryPrimaryAction({
    workspaceId: "workspace_1",
    item: {
      id: "job_1",
      primaryAction: "open_app",
      installationId: "missing_app",
    },
    installations: [],
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async () => {
        throw new Error("stopApp should not be called");
      },
    },
    workbenchActions: {
      openApp: async () => {
        throw new Error("openApp should not be called");
      },
    },
  });

  assert.deepEqual(result, {
    action: "open_app",
    opened: false,
    reason: "app_missing",
  });
});

test("opens app factory draft folders through the files workbench node", async () => {
  const calls = [];
  const result = await runAppFactoryPrimaryAction({
    workspaceId: "workspace_1",
    item: {
      id: "job_1",
      primaryAction: "open_draft",
      draftDir: "apps/notes",
      name: "Notes Draft",
    },
    installations: [],
    appActions: {
      startApp: async () => {
        throw new Error("startApp should not be called");
      },
      stopApp: async () => {
        throw new Error("stopApp should not be called");
      },
    },
    workbenchActions: {
      openFiles: async (workspaceId, options) => {
        calls.push({ workspaceId, options });
        return { activeNode: "node_files" };
      },
    },
  });

  assert.deepEqual(calls, [
    {
      workspaceId: "workspace_1",
      options: { title: "Notes Draft", path: "apps/notes" },
    },
  ]);
  assert.deepEqual(result, {
    action: "open_draft",
    opened: true,
    snapshot: { activeNode: "node_files" },
  });
});

test("publishes validated app factory jobs before opening the installed app", async () => {
  const calls = [];
  const result = await runAppFactoryPrimaryAction({
    workspaceId: "workspace_1",
    item: {
      id: "job_1",
      primaryAction: "publish",
    },
    installations: [],
    appFactoryActions: {
      publishJob: async (jobId) => {
        calls.push({ kind: "publish", jobId });
        return {
          job: {
            id: jobId,
            status: "published",
            installationId: "app_installation_1",
          },
          installation: {
            id: "app_installation_1",
            workspaceId: "workspace_1",
            status: "stopped",
            manifest: { name: "Notes" },
          },
        };
      },
    },
    appActions: {
      startApp: async (appId) => {
        calls.push({ kind: "start", appId });
        return {
          id: appId,
          workspaceId: "workspace_1",
          status: "running",
          runtimeUrl: "http://127.0.0.1:49300",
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
        return { activeNode: "app:app_installation_1" };
      },
    },
  });

  assert.deepEqual(calls, [
    { kind: "publish", jobId: "job_1" },
    { kind: "start", appId: "app_installation_1" },
    {
      kind: "open",
      workspaceId: "workspace_1",
      appId: "app_installation_1",
      options: { title: "Notes", runtimeUrl: "http://127.0.0.1:49300" },
    },
  ]);
  assert.equal(result.action, "publish");
  assert.equal(result.publishResult.job.status, "published");
  assert.deepEqual(result.appResult, {
    action: "start",
    app: {
      id: "app_installation_1",
      workspaceId: "workspace_1",
      status: "running",
      runtimeUrl: "http://127.0.0.1:49300",
      manifest: { name: "Notes", permissions: ["network.loopback"] },
    },
    opened: true,
    snapshot: { activeNode: "app:app_installation_1" },
  });
});

test("validates app factory jobs through the secondary action", async () => {
  const calls = [];
  const result = await runAppFactorySecondaryAction({
    item: {
      id: "job_1",
      secondaryAction: "validate",
    },
    appFactoryActions: {
      validateJob: async (jobId) => {
        calls.push({ kind: "validate", jobId });
        return {
          id: jobId,
          workspaceId: "workspace_1",
          status: "validated",
          manifest: { name: "Notes", version: "0.1.0" },
        };
      },
    },
  });

  assert.deepEqual(calls, [{ kind: "validate", jobId: "job_1" }]);
  assert.deepEqual(result, {
    action: "validate",
    job: {
      id: "job_1",
      workspaceId: "workspace_1",
      status: "validated",
      manifest: { name: "Notes", version: "0.1.0" },
    },
  });
});

test("queues app factory repair through the secondary action", async () => {
  const calls = [];
  const result = await runAppFactorySecondaryAction({
    item: {
      id: "job_1",
      secondaryAction: "repair",
    },
    appFactoryActions: {
      repairJob: async (jobId) => {
        calls.push({ kind: "repair", jobId });
        return {
          id: jobId,
          workspaceId: "workspace_1",
          status: "validation_failed",
          agentSessionId: "agent_session_1",
          validationError: "manifest file was not found",
        };
      },
    },
  });

  assert.deepEqual(calls, [{ kind: "repair", jobId: "job_1" }]);
  assert.deepEqual(result, {
    action: "repair",
    job: {
      id: "job_1",
      workspaceId: "workspace_1",
      status: "validation_failed",
      agentSessionId: "agent_session_1",
      validationError: "manifest file was not found",
    },
  });
});

test("rolls back app factory jobs through the secondary action", async () => {
  const calls = [];
  const result = await runAppFactorySecondaryAction({
    item: {
      id: "job_1",
      secondaryAction: "rollback",
    },
    appFactoryActions: {
      rollbackJob: async (jobId) => {
        calls.push({ kind: "rollback", jobId });
        return {
          job: {
            id: jobId,
            workspaceId: "workspace_1",
            status: "rolled_back",
            installationId: "app_installation_1",
            activeVersionId: "app_package_version_1",
          },
          installation: {
            id: "app_installation_1",
            workspaceId: "workspace_1",
            status: "stopped",
            manifest: { name: "Notes", version: "0.1.0" },
          },
        };
      },
    },
  });

  assert.deepEqual(calls, [{ kind: "rollback", jobId: "job_1" }]);
  assert.deepEqual(result, {
    action: "rollback",
    rollbackResult: {
      job: {
        id: "job_1",
        workspaceId: "workspace_1",
        status: "rolled_back",
        installationId: "app_installation_1",
        activeVersionId: "app_package_version_1",
      },
      installation: {
        id: "app_installation_1",
        workspaceId: "workspace_1",
        status: "stopped",
        manifest: { name: "Notes", version: "0.1.0" },
      },
    },
  });
});
