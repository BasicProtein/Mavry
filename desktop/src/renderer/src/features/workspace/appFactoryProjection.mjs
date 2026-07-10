export function buildAppFactoryProjection(jobs) {
  const items = [...jobs].map(projectJob).sort(compareJobs);

  return {
    items,
    counts: {
      drafting: items.filter((item) => item.status === "drafting").length,
      validationFailed: items.filter((item) => item.status === "validation_failed").length,
      validated: items.filter((item) => item.status === "validated").length,
      published: items.filter((item) => item.status === "published").length,
      rolledBack: items.filter((item) => item.status === "rolled_back").length,
    },
  };
}

export function buildAppFactoryDetailProjection({ job, logs }) {
  if (!job) {
    return {
      job: null,
      logs: [],
      versions: [],
      summary: {
        status: "",
        latestLogMessage: "",
        hasErrors: false,
        activeVersionId: "",
        repairQueued: false,
        repairQueuedAt: "",
      },
    };
  }

  const projectedJob = projectJob(job);
  const orderedLogs = [...(logs ?? [])]
    .map((log) => ({ ...log }))
    .sort((left, right) => left.sequence - right.sequence);
  const latestLog = orderedLogs.at(-1);
  const repairQueuedLog = lastRepairQueuedLog(orderedLogs);

  return {
    job: projectedJob,
    logs: orderedLogs,
    versions: buildVersionItems(job),
    summary: {
      status: projectedJob.status,
      latestLogMessage: latestLog?.message ?? "",
      hasErrors: orderedLogs.some((log) => log.level === "error"),
      activeVersionId: projectedJob.activeVersionId,
      repairQueued: Boolean(repairQueuedLog),
      repairQueuedAt: repairQueuedLog?.createdAt ?? "",
    },
  };
}

function projectJob(job) {
  const manifest = job.manifest ?? {};
  const activeVersion = activePublishedVersion(job);
  const canRollback = hasPreviousVersion(job.publishedVersions ?? [], job.activeVersionId);

  return {
    id: job.id,
    workspaceId: job.workspaceId,
    prompt: job.prompt ?? "",
    provider: job.provider ?? "",
    target: job.target ?? "",
    agentSessionId: job.agentSessionId ?? "",
    status: job.status,
    name: manifest.name || job.prompt || job.id,
    appId: manifest.appId ?? "",
    version: manifest.version ?? "",
    description: manifest.description ?? "",
    draftDir: job.draftDir ?? "",
    versionsDir: job.versionsDir ?? "",
    validationError: job.validationError ?? "",
    installationId: job.installationId ?? "",
    activeVersionId: job.activeVersionId ?? "",
    activePackageDir: activeVersion?.packageDir ?? "",
    publishedVersionCount: (job.publishedVersions ?? []).length,
    createdAt: job.createdAt ?? "",
    updatedAt: job.updatedAt ?? "",
    primaryAction: primaryActionFor(job),
    secondaryAction: secondaryActionFor(job, canRollback),
    actions: actionsFor(job, canRollback),
    canRollback,
  };
}

function actionsFor(job, canRollback) {
  const primaryAction = primaryActionFor(job);
  const secondaryAction = secondaryActionFor(job, canRollback);
  return {
    primary: actionForJob(primaryAction, job),
    secondary: actionForJob(secondaryAction, job),
    openDraft: actionForJob("open_draft", job),
    openApp: job.installationId ? actionForJob("open_app", job) : null,
    openAgent: job.agentSessionId ? { id: "open-agent-session", jobId: job.id, sessionId: job.agentSessionId, disabled: false } : null,
    validate: actionForJob("validate", job),
    repair: job.agentSessionId ? actionForJob("repair", job) : null,
    publish: actionForJob("publish", job),
    rollback: canRollback ? actionForJob("rollback", job) : null,
    readLogs: { id: "read-app-factory-logs", jobId: job.id, disabled: false },
  };
}

function actionForJob(action, job) {
  switch (action) {
    case "open_draft":
      return { id: "open-app-factory-draft", jobId: job.id, disabled: false };
    case "open_app":
      return { id: "open-app-factory-app", jobId: job.id, installationId: job.installationId ?? "", disabled: !job.installationId };
    case "validate":
      return { id: "validate-app-factory-job", jobId: job.id, disabled: false };
    case "repair":
      return { id: "repair-app-factory-job", jobId: job.id, sessionId: job.agentSessionId ?? "", disabled: !job.agentSessionId };
    case "publish":
      return { id: "publish-app-factory-job", jobId: job.id, disabled: false };
    case "rollback":
      return { id: "rollback-app-factory-job", jobId: job.id, disabled: false };
    default:
      return null;
  }
}

function secondaryActionFor(job, canRollback) {
  if (canRollback) {
    return "rollback";
  }
  switch (job.status) {
    case "drafting":
      return "validate";
    case "validation_failed":
      return job.agentSessionId ? "repair" : "validate";
    default:
      return "";
  }
}

function primaryActionFor(job) {
  switch (job.status) {
    case "drafting":
    case "validation_failed":
      return "open_draft";
    case "validated":
      return "publish";
    case "published":
    case "rolled_back":
      return job.installationId ? "open_app" : "open_draft";
    default:
      return "open_draft";
  }
}

function compareJobs(left, right) {
  const rankOrder = statusRank(left.status) - statusRank(right.status);
  if (rankOrder !== 0) {
    return rankOrder;
  }

  const updatedOrder = timestampValue(right.updatedAt) - timestampValue(left.updatedAt);
  if (updatedOrder !== 0) {
    return updatedOrder;
  }

  return left.name.localeCompare(right.name);
}

function statusRank(status) {
  switch (status) {
    case "validation_failed":
      return 0;
    case "drafting":
      return 1;
    case "validated":
      return 2;
    case "published":
      return 3;
    case "rolled_back":
      return 4;
    default:
      return 5;
  }
}

function timestampValue(value) {
  if (!value) {
    return 0;
  }
  const timestamp = Date.parse(value);
  return Number.isFinite(timestamp) ? timestamp : 0;
}

function activePublishedVersion(job) {
  if (!job.activeVersionId) {
    return null;
  }
  return (job.publishedVersions ?? []).find((version) => version.id === job.activeVersionId) ?? null;
}

function hasPreviousVersion(versions, activeVersionId) {
  if (!activeVersionId) {
    return false;
  }
  const activeIndex = versions.findIndex((version) => version.id === activeVersionId);
  return activeIndex > 0;
}

function buildVersionItems(job) {
  return [...(job.publishedVersions ?? [])]
    .map((version) => ({
      id: version.id,
      packageDir: version.packageDir ?? "",
      name: version.manifest?.name ?? "",
      version: version.manifest?.version ?? "",
      publishedAt: version.publishedAt ?? "",
      active: version.id === job.activeVersionId,
    }))
    .sort(compareVersions);
}

function compareVersions(left, right) {
  const publishedOrder = timestampValue(right.publishedAt) - timestampValue(left.publishedAt);
  if (publishedOrder !== 0) {
    return publishedOrder;
  }
  return left.version.localeCompare(right.version);
}

function lastRepairQueuedLog(logs) {
  return logs.findLast((log) => log.level === "info" && log.message === "Repair request queued") ?? null;
}
