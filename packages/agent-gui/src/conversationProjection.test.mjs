import assert from "node:assert/strict";
import test from "node:test";

import { buildConversationProjection } from "./conversationProjection.mjs";

test("sorts messages by version and groups adjacent roles", () => {
  const projection = buildConversationProjection([
    { id: "m2", version: 2, role: "user", text: "second" },
    { id: "m1", version: 1, role: "user", text: "first" },
    { id: "m3", version: 3, role: "assistant", text: "queued" },
  ]);

  assert.deepEqual(
    projection.groups.map((group) => ({ role: group.role, ids: group.messages.map((message) => message.id) })),
    [
      { role: "user", ids: ["m1", "m2"] },
      { role: "assistant", ids: ["m3"] },
    ],
  );
  assert.equal(projection.latestVersion, 3);
});

test("marks assistant placeholder as pending", () => {
  const projection = buildConversationProjection([
    { id: "m1", version: 1, role: "assistant", text: "Request queued for provider processing." },
  ]);

  assert.equal(projection.groups[0].messages[0].pending, true);
});

test("projects tool calls and generated files into message activities", () => {
  const projection = buildConversationProjection([
    {
      id: "m1",
      sessionId: "session_1",
      version: 1,
      role: "assistant",
      text: "Updated the workspace.",
      toolCalls: [
        { id: "tool_1", name: "write_file", status: "completed", summary: "Wrote notes.md" },
        { id: "tool_2", name: "run_command", status: "running", terminalId: "terminal_1" },
      ],
      generatedFiles: [
        { id: "file_1", path: "notes.md", change: "created", summary: "Project notes" },
        { id: "file_2", path: "todo.md", change: "modified" },
      ],
    },
  ]);

  assert.deepEqual(projection.groups[0].messages[0].activities, [
    { id: "tool_1", type: "tool_call", title: "write_file", status: "completed", detail: "Wrote notes.md", actions: [] },
    {
      id: "tool_2",
      type: "tool_call",
      title: "run_command",
      status: "running",
      detail: "",
      actions: [{ id: "open_terminal", terminalId: "terminal_1", sessionId: "session_1", messageId: "m1", disabled: false }],
    },
    {
      id: "file_1",
      type: "generated_file",
      title: "notes.md",
      status: "created",
      detail: "Project notes",
      actions: [{ id: "open_file", path: "notes.md", sessionId: "session_1", messageId: "m1", disabled: false }],
    },
    {
      id: "file_2",
      type: "generated_file",
      title: "todo.md",
      status: "modified",
      detail: "",
      actions: [{ id: "open_file", path: "todo.md", sessionId: "session_1", messageId: "m1", disabled: false }],
    },
  ]);
  assert.equal(Object.hasOwn(projection.groups[0].messages[0], "toolCalls"), false);
  assert.equal(Object.hasOwn(projection.groups[0].messages[0], "generatedFiles"), false);
});
