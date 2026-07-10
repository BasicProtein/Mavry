import { createAgentGuiController } from "../../../../../../packages/agent-gui/src/agentGuiController.mjs";

import { createAgentGuiDesktopAdapter } from "./agentGuiDesktopAdapter.mjs";

export function createAgentGuiWorkspaceController({ store, actions, workspaceId, activeSessionId = "", selectedTargetId = "", nodeState = {} }) {
  const api = createAgentGuiDesktopAdapter({ store, actions });
  const focus = buildFocusFromNodeState(nodeState);
  const initialState = buildInitialStateFromStore(store, workspaceId);
  const controller = createAgentGuiController({
    api,
    workspaceId,
    activeSessionId,
    selectedTargetId,
    focusMessageId: focus.messageId,
    focusVersion: focus.version,
    ...initialState,
  });

  return {
    getState() {
      return controller.getState();
    },
    getView() {
      return controller.getView();
    },
    load() {
      return controller.load();
    },
    createSessionFromSelectedTarget() {
      return controller.createSessionFromSelectedTarget();
    },
    selectSession(sessionId) {
      return controller.selectSession(sessionId);
    },
    setSelectedTarget(targetId) {
      return controller.setSelectedTarget(targetId);
    },
    sendText(sessionId, text) {
      return controller.sendText(sessionId, text);
    },
    resolveApproval(sessionId, approvalId, status) {
      return controller.resolveApproval(sessionId, approvalId, status);
    },
    answerInteractive(sessionId, promptId, answer) {
      return controller.answerInteractive(sessionId, promptId, answer);
    },
    cancelSession(sessionId) {
      return controller.cancelSession(sessionId);
    },
    resumeSession(sessionId) {
      return controller.resumeSession(sessionId);
    },
    runConversationAction(action) {
      return controller.runConversationAction(action);
    },
    refreshAfterWorkspaceSync() {
      return controller.refreshActiveSession();
    },
    handleWorkspaceEvent(event) {
      return controller.handleWorkspaceEvent(event);
    },
  };
}

function buildInitialStateFromStore(store, workspaceId) {
  const state = store?.getState?.() ?? {};
  const sessions = Object.values(state.agentSessions ?? {}).filter((session) => session.workspaceId === workspaceId);
  const sessionIds = new Set(sessions.map((session) => session.id));
  return {
    initialTargets: Object.values(state.agentTargets ?? {}),
    initialSessions: sessions,
    initialMessagesBySession: Object.fromEntries(
      Object.entries(state.agentMessages ?? {}).filter(([sessionId]) => sessionIds.has(sessionId)),
    ),
    initialRequestsBySession: Object.fromEntries(
      Object.entries(state.agentRequests ?? {}).filter(([sessionId]) => sessionIds.has(sessionId)),
    ),
  };
}

function buildFocusFromNodeState(nodeState) {
  const messageId = typeof nodeState.messageId === "string" ? nodeState.messageId : "";
  const version = Number(nodeState.version ?? 0);
  return {
    messageId,
    version: Number.isFinite(version) ? version : 0,
  };
}
