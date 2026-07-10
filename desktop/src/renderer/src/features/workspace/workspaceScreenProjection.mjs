import { buildAppCenterProjection } from "./appCenterProjection.mjs";
import { buildAppFactoryProjection } from "./appFactoryProjection.mjs";
import { buildControlCenterProjection } from "./controlCenterProjection.mjs";
import { buildWorkbenchPaneProjection } from "./workbenchPaneProjection.mjs";

export function buildWorkspaceScreenProjection(state) {
  const workspaceId = state?.activeWorkspaceId || "";
  const workspace = activeWorkspace(state, workspaceId);
  return {
    workspace,
    connection: {
      status: state?.eventConnection ?? "idle",
      lastTopic: state?.lastEventTopic ?? "",
      pendingCount: pendingSyncCount(state, workspaceId),
    },
    workbench: workspace ? buildWorkbenchPaneProjection(state, workspaceId) : emptyWorkbench(workspaceId),
    files: workspace ? filesProjection(state, workspaceId) : emptyFiles(workspaceId),
    controlCenter: workspace ? buildControlCenterProjection(controlCenterInput(state, workspaceId)) : emptyControlCenter(),
    appFactory: workspace ? buildAppFactoryProjection(state?.appFactoryJobs?.[workspaceId] ?? []) : buildAppFactoryProjection([]),
    appCenter: workspace ? buildAppCenterProjection(appCenterInput(state, workspaceId)) : buildAppCenterProjection([]),
  };
}

function activeWorkspace(state, workspaceId) {
  if (!workspaceId) {
    return null;
  }
  const workspace = (state?.workspaces ?? []).find((item) => item.id === workspaceId);
  return workspace ? { ...workspace } : null;
}

function pendingSyncCount(state, workspaceId) {
  const items = state?.pendingSync ?? [];
  if (!workspaceId) {
    return items.length;
  }
  return items.filter((item) => !item.workspaceId || item.workspaceId === workspaceId).length;
}

function controlCenterInput(state, workspaceId) {
  const taskRuns = workspaceTaskRuns(state, workspaceId);
  return {
    agentTargets: state?.agentTargets ?? {},
    agentRequests: workspaceAgentRequests(state, workspaceId),
    agentMessages: workspaceAgentMessages(state, workspaceId),
    agentSessions: workspaceAgentSessions(state, workspaceId),
    tasks: state?.workspaceTasks?.[workspaceId] ?? [],
    taskRuns,
    taskRunLogs: state?.taskRunLogs ?? {},
    appFactoryJobs: state?.appFactoryJobs?.[workspaceId] ?? [],
  };
}

function appCenterInput(state, workspaceId) {
  return {
    apps: state?.workspaceApps?.[workspaceId] ?? [],
    logsByAppId: state?.appLogs ?? {},
  };
}

function filesProjection(state, workspaceId) {
  const active = activeFilesState(state, workspaceId);
  const path = active.path;
  const ownerKey = fileOwnerKey(workspaceId, active);
  const previews = state?.filePreviews?.[ownerKey] ?? {};
  const previewPath = Object.keys(previews).sort().at(-1) ?? "";
  const preview = previewPath ? previews[previewPath] ?? null : null;
  return {
    workspaceId,
    fileScope: active.fileScope,
    jobId: active.jobId,
    currentPath: path,
    parentPath: parentPath(path),
    breadcrumbs: breadcrumbsFor(path),
    entries: (state?.fileEntries?.[ownerKey]?.[path] ?? []).map((entry) => ({ ...entry })),
    activePreview: preview ? { ...preview } : null,
  };
}

function activeFilesState(state, workspaceId) {
  const snapshot = state?.workbenchSnapshots?.[workspaceId];
  const node = snapshot?.nodes?.find((item) => item.id === "node_files");
  return {
    path: normalizePath(node?.state?.path ?? ""),
    fileScope: node?.state?.fileScope ?? "workspace",
    jobId: node?.state?.jobId ?? "",
  };
}

function fileOwnerKey(workspaceId, active) {
  if (active.fileScope === "app_factory_draft" && active.jobId) {
    return `${workspaceId}::app_factory_draft::${active.jobId}`;
  }
  return workspaceId;
}

function workspaceAgentSessions(state, workspaceId) {
  return Object.fromEntries(
    Object.entries(state?.agentSessions ?? {}).filter(([, session]) => session.workspaceId === workspaceId),
  );
}

function workspaceAgentRequests(state, workspaceId) {
  const sessions = workspaceAgentSessions(state, workspaceId);
  return Object.fromEntries(
    Object.entries(state?.agentRequests ?? {}).filter(([sessionId]) => Boolean(sessions[sessionId])),
  );
}

function workspaceAgentMessages(state, workspaceId) {
  const sessions = workspaceAgentSessions(state, workspaceId);
  return Object.fromEntries(
    Object.entries(state?.agentMessages ?? {}).filter(([sessionId]) => Boolean(sessions[sessionId])),
  );
}

function workspaceTaskRuns(state, workspaceId) {
  const tasks = new Set((state?.workspaceTasks?.[workspaceId] ?? []).map((task) => task.id));
  return Object.values(state?.taskRuns ?? {})
    .flat()
    .filter((run) => run.workspaceId === workspaceId || tasks.has(run.taskId));
}

function emptyWorkbench(workspaceId) {
  return {
    workspaceId,
    activeNode: "",
    tabs: [],
    activePane: null,
    panesById: {},
  };
}

function emptyFiles(workspaceId) {
  return {
    workspaceId,
    currentPath: "",
    parentPath: "",
    breadcrumbs: [{ label: "Files", path: "" }],
    entries: [],
    activePreview: null,
  };
}

function emptyControlCenter() {
  return {
    items: [],
    counts: {
      needsInput: 0,
      setupRequired: 0,
      blocked: 0,
      running: 0,
    },
  };
}

function parentPath(path) {
  const normalized = normalizePath(path);
  const index = normalized.lastIndexOf("/");
  return index === -1 ? "" : normalized.slice(0, index);
}

function breadcrumbsFor(path) {
  const normalized = normalizePath(path);
  const breadcrumbs = [{ label: "Files", path: "" }];
  if (!normalized) {
    return breadcrumbs;
  }
  const parts = normalized.split("/").filter(Boolean);
  let current = "";
  for (const part of parts) {
    current = current ? `${current}/${part}` : part;
    breadcrumbs.push({ label: part, path: current });
  }
  return breadcrumbs;
}

function normalizePath(path) {
  return String(path ?? "").replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
}
