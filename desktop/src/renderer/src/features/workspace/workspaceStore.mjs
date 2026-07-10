export function createWorkspaceStore(initialState = {}) {
  let state = {
    activeWorkspaceId: null,
    appFactoryJobs: {},
    appFactoryJobLogs: {},
    appLogs: {},
    agentRequests: {},
    agentTargets: {},
    agentMessages: {},
    agentSessions: {},
    fileEntries: {},
    filePreviews: {},
    eventConnection: "idle",
    lastEventTopic: null,
    pendingSync: [],
    taskRunLogs: {},
    taskRuns: {},
    terminalSessions: {},
    workspaceApps: {},
    workspaceTasks: {},
    workbenchSnapshots: {},
    workspaces: [],
    ...initialState,
  };

  return {
    getState() {
      return state;
    },
    setActiveWorkspace(workspaceId) {
      state = {
        ...state,
        activeWorkspaceId: workspaceId,
      };
    },
    replaceWorkspaces(workspaces) {
      state = {
        ...state,
        workspaces: [...workspaces],
      };
    },
    setWorkbenchSnapshot(snapshot) {
      state = {
        ...state,
        workbenchSnapshots: {
          ...state.workbenchSnapshots,
          [snapshot.workspaceId]: {
            ...snapshot,
            nodes: [...snapshot.nodes],
          },
        },
      };
    },
    setFileEntries(workspaceId, logicalPath, entries) {
      state = {
        ...state,
        fileEntries: {
          ...state.fileEntries,
          [workspaceId]: {
            ...(state.fileEntries[workspaceId] ?? {}),
            [logicalPath]: entries.map((entry) => ({ ...entry })),
          },
        },
      };
    },
    setFilePreview(workspaceId, preview) {
      state = {
        ...state,
        filePreviews: {
          ...state.filePreviews,
          [workspaceId]: {
            ...(state.filePreviews[workspaceId] ?? {}),
            [preview.path]: { ...preview },
          },
        },
      };
    },
    setEventConnection(status) {
      state = {
        ...state,
        eventConnection: status,
      };
    },
    recordEventTopic(topic) {
      state = {
        ...state,
        lastEventTopic: topic,
      };
    },
    recordDirtyEvent(event) {
      const items = syncItemsForEvent(event);
      if (items.length === 0) {
        state = {
          ...state,
          lastEventTopic: event.topic,
        };
        return;
      }
      state = {
        ...state,
        lastEventTopic: event.topic,
        pendingSync: mergePendingSync(state.pendingSync, items),
      };
    },
    clearPendingSync(keys) {
      const done = new Set(keys);
      state = {
        ...state,
        pendingSync: state.pendingSync.filter((item) => !done.has(item.key)),
      };
    },
    applySyncResult(item, data) {
      state = applySyncData(state, item, data);
    },
    setTerminalSession(session) {
      state = {
        ...state,
        terminalSessions: {
          ...state.terminalSessions,
          [session.id]: { ...session },
        },
      };
    },
    setAgentSession(session) {
      state = {
        ...state,
        agentSessions: {
          ...state.agentSessions,
          [session.id]: { ...session },
        },
      };
    },
    setAgentMessages(sessionId, messages) {
      state = {
        ...state,
        agentMessages: {
          ...state.agentMessages,
          [sessionId]: messages.map(cloneAgentMessage),
        },
      };
    },
    setAgentRequests(sessionId, requests) {
      state = {
        ...state,
        agentRequests: {
          ...state.agentRequests,
          [sessionId]: cloneAgentRequests(requests),
        },
      };
    },
    mergeAgentMessages(sessionId, messages) {
      const byId = new Map((state.agentMessages[sessionId] ?? []).map((message) => [message.id, cloneAgentMessage(message)]));
      for (const message of messages) {
        byId.set(message.id, cloneAgentMessage(message));
      }
      state = {
        ...state,
        agentMessages: {
          ...state.agentMessages,
          [sessionId]: [...byId.values()].sort((left, right) => left.version - right.version),
        },
      };
    },
    setAgentTargets(targets) {
      state = {
        ...state,
        agentTargets: Object.fromEntries(targets.map((target) => [target.id, { ...target }])),
      };
    },
    setWorkspaceTasks(workspaceId, tasks) {
      state = {
        ...state,
        workspaceTasks: {
          ...state.workspaceTasks,
          [workspaceId]: tasks.map((task) => ({ ...task })),
        },
      };
    },
    setTaskRuns(taskId, runs) {
      state = {
        ...state,
        taskRuns: {
          ...state.taskRuns,
          [taskId]: runs.map((run) => ({ ...run })),
        },
      };
    },
    setTaskRunLogs(runId, logs) {
      state = {
        ...state,
        taskRunLogs: {
          ...state.taskRunLogs,
          [runId]: logs.map((log) => ({ ...log })),
        },
      };
    },
    setWorkspaceApps(workspaceId, apps) {
      state = {
        ...state,
        workspaceApps: {
          ...state.workspaceApps,
          [workspaceId]: apps.map(cloneWorkspaceApp),
        },
      };
    },
    setAppLogs(appId, logs) {
      state = {
        ...state,
        appLogs: {
          ...state.appLogs,
          [appId]: cloneAppLogs(logs),
        },
      };
    },
    setAppFactoryJobs(workspaceId, jobs) {
      state = {
        ...state,
        appFactoryJobs: {
          ...state.appFactoryJobs,
          [workspaceId]: jobs.map(cloneAppFactoryJob),
        },
      };
    },
    setAppFactoryJobLogs(jobId, logs) {
      state = {
        ...state,
        appFactoryJobLogs: {
          ...state.appFactoryJobLogs,
          [jobId]: logs.map((log) => ({ ...log })),
        },
      };
    },
  };
}

function syncItemsForEvent(event) {
  const payload = event.payload ?? {};
  switch (event.topic) {
    case "workspace.changed":
      return [{ key: "workspaces", kind: "workspaces", workspaceId: event.workspaceId ?? payload.workspaceId }];
    case "workbench.changed": {
      const workspaceId = event.workspaceId ?? payload.workspaceId;
      return workspaceId ? [{ key: `workbench:${workspaceId}`, kind: "workbench", workspaceId }] : [];
    }
    case "file.changed":
      return fileSyncItems(event.workspaceId ?? payload.workspaceId, payload);
    case "terminal.changed":
      return payload.sessionId ? [{ key: `terminal:${payload.sessionId}`, kind: "terminal", workspaceId: event.workspaceId, sessionId: payload.sessionId }] : [];
    case "agent.session.changed":
      return [{ key: `agent-sessions:${event.workspaceId}`, kind: "agent-sessions", workspaceId: event.workspaceId }];
    case "agent.message.changed":
      if (!payload.sessionId) {
        return [];
      }
      return [
        {
          key: `agent-messages:${payload.sessionId}`,
          kind: "agent-messages",
          workspaceId: event.workspaceId,
          sessionId: payload.sessionId,
          afterVersion: Number(payload.version ?? 0),
        },
      ];
    case "agent.request.changed":
      if (!payload.sessionId) {
        return [];
      }
      return agentRequestSyncItems(event.workspaceId ?? payload.workspaceId, payload.sessionId);
    case "task.changed":
      return [{ key: `workspace-tasks:${event.workspaceId}`, kind: "workspace-tasks", workspaceId: event.workspaceId }];
    case "task.run.changed":
      return taskRunSyncItems(event.workspaceId, payload);
    case "app.changed":
      return [{ key: `workspace-apps:${event.workspaceId}`, kind: "workspace-apps", workspaceId: event.workspaceId }];
    case "app.factory.job.changed":
      return appFactorySyncItems(event.workspaceId, payload);
    default:
      return [];
  }
}

function agentRequestSyncItems(workspaceId, sessionId) {
  const items = [
    {
      key: `agent-requests:${sessionId}`,
      kind: "agent-requests",
      workspaceId,
      sessionId,
    },
  ];

  if (workspaceId) {
    items.push({ key: `agent-sessions:${workspaceId}`, kind: "agent-sessions", workspaceId });
  }

  items.push({
    key: `agent-messages:${sessionId}`,
    kind: "agent-messages",
    workspaceId,
    sessionId,
    afterVersion: 0,
  });

  return items;
}

function appFactorySyncItems(workspaceId, payload) {
  const items = [{ key: `app-factory-jobs:${workspaceId}`, kind: "app-factory-jobs", workspaceId }];
  if (payload.jobId) {
    items.push({
      key: `app-factory-job-logs:${payload.jobId}`,
      kind: "app-factory-job-logs",
      workspaceId,
      jobId: payload.jobId,
    });
  }
  return items;
}

function taskRunSyncItems(workspaceId, payload) {
  const items = [];
  if (workspaceId) {
    items.push({ key: `workspace-tasks:${workspaceId}`, kind: "workspace-tasks", workspaceId });
  }
  if (payload.taskId) {
    items.push({ key: `task-runs:${payload.taskId}`, kind: "task-runs", workspaceId, taskId: payload.taskId });
  }
  if (payload.runId) {
    items.push({ key: `task-run-logs:${payload.runId}`, kind: "task-run-logs", workspaceId, taskId: payload.taskId, runId: payload.runId });
  }
  return items;
}

function fileSyncItems(workspaceId, payload) {
  if (!workspaceId) {
    return [];
  }

  const fileScope = normalizedFileScope(payload);
  const ownerKey = fileOwnerKey(workspaceId, fileScope);
  const items = [];
  for (const path of normalizedFileParentPaths(payload)) {
    items.push({ key: `file-entries:${ownerKey}:${path}`, kind: "file-entries", workspaceId, path, ...fileScope });
  }
  if (typeof payload.previewPath === "string" && payload.previewPath !== "") {
    items.push({ key: `file-preview:${ownerKey}:${payload.previewPath}`, kind: "file-preview", workspaceId, path: payload.previewPath, ...fileScope });
  }
  return items;
}

function normalizedFileScope(payload) {
  const fileScope = String(payload?.fileScope ?? "workspace");
  const jobId = String(payload?.jobId ?? "").trim();
  if (fileScope === "app_factory_draft" && jobId) {
    return { fileScope, jobId };
  }
  return { fileScope: "workspace", jobId: "" };
}

function fileOwnerKey(workspaceId, scope) {
  if (scope.fileScope === "app_factory_draft" && scope.jobId) {
    return `${workspaceId}::app_factory_draft::${scope.jobId}`;
  }
  return workspaceId;
}

function normalizedFileParentPaths(payload) {
  const rawPaths = Array.isArray(payload.parentPaths) ? payload.parentPaths : [payload.parentPath];
  const paths = rawPaths.filter((path) => typeof path === "string");
  if (paths.length === 0 && typeof payload.path === "string") {
    paths.push(parentPathForFile(payload.path));
  }

  const seen = new Set();
  const result = [];
  for (const path of paths) {
    const normalized = normalizeLogicalPath(path);
    if (seen.has(normalized)) {
      continue;
    }
    seen.add(normalized);
    result.push(normalized);
  }
  return result;
}

function parentPathForFile(path) {
  const normalized = normalizeLogicalPath(path);
  const index = normalized.lastIndexOf("/");
  return index === -1 ? "" : normalized.slice(0, index);
}

function normalizeLogicalPath(path) {
  return path.replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
}

function mergePendingSync(existing, incoming) {
  const byKey = new Map(existing.map((item) => [item.key, { ...item }]));
  for (const item of incoming) {
    const previous = byKey.get(item.key);
    if (previous?.kind === "agent-messages") {
      byKey.set(item.key, {
        ...previous,
        ...item,
        afterVersion: Math.max(previous.afterVersion ?? 0, item.afterVersion ?? 0),
      });
      continue;
    }
    byKey.set(item.key, { ...previous, ...item });
  }
  return [...byKey.values()];
}

function applySyncData(state, item, data) {
  if (!item) {
    return state;
  }

  const nextState = applySyncPayload(state, item, data);
  return {
    ...nextState,
    pendingSync: nextState.pendingSync.filter((pending) => pending.key !== item.key),
  };
}

function applySyncPayload(state, item, data) {
  switch (item.kind) {
    case "workspaces":
      return {
        ...state,
        workspaces: data.map((workspace) => ({ ...workspace })),
      };
    case "workbench":
      return {
        ...state,
        workbenchSnapshots: {
          ...state.workbenchSnapshots,
          [item.workspaceId]: cloneWorkbenchSnapshot(data),
        },
      };
    case "file-entries":
      return {
        ...state,
        fileEntries: {
          ...state.fileEntries,
          [syncFileOwnerKey(item)]: {
            ...(state.fileEntries[syncFileOwnerKey(item)] ?? {}),
            [item.path]: data.map((entry) => ({ ...entry })),
          },
        },
      };
    case "file-preview":
      return {
        ...state,
        filePreviews: {
          ...state.filePreviews,
          [syncFileOwnerKey(item)]: {
            ...(state.filePreviews[syncFileOwnerKey(item)] ?? {}),
            [data.path]: { ...data },
          },
        },
      };
    case "terminal":
      return {
        ...state,
        terminalSessions: {
          ...state.terminalSessions,
          [item.sessionId]: cloneTerminalSession(data),
        },
      };
    case "agent-sessions":
      return {
        ...state,
        agentSessions: replaceWorkspaceSessions(state.agentSessions, item.workspaceId, data),
      };
    case "agent-messages":
      return {
        ...state,
        agentMessages: {
          ...state.agentMessages,
          [item.sessionId]: mergeMessages(state.agentMessages[item.sessionId] ?? [], data),
        },
      };
    case "agent-requests":
      return {
        ...state,
        agentRequests: {
          ...state.agentRequests,
          [item.sessionId]: cloneAgentRequests(data),
        },
      };
    case "workspace-tasks":
      return {
        ...state,
        workspaceTasks: {
          ...state.workspaceTasks,
          [item.workspaceId]: data.map((task) => ({ ...task })),
        },
      };
    case "task-runs":
      return {
        ...state,
        taskRuns: {
          ...state.taskRuns,
          [item.taskId]: data.map((run) => ({ ...run })),
        },
      };
    case "task-run-logs":
      return {
        ...state,
        taskRunLogs: {
          ...state.taskRunLogs,
          [item.runId]: data.map((log) => ({ ...log })),
        },
      };
    case "workspace-apps":
      return {
        ...state,
        workspaceApps: {
          ...state.workspaceApps,
          [item.workspaceId]: data.map(cloneWorkspaceApp),
        },
      };
    case "app-factory-jobs":
      return {
        ...state,
        appFactoryJobs: {
          ...state.appFactoryJobs,
          [item.workspaceId]: data.map(cloneAppFactoryJob),
        },
      };
    case "app-factory-job-logs":
      return {
        ...state,
        appFactoryJobLogs: {
          ...state.appFactoryJobLogs,
          [item.jobId]: data.map((log) => ({ ...log })),
        },
      };
    default:
      return state;
  }
}

function syncFileOwnerKey(item) {
  return fileOwnerKey(item.workspaceId, {
    fileScope: item.fileScope ?? "workspace",
    jobId: item.jobId ?? "",
  });
}

function mergeMessages(existing, incoming) {
  const byId = new Map(existing.map((message) => [message.id, cloneAgentMessage(message)]));
  for (const message of incoming) {
    byId.set(message.id, cloneAgentMessage(message));
  }
  return [...byId.values()].sort((left, right) => left.version - right.version);
}

function replaceWorkspaceSessions(existing, workspaceId, sessions) {
  const next = Object.fromEntries(Object.entries(existing).filter(([, session]) => session.workspaceId !== workspaceId));
  for (const session of sessions) {
    next[session.id] = { ...session };
  }
  return next;
}

function cloneWorkbenchSnapshot(snapshot) {
  return {
    ...snapshot,
    nodes: snapshot.nodes?.map((node) => ({ ...node })) ?? [],
  };
}

function cloneTerminalSession(session) {
  return {
    ...session,
    transcript: session.transcript?.map((entry) => ({ ...entry })),
  };
}

function cloneAgentMessage(message) {
  return {
    ...message,
    toolCalls: message.toolCalls?.map((call) => ({ ...call })),
    generatedFiles: message.generatedFiles?.map((file) => ({ ...file })),
  };
}

function cloneAgentRequests(requests) {
  return {
    approvals: (requests.approvals ?? []).map((approval) => ({ ...approval })),
    interactive: (requests.interactive ?? []).map((prompt) => ({ ...prompt })),
  };
}

function cloneWorkspaceApp(app) {
  return {
    ...app,
    manifest: { ...(app.manifest ?? {}) },
  };
}

function cloneAppLogs(logs) {
  return {
    ...logs,
  };
}

function cloneAppFactoryJob(job) {
  return {
    ...job,
    manifest: job.manifest ? { ...job.manifest } : job.manifest,
    publishedVersions: job.publishedVersions?.map((version) => ({
      ...version,
      manifest: version.manifest ? { ...version.manifest } : version.manifest,
    })),
  };
}
