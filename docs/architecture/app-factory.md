# App Factory Architecture

App Factory turns a workspace prompt into a local app package managed by Mavry. The daemon owns job state, filesystem writes, validation, publishing, rollback, and repair input. The renderer projects current state and sends user intent through daemon APIs.

## Goals

- Keep generated packages inside workspace-owned storage.
- Make every durable job state readable through HTTP.
- Use business events only as refresh signals.
- Preserve a clear boundary between daemon services, renderer projections, CLI commands, and agent session input.
- Keep package validation deterministic enough for tests and local troubleshooting.

## Ownership

The daemon is the authority for App Factory data. It creates job records, assigns draft directories, writes lifecycle logs, validates package metadata, publishes versioned packages, rolls back active versions, and queues repair prompts for the linked agent session.

The renderer never mutates package files directly. It reads jobs and logs through the workspace sync service, builds App Factory and Control Center projections, and invokes create, validate, publish, rollback, and repair actions through typed workspace actions.

The CLI is a thin daemon client. It does not implement package rules or inspect workspace storage on its own.

## Lifecycle

1. `drafting`: A job exists with a prompt, provider, target, draft directory, optional agent session, and lifecycle log entries.
2. `validation_failed`: Validation found a blocking package issue. The job stores `validationError`, and logs provide ordered troubleshooting details.
3. `validated`: The draft has a manifest and runtime entrypoint that satisfy daemon validation.
4. `published`: A validated draft was copied into a versioned package directory, installed as a workspace app, and marked as the active version.
5. `rolled_back`: The active package version was changed to a previous published version and the linked installation was updated.

Jobs stay durable after each transition. A failed validation does not delete draft files; it keeps the workspace root bounded draft path available for repair and inspection.

## Data Model

An App Factory job contains:

- `id`, `workspaceId`, `prompt`, `provider`, `target`, `status`.
- `agentSessionId` when the job is tied to an agent session.
- `draftDir`, `versionsDir`, `installationId`, `activeVersionId`.
- `validationError` for blocked validation.
- `manifest` after a valid package is found.
- `publishedVersions` as ordered durable package versions.
- `createdAt` and `updatedAt`.

Job logs contain ordered entries with `sequence`, `level`, `message`, and `createdAt`. Logs are append-only operational records for the job detail view.

## Validation

Validation runs in the daemon and checks the draft package before publishing:

- The manifest file must exist and decode into the Mavry app manifest shape.
- Required manifest fields must be present.
- Runtime bootstrap paths must stay inside the draft package.
- Runtime healthcheck settings must be valid for local app launch.
- Errors must be stored on the job and returned as `AppFactoryValidationError`.

Validation failure writes an error log, updates the job to `validation_failed`, and emits `app.factory.job.changed`.

## Publish

Publish only accepts validated jobs. The daemon copies the draft package into a versioned package directory, records the published version, installs or updates the workspace app, and stores the active version id. Publish emits `app.factory.job.changed` and `app.changed` so clients refresh job and app state through HTTP.

## Rollback

Rollback only applies when a job has a current active version and at least one older published version. The daemon moves the active version pointer to the previous package version and updates the linked app installation. Rollback emits the same durable refresh signals as publish.

## Repair

Repair prepares input for the linked agent session when a job is in `validation_failed` and has a stored `validationError`. The daemon builds a concise prompt from the draft directory and validation error, sends it to the agent session, appends a repair log entry, updates `updatedAt`, and emits `app.factory.job.changed`.

Repair does not mark the job as valid. The next validation decides whether the draft can advance.

## Events And Sync

`app.factory.job.changed` carries compact metadata such as `jobId` and `workspaceId`. Clients treat it as a refresh signal and read durable state through:

- `GET /workspaces/{workspaceId}/app-factory/jobs`
- `GET /app-factory/jobs/{jobId}/logs`

The event stream must not become the source of truth for job status, logs, or published versions.

## Security And Boundaries

All draft and package paths must remain inside workspace root owned storage or daemon-managed app storage. The daemon rejects path traversal and avoids following package input into arbitrary filesystem locations.

Renderer code must not access Electron APIs directly for App Factory behavior. Native file opening goes through workspace actions and the host bridge. Agent session communication goes through daemon services so approvals, messages, and job logs remain durable.

## Verification

Required checks before changing this area:

- App Factory service tests for lifecycle transitions.
- HTTP API tests for create, validate, publish, rollback, repair, logs, and dirty events.
- Renderer action and projection tests for job lists, detail summaries, Control Center blocked items, and primary or secondary actions.
- Contract checks for OpenAPI job fields, logs, and repair route.
- Policy scans for source independence and user-facing text ownership.
