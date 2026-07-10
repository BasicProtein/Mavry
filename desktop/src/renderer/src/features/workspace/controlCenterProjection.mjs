export function buildControlCenterProjection(input) {
  const requestItems = buildRequestItems(input.agentRequests ?? {}, input.agentMessages ?? {});
  const targetItems = Object.values(input.agentTargets ?? {})
    .filter((target) => target.status === "setup_required")
    .map((target) => ({
      id: target.id,
      type: "agent_target",
      severity: "setup_required",
      title: target.label,
      detail: `${target.provider} / ${target.target}`,
    }));
  const taskItems = (input.tasks ?? [])
    .filter((task) => task.status === "blocked")
    .map((task) => ({
      id: task.id,
      type: "task",
      severity: "blocked",
      title: task.title,
      detail: task.agentSessionId ?? "",
      sessionId: task.agentSessionId ?? "",
      focus: buildTaskFocus(task),
      actions: buildTaskActions(task),
    }));
  const taskRunItems = (input.taskRuns ?? [])
    .filter((run) => run.status === "running" || run.status === "failed")
    .map((run) => {
      const latestLog = latestTaskRunLog(input.taskRunLogs?.[run.id]);
      return {
        id: run.id,
        type: "task_run",
        severity: run.status === "failed" ? "blocked" : "running",
        title: run.summary || run.taskId,
        detail: latestLog?.message ?? run.agentSessionId ?? "",
        sessionId: run.agentSessionId ?? "",
        latestLog,
        focus: buildTaskRunFocus(run),
        actions: buildTaskRunActions(run),
      };
    });
  const appFactoryItems = (input.appFactoryJobs ?? [])
    .filter((job) => job.status === "validation_failed")
    .map((job) => ({
      id: job.id,
      type: "app_factory_job",
      severity: "blocked",
      title: job.manifest?.name || job.prompt || job.id,
      detail: buildAppFactoryFailureDetail(job),
      sessionId: appFactoryJobAgentSessionId(job),
      focus: buildAppFactoryFocus(job),
      actions: buildAppFactoryActions(job),
    }));
  const agentItems = Object.values(input.agentSessions ?? {})
    .filter((session) => session.status === "running")
    .map((session) => ({
      id: session.id,
      type: "agent",
      severity: "running",
      title: `${session.provider} / ${session.target}`,
      detail: session.workspaceId,
      sessionId: session.id,
      focus: buildAgentSessionFocus(session),
      actions: [{ id: "open-agent-session", sessionId: session.id, disabled: false }],
    }));
  const failedAgentItems = Object.values(input.agentSessions ?? {})
    .filter((session) => session.status === "failed")
    .map((session) => ({
      id: session.id,
      type: "agent",
      severity: "blocked",
      title: `${session.provider} / ${session.target}`,
      detail: session.statusReason || session.workspaceId,
      sessionId: session.id,
      focus: buildAgentSessionFocus(session),
      action: { id: "resume-agent-session", sessionId: session.id, disabled: false },
      actions: [
        { id: "open-agent-session", sessionId: session.id, disabled: false },
        { id: "resume-agent-session", sessionId: session.id, disabled: false },
      ],
    }));

  const blockedRunItems = taskRunItems.filter((item) => item.severity === "blocked");
  const runningRunItems = taskRunItems.filter((item) => item.severity === "running");
  const items = [...requestItems, ...targetItems, ...taskItems, ...appFactoryItems, ...blockedRunItems, ...failedAgentItems, ...runningRunItems, ...agentItems];
  return {
    items,
    groups: buildGroups({
      requestItems,
      targetItems,
      blockedItems: [...taskItems, ...appFactoryItems, ...blockedRunItems, ...failedAgentItems],
      runningItems: [...runningRunItems, ...agentItems],
    }),
    sessionSummaries: buildSessionSummaries({
      sessions: Object.values(input.agentSessions ?? {}),
      requestItems,
      taskItems,
      blockedRunItems,
      failedAgentItems,
      runningRunItems,
      agentItems,
    }),
    counts: {
      needsInput: requestItems.length,
      setupRequired: targetItems.length,
      blocked: taskItems.length + appFactoryItems.length + blockedRunItems.length + failedAgentItems.length,
      running: agentItems.length + runningRunItems.length,
    },
  };
}

function latestTaskRunLog(logs) {
  const latest = (logs ?? []).toSorted((left, right) => (right.sequence ?? 0) - (left.sequence ?? 0))[0];
  if (!latest) {
    return undefined;
  }
  return {
    id: latest.id,
    sequence: latest.sequence,
    level: latest.level,
    message: latest.message,
  };
}

function buildTaskRunActions(run) {
  const actions = [];
  const sessionId = taskRunAgentSessionId(run);
  if (sessionId) {
    actions.push({
      id: "open-agent-session",
      sessionId,
      runId: run.id,
      taskId: run.taskId,
      messageId: run.agentMessageId ?? "",
      version: Number(run.agentMessageVersion ?? 0),
      disabled: false,
    });
  }
  actions.push({ id: "read-task-run-logs", runId: run.id, taskId: run.taskId, disabled: false });
  if (run.status === "failed") {
    actions.push({ id: "retry-task-run", runId: run.id, taskId: run.taskId, disabled: false });
  }
  return actions;
}

function buildTaskRunFocus(run) {
  const sessionId = taskRunAgentSessionId(run);
  if (!sessionId) {
    return undefined;
  }
  return {
    id: "open-agent-session",
    sessionId,
    runId: run.id,
    taskId: run.taskId,
    messageId: run.agentMessageId ?? "",
    version: Number(run.agentMessageVersion ?? 0),
    disabled: false,
  };
}

function taskRunAgentSessionId(run) {
  return String(run.agentSessionId ?? "").trim();
}

function buildTaskActions(task) {
  const actions = [{ id: "open-task", taskId: task.id, disabled: false }];
  const sessionId = String(task.agentSessionId ?? "").trim();
  if (sessionId) {
    actions.push({ id: "open-agent-session", sessionId, taskId: task.id, disabled: false });
  }
  return actions;
}

function buildTaskFocus(task) {
  const sessionId = String(task.agentSessionId ?? "").trim();
  if (!sessionId) {
    return undefined;
  }
  return {
    id: "open-agent-session",
    sessionId,
    taskId: task.id,
    disabled: false,
  };
}

function buildGroups({ requestItems, targetItems, blockedItems, runningItems }) {
  return [
    buildGroup("needs_input", "Needs input", requestItems),
    buildGroup("blocked", "Blocked", blockedItems),
    buildGroup("running", "Running", runningItems),
    buildGroup("setup_required", "Setup required", targetItems),
  ];
}

function buildGroup(id, title, items) {
  return {
    id,
    title,
    count: items.length,
    itemIds: items.map((item) => item.id),
  };
}

function buildSessionSummaries({ sessions, requestItems, taskItems, blockedRunItems, failedAgentItems, runningRunItems, agentItems }) {
  return sessions
    .filter((session) => session.status === "active" || session.status === "running" || session.status === "waiting" || session.status === "failed")
    .map((session) => ({
      sessionId: session.id,
      title: `${session.provider} / ${session.target}`,
      status: session.status,
      pendingRequests: countBySession(requestItems, session.id),
      blockedItems: countBySession([...taskItems, ...blockedRunItems, ...failedAgentItems], session.id),
      runningItems: countBySession([...runningRunItems, ...agentItems], session.id),
    }))
    .filter((summary) => (
      summary.pendingRequests > 0
      || summary.blockedItems > 0
      || summary.runningItems > 0
      || summary.status === "waiting"
      || summary.status === "failed"
    ));
}

function countBySession(items, sessionId) {
  return items.filter((item) => item.sessionId === sessionId).length;
}

function buildAppFactoryFailureDetail(job) {
  const parts = [job.validationError || job.status];
  const target = [job.provider, job.target].filter(Boolean).join(" / ");
  if (target) {
    parts.push(target);
  }
  if (job.agentSessionId) {
    parts.push(job.agentSessionId);
  }
  return parts.join(" | ");
}

function buildAppFactoryActions(job) {
  const actions = [];
  const sessionId = appFactoryJobAgentSessionId(job);
  if (sessionId) {
    actions.push({ id: "open-agent-session", sessionId, jobId: job.id, disabled: false });
    actions.push({ id: "repair-app-factory-job", jobId: job.id, disabled: false });
  }
  actions.push({ id: "validate-app-factory-job", jobId: job.id, disabled: false });
  return actions;
}

function buildAppFactoryFocus(job) {
  const sessionId = appFactoryJobAgentSessionId(job);
  if (!sessionId) {
    return undefined;
  }
  return {
    id: "open-agent-session",
    sessionId,
    jobId: job.id,
    disabled: false,
  };
}

function appFactoryJobAgentSessionId(job) {
  return String(job.agentSessionId ?? "").trim();
}

function buildAgentSessionFocus(session) {
  const sessionId = String(session.id ?? "").trim();
  if (!sessionId) {
    return undefined;
  }
  return {
    id: "open-agent-session",
    sessionId,
    disabled: false,
  };
}

function buildRequestItems(requestsBySession, messagesBySession) {
  const items = [];
  for (const [sessionId, requests] of Object.entries(requestsBySession)) {
    for (const approval of requests.approvals ?? []) {
      if (approval.status !== "pending") {
        continue;
      }
      items.push({
        id: approval.id,
        type: "approval",
        severity: "needs_input",
        title: approval.summary,
        detail: `${sessionId}:${approval.kind}`,
        sessionId,
        source: buildRequestSource(approval.messageId, messagesBySession[sessionId]),
        focus: buildRequestFocus(sessionId, approval.messageId, messagesBySession[sessionId]),
        actions: [
          { id: "approve", approvalId: approval.id, sessionId, status: "approved", disabled: false },
          { id: "deny", approvalId: approval.id, sessionId, status: "denied", disabled: false },
        ],
      });
    }
    for (const prompt of requests.interactive ?? []) {
      if (prompt.status !== "pending") {
        continue;
      }
      items.push({
        id: prompt.id,
        type: "interactive",
        severity: "needs_input",
        title: prompt.question,
        detail: `${sessionId}:${(prompt.choices ?? []).join(", ")}`,
        sessionId,
        source: buildRequestSource(prompt.messageId, messagesBySession[sessionId]),
        focus: buildRequestFocus(sessionId, prompt.messageId, messagesBySession[sessionId]),
        actions: [
          { id: "answer", promptId: prompt.id, sessionId, choices: prompt.choices ?? [], disabled: false },
        ],
      });
    }
  }
  return items;
}

function buildRequestSource(messageId, messages) {
  if (!messageId) {
    return undefined;
  }
  const message = (messages ?? []).find((candidate) => candidate.id === messageId);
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

function buildRequestFocus(sessionId, messageId, messages) {
  const source = buildRequestSource(messageId, messages);
  if (!source) {
    return undefined;
  }
  return {
    id: "open-agent-message",
    sessionId,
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
