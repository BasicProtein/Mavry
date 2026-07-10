import { buildSessionViewProjection } from "../../../../../../packages/agent-gui/src/sessionViewProjection.mjs";

import { buildAgentPaneViewModel } from "./agentPaneViewModel.mjs";
import { buildWebSurfacePolicy } from "./webSurfacePolicy.mjs";

export function buildWorkbenchPaneProjection(state, workspaceId) {
  const snapshot = state?.workbenchSnapshots?.[workspaceId] ?? emptySnapshot(workspaceId);
  const panes = snapshot.nodes.map((node) => projectPane(state, node));
  const panesById = Object.fromEntries(panes.map((pane) => [pane.id, pane]));
  return {
    workspaceId,
    activeNode: snapshot.activeNode ?? "",
    tabs: snapshot.nodes.map((node) => ({
      id: node.id,
      kind: node.kind,
      title: node.title ?? titleForKind(node.kind),
      active: node.id === snapshot.activeNode,
      closable: true,
    })),
    activePane: panesById[snapshot.activeNode] ?? null,
    panesById,
  };
}

function projectPane(state, node) {
  const base = {
    id: node.id,
    kind: node.kind,
    title: node.title ?? titleForKind(node.kind),
    closable: true,
  };
  switch (node.kind) {
    case "agent":
      return { ...base, ...agentPane(state, node) };
    case "terminal":
      return { ...base, ...terminalPane(state, node) };
    case "files":
      return { ...base, ...filesPane(node) };
    case "app":
      return { ...base, ...appPane(node) };
    case "browser":
      return { ...base, ...browserPane(node) };
    case "task":
      return { ...base, ...taskPane(state, node) };
    default:
      return base;
  }
}

function filesPane(node) {
  return {
    path: node.state?.path ?? "",
    fileScope: node.state?.fileScope ?? "workspace",
    jobId: node.state?.jobId ?? "",
  };
}

function taskPane(state, node) {
  const taskId = decodeNodeSuffix(node.id, "task:");
  const task = findTask(state, taskId);
  const agentSessionId = String(task?.agentSessionId ?? "").trim();
  const runs = (state?.taskRuns?.[taskId] ?? []).map((run) => taskRunPaneItem(state, run));
  return {
    taskId,
    taskTitle: task?.title ?? node.title ?? "",
    taskBody: task?.body ?? "",
    taskStatus: task?.status ?? "",
    agentSessionId,
    runs,
    actions: {
      openAgent: agentSessionId ? { id: "open-agent-session", sessionId: agentSessionId, taskId, disabled: false } : null,
      startRun: { id: "start-task-run", taskId, agentSessionId, summary: task?.title ?? node.title ?? "", disabled: false },
      markBlocked: { id: "update-task-status", taskId, status: "blocked", agentSessionId, disabled: task?.status === "blocked" },
      markDone: { id: "update-task-status", taskId, status: "done", agentSessionId, disabled: task?.status === "done" },
    },
  };
}

function taskRunPaneItem(state, run) {
  const sessionId = String(run.agentSessionId ?? "").trim();
  return {
    ...run,
    logs: (state?.taskRunLogs?.[run.id] ?? []).map((log) => ({ ...log })),
    actions: {
      openAgent: sessionId ? {
        id: "open-agent-session",
        sessionId,
        runId: run.id,
        taskId: run.taskId,
        messageId: run.agentMessageId ?? "",
        version: Number(run.agentMessageVersion ?? 0),
        disabled: false,
      } : null,
      readLogs: { id: "read-task-run-logs", runId: run.id, taskId: run.taskId, disabled: false },
      appendLog: { id: "append-task-run-log", runId: run.id, taskId: run.taskId, disabled: false },
      complete: run.status === "running" ? { id: "complete-task-run", runId: run.id, taskId: run.taskId, status: "succeeded", disabled: false } : null,
      retry: run.status === "failed" ? { id: "retry-task-run", runId: run.id, taskId: run.taskId, disabled: false } : null,
    },
  };
}

function findTask(state, taskId) {
  for (const tasks of Object.values(state?.workspaceTasks ?? {})) {
    const task = (tasks ?? []).find((candidate) => candidate.id === taskId);
    if (task) {
      return task;
    }
  }
  return null;
}

function appPane(node) {
  const appId = decodeNodeSuffix(node.id, "app:");
  const runtimeUrl = node.state?.runtimeUrl ?? "";
  return {
    runtimeUrl,
    webSurface: runtimeUrl ? buildWebSurfacePolicy({ kind: "app", url: runtimeUrl, ownerId: appId, title: node.title ?? titleForKind("app") }) : null,
  };
}

function browserPane(node) {
  const browserId = decodeNodeSuffix(node.id, "browser:");
  const url = node.state?.url ?? "";
  return {
    url,
    webSurface: url ? buildWebSurfacePolicy({ kind: "browser", url, ownerId: browserId, title: node.title ?? titleForKind("browser") }) : null,
  };
}

function agentPane(state, node) {
  const sessionId = decodeNodeSuffix(node.id, "agent-session:");
  const session = state?.agentSessions?.[sessionId] ?? {};
  const requests = state?.agentRequests?.[sessionId] ?? { approvals: [], interactive: [] };
  const focus = {
    messageId: typeof node.state?.messageId === "string" ? node.state.messageId : "",
    version: finiteNumber(node.state?.version),
    fileScope: typeof node.state?.fileScope === "string" ? node.state.fileScope : "",
    jobId: typeof node.state?.jobId === "string" ? node.state.jobId : "",
  };
  return {
    sessionId,
    sessionStatus: session.status ?? "",
    pendingRequestCount: pendingCount(requests),
    focus,
    agentPane: compactAgentPaneViewModel(state, sessionId, session, requests, focus),
  };
}

function compactAgentPaneViewModel(state, sessionId, session, requests, focus) {
  const model = buildAgentPaneViewModel({
    selected: buildSessionViewProjection({
      session: session.id ? session : null,
      messages: state?.agentMessages?.[sessionId] ?? [],
      requests,
      focus,
    }),
  });
  return {
    header: model.header,
    composer: model.composer,
    requestCount: model.requests.pendingCount,
    requestControls: model.requests.items.map((item) => [item.id, item.controls.map((control) => control.id)]),
    focusEffect: model.focusEffect,
  };
}

function terminalPane(state, node) {
  const terminalId = decodeNodeSuffix(node.id, "terminal:");
  const session = state?.terminalSessions?.[terminalId] ?? {};
  const status = session.status ?? "";
  const transcript = (session.transcript ?? []).map((entry) => ({ ...entry }));
  return {
    terminalId,
    terminalStatus: status,
    columns: session.columns ?? 0,
    rows: session.rows ?? 0,
    output: session.output ?? "",
    transcript,
    recentTranscript: transcript.slice(-200).map((entry) => ({ ...entry })),
    actions: {
      close: { id: "close-terminal", sessionId: terminalId, disabled: status === "closed" },
      snapshot: { id: "snapshot-terminal", sessionId: terminalId, disabled: status === "closed" },
    },
  };
}

function pendingCount(requests) {
  return countPending(requests.approvals) + countPending(requests.interactive);
}

function countPending(items = []) {
  return items.filter((item) => item.status === "pending").length;
}

function decodeNodeSuffix(id, prefix) {
  if (!id?.startsWith(prefix)) {
    return "";
  }
  try {
    return decodeURIComponent(id.slice(prefix.length));
  } catch {
    return "";
  }
}

function finiteNumber(value) {
  const number = Number(value ?? 0);
  return Number.isFinite(number) ? number : 0;
}

function titleForKind(kind) {
  switch (kind) {
    case "agent":
      return "Agent";
    case "app":
      return "App";
    case "browser":
      return "Browser";
    case "files":
      return "Files";
    case "task":
      return "Task";
    case "terminal":
      return "Terminal";
    default:
      return "Pane";
  }
}

function emptySnapshot(workspaceId) {
  return {
    workspaceId,
    version: 1,
    activeNode: "",
    nodes: [],
  };
}
