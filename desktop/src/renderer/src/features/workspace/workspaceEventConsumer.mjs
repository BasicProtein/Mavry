export function createWorkspaceEventConsumer({ store, syncWorkspace }) {
  return {
    async handleFrame(frame) {
      switch (frame.type) {
        case "ready":
          store.setEventConnection("connected");
          return { synced: false, reason: "ready" };
        case "event":
          return handleEventFrame(store, syncWorkspace, frame.event);
        case "gap":
          store.setEventConnection("reconnect_required");
          return { synced: false, reason: "gap" };
        case "error":
          store.setEventConnection("error");
          return { synced: false, reason: "error" };
        default:
          return { synced: false, reason: "ignored" };
      }
    },
  };
}

async function handleEventFrame(store, syncWorkspace, event) {
  const beforeSync = JSON.stringify(store.getState().pendingSync);
  store.recordDirtyEvent(event);
  const pendingSync = store.getState().pendingSync;
  if (pendingSync.length === 0 || JSON.stringify(pendingSync) === beforeSync) {
    return { synced: false, reason: "no_pending_sync" };
  }
  return {
    synced: true,
    result: await syncWorkspace(),
  };
}
