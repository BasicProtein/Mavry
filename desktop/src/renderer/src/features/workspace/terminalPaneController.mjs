import { createTerminalActions } from "./terminalActions.mjs";
import { createTerminalStreamClient } from "./terminalStreamClient.mjs";
import { createWorkbenchActions } from "./workbenchActions.mjs";

export function createTerminalPaneController({
  store,
  backendConfig,
  readJson,
  writeJson,
  WebSocketImpl = globalThis.WebSocket,
  onError = () => {},
  onFrame = () => {},
}) {
  const terminalActions = createTerminalActions({ store, writeJson });
  const workbenchActions = createWorkbenchActions({ store, readJson, writeJson });
  const connections = new Map();
  const connectionStatuses = new Map();

  return {
    async openTerminal(workspaceId, options = {}) {
      const session = await terminalActions.createTerminal(workspaceId, {
        cwd: options.cwd,
        columns: options.columns,
        rows: options.rows,
      });
      await workbenchActions.openTerminal(workspaceId, session.id, {
        title: options.title ?? "Terminal",
      });
      attachTerminal(session.id);
      return paneProjection(store, connectionStatuses, session.id);
    },
    attachActiveTerminal(workspaceId) {
      return attachTerminal(activeTerminalSessionId(store, workspaceId));
    },
    attachTerminal,
    sendInput(sessionId, data) {
      ensureConnection(sessionId).sendInput(data);
    },
    resize(sessionId, size) {
      ensureConnection(sessionId).resize(size);
    },
    requestSnapshot(sessionId) {
      ensureConnection(sessionId).requestSnapshot();
    },
    async closeTerminal(workspaceIdOrSessionId, maybeSessionId) {
      const workspaceId = maybeSessionId ? workspaceIdOrSessionId : "";
      const sessionId = maybeSessionId ?? workspaceIdOrSessionId;
      const connection = ensureConnection(sessionId);
      connection.closeTerminal();
      connection.close();
      if (workspaceId) {
        await workbenchActions.closeTerminal(workspaceId, sessionId);
      }
      return paneProjection(store, connectionStatuses, sessionId);
    },
    getPane(sessionId) {
      return paneProjection(store, connectionStatuses, sessionId);
    },
  };

  function attachTerminal(sessionId) {
    if (!sessionId) {
      throw new Error("terminal session id is required");
    }
    ensureConnection(sessionId);
    return paneProjection(store, connectionStatuses, sessionId);
  }

  function ensureConnection(sessionId) {
    const existing = connections.get(sessionId);
    if (existing) {
      return existing;
    }
    const client = createTerminalStreamClient({
      endpoint: backendConfig.endpoint,
      token: backendConfig.token,
      store,
      WebSocketImpl,
      onError,
      onFrame,
      onStatusChange(status) {
        connectionStatuses.set(sessionId, status);
      },
    });
    const connection = client.connect(sessionId);
    connections.set(sessionId, connection);
    return connection;
  }
}

function activeTerminalSessionId(store, workspaceId) {
  const snapshot = store.getState().workbenchSnapshots[workspaceId];
  const activeNode = snapshot?.nodes?.find((node) => node.id === snapshot.activeNode);
  if (activeNode?.kind !== "terminal" || !activeNode.id.startsWith("terminal:")) {
    throw new Error("active workbench node is not a terminal");
  }
  return decodeURIComponent(activeNode.id.slice("terminal:".length));
}

function paneProjection(store, connectionStatuses, sessionId) {
  const session = store.getState().terminalSessions[sessionId] ?? { id: sessionId, output: "", transcript: [] };
  return {
    session: cloneSession(session),
    connectionStatus: connectionStatuses.get(sessionId) ?? "idle",
    output: session.output ?? "",
    transcript: (session.transcript ?? []).map((entry) => ({ ...entry })),
  };
}

function cloneSession(session) {
  return {
    ...session,
    transcript: session.transcript?.map((entry) => ({ ...entry })),
  };
}
