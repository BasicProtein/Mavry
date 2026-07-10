import assert from "node:assert/strict";
import test from "node:test";

import { createWorkspaceBackendReader, createWorkspaceBackendWriter } from "./workspaceBackendClient.mjs";

test("reads JSON from the daemon endpoint with bearer auth", async () => {
  const calls = [];
  const readJson = createWorkspaceBackendReader({
    endpoint: "http://127.0.0.1:49152/",
    token: "token-value",
    fetchImpl: async (url, options) => {
      calls.push({ url, options });
      return jsonResponse(200, [{ id: "task_1" }]);
    },
  });

  const data = await readJson({ path: "/workspaces/workspace_1/tasks" });

  assert.deepEqual(data, [{ id: "task_1" }]);
  assert.equal(calls[0].url, "http://127.0.0.1:49152/workspaces/workspace_1/tasks");
  assert.deepEqual(calls[0].options, {
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer token-value",
    },
  });
});

test("preserves query strings when reading JSON", async () => {
  let requestedUrl = "";
  const readJson = createWorkspaceBackendReader({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    fetchImpl: async (url) => {
      requestedUrl = url;
      return jsonResponse(200, []);
    },
  });

  await readJson({ path: "/agent-sessions/agent_session_1/messages?afterVersion=7" });

  assert.equal(requestedUrl, "http://127.0.0.1:49152/agent-sessions/agent_session_1/messages?afterVersion=7");
});

test("rejects paths that are not daemon relative reads", async () => {
  const readJson = createWorkspaceBackendReader({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    fetchImpl: async () => jsonResponse(200, []),
  });

  await assert.rejects(() => readJson({ path: "https://example.test/tasks" }), /daemon relative path/);
  await assert.rejects(() => readJson({ path: "//example.test/tasks" }), /daemon relative path/);
  await assert.rejects(() => readJson({ path: "/../tasks" }), /daemon relative path/);
});

test("throws a structured message when the daemon read fails", async () => {
  const readJson = createWorkspaceBackendReader({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    fetchImpl: async () => jsonResponse(503, { code: "daemon_unavailable", message: "Daemon unavailable" }),
  });

  await assert.rejects(() => readJson({ path: "/workspaces/workspace_1/tasks" }), /daemon_unavailable: Daemon unavailable/);
});

test("throws a clear message when daemon JSON cannot be decoded", async () => {
  const readJson = createWorkspaceBackendReader({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    fetchImpl: async () => ({
      ok: true,
      status: 200,
      async json() {
        throw new Error("Unexpected token");
      },
    }),
  });

  await assert.rejects(() => readJson({ path: "/workspaces/workspace_1/tasks" }), /daemon response was not valid JSON/);
});

test("writes JSON to the daemon endpoint with bearer auth", async () => {
  const calls = [];
  const writeJson = createWorkspaceBackendWriter({
    endpoint: "http://127.0.0.1:49152/",
    token: "token-value",
    fetchImpl: async (url, options) => {
      calls.push({ url, options });
      return jsonResponse(201, { id: "app_factory_job_1", status: "drafting" });
    },
  });

  const data = await writeJson({
    path: "/workspaces/workspace_1/app-factory/jobs",
    method: "POST",
    body: { prompt: "Build notes" },
  });

  assert.deepEqual(data, { id: "app_factory_job_1", status: "drafting" });
  assert.equal(calls[0].url, "http://127.0.0.1:49152/workspaces/workspace_1/app-factory/jobs");
  assert.deepEqual(calls[0].options, {
    method: "POST",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer token-value",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ prompt: "Build notes" }),
  });
});

function jsonResponse(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    async json() {
      return body;
    },
  };
}
