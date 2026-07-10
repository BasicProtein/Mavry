# App Center Architecture

App Center manages local app packages that can be installed into a workspace, started as local processes, opened from runtime URLs, stopped, restarted, inspected through logs, and removed without losing the rest of the workspace.

## Goals

- Keep app lifecycle state durable and readable through daemon APIs.
- Keep package validation and process supervision in the daemon.
- Treat renderer views as projections of durable state.
- Use business events only as refresh signals.
- Preserve data, log, and run directories under daemon-managed storage.

## Ownership

The daemon owns app installation records, package validation, runtime directories, process lifecycle, runtime URL loading, healthcheck probing, log files, and uninstall state.

The renderer builds App Center lists and primary actions from workspace state. It can request install, start, stop, restart, uninstall, log reads, and app opening through workspace actions, but it does not inspect package contents or mutate lifecycle records directly.

The CLI is a daemon client. It forwards user intent to the HTTP API and displays daemon responses without duplicating package rules.

## Lifecycle

1. `stopped`: An app package is installed, has data, log, and run directories, and is not currently supervised as a running process.
2. `running`: The daemon has started the runtime command, captured stdout and stderr, and optionally stored a loopback runtime URL.
3. `stopped`: A stop request ends the runtime process, clears transient runtime URL state, and keeps logs available.
4. `running`: A restart request stops any active process and starts a fresh process with the same installation record.
5. `uninstalled`: The installation is hidden from workspace app lists and no longer accepts lifecycle commands.

## Data Model

An app installation contains:

- `id`, `workspaceId`, `status`, `packageDir`, and `manifest`.
- `dataDir`, `logDir`, and `runDir` for app-owned local state.
- `logs` with stdout and stderr file paths.
- `runtimeUrl` when a running app exposes a local browser surface.
- `createdAt` and `updatedAt` in daemon stores.

The manifest defines app identity, version, display name, description, runtime kind, bootstrap command, optional runtime URL file, and optional healthcheck path.

## Install

Install reads a package manifest from a user-selected package directory, validates required manifest fields, validates runtime bootstrap file containment, rejects unknown manifest fields, and prepares daemon-owned data, log, and run directories.

The package boundary is enforced before installation. Runtime bootstrap candidates and runtime URL file declarations must stay inside their expected package or run-directory boundaries. Package metadata must not grant the renderer direct filesystem authority.

## Runtime

Start launches the manifest bootstrap command with environment variables for data, log, and run directories. Stdout and stderr are captured in durable log files. If the manifest declares a runtime URL file, the daemon waits for that file under the run directory, validates that the URL uses a loopback HTTP host and port, and stores it on the running installation.

Stop terminates the active process and clears transient runtime URL state. Restart performs a stop followed by a start while preserving the installation identity and data directory.

## Logs

Logs are read through the daemon from the stored stdout and stderr paths. The renderer can display them in App Center or detail views, but log file paths are not treated as write authority for renderer code.

## Events And Sync

`app.changed` carries compact metadata such as `appId` and `workspaceId`. Clients treat it as a refresh signal and read durable state through:

- `GET /workspaces/{workspaceId}/apps`
- `GET /apps/{appId}/logs`

The event stream must not become the source of truth for app status, runtime URLs, package metadata, or log content.

## Security And Boundaries

App package input is validated by daemon services before installation or package switching. Runtime URL files must remain inside the run directory, bootstrap package files must remain inside the package boundary, and published package copies must reject symbolic links.

Renderer code must not access Electron APIs directly for App Center behavior. Native opening and file access go through workspace actions and the host bridge, while lifecycle operations go through daemon HTTP routes.

## Verification

Required checks before changing this area:

- App service tests for install, start, stop, restart, uninstall, manifest validation, runtime URL handling, healthchecks, and logs.
- HTTP API tests for app lifecycle routes, log reads, and dirty events.
- Renderer projection and action tests for list ordering, counts, primary actions, and app launch intents.
- Contract checks for AppInstallation, AppManifest, AppRuntimeManifest, AppLogs, and app lifecycle routes.
- Policy scans for source independence and user-facing text ownership.
