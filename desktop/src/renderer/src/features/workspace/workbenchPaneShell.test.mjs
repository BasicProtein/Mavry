import assert from "node:assert/strict";
import test from "node:test";

import { createWorkbenchPaneShell } from "./workbenchPaneShell.mjs";

test("creates an executable shell for the active agent pane", async () => {
  const calls = [];
  const screenController = {
    async sendAgentText(sessionId, text, options) {
      calls.push(["sendAgentText", sessionId, text, options]);
      return { view: agentView("Waiting for user action", pendingRequests()) };
    },
    async resolveAgentApproval(sessionId, approvalId, status, options) {
      calls.push(["resolveAgentApproval", sessionId, approvalId, status, options]);
      return { view: agentView("active", { items: [], pendingCount: 0 }) };
    },
    async resumeAgentSession(sessionId, options) {
      calls.push(["resumeAgentSession", sessionId, options]);
      return { view: agentView("active", { items: [], pendingCount: 0 }) };
    },
  };
  const shell = createWorkbenchPaneShell({
    screen: {
      workbench: {
        activePane: {
          id: "agent-session:session_1",
          kind: "agent",
          title: "Agent",
          sessionId: "session_1",
          focus: { messageId: "message_2", version: 2 },
        },
      },
    },
    view: agentView("active", { items: [], pendingCount: 0 }),
    screenController,
  });

  let frame = shell.render();
  assert.equal(frame.kind, "agent");
  assert.equal(frame.pane.id, "agent-session:session_1");
  assert.equal(frame.agent.header.title, "generic / shell");
  assert.deepEqual(frame.agent.regions.map((region) => region.id), ["header", "requests", "timeline", "composer"]);

  frame = await shell.agent.submitText(" Run checks ");
  assert.equal(frame.agent.requests.pendingCount, 1);

  frame = await shell.agent.runRequestControl(frame.agent.requests.items[0].controls[0]);
  assert.equal(frame.agent.requests.pendingCount, 0);

  frame = await shell.agent.runHeaderCommand({ id: "resume", action: { id: "resume", sessionId: "session_1" } });
  assert.equal(frame.agent.header.subtitle, "active");
  assert.deepEqual(calls, [
    ["sendAgentText", "session_1", "Run checks", { messageId: "message_2", version: 2 }],
    ["resolveAgentApproval", "session_1", "approval_1", "approved", { messageId: "message_2", version: 2 }],
    ["resumeAgentSession", "session_1", { messageId: "message_2", version: 2 }],
  ]);
});

test("returns an inert shell when the active pane is not an agent pane", () => {
  const shell = createWorkbenchPaneShell({
    screen: {
      workbench: {
        activePane: {
          id: "terminal:term_1",
          kind: "terminal",
          title: "Shell",
          terminalId: "term_1",
        },
      },
    },
    screenController: {},
  });

  assert.deepEqual(shell.render(), {
    kind: "terminal",
    pane: {
      id: "terminal:term_1",
      kind: "terminal",
      title: "Shell",
      terminalId: "term_1",
    },
    agent: null,
  });
  assert.equal(shell.agent, null);
});

function pendingRequests() {
  return {
    pendingCount: 1,
    items: [
      {
        id: "approval_1",
        type: "approval",
        title: "Run checks",
        actions: [{ id: "approve", approvalId: "approval_1", status: "approved", disabled: false }],
      },
    ],
  };
}

function agentView(status, requests) {
  return {
    selected: {
      header: {
        title: "generic / shell",
        subtitle: status,
        sessionId: "session_1",
        actions: status === "active"
          ? [{ id: "cancel", sessionId: "session_1", disabled: false }]
          : [{ id: "resume", sessionId: "session_1", disabled: false }],
      },
      timeline: {
        groups: [
          { role: "user", messages: [{ id: "message_1", text: "Start" }] },
          { role: "assistant", messages: [{ id: "message_2", text: "Ready" }] },
        ],
        latestVersion: 2,
      },
      requests,
      focus: null,
      empty: false,
    },
  };
}
