import assert from "node:assert/strict";
import test from "node:test";

import { buildAgentPaneViewModel } from "./agentPaneViewModel.mjs";

test("builds renderer controls for an active agent pane", () => {
  const model = buildAgentPaneViewModel({
    selected: {
      header: {
        title: "generic / shell",
        subtitle: "active",
        sessionId: "session_1",
        actions: [{ id: "cancel", sessionId: "session_1", disabled: false }],
      },
      timeline: {
        groups: [
          { role: "user", messages: [{ id: "message_1", text: "Start" }] },
          { role: "assistant", messages: [{ id: "message_2", text: "Ready" }] },
        ],
        latestVersion: 2,
      },
      requests: { items: [], pendingCount: 0 },
      focus: null,
      empty: false,
    },
  });

  assert.equal(model.empty, false);
  assert.equal(model.header.title, "generic / shell");
  assert.deepEqual(model.header.commands, [
    { id: "cancel", label: "Cancel", action: { id: "cancel", sessionId: "session_1", disabled: false }, disabled: false },
  ]);
  assert.deepEqual(model.composer, {
    sessionId: "session_1",
    placeholder: "Message generic / shell",
    sendAction: { id: "send-text", sessionId: "session_1", disabled: false },
  });
  assert.equal(model.timeline.groups.length, 2);
});

test("builds request controls for approval and interactive items", () => {
  const model = buildAgentPaneViewModel({
    selected: {
      header: {
        title: "codex / local",
        subtitle: "Waiting for user action",
        sessionId: "session_1",
        actions: [{ id: "resume", sessionId: "session_1", disabled: false }],
      },
      timeline: { groups: [], latestVersion: 2 },
      requests: {
        pendingCount: 2,
        items: [
          {
            id: "approval_1",
            type: "approval",
            title: "Run tests",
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
      empty: false,
    },
  });

  assert.deepEqual(
    model.requests.items.map((item) => [item.id, item.kind, item.controls.map((control) => control.id)]),
    [
      ["approval_1", "approval", ["approve", "deny"]],
      ["prompt_1", "interactive", ["answer"]],
    ],
  );
  assert.deepEqual(model.requests.items[0].controls[0], {
    id: "approve",
    label: "Approve",
    requestId: "approval_1",
    run: { type: "approval", action: { id: "approve", approvalId: "approval_1", status: "approved", disabled: false } },
    disabled: false,
  });
  assert.deepEqual(model.requests.items[1].controls[0], {
    id: "answer",
    label: "Answer",
    requestId: "prompt_1",
    choices: ["desktop", "daemon"],
    run: { type: "interactive", action: { id: "answer", promptId: "prompt_1", choices: ["desktop", "daemon"], disabled: false } },
    disabled: false,
  });
  assert.equal(model.composer.sendAction.disabled, true);
  assert.equal(model.focusEffect.targetId, "agent-message-message_2");
});

test("disables the composer while the selected session is running", () => {
  const model = buildAgentPaneViewModel({
    selected: {
      header: {
        title: "generic / shell",
        subtitle: "Running",
        sessionId: "session_1",
        actions: [{ id: "cancel", sessionId: "session_1", disabled: false }],
      },
      timeline: { groups: [], latestVersion: 1 },
      requests: { items: [], pendingCount: 0 },
      focus: null,
      empty: false,
    },
  });

  assert.equal(model.composer.sendAction.disabled, true);
});

test("builds an empty model when no session is selected", () => {
  const model = buildAgentPaneViewModel({
    selected: {
      header: null,
      timeline: { groups: [], latestVersion: 0 },
      requests: { items: [], pendingCount: 0 },
      empty: true,
    },
  });

  assert.deepEqual(model, {
    empty: true,
    header: null,
    timeline: { groups: [], latestVersion: 0 },
    requests: { items: [], pendingCount: 0 },
    composer: { sessionId: "", placeholder: "", sendAction: { id: "send-text", sessionId: "", disabled: true } },
    focusEffect: null,
  });
});
