import { serializePromptDocument } from "./promptSerializer.mjs";
import { safeMentionHref } from "./mentionHref.mjs";

export function createComposerDraft() {
  return { blocks: [] };
}

export function appendText(draft, text) {
  if (!text) {
    return cloneDraft(draft);
  }

  const blocks = [...(draft.blocks ?? [])];
  const last = blocks.at(-1);
  if (last?.type === "text") {
    blocks[blocks.length - 1] = { ...last, text: `${last.text ?? ""}${text}` };
  } else {
    blocks.push({ type: "text", text });
  }
  return { blocks };
}

export function insertMention(draft, mention) {
  const href = safeMentionHref(mention.href);
  return {
    blocks: [
      ...(draft.blocks ?? []).map(cloneBlock),
      {
        type: "mention",
        kind: mention.kind,
        id: mention.id,
        label: mention.label,
        ...(href ? { href } : {}),
      },
    ],
  };
}

export function buildComposerPayload(draft) {
  const blocks = (draft.blocks ?? []).map(cloneBlock);
  const text = serializePromptDocument({ blocks });
  return {
    blocks,
    text,
    canSend: text.trim().length > 0,
  };
}

function cloneDraft(draft) {
  return { blocks: (draft.blocks ?? []).map(cloneBlock) };
}

function cloneBlock(block) {
  return { ...block };
}
