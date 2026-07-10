export async function openLaunchIntent({ workspaceId, intent, workbenchActions }) {
  if (!canOpenAppIntent(intent)) {
    return { opened: false };
  }

  const snapshot = await workbenchActions.openApp(workspaceId, intent.appId, {
    title: intent.title,
    runtimeUrl: intent.runtimeUrl,
  });
  return { opened: true, snapshot };
}

export async function runAppPrimaryAction({ workspaceId, app, action = "", appActions, workbenchActions }) {
  if (app?.status === "running" && app?.id && app?.runtimeUrl && shouldStopApp(action)) {
    const stopped = await appActions.stopApp(app.id);
    const snapshot = await closeAppNode({ workspaceId, appId: app.id, workbenchActions });
    return {
      action: "stop",
      app: stopped,
      opened: false,
      ...(snapshot ? { snapshot } : {}),
    };
  }

  if (canOpenApp(app)) {
    return {
      action: "open",
      ...(await openLaunchIntent({
        workspaceId,
        intent: intentForApp(app),
        workbenchActions,
      })),
    };
  }

  if (app?.status === "running") {
    const stopped = await appActions.stopApp(app.id);
    return {
      action: "stop",
      app: stopped,
      opened: false,
    };
  }

  const started = await appActions.startApp(app.id);
  const opened = await openLaunchIntent({
    workspaceId,
    intent: intentForApp(started),
    workbenchActions,
  });
  return {
    action: "start",
    app: started,
    ...opened,
  };
}

async function closeAppNode({ workspaceId, appId, workbenchActions }) {
  if (typeof workbenchActions?.closeApp !== "function") {
    return null;
  }
  return workbenchActions.closeApp(workspaceId, appId);
}

function shouldStopApp(action) {
  return action === "stop";
}

function canOpenApp(app) {
  return app?.status === "running" && Boolean(app.runtimeUrl) && hasPermission(app.manifest?.permissions, "network.loopback");
}

function intentForApp(app) {
  return {
    kind: "app",
    appId: app?.id,
    title: app?.manifest?.name ?? app?.id,
    runtimeUrl: app?.runtimeUrl,
  };
}

function canOpenAppIntent(intent) {
  return intent?.kind === "app" && Boolean(intent.appId) && Boolean(intent.runtimeUrl);
}

function hasPermission(permissions, permission) {
  return Array.isArray(permissions) && permissions.includes(permission);
}
