export function buildRequestProjection(requests, options = {}) {
  const approvals = (requests.approvals ?? [])
    .filter((approval) => approval.status === "pending")
    .map((approval) => ({
      id: approval.id,
      messageId: approval.messageId,
      type: "approval",
      title: approval.summary,
      detail: approval.kind,
      source: buildRequestSource(approval.messageId, options.messageLookup),
      focus: buildRequestFocus(approval.messageId, options),
      actions: [
        { id: "approve", approvalId: approval.id, status: "approved", disabled: false },
        { id: "deny", approvalId: approval.id, status: "denied", disabled: false },
      ],
    }));

  const interactive = (requests.interactive ?? [])
    .filter((prompt) => prompt.status === "pending")
    .map((prompt) => ({
      id: prompt.id,
      messageId: prompt.messageId,
      type: "interactive",
      title: prompt.question,
      detail: (prompt.choices ?? []).join(", "),
      source: buildRequestSource(prompt.messageId, options.messageLookup),
      focus: buildRequestFocus(prompt.messageId, options),
      actions: [
        {
          id: "answer",
          promptId: prompt.id,
          choices: prompt.choices ?? [],
          disabled: false,
        },
      ],
    }));

  const items = [...approvals, ...interactive];
  return {
    items,
    pendingCount: items.length,
  };
}

function buildRequestSource(messageId, messageLookup) {
  if (!messageId || !messageLookup) {
    return undefined;
  }
  const message = messageLookup.get?.(messageId) ?? messageLookup[messageId];
  if (!message) {
    return undefined;
  }
  return {
    messageId,
    version: message.version,
    role: message.role,
    preview: buildPreview(message.text),
  };
}

function buildRequestFocus(messageId, options) {
  const source = buildRequestSource(messageId, options.messageLookup);
  if (!source || !options.sessionId) {
    return undefined;
  }
  return {
    id: options.focusActionId ?? "focus-message",
    sessionId: options.sessionId,
    messageId,
    version: source.version,
    disabled: false,
  };
}

function buildPreview(text) {
  const normalized = String(text ?? "").replace(/\s+/g, " ").trim();
  if (normalized.length <= 120) {
    return normalized;
  }
  return `${normalized.slice(0, 117)}...`;
}
