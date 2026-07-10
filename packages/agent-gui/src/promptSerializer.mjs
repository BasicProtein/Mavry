import { safeMentionHref } from "./mentionHref.mjs";

export function serializePromptDocument(document) {
  return document.blocks.map(serializeBlock).join("");
}

function serializeBlock(block) {
  if (block.type === "text") {
    return block.text ?? "";
  }
  if (block.type === "mention") {
    const target = safeMentionHref(block.href) || block.id;
    return `@${block.kind}(${block.label}:${target})`;
  }
  return "";
}
