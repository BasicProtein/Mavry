import assert from "node:assert/strict";
import test from "node:test";

import { appendText, buildComposerPayload, createComposerDraft, insertMention } from "./composerDraft.mjs";

test("appends text into a draft and builds a sendable payload", () => {
  const draft = appendText(createComposerDraft(), "Review the plan");
  const payload = buildComposerPayload(draft);

  assert.equal(payload.canSend, true);
  assert.equal(payload.text, "Review the plan");
  assert.deepEqual(payload.blocks, [{ type: "text", text: "Review the plan" }]);
});

test("inserts mentions without storing visual metadata in the prompt text", () => {
  const withText = appendText(createComposerDraft(), "Open ");
  const withMention = insertMention(withText, {
    kind: "file",
    id: "file_1",
    label: "README.md",
    href: "workspace://files/README.md",
    icon: "unused",
  });
  const draft = appendText(withMention, " next");
  const payload = buildComposerPayload(draft);

  assert.equal(payload.canSend, true);
  assert.equal(payload.text, "Open @file(README.md:workspace://files/README.md) next");
  assert.deepEqual(payload.blocks, [
    { type: "text", text: "Open " },
    { type: "mention", kind: "file", id: "file_1", label: "README.md", href: "workspace://files/README.md" },
    { type: "text", text: " next" },
  ]);
});

test("drops local absolute paths from inserted mentions", () => {
  const draft = insertMention(createComposerDraft(), {
    kind: "file",
    id: "file_1",
    label: "notes.md",
    href: "E:/Projects/Mavry/notes.md",
  });
  const payload = buildComposerPayload(draft);

  assert.deepEqual(payload.blocks, [{ type: "mention", kind: "file", id: "file_1", label: "notes.md" }]);
  assert.equal(payload.text, "@file(notes.md:file_1)");
});

test("keeps workspace-scoped mention hrefs", () => {
  const draft = insertMention(createComposerDraft(), {
    kind: "file",
    id: "file_1",
    label: "notes.md",
    href: "workspace://files/notes.md",
  });

  assert.deepEqual(buildComposerPayload(draft).blocks, [
    { type: "mention", kind: "file", id: "file_1", label: "notes.md", href: "workspace://files/notes.md" },
  ]);
});

test("blocks empty or whitespace-only drafts from sending", () => {
  const draft = appendText(createComposerDraft(), "   \n\t");
  const payload = buildComposerPayload(draft);

  assert.equal(payload.canSend, false);
  assert.equal(payload.text, "   \n\t");
});
