import assert from "node:assert/strict";
import test from "node:test";

import { createAgentPaneShell } from "./agentPaneShell.mjs";

test("renders stable agent pane regions with executable command payloads", () => {
  const shell = createAgentPaneShell({
    paneId: "agent-session:session_1",
    view: agentView({
      status: "Waiting for user action",
      requests: {
        pendingCount: 2,
        items: [
          {
            id: "approval_1",
            type: "approval",
            title: "Run checks",
            detail: "command",
            actions: [
              { id: "approve", approvalId: "approval_1", status: "approved", disabled: false },
              { id: "deny", approvalId: "approval_1", status: "denied", disabled: false },
            ],
          },
          {
            id: "prompt_1",
            type: "interactive",
            title: "Choose target",
            actions: [{ id: "answer", promptId: "prompt_1", choices: ["desktop", "daemon"], disabled: false }],
          },
        ],
      },
      focus: { effect: { id: "focus-message", targetId: "agent-message-message_2" } },
    }),
    screenController: {},
  });

  const frame = shell.render();

  assert.equal(frame.paneId, "agent-session:session_1");
  assert.equal(frame.empty, false);
  assert.deepEqual(frame.regions.map((region) => [region.id, region.kind, region.visible]), [
    ["header", "agent-header", true],
    ["requests", "agent-requests", true],
    ["timeline", "agent-timeline", true],
    ["composer", "agent-composer", true],
  ]);
  assert.deepEqual(frame.header.commands, [
    {
      id: "resume",
      label: "Resume",
      disabled: false,
      run: {
        type: "agent.header",
        action: { id: "resume", sessionId: "session_1", disabled: false },
      },
    },
  ]);
  assert.deepEqual(frame.requests.items.map((item) => [item.id, item.kind, item.controls.map((control) => control.id)]), [
    ["approval_1", "approval", ["approve", "deny"]],
    ["prompt_1", "interactive", ["answer"]],
  ]);
  assert.deepEqual(frame.composer.submit, {
    type: "agent.composer",
    action: { id: "send-text", sessionId: "session_1", disabled: true },
  });
  assert.deepEqual(frame.effects, [{ id: "focus-message", targetId: "agent-message-message_2" }]);
});

test("routes composer and request controls through the workspace controller", async () => {
  const calls = [];
  const shell = createAgentPaneShell({
    paneId: "agent-session:session_1",
    nodeState: { messageId: "message_2", version: 2 },
    view: agentView({ status: "active", requests: { items: [], pendingCount: 0 } }),
    screenController: {
      async sendAgentText(sessionId, text, options) {
        calls.push(["sendAgentText", sessionId, text, options]);
        return { view: agentView({ status: "Waiting for user action", requests: pendingRequests() }) };
      },
      async resolveAgentApproval(sessionId, approvalId, status, options) {
        calls.push(["resolveAgentApproval", sessionId, approvalId, status, options]);
        return { view: agentView({ status: "active", requests: { items: [], pendingCount: 0 } }) };
      },
      async answerAgentInteractive(sessionId, promptId, answer, options) {
        calls.push(["answerAgentInteractive", sessionId, promptId, answer, options]);
        return { view: agentView({ status: "active", requests: { items: [], pendingCount: 0 } }) };
      },
      async runAgentActivityAction(action, options) {
        calls.push(["runAgentActivityAction", action, options]);
        return { screen: { workbench: { activePane: { kind: "files", path: "notes" } } } };
      },
    },
  });

  let frame = await shell.submitText(" Run checks ");
  assert.equal(frame.header.subtitle, "Waiting for user action");
  assert.equal(frame.requests.pendingCount, 2);

  frame = await shell.runRequestControl(frame.requests.items[0].controls[0]);
  assert.equal(frame.requests.pendingCount, 0);

  frame = await shell.submitText("Ask again");
  frame = await shell.runRequestControl(frame.requests.items[1].controls[0], "daemon");
  assert.equal(frame.requests.pendingCount, 0);

  const activityResult = await shell.runActivityCommand({ action: { id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" } });
  assert.equal(activityResult.screen.workbench.activePane.kind, "files");
  assert.deepEqual(calls, [
    ["sendAgentText", "session_1", "Run checks", { messageId: "message_2", version: 2 }],
    ["resolveAgentApproval", "session_1", "approval_1", "approved", { messageId: "message_2", version: 2 }],
    ["sendAgentText", "session_1", "Ask again", { messageId: "message_2", version: 2 }],
    ["answerAgentInteractive", "session_1", "prompt_1", "daemon", { messageId: "message_2", version: 2 }],
    ["runAgentActivityAction", { id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" }, { messageId: "message_2", version: 2 }],
  ]);
});

function pendingRequests() {
  return {
    pendingCount: 2,
    items: [
      {
        id: "approval_1",
        type: "approval",
        title: "Run checks",
        actions: [{ id: "approve", approvalId: "approval_1", status: "approved", disabled: false }],
      },
      {
        id: "prompt_1",
        type: "interactive",
        title: "Choose target",
        actions: [{ id: "answer", promptId: "prompt_1", choices: ["desktop", "daemon"], disabled: false }],
      },
    ],
  };
}

function agentView({ status, requests, focus = null }) {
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
      focus,
      empty: false,
    },
  };
}
