export function createWorkbenchActions({ store, readJson, writeJson }) {
  return {
    async loadSnapshot(workspaceId) {
      const snapshot = await readJson({
        path: workbenchPath(workspaceId),
        method: "GET",
      });
      store.setWorkbenchSnapshot(snapshot);
      return snapshot;
    },
    async saveSnapshot(workspaceId, snapshot) {
      const saved = await writeJson({
        path: workbenchPath(workspaceId),
        method: "PUT",
        body: snapshotBody(snapshot),
      });
      store.setWorkbenchSnapshot(saved);
      return saved;
    },
    async openFiles(workspaceId, options = {}) {
      return saveWithNode(store, writeJson, workspaceId, {
        id: "node_files",
        kind: "files",
        title: options.title ?? "Files",
        state: fileNodeState(options),
      });
    },
    async openTerminal(workspaceId, terminalId, options = {}) {
      return saveWithNode(store, writeJson, workspaceId, {
        id: `terminal:${encodeSegment(terminalId)}`,
        kind: "terminal",
        title: options.title ?? "Terminal",
      });
    },
    async openAgentSession(workspaceId, sessionId, options = {}) {
      return saveWithNode(store, writeJson, workspaceId, {
        id: `agent-session:${encodeSegment(sessionId)}`,
        kind: "agent",
        title: options.title ?? "Agent",
        state: agentNodeState(options),
      });
    },
    async openTask(workspaceId, taskId, options = {}) {
      return saveWithNode(store, writeJson, workspaceId, {
        id: `task:${encodeSegment(taskId)}`,
        kind: "task",
        title: options.title ?? "Task",
      });
    },
    async openApp(workspaceId, appId, options = {}) {
      assertLoopbackUrl(options.runtimeUrl, "app runtime URL");
      return saveWithNode(store, writeJson, workspaceId, {
        id: `app:${encodeSegment(appId)}`,
        kind: "app",
        title: options.title ?? "App",
        state: appNodeState(options),
      });
    },
    async openBrowser(workspaceId, browserId, options = {}) {
      assertLoopbackUrl(options.url, "browser URL");
      return saveWithNode(store, writeJson, workspaceId, {
        id: `browser:${encodeSegment(browserId)}`,
        kind: "browser",
        title: options.title ?? "Browser",
        state: browserNodeState(options),
      });
    },
    async reloadBrowser(workspaceId, browserId, options = {}) {
      assertLoopbackUrl(options.url, "browser URL");
      return updateNodeState(store, writeJson, workspaceId, `browser:${encodeSegment(browserId)}`, browserNodeState(options));
    },
    async reloadApp(workspaceId, appId, options = {}) {
      assertLoopbackUrl(options.runtimeUrl, "app runtime URL");
      return updateNodeState(store, writeJson, workspaceId, `app:${encodeSegment(appId)}`, appNodeState(options));
    },
    async closeApp(workspaceId, appId) {
      return closeNodeById(store, writeJson, workspaceId, `app:${encodeSegment(appId)}`);
    },
    async closeTerminal(workspaceId, terminalId) {
      return closeNodeById(store, writeJson, workspaceId, `terminal:${encodeSegment(terminalId)}`);
    },
    async closeNode(workspaceId, nodeId) {
      return closeNodeById(store, writeJson, workspaceId, nodeId);
    },
    async activateNode(workspaceId, nodeId) {
      return activateNodeById(store, writeJson, workspaceId, nodeId);
    },
    async moveNode(workspaceId, nodeId, targetIndex) {
      const current = currentSnapshot(store, workspaceId);
      return saveSnapshotBody(store, writeJson, workspaceId, {
        version: current.version + 1,
        activeNode: current.activeNode,
        nodes: moveNodeToIndex(current.nodes, nodeId, targetIndex),
      });
    },
  };
}

async function activateNodeById(store, writeJson, workspaceId, nodeId) {
  const current = currentSnapshot(store, workspaceId);
  if (!current.nodes.some((node) => node.id === nodeId)) {
    throw new Error("workbench node was not found");
  }
  return saveSnapshotBody(store, writeJson, workspaceId, {
    version: current.version + 1,
    activeNode: nodeId,
    nodes: current.nodes.map((node) => ({ ...node })),
  });
}

async function saveWithNode(store, writeJson, workspaceId, node) {
  const current = currentSnapshot(store, workspaceId);
  return saveSnapshotBody(store, writeJson, workspaceId, {
    version: current.version + 1,
    activeNode: node.id,
    nodes: upsertNode(current.nodes, node),
  });
}

async function closeNodeById(store, writeJson, workspaceId, nodeId) {
  const current = currentSnapshot(store, workspaceId);
  const nodes = current.nodes.filter((node) => node.id !== nodeId);
  const activeNode = current.activeNode === nodeId ? (nodes[0]?.id ?? "") : current.activeNode;
  return saveSnapshotBody(store, writeJson, workspaceId, {
    version: current.version + 1,
    activeNode,
    nodes,
  });
}

async function updateNodeState(store, writeJson, workspaceId, nodeId, state) {
  const current = currentSnapshot(store, workspaceId);
  return saveSnapshotBody(store, writeJson, workspaceId, {
    version: current.version + 1,
    activeNode: nodeId,
    nodes: current.nodes.map((node) => node.id === nodeId ? { ...node, state: nodeState(state) } : { ...node }),
  });
}

async function saveSnapshotBody(store, writeJson, workspaceId, snapshot) {
  const saved = await writeJson({
    path: workbenchPath(workspaceId),
    method: "PUT",
    body: snapshotBody(snapshot),
  });
  store.setWorkbenchSnapshot(saved);
  return saved;
}

function currentSnapshot(store, workspaceId) {
  const snapshot = store.getState().workbenchSnapshots[workspaceId];
  return {
    workspaceId,
    version: snapshot?.version ?? 1,
    activeNode: snapshot?.activeNode ?? "",
    nodes: snapshot?.nodes ?? [],
  };
}

function upsertNode(nodes, node) {
  const byId = new Map(nodes.map((item) => [item.id, { ...item }]));
  byId.set(node.id, { ...node });
  return [...byId.values()];
}

function moveNodeToIndex(nodes, nodeId, targetIndex) {
  const currentIndex = nodes.findIndex((node) => node.id === nodeId);
  if (currentIndex === -1) {
    return nodes.map((node) => ({ ...node }));
  }

  const next = nodes.map((node) => ({ ...node }));
  const [node] = next.splice(currentIndex, 1);
  const insertIndex = clampIndex(targetIndex, next.length);
  next.splice(insertIndex, 0, node);
  return next;
}

function clampIndex(value, maxIndex) {
  if (!Number.isFinite(value)) {
    return maxIndex;
  }
  return Math.min(Math.max(Math.trunc(value), 0), maxIndex);
}

function snapshotBody(snapshot) {
  return {
    version: snapshot.version,
    activeNode: snapshot.activeNode,
    nodes: snapshot.nodes.map(nodeBody),
  };
}

function nodeBody(node) {
  const body = {
    id: node.id,
    kind: node.kind,
    title: node.title,
  };
  const state = nodeState(node.state);
  if (Object.keys(state).length > 16) {
    throw new Error("workbench node state has too many entries");
  }
  validateNodeStateBoundary(node.kind, state);
  if (Object.keys(state).length > 0) {
    body.state = state;
  }
  return body;
}

function validateNodeStateBoundary(kind, state) {
  if (kind === "browser") {
    assertLoopbackUrl(state.url, "browser URL");
  }
  if (kind === "app") {
    assertLoopbackUrl(state.runtimeUrl, "app runtime URL");
  }
}

function appNodeState(options) {
  return nodeState({ runtimeUrl: options.runtimeUrl });
}

function browserNodeState(options) {
  return nodeState({ url: options.url });
}

function fileNodeState(options) {
  const state = { path: options.path };
  if (options.fileScope === "app_factory_draft" && options.jobId) {
    state.fileScope = options.fileScope;
    state.jobId = options.jobId;
  }
  return nodeState(state);
}

function agentNodeState(options) {
  return nodeState({
    messageId: options.messageId,
    version: options.version == null ? "" : String(options.version),
    fileScope: options.fileScope,
    jobId: options.jobId,
  });
}

function nodeState(state) {
  if (!state || typeof state !== "object") {
    return {};
  }
  return Object.fromEntries(
    Object.entries(state).filter(([, value]) => typeof value === "string" && value !== ""),
  );
}

function workbenchPath(workspaceId) {
  return `/workspaces/${encodeSegment(workspaceId)}/workbench`;
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}

function assertLoopbackUrl(rawUrl, label) {
  if (!rawUrl) {
    return;
  }
  let parsed;
  try {
    parsed = new URL(rawUrl);
  } catch {
    throw new Error(`${label} must be a valid loopback URL`);
  }
  if (!["http:", "https:"].includes(parsed.protocol)) {
    throw new Error(`${label} must use http or https`);
  }
  if (!isLoopbackHost(parsed.hostname)) {
    throw new Error(`${label} must use a loopback host`);
  }
}

function isLoopbackHost(hostname) {
  const normalized = hostname.toLowerCase();
  return normalized === "localhost" || normalized === "127.0.0.1" || normalized === "::1";
}
