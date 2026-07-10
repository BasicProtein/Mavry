import assert from "node:assert/strict";
import test from "node:test";

import { buildAppFactoryDetailProjection, buildAppFactoryProjection } from "./appFactoryProjection.mjs";

test("projects app factory jobs with actions and attention states first", () => {
  const projection = buildAppFactoryProjection([
    {
      id: "job_published",
      workspaceId: "workspace_1",
      status: "published",
      prompt: "Build a notes app",
      draftDir: "E:/Drafts/job_published/draft",
      installationId: "app_installation_1",
      activeVersionId: "app_package_version_2",
      manifest: { appId: "notes", name: "Notes", version: "0.2.0", description: "Quick capture" },
      publishedVersions: [
        {
          id: "app_package_version_1",
          packageDir: "E:/Drafts/job_published/versions/app_package_version_1",
          publishedAt: "2026-07-07T10:00:00Z",
          manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
        },
        {
          id: "app_package_version_2",
          packageDir: "E:/Drafts/job_published/versions/app_package_version_2",
          publishedAt: "2026-07-08T10:00:00Z",
          manifest: { appId: "notes", name: "Notes", version: "0.2.0" },
        },
      ],
      updatedAt: "2026-07-08T10:00:00Z",
    },
    {
      id: "job_drafting",
      workspaceId: "workspace_1",
      status: "drafting",
      prompt: "Build a board app",
      draftDir: "E:/Drafts/job_drafting/draft",
      updatedAt: "2026-07-08T11:00:00Z",
    },
    {
      id: "job_failed",
      workspaceId: "workspace_1",
      status: "validation_failed",
      prompt: "Build a launcher",
      provider: "codex",
      target: "local",
      agentSessionId: "agent_session_1",
      draftDir: "E:/Drafts/job_failed/draft",
      validationError: "manifest file was not found",
      updatedAt: "2026-07-08T12:00:00Z",
    },
    {
      id: "job_validated",
      workspaceId: "workspace_1",
      status: "validated",
      prompt: "Build a timer",
      draftDir: "E:/Drafts/job_validated/draft",
      manifest: { appId: "timer", name: "Timer", version: "0.1.0" },
      updatedAt: "2026-07-08T09:00:00Z",
    },
  ]);

  assert.deepEqual(
    projection.items.map((item) => ({
      id: item.id,
      status: item.status,
      name: item.name,
      action: item.primaryAction,
      secondaryAction: item.secondaryAction,
      canRollback: item.canRollback,
    })),
    [
      { id: "job_failed", status: "validation_failed", name: "Build a launcher", action: "open_draft", secondaryAction: "repair", canRollback: false },
      { id: "job_drafting", status: "drafting", name: "Build a board app", action: "open_draft", secondaryAction: "validate", canRollback: false },
      { id: "job_validated", status: "validated", name: "Timer", action: "publish", secondaryAction: "", canRollback: false },
      { id: "job_published", status: "published", name: "Notes", action: "open_app", secondaryAction: "rollback", canRollback: true },
    ],
  );
  assert.equal(projection.items[0].validationError, "manifest file was not found");
  assert.equal(projection.items[0].provider, "codex");
  assert.equal(projection.items[0].target, "local");
  assert.equal(projection.items[0].agentSessionId, "agent_session_1");
  assert.equal(projection.items[3].activeVersionId, "app_package_version_2");
  assert.equal(projection.items[3].installationId, "app_installation_1");
  assert.equal(projection.items[3].version, "0.2.0");
  assert.equal(projection.counts.validationFailed, 1);
  assert.equal(projection.counts.drafting, 1);
  assert.equal(projection.counts.validated, 1);
  assert.equal(projection.counts.published, 1);
  assert.equal(projection.counts.rolledBack, 0);
});

test("returns an empty app factory projection", () => {
  const projection = buildAppFactoryProjection([]);

  assert.deepEqual(projection, {
    items: [],
    counts: { drafting: 0, validationFailed: 0, validated: 0, published: 0, rolledBack: 0 },
  });
});

test("builds an app factory detail projection with ordered logs and versions", () => {
  const detail = buildAppFactoryDetailProjection({
    job: {
      id: "job_published",
      workspaceId: "workspace_1",
      status: "published",
      prompt: "Build notes",
      draftDir: "E:/Drafts/job_published/draft",
      installationId: "app_installation_1",
      activeVersionId: "app_package_version_2",
      manifest: { appId: "notes", name: "Notes", version: "0.2.0", description: "Quick capture" },
      publishedVersions: [
        {
          id: "app_package_version_1",
          packageDir: "E:/Drafts/job_published/versions/app_package_version_1",
          publishedAt: "2026-07-07T10:00:00Z",
          manifest: { appId: "notes", name: "Notes", version: "0.1.0" },
        },
        {
          id: "app_package_version_2",
          packageDir: "E:/Drafts/job_published/versions/app_package_version_2",
          publishedAt: "2026-07-08T10:00:00Z",
          manifest: { appId: "notes", name: "Notes", version: "0.2.0" },
        },
      ],
      updatedAt: "2026-07-08T10:00:00Z",
    },
    logs: [
      { id: "log_2", jobId: "job_published", sequence: 2, level: "info", message: "Validation passed", createdAt: "2026-07-08T09:00:00Z" },
      { id: "log_1", jobId: "job_published", sequence: 1, level: "info", message: "Draft created", createdAt: "2026-07-08T08:00:00Z" },
      { id: "log_3", jobId: "job_published", sequence: 3, level: "info", message: "Published version 0.2.0", createdAt: "2026-07-08T10:00:00Z" },
    ],
  });

  assert.equal(detail.job.id, "job_published");
  assert.equal(detail.job.name, "Notes");
  assert.equal(detail.summary.status, "published");
  assert.equal(detail.summary.latestLogMessage, "Published version 0.2.0");
  assert.deepEqual(
    detail.logs.map((log) => ({ sequence: log.sequence, level: log.level, message: log.message })),
    [
      { sequence: 1, level: "info", message: "Draft created" },
      { sequence: 2, level: "info", message: "Validation passed" },
      { sequence: 3, level: "info", message: "Published version 0.2.0" },
    ],
  );
  assert.deepEqual(
    detail.versions.map((version) => ({ id: version.id, version: version.version, active: version.active })),
    [
      { id: "app_package_version_2", version: "0.2.0", active: true },
      { id: "app_package_version_1", version: "0.1.0", active: false },
    ],
  );
});

test("marks app factory repair requests from ordered detail logs", () => {
  const detail = buildAppFactoryDetailProjection({
    job: {
      id: "job_failed",
      workspaceId: "workspace_1",
      status: "validation_failed",
      prompt: "Build notes",
      agentSessionId: "agent_session_1",
      validationError: "manifest file was not found",
      updatedAt: "2026-07-08T10:00:00Z",
    },
    logs: [
      { id: "log_2", jobId: "job_failed", sequence: 2, level: "info", message: "Repair request queued", createdAt: "2026-07-08T10:05:00Z" },
      { id: "log_1", jobId: "job_failed", sequence: 1, level: "error", message: "manifest file was not found", createdAt: "2026-07-08T10:00:00Z" },
    ],
  });

  assert.equal(detail.summary.repairQueued, true);
  assert.equal(detail.summary.repairQueuedAt, "2026-07-08T10:05:00Z");
});

test("returns an empty app factory detail when no job is selected", () => {
  const detail = buildAppFactoryDetailProjection({ job: null, logs: [] });

  assert.deepEqual(detail, {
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
  });
});
