import assert from "node:assert/strict";
import test from "node:test";

import { createAgentActions } from "./agentActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("loads agent targets and creates workspace sessions", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      return [
        { id: "codex.local", provider: "codex", target: "local", status: "available", label: "Codex CLI" },
        { id: "generic.shell", provider: "generic", target: "shell", status: "available", label: "Shell" },
      ];
    },
    writeJson: async (request) => {
      writes.push(request);
      return {
        id: "agent_session_1",
        workspaceId: "workspace / 1",
        provider: "generic",
        target: "shell",
        status: "active",
      };
    },
  });

  const targets = await actions.loadTargets();
  const session = await actions.createSession("workspace / 1", { provider: "generic", target: "shell" });

  assert.equal(targets[0].id, "codex.local");
  assert.equal(session.id, "agent_session_1");
  assert.deepEqual(reads, [{ path: "/agent-targets", method: "GET" }]);
  assert.deepEqual(writes, [
    {
      path: "/workspaces/workspace%20%2F%201/agent-sessions",
      method: "POST",
      body: { provider: "generic", target: "shell" },
    },
  ]);
  assert.equal(store.getState().agentTargets["generic.shell"].label, "Shell");
  assert.equal(store.getState().agentSessions.agent_session_1.status, "active");
});

test("loads workspace agent sessions into the workspace store", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      return [
        { id: "agent_session_1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "active" },
      ];
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const sessions = await actions.loadSessions("workspace / 1");

  assert.deepEqual(reads, [{ path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" }]);
  assert.equal(sessions[0].id, "agent_session_1");
  assert.equal(store.getState().agentSessions.agent_session_1.target, "shell");
});


test("sends agent input and merges returned messages", async () => {
  const store = createWorkspaceStore({
    agentMessages: {
      agent_session_1: [{ id: "message_1", sessionId: "agent_session_1", version: 1, role: "user", text: "hello" }],
    },
  });
  const calls = [];
  const actions = createAgentActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      calls.push(request);
      return [
        { id: "message_2", sessionId: "agent_session_1", version: 2, role: "user", text: "build notes" },
        { id: "message_3", sessionId: "agent_session_1", version: 3, role: "assistant", text: "Queued." },
      ];
    },
  });

  const messages = await actions.sendInput("agent_session_1", "build notes");

  assert.equal(messages.length, 2);
  assert.deepEqual(calls, [
    {
      path: "/agent-sessions/agent_session_1/input",
      method: "POST",
      body: { text: "build notes" },
    },
  ]);
  assert.deepEqual(
    store.getState().agentMessages.agent_session_1.map((message) => message.id),
    ["message_1", "message_2", "message_3"],
  );
});

test("runs agent session lifecycle actions and updates session state", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      "agent session / 1": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
    },
  });
  const calls = [];
  const responses = {
    "/agent-sessions/agent%20session%20%2F%201/cancel": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "canceled" },
    "/agent-sessions/agent%20session%20%2F%201/resume": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
    "/agent-sessions/agent%20session%20%2F%201/pin": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active", pinned: true },
    "/agent-sessions/agent%20session%20%2F%201/unpin": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active", pinned: false },
    "/agent-sessions/agent%20session%20%2F%201/hide": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "hidden" },
    "/agent-sessions/agent%20session%20%2F%201": { id: "agent session / 1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "deleted" },
  };
  const actions = createAgentActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      calls.push(request);
      const response = responses[request.path];
      if (!response) {
        throw new Error(`unexpected write: ${request.path}`);
      }
      return response;
    },
  });

  await actions.cancelSession("agent session / 1");
  await actions.resumeSession("agent session / 1");
  await actions.pinSession("agent session / 1");
  await actions.unpinSession("agent session / 1");
  await actions.hideSession("agent session / 1");
  await actions.deleteSession("agent session / 1");

  assert.deepEqual(calls, [
    { path: "/agent-sessions/agent%20session%20%2F%201/cancel", method: "POST", body: {} },
    { path: "/agent-sessions/agent%20session%20%2F%201/resume", method: "POST", body: {} },
    { path: "/agent-sessions/agent%20session%20%2F%201/pin", method: "POST", body: {} },
    { path: "/agent-sessions/agent%20session%20%2F%201/unpin", method: "POST", body: {} },
    { path: "/agent-sessions/agent%20session%20%2F%201/hide", method: "POST", body: {} },
    { path: "/agent-sessions/agent%20session%20%2F%201", method: "DELETE", body: {} },
  ]);
  assert.equal(store.getState().agentSessions["agent session / 1"].status, "deleted");
});

test("handles agent requests and refreshes pending request state", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/agent_session_1/messages?afterVersion=0") {
        return [];
      }
      return {
        approvals: [{ id: "approval_1", sessionId: "agent_session_1", status: "pending" }],
        interactive: [{ id: "prompt_1", sessionId: "agent_session_1", status: "pending" }],
      };
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/agent_session_1/approvals") {
        return { id: "approval_1", sessionId: "agent_session_1", kind: "command", summary: "Run tests", status: "pending" };
      }
      if (request.path === "/agent-approvals/approval_1/resolve") {
        return { id: "approval_1", sessionId: "agent_session_1", kind: "command", summary: "Run tests", status: "approved" };
      }
      if (request.path === "/agent-sessions/agent_session_1/interactive") {
        return { id: "prompt_1", sessionId: "agent_session_1", question: "Continue?", status: "pending" };
      }
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", sessionId: "agent_session_1", question: "Continue?", status: "answered", answer: "yes" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.loadRequests("agent_session_1");
  await actions.createApproval("agent_session_1", { kind: "command", summary: "Run tests" });
  await actions.resolveApproval("approval_1", { sessionId: "agent_session_1", status: "approved" });
  await actions.createInteractive("agent_session_1", { question: "Continue?", choices: ["yes", "no"] });
  await actions.answerInteractive("prompt_1", { sessionId: "agent_session_1", answer: "yes" });

  assert.deepEqual(reads, [
    { path: "/agent-sessions/agent_session_1/requests", method: "GET" },
    { path: "/agent-sessions/agent_session_1/messages?afterVersion=0", method: "GET" },
    { path: "/agent-sessions/agent_session_1/requests", method: "GET" },
    { path: "/agent-sessions/agent_session_1/messages?afterVersion=0", method: "GET" },
    { path: "/agent-sessions/agent_session_1/requests", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    { path: "/agent-sessions/agent_session_1/approvals", method: "POST", body: { kind: "command", summary: "Run tests" } },
    { path: "/agent-approvals/approval_1/resolve", method: "POST", body: { status: "approved" } },
    { path: "/agent-sessions/agent_session_1/interactive", method: "POST", body: { question: "Continue?", choices: ["yes", "no"] } },
    { path: "/agent-interactive/prompt_1/answer", method: "POST", body: { answer: "yes" } },
  ]);
  assert.equal(store.getState().agentRequests.agent_session_1.approvals[0].id, "approval_1");
});

test("stores newly created agent requests immediately", async () => {
  const store = createWorkspaceStore();
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/approvals") {
        return { id: "approval_1", sessionId: "agent session / 1", kind: "command", summary: "Run tests", status: "pending" };
      }
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/interactive") {
        return { id: "prompt_1", sessionId: "agent session / 1", question: "Continue?", status: "pending" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.createApproval("agent session / 1", { kind: "command", summary: "Run tests" });
  await actions.createInteractive("agent session / 1", { question: "Continue?" });

  assert.deepEqual(writes, [
    { path: "/agent-sessions/agent%20session%20%2F%201/approvals", method: "POST", body: { kind: "command", summary: "Run tests" } },
    { path: "/agent-sessions/agent%20session%20%2F%201/interactive", method: "POST", body: { question: "Continue?", choices: [] } },
  ]);
  assert.deepEqual(
    store.getState().agentRequests["agent session / 1"].approvals.map((approval) => approval.id),
    ["approval_1"],
  );
  assert.deepEqual(
    store.getState().agentRequests["agent session / 1"].interactive.map((prompt) => prompt.id),
    ["prompt_1"],
  );
});

test("loads new agent messages after request actions are resolved", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      "agent session / 1": { id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      "agent session / 1": [
        { id: "message_1", sessionId: "agent session / 1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "agent session / 1", version: 2, role: "assistant", text: "Waiting" },
      ],
    },
  });
  const reads = [];
  const writes = [];
  let messageReads = 0;
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2") {
        messageReads += 1;
        return messageReads === 2
          ? [{ id: "message_3", sessionId: "agent session / 1", version: 3, role: "assistant", text: "Continued" }]
          : [];
      }
      if (request.path === "/workspaces/workspace%20%2F%201/agent-sessions") {
        return [{ id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: messageReads === 2 ? "active" : "waiting" }];
      }
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/requests") {
        return messageReads === 2
          ? { approvals: [], interactive: [] }
          : {
              approvals: [{ id: "approval_1", sessionId: "agent session / 1", status: "approved" }],
              interactive: [{ id: "prompt_1", sessionId: "agent session / 1", status: "pending" }],
            };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-approvals/approval_1/resolve") {
        return { id: "approval_1", sessionId: "agent session / 1", status: "approved" };
      }
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", sessionId: "agent session / 1", status: "answered", answer: "yes" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.resolveApproval("approval_1", { sessionId: "agent session / 1", status: "approved" });
  await actions.answerInteractive("prompt_1", { sessionId: "agent session / 1", answer: "yes" });

  assert.deepEqual(writes, [
    { path: "/agent-approvals/approval_1/resolve", method: "POST", body: { status: "approved" } },
    { path: "/agent-interactive/prompt_1/answer", method: "POST", body: { answer: "yes" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/requests", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/requests", method: "GET" },
  ]);
  assert.deepEqual(
    store.getState().agentMessages["agent session / 1"].map((message) => message.id),
    ["message_1", "message_2", "message_3"],
  );
});

test("refreshes session and pending requests after request actions resume runtime", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      "agent session / 1": { id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      "agent session / 1": [
        { id: "message_1", sessionId: "agent session / 1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "agent session / 1", version: 2, role: "assistant", text: "Waiting" },
      ],
    },
    agentRequests: {
      "agent session / 1": {
        approvals: [{ id: "approval_1", sessionId: "agent session / 1", kind: "command", summary: "Run tests", status: "approved" }],
        interactive: [{ id: "prompt_1", sessionId: "agent session / 1", question: "Continue?", status: "pending" }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2") {
        return [{ id: "message_3", sessionId: "agent session / 1", version: 3, role: "assistant", text: "Continued" }];
      }
      if (request.path === "/workspaces/workspace%20%2F%201/agent-sessions") {
        return [{ id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "active" }];
      }
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", sessionId: "agent session / 1", status: "answered", answer: "yes" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.answerInteractive("prompt_1", { sessionId: "agent session / 1", answer: "yes" });

  assert.deepEqual(writes, [
    { path: "/agent-interactive/prompt_1/answer", method: "POST", body: { answer: "yes" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/requests", method: "GET" },
  ]);
  assert.equal(store.getState().agentSessions["agent session / 1"].status, "active");
  assert.deepEqual(store.getState().agentRequests["agent session / 1"], { approvals: [], interactive: [] });
  assert.deepEqual(
    store.getState().agentMessages["agent session / 1"].map((message) => message.id),
    ["message_1", "message_2", "message_3"],
  );
});

test("uses response session ids to refresh after request actions", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      "agent session / 1": { id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      "agent session / 1": [
        { id: "message_1", sessionId: "agent session / 1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "agent session / 1", version: 2, role: "assistant", text: "Waiting" },
      ],
    },
    agentRequests: {
      "agent session / 1": {
        approvals: [{ id: "approval_1", sessionId: "agent session / 1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [{ id: "prompt_1", sessionId: "agent session / 1", question: "Continue?", status: "pending" }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2") {
        return [{ id: "message_3", sessionId: "agent session / 1", version: 3, role: "assistant", text: "Continued" }];
      }
      if (request.path === "/workspaces/workspace%20%2F%201/agent-sessions") {
        return [{ id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "active" }];
      }
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-interactive/prompt_1/answer") {
        return { id: "prompt_1", sessionId: "agent session / 1", status: "answered", answer: "yes" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.answerInteractive("prompt_1", { answer: "yes" });

  assert.deepEqual(writes, [
    { path: "/agent-interactive/prompt_1/answer", method: "POST", body: { answer: "yes" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/requests", method: "GET" },
  ]);
  assert.equal(store.getState().agentSessions["agent session / 1"].status, "active");
  assert.deepEqual(store.getState().agentRequests["agent session / 1"], { approvals: [], interactive: [] });
  assert.deepEqual(
    store.getState().agentMessages["agent session / 1"].map((message) => message.id),
    ["message_1", "message_2", "message_3"],
  );
});

test("refreshes canceled session and clears requests after approval denial", async () => {
  const store = createWorkspaceStore({
    agentSessions: {
      "agent session / 1": { id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "waiting" },
    },
    agentMessages: {
      "agent session / 1": [
        { id: "message_1", sessionId: "agent session / 1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "agent session / 1", version: 2, role: "assistant", text: "Waiting" },
      ],
    },
    agentRequests: {
      "agent session / 1": {
        approvals: [{ id: "approval_1", sessionId: "agent session / 1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [{ id: "prompt_1", sessionId: "agent session / 1", question: "Continue?", status: "pending" }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2") {
        return [];
      }
      if (request.path === "/workspaces/workspace%20%2F%201/agent-sessions") {
        return [{ id: "agent session / 1", workspaceId: "workspace / 1", provider: "generic", target: "shell", status: "canceled", statusReason: "approval denied" }];
      }
      if (request.path === "/agent-sessions/agent%20session%20%2F%201/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-approvals/approval_1/resolve") {
        return { id: "approval_1", sessionId: "agent session / 1", status: "denied" };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  await actions.resolveApproval("approval_1", { sessionId: "agent session / 1", status: "denied" });

  assert.deepEqual(writes, [
    { path: "/agent-approvals/approval_1/resolve", method: "POST", body: { status: "denied" } },
  ]);
  assert.deepEqual(reads, [
    { path: "/agent-sessions/agent%20session%20%2F%201/messages?afterVersion=2", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/agent-sessions", method: "GET" },
    { path: "/agent-sessions/agent%20session%20%2F%201/requests", method: "GET" },
  ]);
  assert.equal(store.getState().agentSessions["agent session / 1"].status, "canceled");
  assert.equal(store.getState().agentSessions["agent session / 1"].statusReason, "approval denied");
  assert.deepEqual(store.getState().agentRequests["agent session / 1"], { approvals: [], interactive: [] });
  assert.deepEqual(
    store.getState().agentMessages["agent session / 1"].map((message) => message.id),
    ["message_1", "message_2"],
  );
});
