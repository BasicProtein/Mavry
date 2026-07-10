import { buildConversationProjection } from "./conversationProjection.mjs";
import { buildRequestProjection } from "./requestProjection.mjs";

export function buildSessionViewProjection(input) {
  if (!input.session) {
    return {
      header: null,
      timeline: { groups: [], latestVersion: 0 },
      requests: { items: [], pendingCount: 0 },
      empty: true,
    };
  }

  const timeline = buildConversationProjection(input.messages ?? []);
  return {
    header: {
      title: buildTitle(input.session),
      subtitle: buildSubtitle(input.session),
      sessionId: input.session.id,
      actions: buildLifecycleActions(input.session),
    },
    timeline,
    requests: buildRequestProjection(input.requests ?? {}, {
      sessionId: input.session.id,
      messageLookup: buildMessageLookup(input.messages ?? []),
    }),
    focus: buildFocusProjection(input.focus, timeline),
    empty: false,
  };
}

function buildTitle(session) {
  const provider = session.provider?.trim() ?? "";
  const target = session.target?.trim() ?? "";
  return target ? `${provider} / ${target}` : provider;
}

function buildSubtitle(session) {
  if (session.status === "failed" && session.statusReason) {
    return session.statusReason;
  }
  if (session.status === "waiting") {
    return "Waiting for user action";
  }
  if (session.status === "running") {
    return "Running";
  }
  return session.status;
}

function buildLifecycleActions(session) {
  if (session.status === "active" || session.status === "running") {
    return [{ id: "cancel", sessionId: session.id, disabled: false }];
  }

  if (session.status === "waiting" || session.status === "canceled" || session.status === "failed") {
    return [{ id: "resume", sessionId: session.id, disabled: false }];
  }

  return [];
}

function buildMessageLookup(messages) {
  return new Map((messages ?? []).map((message) => [message.id, message]));
}

function buildFocusProjection(focus, timeline) {
  if (!focus?.messageId) {
    return null;
  }
  const version = Number(focus.version ?? 0);
  for (const [groupIndex, group] of timeline.groups.entries()) {
    const messageIndex = group.messages.findIndex((message) => message.id === focus.messageId);
    if (messageIndex !== -1) {
      return {
        messageId: focus.messageId,
        version: Number.isFinite(version) ? version : 0,
        loaded: true,
        groupIndex,
        messageIndex,
        effect: buildFocusEffect(focus.messageId, version),
      };
    }
  }
  return {
    messageId: focus.messageId,
    version: Number.isFinite(version) ? version : 0,
    loaded: false,
    groupIndex: -1,
    messageIndex: -1,
  };
}

function buildFocusEffect(messageId, version) {
  const normalizedVersion = Number.isFinite(version) ? version : 0;
  return {
    id: "focus-message",
    targetId: `agent-message-${messageId}`,
    behavior: "scroll-into-view",
    block: "center",
    highlight: `agent-message-focus-${messageId}-v${normalizedVersion}`,
  };
}
