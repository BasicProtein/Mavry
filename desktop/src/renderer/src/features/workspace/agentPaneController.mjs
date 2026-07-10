export function createAgentPaneController({ screenController, sessionId, nodeState = {} }) {
  const focusOptions = normalizeNodeState(nodeState);

  return {
    async sendText(text) {
      const normalizedText = String(text ?? "").trim();
      if (!normalizedText) {
        throw new Error("agent text is required");
      }
      return screenController.sendAgentText(requireSessionId(sessionId), normalizedText, focusOptions);
    },
    async runRequestAction(requestItem) {
      const action = requestItem?.action ?? firstEnabledAction(requestItem?.actions);
      if (requestItem?.type === "approval" && (action.id === "approve" || action.id === "deny")) {
        return screenController.resolveAgentApproval(
          requireSessionId(sessionId),
          requireValue(action.approvalId, "approval id is required"),
          requireValue(action.status, "approval status is required"),
          focusOptions,
        );
      }
      if (requestItem?.type === "interactive" && action.id === "answer") {
        return screenController.answerAgentInteractive(
          requireSessionId(sessionId),
          requireValue(action.promptId, "interactive prompt id is required"),
          requireValue(requestItem.answer, "interactive answer is required"),
          focusOptions,
        );
      }
      throw new Error("agent request action is not supported");
    },
    async runRequestFocus(action) {
      if (action?.id !== "focus-message") {
        throw new Error("agent request focus action is not supported");
      }
      return screenController.selectAgentSession(
        action.sessionId ?? requireSessionId(sessionId),
        {
          messageId: requireValue(action.messageId, "agent message id is required"),
          version: action.version,
        },
      );
    },
    async runHeaderAction(action) {
      if (action?.id === "cancel") {
        return screenController.cancelAgentSession(requireSessionId(sessionId), focusOptions);
      }
      if (action?.id === "resume") {
        return screenController.resumeAgentSession(requireSessionId(sessionId), focusOptions);
      }
      throw new Error("agent header action is not supported");
    },
    async runConversationAction(action) {
      return screenController.runAgentConversationAction({
        ...action,
        sessionId: action?.sessionId ?? requireSessionId(sessionId),
      });
    },
    async runActivityAction(action) {
      if (action?.id === "open_file") {
        return screenController.runAgentActivityAction({
          id: action.id,
          path: requireValue(action.path, "file path is required"),
          sessionId: action.sessionId ?? sessionId,
          messageId: action.messageId ?? focusOptions.messageId,
          fileScope: action.fileScope ?? focusOptions.fileScope,
          jobId: action.jobId ?? focusOptions.jobId,
        }, focusOptions);
      }
      if (action?.id === "open_terminal") {
        return screenController.runAgentActivityAction({
          id: action.id,
          terminalId: requireValue(action.terminalId, "terminal session id is required"),
          sessionId: action.sessionId ?? sessionId,
          messageId: action.messageId ?? focusOptions.messageId,
        }, focusOptions);
      }
      throw new Error("agent activity action is not supported");
    },
  };
}

function firstEnabledAction(actions) {
  return (actions ?? []).find((action) => !action.disabled) ?? {};
}

function normalizeNodeState(nodeState) {
  const messageId = typeof nodeState.messageId === "string" ? nodeState.messageId : "";
  const version = Number(nodeState.version ?? 0);
  return {
    messageId,
    version: Number.isFinite(version) ? version : 0,
    fileScope: typeof nodeState.fileScope === "string" ? nodeState.fileScope : "",
    jobId: typeof nodeState.jobId === "string" ? nodeState.jobId : "",
  };
}

function requireSessionId(sessionId) {
  return requireValue(sessionId, "agent session id is required");
}

function requireValue(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}
