import { runAppPrimaryAction } from "./appLaunchIntent.mjs";

export async function runAppFactoryPrimaryAction({
  workspaceId,
  item,
  installations,
  appFactoryActions,
  appActions,
  workbenchActions,
}) {
  if (item?.primaryAction === "open_draft") {
    const snapshot = await workbenchActions.openFiles(workspaceId, {
      title: item.name || item.id,
      path: "",
      fileScope: "app_factory_draft",
      jobId: item.id,
    });
    return {
      action: "open_draft",
      opened: true,
      snapshot,
    };
  }

  if (item?.primaryAction === "publish") {
    const publishResult = await appFactoryActions.publishJob(item.id);
    const appResult = await runAppPrimaryAction({
      workspaceId,
      app: publishResult.installation,
      appActions,
      workbenchActions,
    });
    return {
      action: "publish",
      publishResult,
      appResult,
    };
  }

  if (item?.primaryAction !== "open_app") {
    return { action: item?.primaryAction ?? "", handled: false };
  }

  const app = (installations ?? []).find((installation) => installation.id === item.installationId);
  if (!app) {
    return {
      action: "open_app",
      opened: false,
      reason: "app_missing",
    };
  }

  const appResult = await runAppPrimaryAction({
    workspaceId,
    app,
    appActions,
    workbenchActions,
  });
  return {
    action: "open_app",
    appResult,
  };
}

export async function runAppFactorySecondaryAction({ item, appFactoryActions }) {
  if (item?.secondaryAction === "validate") {
    const job = await appFactoryActions.validateJob(item.id);
    return {
      action: "validate",
      job,
    };
  }

  if (item?.secondaryAction === "repair") {
    const job = await appFactoryActions.repairJob(item.id);
    return {
      action: "repair",
      job,
    };
  }

  if (item?.secondaryAction !== "rollback") {
    return { action: item?.secondaryAction ?? "", handled: false };
  }

  const rollbackResult = await appFactoryActions.rollbackJob(item.id);
  return {
    action: "rollback",
    rollbackResult,
  };
}
