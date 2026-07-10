export function buildAppCenterProjection(input) {
  const apps = Array.isArray(input) ? input : input?.apps ?? [];
  const logsByAppId = Array.isArray(input) ? {} : input?.logsByAppId ?? {};
  const items = [...apps]
    .map((app) => ({
      id: app.id,
      appId: app.manifest?.appId ?? "",
      name: app.manifest?.name ?? "",
      version: app.manifest?.version ?? "",
      description: app.manifest?.description ?? "",
      status: app.status,
      packageDir: app.packageDir,
      runtimeUrl: launchableRuntimeUrl(app),
      primaryAction: primaryActionFor(app),
      actions: actionsFor(app),
      launchIntent: launchIntentFor(app),
      logs: logProjection(logsByAppId[app.id]),
    }))
    .sort(compareApps);

  return {
    items,
    counts: {
      running: items.filter((item) => item.status === "running").length,
      stopped: items.filter((item) => item.status === "stopped").length,
    },
  };
}

function logProjection(logs) {
  return {
    stdoutPreview: logs?.stdout ?? "",
    stderrPreview: logs?.stderr ?? "",
    stdoutPath: logs?.stdoutPath ?? "",
    stderrPath: logs?.stderrPath ?? "",
    hasOutput: Boolean(logs?.stdout),
    hasErrors: Boolean(logs?.stderr),
  };
}

function primaryActionFor(app) {
  if (app.status === "running" && launchableRuntimeUrl(app)) {
    return "open";
  }
  return app.status === "running" ? "stop" : "start";
}

function actionsFor(app) {
  const primaryAction = primaryActionFor(app);
  const running = app.status === "running";
  const launchable = Boolean(launchableRuntimeUrl(app));
  return {
    primary: { id: `${primaryAction}-app`, appId: app.id, disabled: false },
    open: launchable ? { id: "open-app", appId: app.id, disabled: false } : null,
    start: running ? null : { id: "start-app", appId: app.id, disabled: false },
    stop: running ? { id: "stop-app", appId: app.id, disabled: false } : null,
    restart: { id: "restart-app", appId: app.id, disabled: false },
    readLogs: { id: "read-app-logs", appId: app.id, disabled: false },
    uninstall: { id: "uninstall-app", appId: app.id, disabled: false },
  };
}

function launchIntentFor(app) {
  const runtimeUrl = launchableRuntimeUrl(app);
  if (app.status !== "running" || !runtimeUrl) {
    return null;
  }
  return {
    kind: "app",
    appId: app.id,
    title: app.manifest?.name ?? app.id,
    runtimeUrl,
  };
}

function launchableRuntimeUrl(app) {
  if (!app?.runtimeUrl || !hasPermission(app.manifest?.permissions, "network.loopback")) {
    return "";
  }
  return app.runtimeUrl;
}

function hasPermission(permissions, permission) {
  return Array.isArray(permissions) && permissions.includes(permission);
}

function compareApps(left, right) {
  const statusOrder = statusRank(left.status) - statusRank(right.status);
  if (statusOrder !== 0) {
    return statusOrder;
  }
  return left.name.localeCompare(right.name);
}

function statusRank(status) {
  return status === "running" ? 0 : 1;
}
