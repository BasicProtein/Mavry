import assert from "node:assert/strict";
import test from "node:test";

import { buildRequestProjection } from "./requestProjection.mjs";

test("projects pending approvals before interactive prompts", () => {
  const projection = buildRequestProjection({
    approvals: [{ id: "approval_1", kind: "command", summary: "Run tests", status: "pending" }],
    interactive: [{ id: "interactive_1", question: "Continue?", status: "pending" }],
  });

  assert.deepEqual(
    projection.items.map((item) => item.id),
    ["approval_1", "interactive_1"],
  );
  assert.equal(projection.pendingCount, 2);
});

test("projects actions for pending approvals and interactive prompts", () => {
  const projection = buildRequestProjection({
    approvals: [{ id: "approval_1", kind: "command", summary: "Run tests", status: "pending" }],
    interactive: [
      {
        id: "interactive_1",
        question: "Choose path",
        choices: ["Proceed", "Hold"],
        status: "pending",
      },
    ],
  });

  assert.deepEqual(projection.items[0].actions, [
    { id: "approve", approvalId: "approval_1", status: "approved", disabled: false },
    { id: "deny", approvalId: "approval_1", status: "denied", disabled: false },
  ]);
  assert.deepEqual(projection.items[1].actions, [
    {
      id: "answer",
      promptId: "interactive_1",
      choices: ["Proceed", "Hold"],
      disabled: false,
    },
  ]);
});

test("preserves message ids on pending request items", () => {
  const projection = buildRequestProjection({
    approvals: [{ id: "approval_1", messageId: "message_1", kind: "command", summary: "Run tests", status: "pending" }],
    interactive: [{ id: "interactive_1", messageId: "message_2", question: "Continue?", status: "pending" }],
  });

  assert.equal(projection.items[0].messageId, "message_1");
  assert.equal(projection.items[1].messageId, "message_2");
});

test("excludes resolved requests from pending projection", () => {
  const projection = buildRequestProjection({
    approvals: [{ id: "approval_1", kind: "command", summary: "Run tests", status: "approved" }],
    interactive: [{ id: "interactive_1", question: "Continue?", status: "answered" }],
  });

  assert.equal(projection.pendingCount, 0);
  assert.deepEqual(projection.items, []);
});
