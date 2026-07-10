export function createAgentActions({ store, readJson, writeJson }) {
  return {
    async loadTargets() {
      const targets = await readJson({ path: "/agent-targets", method: "GET" });
      store.setAgentTargets(targets);
      return targets;
    },
    async createSession(workspaceId, input) {
      const session = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/agent-sessions`,
        method: "POST",
        body: { provider: input.provider, target: input.target },
      });
      store.setAgentSession(session);
      return session;
    },
    async loadSessions(workspaceId) {
      return loadWorkspaceSessions(store, readJson, workspaceId);
    },
    async sendInput(sessionId, text) {
      const messages = await writeJson({
        path: `/agent-sessions/${encodeSegment(sessionId)}/input`,
        method: "POST",
        body: { text },
      });
      store.mergeAgentMessages(sessionId, messages);
      markSessionRunning(store, sessionId);
      return messages;
    },
    async loadMessages(sessionId, afterVersion) {
      return loadMessagesSinceCurrentVersion(store, readJson, sessionId, afterVersion);
    },
    async refreshSession(sessionId) {
      const session = store.getState().agentSessions[sessionId];
      if (session?.workspaceId) {
        await loadWorkspaceSessions(store, readJson, session.workspaceId);
      }
      await loadMessagesSinceCurrentVersion(store, readJson, sessionId);
      await loadRequestsForSession(store, readJson, sessionId);
      return store.getState().agentSessions[sessionId] ?? session ?? null;
    },
    async cancelSession(sessionId) {
      return updateSession(store, writeJson, sessionId, "cancel");
    },
    async resumeSession(sessionId) {
      return updateSession(store, writeJson, sessionId, "resume");
    },
    async pinSession(sessionId) {
      return updateSession(store, writeJson, sessionId, "pin");
    },
    async unpinSession(sessionId) {
      return updateSession(store, writeJson, sessionId, "unpin");
    },
    async hideSession(sessionId) {
      return updateSession(store, writeJson, sessionId, "hide");
    },
    async deleteSession(sessionId) {
      const session = await writeJson({
        path: `/agent-sessions/${encodeSegment(sessionId)}`,
        method: "DELETE",
        body: {},
      });
      store.setAgentSession(session);
      return session;
    },
    async loadRequests(sessionId) {
      return loadRequestsForSession(store, readJson, sessionId);
    },
    async createApproval(sessionId, input) {
      const approval = await writeJson({
        path: `/agent-sessions/${encodeSegment(sessionId)}/approvals`,
        method: "POST",
        body: { kind: input.kind, summary: input.summary },
      });
      upsertRequest(store, sessionId, "approvals", approval);
      return approval;
    },
    async resolveApproval(approvalId, input) {
      const approval = await writeJson({
        path: `/agent-approvals/${encodeSegment(approvalId)}/resolve`,
        method: "POST",
        body: { status: input.status },
      });
      const sessionId = requestSessionId(input, approval);
      if (sessionId) {
        upsertRequest(store, sessionId, "approvals", approval);
        await refreshSessionAfterRequestAction(store, readJson, sessionId);
      }
      return approval;
    },
    async createInteractive(sessionId, input) {
      const prompt = await writeJson({
        path: `/agent-sessions/${encodeSegment(sessionId)}/interactive`,
        method: "POST",
        body: { question: input.question, choices: input.choices ?? [] },
      });
      upsertRequest(store, sessionId, "interactive", prompt);
      return prompt;
    },
    async answerInteractive(promptId, input) {
      const prompt = await writeJson({
        path: `/agent-interactive/${encodeSegment(promptId)}/answer`,
        method: "POST",
        body: { answer: input.answer },
      });
      const sessionId = requestSessionId(input, prompt);
      if (sessionId) {
        upsertRequest(store, sessionId, "interactive", prompt);
        await refreshSessionAfterRequestAction(store, readJson, sessionId);
      }
      return prompt;
    },
  };
}

async function updateSession(store, writeJson, sessionId, action) {
  const session = await writeJson({
    path: `/agent-sessions/${encodeSegment(sessionId)}/${action}`,
    method: "POST",
    body: {},
  });
  store.setAgentSession(session);
  return session;
}

function upsertRequest(store, sessionId, collection, request) {
  const current = store.getState().agentRequests[sessionId] ?? { approvals: [], interactive: [] };
  const byId = new Map((current[collection] ?? []).map((item) => [item.id, item]));
  byId.set(request.id, request);
  store.setAgentRequests(sessionId, {
    ...current,
    [collection]: [...byId.values()],
  });
}

function markSessionRunning(store, sessionId) {
  const session = store.getState().agentSessions[sessionId];
  if (!session || session.status !== "active") {
    return;
  }
  store.setAgentSession({
    ...session,
    status: "running",
    statusReason: "",
    updatedAt: new Date().toISOString(),
  });
}

function requestSessionId(input, request) {
  return String(input?.sessionId ?? request?.sessionId ?? "").trim();
}

async function loadMessagesSinceCurrentVersion(store, readJson, sessionId, requestedAfterVersion) {
  const afterVersion = requestedAfterVersion ?? latestMessageVersion(store.getState().agentMessages[sessionId] ?? []);
  const messages = await readJson({
    path: `/agent-sessions/${encodeSegment(sessionId)}/messages?afterVersion=${encodeURIComponent(String(afterVersion))}`,
    method: "GET",
  });
  store.mergeAgentMessages(sessionId, messages);
  return messages;
}

async function refreshSessionAfterRequestAction(store, readJson, sessionId) {
  await loadMessagesSinceCurrentVersion(store, readJson, sessionId);
  const session = store.getState().agentSessions[sessionId];
  if (session?.workspaceId) {
    await loadWorkspaceSessions(store, readJson, session.workspaceId);
  }
  await loadRequestsForSession(store, readJson, sessionId);
}

async function loadWorkspaceSessions(store, readJson, workspaceId) {
  const sessions = await readJson({
    path: `/workspaces/${encodeSegment(workspaceId)}/agent-sessions`,
    method: "GET",
  });
  for (const session of sessions) {
    store.setAgentSession(session);
  }
  return sessions;
}

async function loadRequestsForSession(store, readJson, sessionId) {
  const requests = await readJson({
    path: `/agent-sessions/${encodeSegment(sessionId)}/requests`,
    method: "GET",
  });
  store.setAgentRequests(sessionId, requests);
  return requests;
}

function latestMessageVersion(messages) {
  return Math.max(0, ...messages.map((message) => Number(message.version ?? 0)).filter(Number.isFinite));
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
