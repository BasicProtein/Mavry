export function createAgentGuiDesktopAdapter({ store, actions }) {
  return {
    async listTargets() {
      return actions.loadTargets();
    },
    async listSessions(workspaceId) {
      const sessions = await actions.loadSessions(workspaceId);
      return sessions;
    },
    async listMessages(sessionId, afterVersion = 0) {
      const messages = await actions.loadMessages(sessionId, afterVersion);
      return messages;
    },
    async listRequests(sessionId) {
      return actions.loadRequests(sessionId);
    },
    async createSession(workspaceId, input) {
      return actions.createSession(workspaceId, input);
    },
    async sendInput(sessionId, text) {
      return actions.sendInput(sessionId, text);
    },
    async resolveApproval(approvalId, status) {
      const sessionId = findRequestSessionId(store.getState().agentRequests, "approvals", approvalId);
      return actions.resolveApproval(approvalId, { sessionId, status });
    },
    async answerInteractive(promptId, answer) {
      const sessionId = findRequestSessionId(store.getState().agentRequests, "interactive", promptId);
      return actions.answerInteractive(promptId, { sessionId, answer });
    },
    async cancelSession(sessionId) {
      return actions.cancelSession(sessionId);
    },
    async resumeSession(sessionId) {
      return actions.resumeSession(sessionId);
    },
    async pinSession(sessionId) {
      return actions.pinSession(sessionId);
    },
    async unpinSession(sessionId) {
      return actions.unpinSession(sessionId);
    },
    async hideSession(sessionId) {
      return actions.hideSession(sessionId);
    },
    async deleteSession(sessionId) {
      return actions.deleteSession(sessionId);
    },
  };
}

function findRequestSessionId(requestsBySession, collection, requestId) {
  for (const [sessionId, requests] of Object.entries(requestsBySession ?? {})) {
    if ((requests[collection] ?? []).some((request) => request.id === requestId)) {
      return sessionId;
    }
  }
  return "";
}
