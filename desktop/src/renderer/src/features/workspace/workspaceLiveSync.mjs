import { createWorkspaceBackendReader } from "./workspaceBackendClient.mjs";
import { createWorkspaceEventConsumer } from "./workspaceEventConsumer.mjs";
import { createWorkspaceEventStreamClient } from "./workspaceEventStreamClient.mjs";
import { runWorkspaceSync } from "./workspaceSyncService.mjs";

export function createWorkspaceLiveSync({
  store,
  backendConfig,
  fetchImpl = globalThis.fetch,
  WebSocketImpl = globalThis.WebSocket,
  onError = () => {},
  onChange = () => {},
  scheduler = defaultScheduler,
  reconnectDelayMs = 1000,
}) {
  const readJson = createWorkspaceBackendReader({
    endpoint: backendConfig.endpoint,
    token: backendConfig.token,
    fetchImpl,
  });
  const syncNow = async () => {
    const result = await runWorkspaceSync({ store, readJson });
    onChange(store.getState());
    return result;
  };
  const consumer = createWorkspaceEventConsumer({ store, syncWorkspace: syncNow });
  let activeConnection = null;
  let activeOptions = {};
  let latestCursor = null;
  let manualClose = false;
  let cancelReconnect = null;

  return {
    connect(options) {
      activeOptions = options ?? {};
      manualClose = false;
      activeConnection = openStream();
      return {
        socket: activeConnection.socket,
        close() {
          manualClose = true;
          cancelScheduledReconnect();
          activeConnection?.close();
        },
      };
    },
    syncNow,
  };

  function openStream() {
    const streamClient = createWorkspaceEventStreamClient({
      endpoint: backendConfig.endpoint,
      token: backendConfig.token,
      WebSocketImpl,
      handleFrame: (frame) => handleFrame(frame),
      onStatusChange(status) {
        if (status === "closed" && !manualClose) {
          scheduleReconnect();
          return;
        }
        store.setEventConnection(status);
      },
      onError(error) {
        store.setEventConnection("error");
        onError(error);
      },
    });
    return streamClient.connect(optionsWithLatestCursor());
  }

  async function handleFrame(frame) {
    recordFrameCursor(frame);
    const result = await consumer.handleFrame(frame);
    onChange(store.getState());
    if (frame.type === "gap") {
      scheduleReconnect();
      activeConnection?.close();
    }
    if (frame.type === "ready" && store.getState().pendingSync.length > 0) {
      await syncNow();
    }
    return result;
  }

  function optionsWithLatestCursor() {
    if (latestCursor === null) {
      return activeOptions;
    }
    return {
      ...activeOptions,
      afterCursor: latestCursor,
    };
  }

  function recordFrameCursor(frame) {
    const cursor = Number(frame.cursor ?? frame.event?.cursor);
    if (Number.isInteger(cursor) && cursor > 0) {
      latestCursor = Math.max(latestCursor ?? 0, cursor);
    }
  }

  function scheduleReconnect() {
    cancelScheduledReconnect();
    store.setEventConnection("reconnecting");
    cancelReconnect = scheduler(() => {
      cancelReconnect = null;
      activeConnection = openStream();
    }, reconnectDelayMs);
  }

  function cancelScheduledReconnect() {
    cancelReconnect?.();
    cancelReconnect = null;
  }
}

function defaultScheduler(callback, delayMs) {
  const timer = setTimeout(callback, delayMs);
  return () => clearTimeout(timer);
}
