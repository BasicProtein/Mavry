import { buildConversationListProjection } from "./conversationListProjection.mjs";
import { buildCreateSessionPayload, buildProviderTargetProjection } from "./providerTargetProjection.mjs";
import { buildSessionViewProjection } from "./sessionViewProjection.mjs";

export function createAgentGuiController({
  api,
  workspaceId,
  activeSessionId = "",
  selectedTargetId = "",
  focusMessageId = "",
  focusVersion = 0,
  initialTargets = [],
  initialSessions = [],
  initialMessagesBySession = {},
  initialRequestsBySession = {},
}) {
  const state = {
    activeSessionId,
    selectedTargetId,
    focusMessageId,
    focusVersion,
    targets: initialTargets.map((target) => ({ ...target })),
    targetsLoaded: initialTargets.length > 0,
    sessions: initialSessions.map((session) => ({ ...session })),
    messagesBySession: cloneMessagesBySession(initialMessagesBySession),
    requestsBySession: cloneRequestsBySession(initialRequestsBySession),
  };

  return {
    getState() {
      return cloneState(state);
    },
    getView() {
      return buildView(state);
    },
    async load() {
      state.targets = await api.listTargets();
      state.targetsLoaded = true;
      await refreshSessions(api, workspaceId, state);
      if (state.activeSessionId) {
        await refreshSessionDetails(api, state.activeSessionId, state);
      }
      return buildView(state);
    },
    async createSessionFromSelectedTarget() {
      const payload = buildCreateSessionPayload({
        workspaceId,
        selectedTargetId: state.selectedTargetId,
        targets: state.targets,
      });
      const session = await api.createSession(workspaceId, {
        provider: payload.provider,
        target: payload.target,
      });
      upsertSession(state, session);
      state.activeSessionId = session.id;
      await refreshSessionDetails(api, session.id, state);
      return buildView(state);
    },
    async selectSession(sessionId) {
      state.activeSessionId = sessionId;
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    setSelectedTarget(targetId) {
      state.selectedTargetId = targetId;
      return buildView(state);
    },
    async sendText(sessionId, text) {
      ensureSessionAcceptsInput(state, sessionId);
      const messages = await api.sendInput(sessionId, text);
      mergeMessages(state, sessionId, messages);
      await refreshSessions(api, workspaceId, state);
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    async resolveApproval(sessionId, approvalId, status) {
      const normalizedStatus = normalizeApprovalStatus(status);
      await api.resolveApproval(approvalId, normalizedStatus);
      await refreshSessions(api, workspaceId, state);
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    async answerInteractive(sessionId, promptId, answer) {
      const normalizedAnswer = normalizeInteractiveAnswer(state, sessionId, promptId, answer);
      await api.answerInteractive(promptId, normalizedAnswer);
      await refreshSessions(api, workspaceId, state);
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    async cancelSession(sessionId) {
      await api.cancelSession(sessionId);
      await refreshSessions(api, workspaceId, state);
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    async resumeSession(sessionId) {
      await api.resumeSession(sessionId);
      await refreshSessions(api, workspaceId, state);
      await refreshSessionDetails(api, sessionId, state);
      return buildView(state);
    },
    async runConversationAction(action = {}) {
      const sessionId = requiredActionValue(action.sessionId, "agent session id is required");
      switch (action.id) {
        case "pin":
          await api.pinSession(sessionId);
          break;
        case "unpin":
          await api.unpinSession(sessionId);
          break;
        case "resume":
          await api.resumeSession(sessionId);
          break;
        case "open_window":
          state.activeSessionId = sessionId;
          break;
        case "hide":
          await api.hideSession(sessionId);
          break;
        case "delete":
          await api.deleteSession(sessionId);
          break;
        default:
          throw new Error("agent conversation action is not supported");
      }
      await refreshSessions(api, workspaceId, state);
      if (state.activeSessionId) {
        await refreshSessionDetails(api, state.activeSessionId, state);
      }
      return buildView(state);
    },
    async refreshActiveSession() {
      await refreshSessions(api, workspaceId, state);
      if (state.activeSessionId) {
        await refreshSessionDetails(api, state.activeSessionId, state);
      }
      return buildView(state);
    },
    async handleWorkspaceEvent(event) {
      if (!eventAffectsActiveAgentSession(event, workspaceId, state.activeSessionId)) {
        return buildView(state);
      }
      if (!state.targetsLoaded) {
        state.targets = await api.listTargets();
        state.targetsLoaded = true;
      }
      await refreshSessions(api, workspaceId, state);
      if (state.activeSessionId) {
        await refreshSessionDetails(api, state.activeSessionId, state);
      }
      return buildView(state);
    },
  };
}

function buildView(state) {
  const targets = buildProviderTargetProjection({
    targets: state.targets,
    selectedTargetId: state.selectedTargetId,
  });
  state.selectedTargetId = targets.selectedTargetId;
  const activeSession = state.sessions.find((session) => session.id === state.activeSessionId) ?? null;
  return {
    targets,
    conversations: buildConversationListProjection({
      sessions: state.sessions,
      messagesBySession: state.messagesBySession,
      requestsBySession: state.requestsBySession,
      activeSessionId: state.activeSessionId,
    }),
    selected: buildSessionViewProjection({
      session: activeSession,
      messages: activeSession ? state.messagesBySession[activeSession.id] ?? [] : [],
      requests: activeSession ? state.requestsBySession[activeSession.id] ?? {} : {},
      focus: {
        messageId: state.focusMessageId,
        version: state.focusVersion,
      },
    }),
  };
}

async function refreshSessions(api, workspaceId, state) {
  state.sessions = await api.listSessions(workspaceId);
  const activeSession = state.sessions.find((session) => session.id === state.activeSessionId);
  if (!state.activeSessionId || !isSelectableSession(activeSession)) {
    state.activeSessionId = state.sessions.find(isSelectableSession)?.id ?? "";
  }
}

function isSelectableSession(session) {
  return Boolean(session) && session.status !== "hidden" && session.status !== "deleted";
}

async function refreshSessionDetails(api, sessionId, state) {
  const latestVersion = Math.max(0, ...(state.messagesBySession[sessionId] ?? []).map((message) => message.version ?? 0));
  const messages = await api.listMessages(sessionId, latestVersion);
  mergeMessages(state, sessionId, messages);
  await refreshRequests(api, sessionId, state);
}

async function refreshRequests(api, sessionId, state) {
  state.requestsBySession = {
    ...state.requestsBySession,
    [sessionId]: cloneRequests(await api.listRequests(sessionId)),
  };
}

function upsertSession(state, session) {
  const byId = new Map(state.sessions.map((existing) => [existing.id, { ...existing }]));
  byId.set(session.id, { ...session });
  state.sessions = [...byId.values()];
}

function mergeMessages(state, sessionId, messages) {
  const byId = new Map((state.messagesBySession[sessionId] ?? []).map((message) => [message.id, cloneMessage(message)]));
  for (const message of messages ?? []) {
    byId.set(message.id, cloneMessage(message));
  }
  state.messagesBySession = {
    ...state.messagesBySession,
    [sessionId]: [...byId.values()].sort((left, right) => (left.version ?? 0) - (right.version ?? 0)),
  };
}

function normalizeApprovalStatus(status) {
  const normalizedStatus = String(status ?? "").trim();
  if (normalizedStatus !== "approved" && normalizedStatus !== "denied") {
    throw new Error("approval status must be approved or denied");
  }
  return normalizedStatus;
}

function requiredActionValue(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}

function ensureSessionAcceptsInput(state, sessionId) {
  const session = state.sessions.find((item) => item.id === sessionId);
  if (!session || session.status !== "active") {
    throw new Error("agent session is not active");
  }
}

function normalizeInteractiveAnswer(state, sessionId, promptId, answer) {
  const normalizedAnswer = String(answer ?? "").trim();
  const prompt = (state.requestsBySession[sessionId]?.interactive ?? []).find((item) => item.id === promptId);
  const choices = prompt?.choices ?? [];
  if (choices.length === 0) {
    return normalizedAnswer;
  }
  for (const choice of choices) {
    const normalizedChoice = String(choice ?? "").trim();
    if (normalizedChoice === normalizedAnswer) {
      return normalizedChoice;
    }
  }
  throw new Error("interactive answer must match one of the choices");
}

function eventAffectsActiveAgentSession(event, workspaceId, activeSessionId) {
  if (!event || event.workspaceId !== workspaceId || !activeSessionId) {
    return false;
  }
  if (event.topic === "agent.session.changed") {
    const sessionId = event.payload?.sessionId;
    return !sessionId || sessionId === activeSessionId;
  }
  if (event.topic === "agent.message.changed" || event.topic === "agent.request.changed") {
    return event.payload?.sessionId === activeSessionId;
  }
  return false;
}

function cloneState(state) {
  return {
    activeSessionId: state.activeSessionId,
    selectedTargetId: state.selectedTargetId,
    focusMessageId: state.focusMessageId,
    focusVersion: state.focusVersion,
    targets: state.targets.map((target) => ({ ...target })),
    sessions: state.sessions.map((session) => ({ ...session })),
    messagesBySession: cloneMessagesBySession(state.messagesBySession),
    requestsBySession: cloneRequestsBySession(state.requestsBySession),
  };
}

function cloneMessagesBySession(messagesBySession) {
  return Object.fromEntries(
    Object.entries(messagesBySession ?? {}).map(([sessionId, messages]) => [
      sessionId,
      (messages ?? []).map(cloneMessage),
    ]),
  );
}

function cloneRequestsBySession(requestsBySession) {
  return Object.fromEntries(
    Object.entries(requestsBySession ?? {}).map(([sessionId, requests]) => [
      sessionId,
      cloneRequests(requests),
    ]),
  );
}

function cloneMessage(message) {
  return {
    ...message,
    toolCalls: message.toolCalls?.map((call) => ({ ...call })),
    generatedFiles: message.generatedFiles?.map((file) => ({ ...file })),
  };
}

function cloneRequests(requests) {
  return {
    approvals: (requests.approvals ?? []).map((approval) => ({ ...approval })),
    interactive: (requests.interactive ?? []).map((prompt) => ({
      ...prompt,
      choices: prompt.choices ? [...prompt.choices] : prompt.choices,
    })),
  };
}
