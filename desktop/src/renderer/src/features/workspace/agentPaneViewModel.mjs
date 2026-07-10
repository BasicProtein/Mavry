export function buildAgentPaneViewModel(view) {
  const selected = view?.selected ?? {};
  if (!selected.header) {
    return emptyModel();
  }

  return {
    empty: Boolean(selected.empty),
    conversations: buildConversations(view?.conversations),
    header: buildHeader(selected.header),
    timeline: cloneTimeline(selected.timeline),
    requests: buildRequests(selected.requests),
    composer: buildComposer(selected.header),
    focusEffect: selected.focus?.effect ? { ...selected.focus.effect } : null,
  };
}

function buildConversations(conversations) {
  return {
    items: (conversations?.items ?? []).map((item) => ({
      ...item,
      actions: (item.actions ?? []).map((action) => ({
        id: action.id,
        label: commandLabel(action.id),
        sessionId: action.sessionId,
        disabled: Boolean(action.disabled),
        run: { type: "agent.conversation", action: cloneAction(action) },
      })),
    })),
  };
}

function buildHeader(header) {
  return {
    title: header.title ?? "",
    subtitle: header.subtitle ?? "",
    sessionId: header.sessionId ?? "",
    commands: (header.actions ?? []).map((action) => ({
      id: action.id,
      label: commandLabel(action.id),
      action: { ...action },
      disabled: Boolean(action.disabled),
    })),
  };
}

function buildRequests(requests) {
  const items = (requests?.items ?? []).map((item) => ({
    id: item.id,
    kind: item.type,
    title: item.title ?? "",
    detail: item.detail ?? "",
    source: item.source ? { ...item.source } : undefined,
    focus: buildRequestFocusControl(item),
    controls: buildRequestControls(item),
  }));
  return {
    items,
    pendingCount: Number(requests?.pendingCount ?? items.length),
  };
}

function buildRequestFocusControl(item) {
  if (!item.focus || item.focus.disabled) {
    return undefined;
  }
  return {
    id: item.focus.id,
    label: commandLabel(item.focus.id),
    requestId: item.id,
    run: { type: item.type, action: cloneAction(item.focus) },
    disabled: false,
  };
}

function buildRequestControls(item) {
  return (item.actions ?? []).map((action) => ({
    id: action.id,
    label: commandLabel(action.id),
    requestId: item.id,
    ...(action.choices ? { choices: [...action.choices] } : {}),
    run: { type: item.type, action: cloneAction(action) },
    disabled: Boolean(action.disabled),
  }));
}

function buildComposer(header) {
  const sessionId = header.sessionId ?? "";
  const disabled = header.subtitle === "Waiting for user action" || header.subtitle === "Running" || !sessionId;
  return {
    sessionId,
    placeholder: sessionId ? `Message ${header.title ?? "agent"}` : "",
    sendAction: { id: "send-text", sessionId, disabled },
  };
}

function cloneTimeline(timeline) {
  return {
    groups: (timeline?.groups ?? []).map((group) => ({
      ...group,
      messages: (group.messages ?? []).map((message) => ({ ...message })),
    })),
    latestVersion: Number(timeline?.latestVersion ?? 0),
  };
}

function cloneAction(action) {
  const cloned = {
    ...action,
  };
  if (action.choices) {
    cloned.choices = [...action.choices];
  }
  return cloned;
}

function commandLabel(id) {
  switch (id) {
    case "approve":
      return "Approve";
    case "deny":
      return "Deny";
    case "answer":
      return "Answer";
    case "cancel":
      return "Cancel";
    case "resume":
      return "Resume";
    default:
      return titleCase(id);
  }
}

function titleCase(value) {
  const normalized = String(value ?? "").replace(/[-_]+/g, " ").trim();
  if (!normalized) {
    return "";
  }
  return normalized.slice(0, 1).toUpperCase() + normalized.slice(1);
}

function emptyModel() {
  return {
    empty: true,
    conversations: { items: [] },
    header: null,
    timeline: { groups: [], latestVersion: 0 },
    requests: { items: [], pendingCount: 0 },
    composer: { sessionId: "", placeholder: "", sendAction: { id: "send-text", sessionId: "", disabled: true } },
    focusEffect: null,
  };
}
