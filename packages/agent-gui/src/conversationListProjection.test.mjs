import assert from "node:assert/strict";
import test from "node:test";

import { buildConversationListProjection } from "./conversationListProjection.mjs";

test("orders active sessions by most recent activity and marks the active item", () => {
  const projection = buildConversationListProjection({
    sessions: [
      {
        id: "session_old",
        provider: "codex",
        target: "gpt-5.5",
        status: "active",
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:10:00.000Z",
      },
      {
        id: "session_new",
        provider: "claude",
        target: "sonnet",
        status: "active",
        createdAt: "2026-07-08T09:05:00.000Z",
        updatedAt: "2026-07-08T09:20:00.000Z",
      },
    ],
    messagesBySession: {
      session_old: [{ version: 1, role: "user", text: "Earlier work", createdAt: "2026-07-08T09:11:00.000Z" }],
      session_new: [{ version: 2, role: "assistant", text: "Latest update", createdAt: "2026-07-08T09:30:00.000Z" }],
    },
    requestsBySession: {},
    activeSessionId: "session_old",
  });

  assert.deepEqual(
    projection.items.map((item) => ({ id: item.id, active: item.active })),
    [
      { id: "session_new", active: false },
      { id: "session_old", active: true },
    ],
  );
});

test("builds labels, previews, and pending counts for each session", () => {
  const projection = buildConversationListProjection({
    sessions: [
      {
        id: "session_1",
        provider: "codex",
        target: "gpt-5.5",
        status: "active",
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:10:00.000Z",
      },
    ],
    messagesBySession: {
      session_1: [
        { version: 1, role: "user", text: "First note", createdAt: "2026-07-08T09:01:00.000Z" },
        {
          version: 2,
          role: "assistant",
          text: "This is a longer assistant response that should be shortened for a compact list row.",
          createdAt: "2026-07-08T09:02:00.000Z",
        },
      ],
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", status: "pending", summary: "Run command" }],
        interactive: [
          { id: "interactive_1", status: "answered", question: "Continue?" },
          { id: "interactive_2", status: "pending", question: "Choose path" },
        ],
      },
    },
  });

  assert.deepEqual(projection.items[0], {
    id: "session_1",
    label: "codex / gpt-5.5",
    status: "active",
    pinned: false,
    active: false,
    provider: "codex",
    target: "gpt-5.5",
    preview: "This is a longer assistant response that should be shortened for a compact list row.",
    latestVersion: 2,
    pendingCount: 2,
    updatedAt: "2026-07-08T09:10:00.000Z",
    sortTime: "2026-07-08T09:10:00.000Z",
    actions: [
      { id: "pin", sessionId: "session_1", disabled: false },
      { id: "open_window", sessionId: "session_1", disabled: false },
      { id: "hide", sessionId: "session_1", disabled: false },
      { id: "delete", sessionId: "session_1", disabled: false },
    ],
  });
});

test("filters hidden sessions and keeps empty sessions readable", () => {
  const projection = buildConversationListProjection({
    sessions: [
      {
        id: "session_1",
        provider: "codex",
        target: "gpt-5.5",
        status: "hidden",
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:10:00.000Z",
      },
      {
        id: "session_2",
        provider: "generic",
        target: "",
        status: "active",
        createdAt: "2026-07-08T09:05:00.000Z",
        updatedAt: "",
      },
    ],
    messagesBySession: {},
    requestsBySession: {},
    includeHidden: false,
  });

  assert.deepEqual(projection.items, [
    {
      id: "session_2",
      label: "generic",
      status: "active",
      pinned: false,
      active: false,
      provider: "generic",
      target: "",
      preview: "No messages yet",
      latestVersion: 0,
      pendingCount: 0,
      updatedAt: "2026-07-08T09:05:00.000Z",
      sortTime: "2026-07-08T09:05:00.000Z",
      actions: [
        { id: "pin", sessionId: "session_2", disabled: false },
        { id: "open_window", sessionId: "session_2", disabled: false },
        { id: "hide", sessionId: "session_2", disabled: false },
        { id: "delete", sessionId: "session_2", disabled: false },
      ],
    },
  ]);
});

test("projects pinned sessions before recents and exposes session row actions", () => {
  const projection = buildConversationListProjection({
    sessions: [
      {
        id: "session_recent",
        provider: "codex",
        target: "gpt-5.5",
        status: "active",
        pinned: false,
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:30:00.000Z",
      },
      {
        id: "session_pinned",
        provider: "claude",
        target: "sonnet",
        status: "active",
        pinned: true,
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:10:00.000Z",
      },
      {
        id: "session_canceled",
        provider: "generic",
        target: "shell",
        status: "canceled",
        createdAt: "2026-07-08T09:00:00.000Z",
        updatedAt: "2026-07-08T09:20:00.000Z",
      },
    ],
    includeHidden: true,
    messagesBySession: {},
    requestsBySession: {},
  });

  assert.deepEqual(
    projection.items.map((item) => item.id),
    ["session_pinned", "session_recent", "session_canceled"],
  );
  assert.deepEqual(projection.items[0].actions, [
    { id: "unpin", sessionId: "session_pinned", disabled: false },
    { id: "open_window", sessionId: "session_pinned", disabled: false },
    { id: "hide", sessionId: "session_pinned", disabled: false },
    { id: "delete", sessionId: "session_pinned", disabled: false },
  ]);
  assert.deepEqual(projection.items[1].actions, [
    { id: "pin", sessionId: "session_recent", disabled: false },
    { id: "open_window", sessionId: "session_recent", disabled: false },
    { id: "hide", sessionId: "session_recent", disabled: false },
    { id: "delete", sessionId: "session_recent", disabled: false },
  ]);
  assert.deepEqual(projection.items[2].actions, [
    { id: "pin", sessionId: "session_canceled", disabled: false },
    { id: "resume", sessionId: "session_canceled", disabled: false },
    { id: "open_window", sessionId: "session_canceled", disabled: false },
    { id: "hide", sessionId: "session_canceled", disabled: false },
    { id: "delete", sessionId: "session_canceled", disabled: false },
  ]);
});
