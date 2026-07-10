export function buildWorkspaceSyncRequests(items) {
  return items.flatMap((item) => {
    const path = syncPathForItem(item);
    if (!path) {
      return [];
    }
    return [
      {
        key: item.key,
        method: "GET",
        path,
        syncItem: { ...item },
      },
    ];
  });
}

function syncPathForItem(item) {
  switch (item.kind) {
    case "workspaces":
      return "/workspaces";
    case "workbench":
      return item.workspaceId ? `/workspaces/${encodeSegment(item.workspaceId)}/workbench` : null;
    case "file-entries":
      if (item.fileScope === "app_factory_draft") {
        return item.jobId && item.path !== undefined ? `/app-factory/jobs/${encodeSegment(item.jobId)}/draft/files?path=${encodeQueryValue(item.path)}` : null;
      }
      return item.workspaceId && item.path !== undefined ? `/workspaces/${encodeSegment(item.workspaceId)}/files?path=${encodeQueryValue(item.path)}` : null;
    case "file-preview":
      if (item.fileScope === "app_factory_draft") {
        return item.jobId && item.path ? `/app-factory/jobs/${encodeSegment(item.jobId)}/draft/files/preview?path=${encodeQueryValue(item.path)}` : null;
      }
      return item.workspaceId && item.path ? `/workspaces/${encodeSegment(item.workspaceId)}/files/preview?path=${encodeQueryValue(item.path)}` : null;
    case "terminal":
      return item.sessionId ? `/terminals/${encodeSegment(item.sessionId)}` : null;
    case "agent-sessions":
      return item.workspaceId ? `/workspaces/${encodeSegment(item.workspaceId)}/agent-sessions` : null;
    case "agent-messages":
      return item.sessionId ? `/agent-sessions/${encodeSegment(item.sessionId)}/messages?afterVersion=${encodeQueryNumber(item.afterVersion)}` : null;
    case "agent-requests":
      return item.sessionId ? `/agent-sessions/${encodeSegment(item.sessionId)}/requests` : null;
    case "workspace-tasks":
      return item.workspaceId ? `/workspaces/${encodeSegment(item.workspaceId)}/tasks` : null;
    case "workspace-apps":
      return item.workspaceId ? `/workspaces/${encodeSegment(item.workspaceId)}/apps` : null;
    case "task-runs":
      return item.taskId ? `/tasks/${encodeSegment(item.taskId)}/runs` : null;
    case "task-run-logs":
      return item.runId ? `/task-runs/${encodeSegment(item.runId)}/logs` : null;
    case "app-factory-jobs":
      return item.workspaceId ? `/workspaces/${encodeSegment(item.workspaceId)}/app-factory/jobs` : null;
    case "app-factory-job-logs":
      return item.jobId ? `/app-factory/jobs/${encodeSegment(item.jobId)}/logs` : null;
    default:
      return null;
  }
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}

function encodeQueryNumber(value) {
  const numberValue = Number(value ?? 0);
  const normalized = Number.isFinite(numberValue) ? numberValue : 0;
  return encodeURIComponent(String(normalized));
}

function encodeQueryValue(value) {
  return encodeURIComponent(String(value ?? ""));
}
