export function createAppCenterActions({ store, writeJson, readJson }) {
  return {
    async listApps(workspaceId) {
      const installations = await readJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/apps`,
        method: "GET",
      });
      store.setWorkspaceApps(workspaceId, installations);
      return installations;
    },
    async installApp(workspaceId, input) {
      const installation = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/apps`,
        method: "POST",
        body: { packageDir: input.packageDir },
      });
      upsertInstallation(store, installation);
      return installation;
    },
    async startApp(appId) {
      return updateApp(store, writeJson, appId, "start");
    },
    async stopApp(appId) {
      return updateApp(store, writeJson, appId, "stop");
    },
    async restartApp(appId) {
      return updateApp(store, writeJson, appId, "restart");
    },
    async uninstallApp(appId) {
      const installation = await writeJson({
        path: `/apps/${encodeSegment(appId)}`,
        method: "DELETE",
        body: {},
      });
      upsertInstallation(store, installation);
      return installation;
    },
    async readLogs(appId) {
      const logs = await readJson({
        path: `/apps/${encodeSegment(appId)}/logs`,
        method: "GET",
      });
      store.setAppLogs(logs.appId ?? appId, logs);
      return logs;
    },
  };
}

async function updateApp(store, writeJson, appId, action) {
  const installation = await writeJson({
    path: `/apps/${encodeSegment(appId)}/${action}`,
    method: "POST",
    body: {},
  });
  upsertInstallation(store, installation);
  return installation;
}

function upsertInstallation(store, installation) {
  if (!installation?.workspaceId) {
    return;
  }
  const state = store.getState();
  const existing = state.workspaceApps[installation.workspaceId] ?? [];
  const byId = new Map(existing.map((item) => [item.id, item]));
  byId.set(installation.id, installation);
  store.setWorkspaceApps(installation.workspaceId, [...byId.values()]);
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
