const PENDING_TEXT = "Request queued for provider processing.";

export function buildConversationProjection(messages) {
  const sorted = [...messages].sort((left, right) => left.version - right.version);
  const groups = [];

  for (const message of sorted) {
    const projected = {
      id: message.id,
      version: message.version,
      role: message.role,
      text: message.text,
      createdAt: message.createdAt ?? "",
      pending: message.role === "assistant" && message.text === PENDING_TEXT,
      activities: buildActivities(message),
    };
    const previous = groups.at(-1);
    if (previous?.role === projected.role) {
      previous.messages.push(projected);
      continue;
    }
    groups.push({
      role: projected.role,
      messages: [projected],
    });
  }

  return {
    groups,
    latestVersion: sorted.at(-1)?.version ?? 0,
  };
}

function buildActivities(message) {
  return [
    ...(message.toolCalls ?? []).map((call) => ({
      id: call.id,
      type: "tool_call",
      title: call.name,
      status: call.status,
      detail: call.summary ?? "",
      actions: buildToolCallActions(message, call),
    })),
    ...(message.generatedFiles ?? []).map((file) => ({
      id: file.id,
      type: "generated_file",
      title: file.path,
      status: file.change,
      detail: file.summary ?? "",
      actions: buildGeneratedFileActions(message, file),
    })),
  ];
}

function buildToolCallActions(message, call) {
  const terminalId = String(call.terminalId ?? "").trim();
  if (!terminalId) {
    return [];
  }
  return [{
    id: "open_terminal",
    terminalId,
    sessionId: message.sessionId ?? "",
    messageId: message.id ?? "",
    disabled: false,
  }];
}

function buildGeneratedFileActions(message, file) {
  const path = String(file.path ?? "").trim();
  if (!path) {
    return [];
  }
  return [{
    id: "open_file",
    path,
    sessionId: message.sessionId ?? "",
    messageId: message.id ?? "",
    disabled: false,
  }];
}
