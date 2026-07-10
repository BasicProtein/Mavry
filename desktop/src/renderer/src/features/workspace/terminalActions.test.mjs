import assert from "node:assert/strict";
import test from "node:test";

import { createTerminalActions } from "./terminalActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("creates a terminal session and stores the returned snapshot", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const actions = createTerminalActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      return {
        id: "terminal_1",
        workspaceId: "workspace / 1",
        cwd: "E:/Project",
        columns: 100,
        rows: 32,
        status: "running",
      };
    },
  });

  const session = await actions.createTerminal("workspace / 1", {
    cwd: "E:/Project",
    columns: 100,
    rows: 32,
  });

  assert.equal(session.id, "terminal_1");
  assert.deepEqual(calls, [
    {
      path: "/workspaces/workspace%20%2F%201/terminals",
      method: "POST",
      body: { cwd: "E:/Project", columns: 100, rows: 32 },
    },
  ]);
  assert.equal(store.getState().terminalSessions.terminal_1.rows, 32);
});

test("runs terminal lifecycle commands and updates terminal state", async () => {
  const store = createWorkspaceStore({
    terminalSessions: {
      terminal_1: { id: "terminal_1", workspaceId: "workspace_1", columns: 80, rows: 24, status: "running" },
    },
  });
  const calls = [];
  const responses = {
    "/terminals/terminal%20%2F%201/input": { id: "entry_1", sessionId: "terminal / 1", direction: "input", data: "pwd\n", sequence: 1 },
    "/terminals/terminal%20%2F%201/output": { id: "entry_2", sessionId: "terminal / 1", direction: "output", data: "ok\n", sequence: 2 },
    "/terminals/terminal%20%2F%201/resize": { id: "terminal / 1", workspaceId: "workspace_1", columns: 120, rows: 40, status: "running" },
    "/terminals/terminal%20%2F%201/close": { id: "terminal / 1", workspaceId: "workspace_1", columns: 120, rows: 40, status: "closed" },
  };
  const actions = createTerminalActions({
    store,
    writeJson: async (request) => {
      calls.push(request);
      const response = responses[request.path];
      if (!response) {
        throw new Error(`unexpected write: ${request.path}`);
      }
      return response;
    },
  });

  const input = await actions.sendInput("terminal / 1", "pwd\n");
  const output = await actions.appendOutput("terminal / 1", "ok\n");
  const resized = await actions.resizeTerminal("terminal / 1", { columns: 120, rows: 40 });
  const closed = await actions.closeTerminal("terminal / 1");

  assert.equal(input.direction, "input");
  assert.equal(output.direction, "output");
  assert.equal(resized.columns, 120);
  assert.equal(closed.status, "closed");
  assert.deepEqual(calls, [
    { path: "/terminals/terminal%20%2F%201/input", method: "POST", body: { data: "pwd\n" } },
    { path: "/terminals/terminal%20%2F%201/output", method: "POST", body: { data: "ok\n" } },
    { path: "/terminals/terminal%20%2F%201/resize", method: "POST", body: { columns: 120, rows: 40 } },
    { path: "/terminals/terminal%20%2F%201/close", method: "POST", body: {} },
  ]);
  assert.equal(store.getState().terminalSessions["terminal / 1"].status, "closed");
});
