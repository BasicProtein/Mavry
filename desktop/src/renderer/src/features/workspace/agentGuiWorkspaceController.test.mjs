import assert from "node:assert/strict";
import test from "node:test";

import { createAgentActions } from "./agentActions.mjs";
import { createAgentGuiWorkspaceController } from "./agentGuiWorkspaceController.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";


test("loads an agent GUI view with focused workbench message state", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const actions = createAgentActions({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/agent-targets") {
        return [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }];
      }
      if (request.path === "/workspaces/workspace_1/agent-sessions") {
        return [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=0") {
        return [
          { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
          { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Approve command?" },
        ];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return {
          approvals: [{ id: "approval_1", messageId: "message_2", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
          interactive: [],
        };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });
  const controller = createAgentGuiWorkspaceController({
    store,
    actions,
    workspaceId: "workspace_1",
    activeSessionId: "session_1",
    nodeState: { messageId: "message_2", version: "2" },
  });

  const view = await controller.load();

  assert.deepEqual(
    pickFocusPosition(view.selected.focus),
    {
      messageId: "message_2",
      version: 2,
      loaded: true,
      groupIndex: 1,
      messageIndex: 0,
    },
  );
  assert.equal(view.selected.focus.effect.targetId, "agent-message-message_2");
  assert.deepEqual(reads.map((request) => request.path), [
    "/agent-targets",
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=0",
    "/agent-sessions/session_1/requests",
  ]);
});

test("loads an agent GUI view and refreshes it after workspace sync", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  const writes = [];
  let sessionStatus = "waiting";
  let requestsResolved = false;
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
        return sessionStatus === "active"
          ? [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued" }]
          : [];
      }
      if (request.path === "/agent-sessions/session_1/messages?afterVersion=3") {
        return [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return requestsResolved
          ? { approvals: [], interactive: [] }
          : { approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/agent-approvals/approval_1/resolve") {
        requestsResolved = true;
        sessionStatus = "active";
        return { id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "approved" };
      }
      throw new Error(`unexpected write ${request.path}`);
    },
  });
  const controller = createAgentGuiWorkspaceController({ store, actions, workspaceId: "workspace_1" });

  let view = await controller.load();
  assert.equal(view.selected.header.subtitle, "Waiting for user action");
  assert.equal(view.selected.requests.pendingCount, 1);

  view = await controller.resolveApproval("session_1", "approval_1", "approved");
  assert.equal(view.selected.requests.pendingCount, 0);

  view = await controller.refreshAfterWorkspaceSync();
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(view.selected.header.subtitle, "active");
  assert.deepEqual(writes.map((request) => request.path), ["/agent-approvals/approval_1/resolve"]);
  assert.deepEqual(reads.slice(-3).map((request) => request.path), [
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=3",
    "/agent-sessions/session_1/requests",
  ]);
});

test("refreshes an agent GUI view after a matching workspace event", async () => {
  const store = createWorkspaceStore();
  const reads = [];
  let sessionStatus = "waiting";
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
        return sessionStatus === "active"
          ? [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued" }]
          : [];
      }
      if (request.path === "/agent-sessions/session_1/requests") {
        return sessionStatus === "active"
          ? { approvals: [], interactive: [] }
          : { approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }], interactive: [] };
      }
      throw new Error(`unexpected read ${request.path}`);
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });
  const controller = createAgentGuiWorkspaceController({ store, actions, workspaceId: "workspace_1" });
  await controller.load();
  sessionStatus = "active";

  const view = await controller.handleWorkspaceEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "session_1", version: 3 },
  });

  assert.deepEqual(reads.slice(-3).map((request) => request.path), [
    "/workspaces/workspace_1/agent-sessions",
    "/agent-sessions/session_1/messages?afterVersion=2",
    "/agent-sessions/session_1/requests",
  ]);
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(view.selected.requests.pendingCount, 0);
});

function pickFocusPosition(focus) {
  return {
    messageId: focus.messageId,
    version: focus.version,
    loaded: focus.loaded,
    groupIndex: focus.groupIndex,
    messageIndex: focus.messageIndex,
  };
}
