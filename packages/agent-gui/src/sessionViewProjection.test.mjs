import assert from "node:assert/strict";
import test from "node:test";

import { buildSessionViewProjection } from "./sessionViewProjection.mjs";

test("builds a selected session view with timeline and pending requests", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_1",
      provider: "codex",
      target: "gpt-5.5",
      status: "active",
      createdAt: "2026-07-08T09:00:00.000Z",
      updatedAt: "2026-07-08T09:10:00.000Z",
    },
    messages: [
      { id: "m2", version: 2, role: "assistant", text: "Request queued for provider processing." },
      { id: "m1", version: 1, role: "user", text: "Summarize this file" },
    ],
    requests: {
      approvals: [{ id: "approval_1", kind: "command", summary: "Run tests", status: "pending" }],
      interactive: [{ id: "interactive_1", question: "Continue?", choices: ["Yes", "No"], status: "pending" }],
    },
  });

  assert.deepEqual(projection.header, {
    title: "codex / gpt-5.5",
    subtitle: "active",
    sessionId: "session_1",
    actions: [{ id: "cancel", sessionId: "session_1", disabled: false }],
  });
  assert.equal(projection.timeline.latestVersion, 2);
  assert.deepEqual(
    projection.timeline.groups.map((group) => group.role),
    ["user", "assistant"],
  );
  assert.equal(projection.timeline.groups[1].messages[0].pending, true);
  assert.equal(projection.requests.pendingCount, 2);
});


test("links pending requests to their source assistant messages", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_1",
      provider: "codex",
      target: "local",
      status: "waiting",
    },
    messages: [
      { id: "user_1", version: 1, role: "user", text: "Prepare release" },
      { id: "assistant_1", version: 2, role: "assistant", text: "I need permission to run validation." },
    ],
    requests: {
      approvals: [{ id: "approval_1", messageId: "assistant_1", kind: "command", summary: "Run validation", status: "pending" }],
      interactive: [],
    },
  });

  assert.deepEqual(projection.requests.items[0].source, {
    messageId: "assistant_1",
    version: 2,
    role: "assistant",
    preview: "I need permission to run validation.",
  });
  assert.deepEqual(projection.requests.items[0].focus, {
    id: "focus-message",
    sessionId: "session_1",
    messageId: "assistant_1",
    version: 2,
    disabled: false,
  });
});



test("builds a view effect for loaded focused messages", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_1",
      provider: "codex",
      target: "local",
      status: "waiting",
    },
    messages: [
      { id: "message_1", version: 1, role: "user", text: "Start" },
      { id: "message_2", version: 2, role: "assistant", text: "Approve command?" },
    ],
    requests: { approvals: [], interactive: [] },
    focus: { messageId: "message_2", version: 2 },
  });

  assert.deepEqual(projection.focus.effect, {
    id: "focus-message",
    targetId: "agent-message-message_2",
    behavior: "scroll-into-view",
    block: "center",
    highlight: "agent-message-focus-message_2-v2",
  });
});

test("marks focused messages that are not loaded yet", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_1",
      provider: "codex",
      target: "local",
      status: "waiting",
    },
    messages: [{ id: "message_1", version: 1, role: "user", text: "Start" }],
    requests: { approvals: [], interactive: [] },
    focus: { messageId: "message_missing", version: 9 },
  });

  assert.deepEqual(projection.focus, {
    messageId: "message_missing",
    version: 9,
    loaded: false,
    groupIndex: -1,
    messageIndex: -1,
  });
});

test("returns an empty view model when no session is selected", () => {
  const projection = buildSessionViewProjection({
    session: null,
    messages: [{ id: "m1", version: 1, role: "user", text: "Ignored" }],
    requests: {
      approvals: [{ id: "approval_1", kind: "command", summary: "Run tests", status: "pending" }],
    },
  });

  assert.deepEqual(projection, {
    header: null,
    timeline: { groups: [], latestVersion: 0 },
    requests: { items: [], pendingCount: 0 },
    empty: true,
  });
});

test("projects session lifecycle actions in the selected session header", () => {
  const activeProjection = buildSessionViewProjection({
    session: {
      id: "session_active",
      provider: "codex",
      target: "gpt-5.5",
      status: "active",
    },
  });
  const canceledProjection = buildSessionViewProjection({
    session: {
      id: "session_canceled",
      provider: "codex",
      target: "gpt-5.5",
      status: "canceled",
    },
  });

  assert.deepEqual(activeProjection.header.actions, [
    { id: "cancel", sessionId: "session_active", disabled: false },
  ]);
  assert.deepEqual(canceledProjection.header.actions, [
    { id: "resume", sessionId: "session_canceled", disabled: false },
  ]);
});

test("projects running session state with a cancel action", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_running",
      provider: "generic",
      target: "shell",
      status: "running",
    },
  });

  assert.equal(projection.header.subtitle, "Running");
  assert.deepEqual(projection.header.actions, [
    { id: "cancel", sessionId: "session_running", disabled: false },
  ]);
});

test("projects failed session reason and recovery action", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_failed",
      provider: "codex",
      target: "local",
      status: "failed",
      statusReason: "provider exited unexpectedly",
    },
  });

  assert.equal(projection.header.subtitle, "provider exited unexpectedly");
  assert.deepEqual(projection.header.actions, [
    { id: "resume", sessionId: "session_failed", disabled: false },
  ]);
});

test("projects waiting session state and recovery action", () => {
  const projection = buildSessionViewProjection({
    session: {
      id: "session_waiting",
      provider: "generic",
      target: "shell",
      status: "waiting",
    },
  });

  assert.equal(projection.header.subtitle, "Waiting for user action");
  assert.deepEqual(projection.header.actions, [
    { id: "resume", sessionId: "session_waiting", disabled: false },
  ]);
});
