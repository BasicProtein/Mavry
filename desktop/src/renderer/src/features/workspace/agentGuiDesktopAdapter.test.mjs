import assert from "node:assert/strict";
import test from "node:test";

import { createAgentGuiController } from "../../../../../../packages/agent-gui/src/agentGuiController.mjs";
import { createAgentActions } from "./agentActions.mjs";
import { createAgentGuiDesktopAdapter } from "./agentGuiDesktopAdapter.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("drives the agent GUI controller through desktop actions and workspace store", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  let approvalResolved = false;
  let sessionStatus = "active";
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=0") {
        return [
          { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
          { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting" },
        ];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=2") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=3") {
        return [{ id: "message_4", sessionId: "session_1", version: 4, role: "assistant", text: "Continued" }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=4") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        if (approvalResolved) {
          return { approvals: [], interactive: [] };
        }
        return { approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/session_1/input") {
        sessionStatus = "waiting";
        return [
          { id: "message_3", sessionId: "session_1", version: 3, role: "user", text: "Continue" },
        ];
      }
      if (request.path === "/agent-approvals/approval_1/resolve") {
        approvalResolved = true;
        sessionStatus = "active";
        return { id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "approved" };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });
  const api = createAgentGuiDesktopAdapter({ store, actions });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });

  let view = await controller.load();
  view = await controller.sendText("session_1", "Continue");
  view = await controller.resolveApproval("session_1", "approval_1", "approved");

  assert.deepEqual(reads.map((request) => request.path), [
    "/agent-targets",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=0",
    "/agent-sessions/session_1/requests",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=3",
    "/agent-sessions/session_1/requests",
    "/agent-sessions/session_1/messages?afterVersion=4",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/requests",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=4",
    "/agent-sessions/session_1/requests",
  ]);
  assert.deepEqual(writes.map((request) => request.path), [
    "/agent-sessions/session_1/input",
    "/agent-approvals/approval_1/resolve",
  ]);
  assert.deepEqual(
    store.getState().agentMessages.session_1.map((message) => message.id),
    ["message_1", "message_2", "message_3", "message_4"],
  );
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3", "message_4"],
  );
  assert.equal(view.selected.requests.pendingCount, 0);
});

test("routes session lifecycle actions through desktop actions and refreshes the controller view", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  let sessionStatus = "active";
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=0") {
        return [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/session_1/cancel") {
        sessionStatus = "canceled";
        return { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus };
      }
      if (request.path === "/agent-sessions/session_1/resume") {
        sessionStatus = "active";
        return { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: sessionStatus };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });
  const api = createAgentGuiDesktopAdapter({ store, actions });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });

  let view = await controller.load();
  assert.deepEqual(view.selected.header.actions, [{ id: "cancel", sessionId: "session_1", disabled: false }]);

  view = await controller.cancelSession("session_1");
  assert.equal(store.getState().agentSessions.session_1.status, "canceled");
  assert.deepEqual(view.selected.header.actions, [{ id: "resume", sessionId: "session_1", disabled: false }]);

  view = await controller.resumeSession("session_1");
  assert.equal(store.getState().agentSessions.session_1.status, "active");
  assert.deepEqual(view.selected.header.actions, [{ id: "cancel", sessionId: "session_1", disabled: false }]);

  assert.deepEqual(writes.map((request) => request.path), [
    "/agent-sessions/session_1/cancel",
    "/agent-sessions/session_1/resume",
  ]);
});

test("routes conversation row actions through desktop actions", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  const sessionsById = {
    session_1: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active", pinned: false },
    session_2: { id: "session_2", workspaceId: "workspace_1", provider: "codex", target: "local", status: "canceled", pinned: true },
  };
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return Object.values(sessionsById).filter((session) => session.status !== "deleted");
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=0") {
        return [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=1") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return { approvals: [], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-sessions/session_1/pin") {
        sessionsById.session_1 = { ...sessionsById.session_1, pinned: true };
        return sessionsById.session_1;
      }
      if (request.path === "/agent-sessions/session_2/unpin") {
        sessionsById.session_2 = { ...sessionsById.session_2, pinned: false };
        return sessionsById.session_2;
      }
      if (request.path === "/agent-sessions/session_2/hide") {
        sessionsById.session_2 = { ...sessionsById.session_2, status: "hidden" };
        return sessionsById.session_2;
      }
      if (request.path === "/agent-sessions/session_2") {
        sessionsById.session_2 = { ...sessionsById.session_2, status: "deleted" };
        return sessionsById.session_2;
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });
  const api = createAgentGuiDesktopAdapter({ store, actions });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1", activeSessionId: "session_1" });
  await controller.load();

  let view = await controller.runConversationAction({ id: "pin", sessionId: "session_1" });
  assert.equal(store.getState().agentSessions.session_1.pinned, true);
  assert.equal(view.conversations.items.find((item) => item.id === "session_1").pinned, true);

  view = await controller.runConversationAction({ id: "unpin", sessionId: "session_2" });
  assert.equal(store.getState().agentSessions.session_2.pinned, false);
  assert.equal(view.conversations.items.find((item) => item.id === "session_2").pinned, false);

  view = await controller.runConversationAction({ id: "hide", sessionId: "session_2" });
  assert.equal(store.getState().agentSessions.session_2.status, "hidden");
  assert.equal(view.conversations.items.some((item) => item.id === "session_2"), false);

  view = await controller.runConversationAction({ id: "delete", sessionId: "session_2" });
  assert.equal(store.getState().agentSessions.session_2.status, "deleted");
  assert.equal(view.conversations.items.some((item) => item.id === "session_2"), false);
  assert.deepEqual(writes.map((request) => [request.path, request.method, request.body]), [
    ["/agent-sessions/session_1/pin", "POST", {}],
    ["/agent-sessions/session_2/unpin", "POST", {}],
    ["/agent-sessions/session_2/hide", "POST", {}],
    ["/agent-sessions/session_2", "DELETE", {}],
  ]);
});
