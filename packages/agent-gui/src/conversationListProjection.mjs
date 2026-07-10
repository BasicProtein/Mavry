const EMPTY_PREVIEW = "No messages yet";

export function buildConversationListProjection(input) {
  const messagesBySession = input.messagesBySession ?? {};
  const requestsBySession = input.requestsBySession ?? {};
  const activeSessionId = input.activeSessionId ?? "";
  const includeHidden = input.includeHidden ?? false;

  const items = (input.sessions ?? [])
    .filter((session) => includeHidden || session.status !== "hidden")
    .map((session) => {
      const messages = sortedMessages(messagesBySession[session.id] ?? []);
      const latestMessage = messages.at(-1);
      const updatedAt = session.updatedAt || session.createdAt || latestMessage?.createdAt || "";
      return {
        id: session.id,
        label: buildLabel(session),
        status: session.status,
        pinned: Boolean(session.pinned),
        active: session.id === activeSessionId,
        provider: session.provider,
        target: session.target,
        preview: latestMessage?.text || EMPTY_PREVIEW,
        latestVersion: latestMessage?.version ?? 0,
        pendingCount: countPendingRequests(requestsBySession[session.id]),
        updatedAt,
        sortTime: latestIso(updatedAt, latestMessage?.createdAt),
        actions: buildSessionActions(session),
      };
    });

  items.sort(compareItems);

  return { items };
}

function sortedMessages(messages) {
  return [...messages].sort((left, right) => left.version - right.version);
}

function buildLabel(session) {
  const provider = session.provider?.trim() ?? "";
  const target = session.target?.trim() ?? "";
  return target ? `${provider} / ${target}` : provider;
}

function countPendingRequests(requests) {
  const approvals = requests?.approvals ?? [];
  const interactive = requests?.interactive ?? [];
  return [...approvals, ...interactive].filter((request) => request.status === "pending").length;
}

function buildSessionActions(session) {
  const actions = [
    { id: session.pinned ? "unpin" : "pin", sessionId: session.id, disabled: false },
  ];
  if (session.status === "canceled") {
    actions.push({ id: "resume", sessionId: session.id, disabled: false });
  }
  if (session.status !== "hidden") {
    actions.push({ id: "open_window", sessionId: session.id, disabled: false });
    actions.push({ id: "hide", sessionId: session.id, disabled: false });
  }
  actions.push({ id: "delete", sessionId: session.id, disabled: false });
  return actions;
}

function compareItems(left, right) {
  return Number(right.pinned) - Number(left.pinned) || compareIsoDesc(left.sortTime, right.sortTime) || left.id.localeCompare(right.id);
}

function compareIsoDesc(left, right) {
  return Date.parse(right || 0) - Date.parse(left || 0);
}

function latestIso(left, right) {
  const leftTime = Date.parse(left || 0);
  const rightTime = Date.parse(right || 0);
  return rightTime > leftTime ? right : left;
}
