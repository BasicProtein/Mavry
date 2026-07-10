import assert from "node:assert/strict";
import test from "node:test";

import { serializePromptDocument } from "./promptSerializer.mjs";

test("serializes text and file mentions into stable prompt text", () => {
  const prompt = serializePromptDocument({
    blocks: [
      { type: "text", text: "Review " },
      { type: "mention", kind: "file", id: "file_1", label: "README.md", href: "workspace://files/README.md" },
      { type: "text", text: " please" },
    ],
  });

  assert.equal(prompt, "Review @file(README.md:workspace://files/README.md) please");
});

test("skips visual metadata when serializing mentions", () => {
  const prompt = serializePromptDocument({
    blocks: [
      { type: "mention", kind: "task", id: "task_1", label: "Setup", icon: "unused", color: "blue" },
    ],
  });

  assert.equal(prompt, "@task(Setup:task_1)");
});

test("does not serialize local absolute paths from mentions", () => {
  const prompt = serializePromptDocument({
    blocks: [
      { type: "mention", kind: "file", id: "file_1", label: "notes.md", href: "C:/Users/LIN/notes.md" },
      { type: "text", text: " and " },
      { type: "mention", kind: "file", id: "file_2", label: "todo.md", href: "\\Users\\LIN\\todo.md" },
      { type: "text", text: " plus " },
      { type: "mention", kind: "file", id: "file_3", label: "draft.md", href: "file:///C:/Users/LIN/draft.md" },
    ],
  });

  assert.equal(prompt, "@file(notes.md:file_1) and @file(todo.md:file_2) plus @file(draft.md:file_3)");
});
