import assert from "node:assert/strict";
import test from "node:test";

import { createAppFactoryActions } from "./appFactoryActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("creates app factory jobs and refreshes the workspace list", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const actions = createAppFactoryActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      return {
        id: "app_factory_job_1",
        workspaceId: "workspace_1",
        status: "drafting",
        prompt: "Build notes",
        agentSessionId: "agent_session_1",
        draftDir: "E:/Drafts/app_factory_job_1/draft",
      };
    },
  });

  const job = await actions.createJob("workspace_1", { prompt: "Build notes", provider: "codex", target: "local" });

  assert.equal(job.id, "app_factory_job_1");
  assert.equal(job.agentSessionId, "agent_session_1");
  assert.deepEqual(calls, [
    {
      path: "/workspaces/workspace_1/app-factory/jobs",
      method: "POST",
      body: { prompt: "Build notes", provider: "codex", target: "local" },
    },
  ]);
  assert.equal(store.getState().appFactoryJobs.workspace_1[0].id, "app_factory_job_1");
  assert.equal(store.getState().appFactoryJobs.workspace_1[0].agentSessionId, "agent_session_1");
});

test("runs app factory job actions and stores returned jobs", async () => {
  const store = createWorkspaceStore({
    appFactoryJobs: {
      workspace_1: [
        {
          id: "app_factory_job_1",
          workspaceId: "workspace_1",
          status: "drafting",
          prompt: "Build notes",
          draftDir: "E:/Drafts/app_factory_job_1/draft",
        },
      ],
    },
  });
  const calls = [];
  const responses = {
    "/app-factory/jobs/app_factory_job_1/validate": {
      id: "app_factory_job_1",
      workspaceId: "workspace_1",
      status: "validated",
      prompt: "Build notes",
      draftDir: "E:/Drafts/app_factory_job_1/draft",
      manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
    },
    "/app-factory/jobs/app_factory_job_1/publish": {
      job: {
        id: "app_factory_job_1",
        workspaceId: "workspace_1",
        status: "published",
        prompt: "Build notes",
        draftDir: "E:/Drafts/app_factory_job_1/draft",
        installationId: "app_installation_1",
      },
      installation: {
        id: "app_installation_1",
        workspaceId: "workspace_1",
        status: "stopped",
        manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
      },
    },
    "/app-factory/jobs/app_factory_job_1/rollback": {
      job: {
        id: "app_factory_job_1",
        workspaceId: "workspace_1",
        status: "rolled_back",
        prompt: "Build notes",
        draftDir: "E:/Drafts/app_factory_job_1/draft",
        installationId: "app_installation_1",
      },
      installation: {
        id: "app_installation_1",
        workspaceId: "workspace_1",
        status: "stopped",
        manifest: { appId: "notes", name: "Notes", version: "0.0.9" },
      },
    },
    "/app-factory/jobs/app_factory_job_1/repair": {
      id: "app_factory_job_1",
      workspaceId: "workspace_1",
      status: "validation_failed",
      prompt: "Build notes",
      agentSessionId: "agent_session_1",
      draftDir: "E:/Drafts/app_factory_job_1/draft",
      validationError: "manifest file was not found",
    },
  };
  const actions = createAppFactoryActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      return responses[request.path];
    },
  });

  const validated = await actions.validateJob("app_factory_job_1");
  const published = await actions.publishJob("app_factory_job_1");
  const rolledBack = await actions.rollbackJob("app_factory_job_1");
  const repaired = await actions.repairJob("app_factory_job_1");

  assert.equal(validated.status, "validated");
  assert.equal(published.job.status, "published");
  assert.equal(rolledBack.job.status, "rolled_back");
  assert.equal(repaired.status, "validation_failed");
  assert.equal(repaired.agentSessionId, "agent_session_1");
  assert.deepEqual(
    calls.map((call) => ({ path: call.path, method: call.method, body: call.body })),
    [
      { path: "/app-factory/jobs/app_factory_job_1/validate", method: "POST", body: {} },
      { path: "/app-factory/jobs/app_factory_job_1/publish", method: "POST", body: {} },
      { path: "/app-factory/jobs/app_factory_job_1/rollback", method: "POST", body: {} },
      { path: "/app-factory/jobs/app_factory_job_1/repair", method: "POST", body: {} },
    ],
  );
  assert.equal(store.getState().appFactoryJobs.workspace_1[0].status, "validation_failed");
  assert.equal(store.getState().workspaceApps.workspace_1[0].id, "app_installation_1");
  assert.equal(store.getState().workspaceApps.workspace_1[0].manifest.version, "0.0.9");
});

test("reads app factory job logs without mutating job state", async () => {
  const store = createWorkspaceStore({
    appFactoryJobs: {
      workspace_1: [
        {
          id: "app_factory_job_1",
          workspaceId: "workspace_1",
          status: "validation_failed",
          prompt: "Build notes",
        },
      ],
    },
  });
  const calls = [];
  const actions = createAppFactoryActions({
    store,
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
    readJson: async (request) => {
      calls.push(request);
      return [
        { id: "app_factory_log_1", jobId: "app_factory_job_1", sequence: 1, level: "info", message: "Draft created" },
        { id: "app_factory_log_2", jobId: "app_factory_job_1", sequence: 2, level: "error", message: "manifest file was not found" },
      ];
    },
  });

  const logs = await actions.readJobLogs("app_factory_job_1");

  assert.equal(logs.length, 2);
  assert.deepEqual(calls, [{ path: "/app-factory/jobs/app_factory_job_1/logs", method: "GET" }]);
  assert.equal(store.getState().appFactoryJobLogs.app_factory_job_1[1].level, "error");
  assert.equal(store.getState().appFactoryJobs.workspace_1[0].status, "validation_failed");
});
