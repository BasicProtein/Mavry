import { buildWorkspaceSyncRequests } from "./workspaceSyncPlanner.mjs";

export async function runWorkspaceSync({ store, readJson }) {
  const requests = buildWorkspaceSyncRequests(store.getState().pendingSync);
  const applied = [];
  const failed = [];

  for (const request of requests) {
    try {
      const data = await readJson(request);
      store.applySyncResult(request.syncItem, data);
      applied.push(request.key);
    } catch (error) {
      failed.push({
        key: request.key,
        message: error instanceof Error ? error.message : String(error),
      });
    }
  }

  return { applied, failed };
}
