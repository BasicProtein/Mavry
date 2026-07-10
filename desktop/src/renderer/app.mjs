import { createWorkspaceBackendReader, createWorkspaceBackendWriter } from "./src/features/workspace/workspaceBackendClient.mjs";
import { createWorkspaceLiveSync } from "./src/features/workspace/workspaceLiveSync.mjs";
import { attachWorkbenchPane } from "./src/features/workspace/workbenchPaneMount.mjs";
import { attachWorkspaceScreen } from "./src/features/workspace/workspaceScreenMount.mjs";
import { createWorkspaceScreenController } from "./src/features/workspace/workspaceScreenController.mjs";
import { createWorkspaceStore } from "./src/features/workspace/workspaceStore.mjs";

const appRoot = document.querySelector("#app");
const emitter = createEmitter();
const state = {
  backendConfig: null,
  controller: null,
  readJson: null,
  writeJson: null,
  store: null,
  daemonStatus: { state: "idle", message: "" },
  diagnostics: null,
  liveSync: null,
  liveConnection: null,
  screen: null,
  workbenchMount: null,
  webSurfaceFrame: null,
  webSurfaceEvents: null,
  modal: null,
};

boot().catch((error) => showFatal(error));

async function boot() {
  renderBoot("Starting local service...");
  state.daemonStatus = await window.mavryHost.runtime.getDaemonStatus();
  window.mavryHost.runtime.onDaemonStatus((status) => {
    state.daemonStatus = status;
    if (state.screen) {
      renderScreen(state.screen);
    }
  });
  window.mavryHost.runtime.onHostCommand(async ({ command }) => {
    await runHostCommand(command);
  });
  const backendConfig = await window.mavryHost.runtime.getBackendConfig();
  const readJson = createWorkspaceBackendReader({ endpoint: backendConfig.endpoint, token: backendConfig.token });
  const writeJson = createWorkspaceBackendWriter({ endpoint: backendConfig.endpoint, token: backendConfig.token });
  const store = createWorkspaceStore();
  const controller = createWorkspaceScreenController({
    store,
    backendConfig,
    readJson,
    writeJson,
    onError: (error) => showToast(error.message),
    onChange: (screen) => renderScreen(screen),
  });

  Object.assign(state, { backendConfig, controller, readJson, writeJson, store });

  attachWorkspaceScreen({
    controller,
    host: createScreenHost(),
  });

  renderBoot("Loading workspaces...");
  const workspaces = await readJson({ path: "/workspaces", method: "GET" });
  store.replaceWorkspaces(workspaces);
  if (workspaces[0]?.id) {
    renderScreen(await controller.load(workspaces[0].id));
  } else {
    renderScreen(controller.getScreen());
  }

  state.liveSync = createWorkspaceLiveSync({
    store,
    backendConfig,
    onError: (error) => showToast(error.message),
    onChange: () => renderScreen(controller.getScreen()),
  });
  state.liveConnection = state.liveSync.connect();
}

function createScreenHost() {
  return {
    render: renderScreen,
    onRefresh: (handler) => emitter.on("refresh", handler),
    onAppFactoryCreate: (handler) => emitter.on("appFactoryCreate", handler),
    onAppFactoryPrimaryAction: (handler) => emitter.on("appFactoryPrimaryAction", handler),
    onAppFactorySecondaryAction: (handler) => emitter.on("appFactorySecondaryAction", handler),
    onAppFactoryAction: (handler) => emitter.on("appFactoryAction", handler),
    onAppCenterAction: (handler) => emitter.on("appCenterAction", handler),
  };
}

function createWorkbenchHost() {
  return {
    render: renderActivePaneFrame,
    onWorkbenchTabActivate: (handler) => emitter.on("workbenchTabActivate", handler),
    onWorkbenchTabMove: (handler) => emitter.on("workbenchTabMove", handler),
    onWorkbenchTabClose: (handler) => emitter.on("workbenchTabClose", handler),
    onSubmitText: (handler) => emitter.on("submitText", handler),
    onRequestControl: (handler) => emitter.on("requestControl", handler),
    onRequestFocus: (handler) => emitter.on("requestFocus", handler),
    onHeaderCommand: (handler) => emitter.on("headerCommand", handler),
    onAgentConversationCommand: (handler) => emitter.on("agentConversationCommand", handler),
    onAgentActivityCommand: (handler) => emitter.on("agentActivityCommand", handler),
    onTerminalInput: (handler) => emitter.on("terminalInput", handler),
    onTerminalResize: (handler) => emitter.on("terminalResize", handler),
    onTerminalSnapshot: (handler) => emitter.on("terminalSnapshot", handler),
    onTerminalClose: (handler) => emitter.on("terminalClose", handler),
    onFilesOpenPath: (handler) => emitter.on("filesOpenPath", handler),
    onFilesPreview: (handler) => emitter.on("filesPreview", handler),
    onFilesSearch: (handler) => emitter.on("filesSearch", handler),
    onFilesWrite: (handler) => emitter.on("filesWrite", handler),
    onFilesCreateDirectory: (handler) => emitter.on("filesCreateDirectory", handler),
    onFilesCopy: (handler) => emitter.on("filesCopy", handler),
    onFilesMove: (handler) => emitter.on("filesMove", handler),
    onFilesDelete: (handler) => emitter.on("filesDelete", handler),
    onTaskCommand: (handler) => emitter.on("taskCommand", handler),
    onWebPaneCommand: (handler) => emitter.on("webPaneCommand", handler),
  };
}

function createWebSurfaceHost() {
  return {
    mount(config) {
      state.webSurfaceFrame = config;
    },
    onNavigate: (handler) => {
      setWebSurfaceHandler("navigate", handler);
      return () => clearWebSurfaceHandler("navigate", handler);
    },
    onPopup: (handler) => {
      setWebSurfaceHandler("popup", handler);
      return () => clearWebSurfaceHandler("popup", handler);
    },
    onDownload: (handler) => {
      setWebSurfaceHandler("download", handler);
      return () => clearWebSurfaceHandler("download", handler);
    },
    onPermission: (handler) => {
      setWebSurfaceHandler("permission", handler);
      return () => clearWebSurfaceHandler("permission", handler);
    },
  };
}

function renderBoot(message) {
  appRoot.innerHTML = `
    <section class="boot-panel">
      <h1>Mavry</h1>
      <p>${escapeHtml(message)}</p>
    </section>
  `;
}

function renderScreen(screen) {
  if (!screen) {
    return;
  }
  state.screen = screen;
  state.workbenchMount?.detach?.();
  state.workbenchMount = null;
  state.webSurfaceFrame = null;

  appRoot.innerHTML = `
    <div class="workspace-layout">
      ${topbar(screen)}
      <main class="main-grid">
        <aside class="sidebar">
          ${workspaceSection(screen)}
          ${quickActionsSection(screen)}
          ${tasksSection(screen)}
          ${controlCenterSection(screen)}
        </aside>
        <section class="center">
          ${workbenchSection(screen)}
          <div id="pane-host"></div>
        </section>
        <aside class="rightbar">
          ${diagnosticsSection()}
          ${agentSection(screen)}
          ${appFactorySection(screen)}
          ${appCenterSection(screen)}
        </aside>
      </main>
    </div>
  `;
  bindScreenEvents(screen);
  mountWorkbench(screen);
}

function topbar(screen) {
  const workspaceName = screen.workspace?.name ?? "No workspace";
  const status = screen.connection?.status ?? "idle";
  const daemon = state.daemonStatus ?? {};
  const topic = screen.connection?.lastTopic ? ` / ${screen.connection.lastTopic}` : "";
  const daemonBadge = daemon.state && daemon.state !== "running" ? `<span class="badge danger">${escapeHtml(daemon.state)}</span>` : `<span class="badge ok">${escapeHtml(daemon.state || "idle")}</span>`;
  return `
    <header class="topbar">
      <div class="brand"><span>Mavry</span><span class="badge">${escapeHtml(workspaceName)}</span></div>
      <div class="status-line">${daemonBadge} ${escapeHtml(daemon.message ?? "")} · Connection: ${escapeHtml(status)}${escapeHtml(topic)} · Pending: ${Number(screen.connection?.pendingCount ?? 0)}</div>
      <div class="actions">
        <button data-action="refresh">Refresh</button>
        <button data-action="show-diagnostics">Diagnostics</button>
        <button data-action="export-diagnostics">Export</button>
        <button data-action="open-user-data">Data</button>
      </div>
    </header>
  `;
}

function workspaceSection(screen) {
  const workspace = screen.workspace;
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">Workspace</div></div>
      ${workspace ? `
        <div class="item active">
          <div class="item-title">${escapeHtml(workspace.name)}</div>
          <div class="item-detail">${escapeHtml(workspace.root)}</div>
        </div>
      ` : `
        <div class="panel" style="padding:10px">
          <div class="form-row"><input data-field="workspace-name" placeholder="Workspace name" /></div>
          <div class="form-row grid-2"><input data-field="workspace-root" placeholder="Root path" /><button data-action="choose-workspace-root">Choose</button></div>
          <button class="primary" data-action="create-workspace">Create</button>
        </div>
      `}
    </section>
  `;
}

function quickActionsSection(screen) {
  if (!screen.workspace) {
    return "";
  }
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">Open</div></div>
      <div class="actions">
        <button data-action="open-files">Files</button>
        <button data-action="open-terminal">Terminal</button>
        <button data-action="new-agent">Agent</button>
        <button data-action="new-task">Task</button>
      </div>
      <div class="panel" style="padding:10px; margin-top:8px">
        <div class="form-row"><input data-field="task-title" placeholder="Task title" /></div>
        <div class="form-row"><textarea data-field="task-body" placeholder="Task notes"></textarea></div>
        <button data-action="create-task">Create task</button>
      </div>
    </section>
  `;
}

function diagnosticsSection() {
  const diagnostics = state.diagnostics;
  if (!diagnostics) {
    return "";
  }
  const daemon = diagnostics.daemon ?? {};
  const paths = diagnostics.paths ?? {};
  const runtime = diagnostics.runtime ?? {};
  const release = diagnostics.release ?? {};
  const update = release.update ?? null;
  const bundle = release.bundle ?? null;
  return `
    <section class="section">
      <div class="section-header">
        <div class="section-title">Diagnostics</div>
        <button data-action="hide-diagnostics">Hide</button>
      </div>
      <article class="item">
        <div class="item-title">${escapeHtml(daemon.status?.state ?? "unknown")}</div>
        <div class="item-detail">${escapeHtml(daemon.status?.message ?? "")}</div>
        <dl class="facts">
          <div><dt>Endpoint</dt><dd>${escapeHtml(daemon.endpoint || "not ready")}</dd></div>
          <div><dt>PID</dt><dd>${escapeHtml(daemon.pid ?? "not running")}</dd></div>
          <div><dt>Platform</dt><dd>${escapeHtml(`${runtime.platform ?? ""} ${runtime.arch ?? ""}`.trim())}</dd></div>
          <div><dt>User data</dt><dd>${escapeHtml(paths.userData ?? "")}</dd></div>
          <div><dt>Database</dt><dd>${escapeHtml(paths.dbPath ?? "")}</dd></div>
          <div><dt>Bundle</dt><dd>${bundle ? `${Number(bundle.fileCount ?? 0)} files / daemon ${bundle.daemonBundled ? "yes" : "no"}` : "not staged"}</dd></div>
          <div><dt>Update</dt><dd>${update ? `${escapeHtml(update.version || "unknown")} / ${update.sizeMatches ? "verified" : "needs check"}` : "not packaged"}</dd></div>
        </dl>
        <div class="actions">
          <button data-action="export-diagnostics">Export</button>
          <button data-action="open-user-data">Data</button>
          <button data-action="copy-diagnostics">Copy</button>
          <button data-action="open-diagnostics-db">Database</button>
          <button data-action="open-update-manifest">Manifest</button>
          <button data-action="open-release-archive" ${update?.archiveExists ? "" : "disabled"}>Archive</button>
        </div>
        ${daemon.recentOutput?.length ? `<pre class="preview compact">${escapeHtml(formatDaemonOutput(daemon.recentOutput))}</pre>` : ""}
      </article>
    </section>
  `;
}

function controlCenterSection(screen) {
  const items = screen.controlCenter?.items ?? [];
  return `
    <section class="section">
      <div class="section-header">
        <div class="section-title">Control Center</div>
        <span class="badge warn">${Number(screen.controlCenter?.counts?.needsInput ?? 0)} input</span>
      </div>
      <div class="list">
        ${items.length ? items.map(controlCenterItem).join("") : `<div class="empty">No active items.</div>`}
      </div>
    </section>
  `;
}

function tasksSection(screen) {
  const tasks = taskItemsForScreen(screen);
  if (!screen.workspace) {
    return "";
  }
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">Tasks</div></div>
      <div class="list">
        ${tasks.length ? tasks.map(taskListItem).join("") : `<div class="empty">No tasks yet.</div>`}
      </div>
    </section>
  `;
}

function taskItemsForScreen(screen) {
  const state = windowState();
  const workspaceId = screen.workspace?.id ?? "";
  return (state.workspaceTasks?.[workspaceId] ?? []).map((task) => ({ ...task }));
}

function taskListItem(task) {
  const runs = taskRunsForTask(task.id);
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(task.title)}</div>
      <div class="item-detail">${escapeHtml(task.status)}${task.agentSessionId ? ` · ${escapeHtml(task.agentSessionId)}` : ""}</div>
      <div class="actions">
        <button data-action="open-task" data-task-id="${escapeAttr(task.id)}">Open</button>
        <button data-action="start-task-run" data-task-id="${escapeAttr(task.id)}">Run</button>
        <button data-action="mark-task-blocked" data-task-id="${escapeAttr(task.id)}">Blocked</button>
        <button data-action="mark-task-done" data-task-id="${escapeAttr(task.id)}">Done</button>
      </div>
      ${runs.length ? `<div class="list" style="margin-top:8px">${runs.map(taskRunItem).join("")}</div>` : ""}
    </article>
  `;
}

function taskRunsForTask(taskId) {
  return (windowState().taskRuns?.[taskId] ?? []).map((run) => ({ ...run }));
}

function taskRunItem(run) {
  const logs = windowState().taskRunLogs?.[run.id] ?? [];
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(run.summary || run.id)}</div>
      <div class="item-detail">${escapeHtml(run.status)} · ${escapeHtml(run.agentSessionId ?? "")}</div>
      <div class="actions">
        <button data-action="read-task-run-logs" data-run-id="${escapeAttr(run.id)}">Logs</button>
        <button data-action="append-task-run-log" data-run-id="${escapeAttr(run.id)}">Add log</button>
        ${run.status === "running" ? `<button data-action="complete-task-run" data-run-id="${escapeAttr(run.id)}" data-task-id="${escapeAttr(run.taskId)}">Complete</button>` : ""}
      </div>
      ${logs.length ? `<pre class="preview">${escapeHtml(logs.map((log) => `[${log.level}] ${log.message}`).join("\n"))}</pre>` : ""}
    </article>
  `;
}

function controlCenterItem(item) {
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(item.title)}</div>
      <div class="item-detail">${escapeHtml(item.type)} · ${escapeHtml(item.detail ?? "")}</div>
      <div class="actions">
        ${(item.actions ?? []).map((action) => controlCenterButton(item, action)).join("")}
      </div>
    </article>
  `;
}

function controlCenterButton(item, action) {
  const label = actionLabel(action.id);
  const payload = encodePayload({ itemId: item.id, action });
  return `<button data-action="control-center-action" data-payload="${payload}" ${action.disabled ? "disabled" : ""}>${escapeHtml(label)}</button>`;
}

function workbenchSection(screen) {
  const tabs = screen.workbench?.tabs ?? [];
  return `
    <div class="tabs">
      ${tabs.map((tab, index) => `
        <button class="tab ${tab.active ? "primary" : ""}" data-action="activate-tab" data-node-id="${escapeAttr(tab.id)}">
          <span>${escapeHtml(tab.title)}</span>
        </button>
        <button class="ghost" title="Move left" data-action="move-tab" data-node-id="${escapeAttr(tab.id)}" data-index="${Math.max(0, index - 1)}">‹</button>
        <button class="ghost" title="Close" data-action="close-tab" data-node-id="${escapeAttr(tab.id)}">×</button>
      `).join("")}
    </div>
  `;
}

function agentSection(screen) {
  const sessions = Object.values(screen.controlCenter?.sessionSummaries ?? {});
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">Agent</div></div>
      <div class="actions"><button data-action="new-agent">New session</button></div>
      <div class="list" style="margin-top:8px">
        ${sessions.length ? sessions.map((session) => `
          <article class="item">
            <div class="item-title">${escapeHtml(session.title)}</div>
            <div class="item-detail">${escapeHtml(session.status)} · ${escapeHtml(session.sessionId)}</div>
            <div class="actions"><button data-action="open-agent-session" data-session-id="${escapeAttr(session.sessionId)}">Open</button></div>
          </article>
        `).join("") : `<div class="empty">No session activity.</div>`}
      </div>
    </section>
  `;
}

function appFactorySection(screen) {
  const items = screen.appFactory?.items ?? [];
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">App Factory</div></div>
      <div class="panel" style="padding:10px; margin-bottom:8px">
        <div class="form-row"><textarea data-field="factory-prompt" placeholder="Describe the app to build"></textarea></div>
        <div class="grid-2">
          <input data-field="factory-provider" placeholder="Provider" />
          <input data-field="factory-target" placeholder="Target" />
        </div>
        <div class="actions"><button class="primary" data-action="create-app-factory-job">Create</button></div>
      </div>
      <div class="list">
        ${items.length ? items.map(appFactoryItem).join("") : `<div class="empty">No app jobs yet.</div>`}
      </div>
      ${appFactoryLogsPanel()}
    </section>
  `;
}

function appFactoryItem(item) {
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(item.name)}</div>
      <div class="item-detail">${escapeHtml(item.status)} · ${escapeHtml(item.description || item.prompt || item.id)}</div>
      <div class="actions">
        ${jobActionButton(item.actions?.primary, "Primary")}
        ${jobActionButton(item.actions?.secondary, "Secondary")}
        ${jobActionButton(item.actions?.validate, "Validate")}
        ${jobActionButton(item.actions?.publish, "Publish")}
        ${jobActionButton(item.actions?.repair, "Repair")}
        ${jobActionButton(item.actions?.rollback, "Rollback")}
        ${jobActionButton(item.actions?.readLogs, "Logs")}
        ${jobActionButton(item.actions?.openAgent, "Agent")}
      </div>
    </article>
  `;
}

function appFactoryLogsPanel() {
  const logs = state.store?.getState?.().appFactoryJobLogs ?? {};
  const visible = Object.entries(logs).filter(([, entries]) => entries?.length);
  if (!visible.length) {
    return "";
  }
  return `
    <div class="section">
      <div class="section-title">Job logs</div>
      ${visible.map(([jobId, entries]) => `
        <article class="item">
          <div class="item-title">${escapeHtml(jobId)}</div>
          <pre class="preview">${escapeHtml(entries.map((entry) => `[${entry.level}] ${entry.message}`).join("\n"))}</pre>
        </article>
      `).join("")}
    </div>
  `;
}

function jobActionButton(action, label) {
  if (!action) {
    return "";
  }
  return `<button data-action="app-factory-action" data-payload="${encodePayload({ jobId: action.jobId, action })}" ${action.disabled ? "disabled" : ""}>${escapeHtml(label)}</button>`;
}

function appCenterSection(screen) {
  const items = screen.appCenter?.items ?? [];
  return `
    <section class="section">
      <div class="section-header"><div class="section-title">App Center</div><button data-action="install-app">Install</button></div>
      <div class="list">
        ${items.length ? items.map(appCenterItem).join("") : `<div class="empty">No apps installed.</div>`}
      </div>
      ${appLogsPanel(screen)}
    </section>
  `;
}

function appCenterItem(item) {
  const actions = [item.actions?.primary, item.actions?.open, item.actions?.restart, item.actions?.readLogs, item.actions?.uninstall].filter(Boolean);
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(item.name || item.id)}</div>
      <div class="item-detail">${escapeHtml(item.status)} · ${escapeHtml(item.version || item.appId)}</div>
      <div class="actions">
        ${actions.map((action) => `<button data-action="app-center-action" data-payload="${encodePayload({ appId: item.id, action })}" ${action.disabled ? "disabled" : ""}>${escapeHtml(actionLabel(action.id))}</button>`).join("")}
      </div>
    </article>
  `;
}

function appLogsPanel(screen) {
  const logs = state.store?.getState?.().appLogs ?? {};
  const appIds = new Set((screen.appCenter?.items ?? []).map((item) => item.id));
  const visible = Object.entries(logs).filter(([appId, entry]) => appIds.has(appId) && entry);
  if (!visible.length) {
    return "";
  }
  return `
    <div class="section">
      <div class="section-title">App logs</div>
      ${visible.map(([appId, entry]) => `
        <article class="item">
          <div class="item-title">${escapeHtml(appId)}</div>
          ${entry.stdout ? `<pre class="preview">${escapeHtml(entry.stdout)}</pre>` : ""}
          ${entry.stderr ? `<pre class="preview">${escapeHtml(entry.stderr)}</pre>` : ""}
        </article>
      `).join("")}
    </div>
  `;
}

function mountWorkbench(screen) {
  const paneHost = document.querySelector("#pane-host");
  if (!paneHost) {
    return;
  }
  state.workbenchMount = attachWorkbenchPane({
    screen,
    view: null,
    screenController: state.controller,
    host: createWorkbenchHost(),
    webSurfaceHost: createWebSurfaceHost(),
    onWebSurfaceBlocked: (event) => showToast(`Blocked ${event.type}: ${event.reason}`),
  });
  if (state.webSurfaceFrame && screen.workbench?.activePane?.webSurface) {
    renderActivePaneFrame({ kind: screen.workbench.activePane.kind, pane: screen.workbench.activePane });
  }
}

function renderActivePaneFrame(frame) {
  const host = document.querySelector("#pane-host");
  if (!host || !frame) {
    return;
  }
  const kind = frame.kind ?? frame.pane?.kind ?? "";
  if (kind === "files") {
    host.innerHTML = filesPane(frame);
    bindPaneEvents();
    return;
  }
  if (kind === "terminal") {
    host.innerHTML = terminalPane(frame);
    bindPaneEvents();
    return;
  }
  if (kind === "agent") {
    host.innerHTML = agentPane(frame);
    bindPaneEvents();
    return;
  }
  if (kind === "task") {
    host.innerHTML = taskPane(frame);
    bindPaneEvents();
    return;
  }
  if (kind === "app" || kind === "browser") {
    host.innerHTML = webPane(frame);
    bindPaneEvents();
    return;
  }
  host.innerHTML = `<div class="empty pane">Open files, a terminal, an agent session, or an app.</div>`;
}

function setWebSurfaceHandler(name, handler) {
  state.webSurfaceEvents = { ...(state.webSurfaceEvents ?? {}), [name]: handler };
}

function clearWebSurfaceHandler(name, handler) {
  if (state.webSurfaceEvents?.[name] === handler) {
    state.webSurfaceEvents = { ...state.webSurfaceEvents, [name]: null };
  }
}

function filesPane(frame) {
  const files = frame.files ?? {};
  return `
    <section class="pane panel">
      <div class="toolbar">
        <button data-action="files-up" data-path="${escapeAttr(files.parentPath ?? "")}">Up</button>
        <button data-action="files-open" data-path="${escapeAttr(files.currentPath ?? "")}">Refresh</button>
        <button data-action="files-new-file">New file</button>
        <button data-action="files-new-directory">New folder</button>
        <input style="max-width:220px" data-field="files-search" placeholder="Search files" />
        <button data-action="files-search">Search</button>
      </div>
      <div class="meta">${escapeHtml((files.breadcrumbs ?? []).map((item) => item.label).join(" / "))}</div>
      <div class="file-list">
        ${(files.entries ?? []).map((entry) => fileRow(entry, files.currentPath ?? "")).join("") || `<div class="empty">Empty folder.</div>`}
      </div>
      ${frame.search?.results?.length ? `<div class="section"><div class="section-title">Search results</div>${frame.search.results.map((entry) => fileRow(entry, "")).join("")}</div>` : ""}
      ${files.activePreview ? `<pre class="preview">${escapeHtml(files.activePreview.content ?? "")}</pre>` : ""}
    </section>
  `;
}

function fileRow(entry, currentPath) {
  const path = entry.path ?? joinPath(currentPath, entry.name ?? "");
  const icon = entry.kind === "directory" ? "□" : "-";
  return `
    <div class="file-row">
      <span>${icon}</span>
      <button class="ghost" data-action="${entry.kind === "directory" ? "files-open" : "files-preview"}" data-path="${escapeAttr(path)}">${escapeHtml(entry.name ?? path)}</button>
      <span class="actions">
        ${entry.kind === "file" ? `<button class="ghost" data-action="files-edit" data-path="${escapeAttr(path)}">Edit</button>` : ""}
        <button class="ghost" data-action="files-copy" data-path="${escapeAttr(path)}">Copy</button>
        <button class="ghost" data-action="files-move" data-path="${escapeAttr(path)}">Move</button>
        <button class="ghost danger" data-action="files-delete" data-path="${escapeAttr(path)}">Delete</button>
      </span>
    </div>
  `;
}

function terminalPane(frame) {
  const terminal = frame.terminal ?? {};
  const transcript = (terminal.recentTranscript ?? terminal.transcript ?? [])
    .map((entry) => `${entry.direction === "input" ? "> " : ""}${entry.data ?? ""}`)
    .join("");
  return `
    <section class="pane panel">
      <div class="toolbar">
        <span class="badge ${terminal.status === "closed" ? "danger" : "ok"}">${escapeHtml(terminal.status || "unknown")}</span>
        <button data-action="terminal-snapshot">Snapshot</button>
        <button class="danger" data-action="terminal-close">Close</button>
      </div>
      <pre class="terminal">${escapeHtml(transcript || "")}</pre>
      <div class="toolbar">
        <input data-field="terminal-input" placeholder="Command input" />
        <button class="primary" data-action="terminal-send">Send</button>
      </div>
    </section>
  `;
}

function agentPane(frame) {
  const pane = frame.pane ?? {};
  const model = frame.agent ?? pane.agentPane ?? {};
  const header = model.header ?? {};
  return `
    <section class="pane panel">
      <div class="toolbar">
        <span class="badge">${escapeHtml(header.title ?? pane.title ?? "Agent")}</span>
        ${(header.commands ?? []).map((command) => `<button data-action="agent-header-command" data-payload="${encodePayload(command)}" ${command.disabled ? "disabled" : ""}>${escapeHtml(command.label)}</button>`).join("")}
      </div>
      <div class="meta">${escapeHtml(pane.sessionId ?? "")}</div>
      ${agentRequests(model.requests)}
      <div id="agent-messages" class="list" style="margin-top:12px">${agentTimeline(model.timeline, pane.sessionId)}</div>
      <div class="toolbar" style="margin-top:12px">
        <textarea data-field="agent-text" placeholder="${escapeAttr(model.composer?.placeholder ?? "Message")}"></textarea>
        <button class="primary" data-action="agent-send" ${model.composer?.sendAction?.disabled ? "disabled" : ""}>Send</button>
      </div>
    </section>
  `;
}

function agentRequests(requests = {}) {
  const items = requests.items ?? [];
  if (!items.length) {
    return "";
  }
  return `
    <div class="section">
      <div class="section-title">Requests</div>
      <div class="list">
        ${items.map((item) => `
          <article class="item">
            <div class="item-title">${escapeHtml(item.title)}</div>
            <div class="item-detail">${escapeHtml(item.detail ?? "")}</div>
            <div class="actions">
              ${item.focus ? `<button data-action="agent-request-focus" data-payload="${encodePayload(item.focus)}">Focus</button>` : ""}
              ${(item.controls ?? []).map((control) => `<button data-action="agent-request-control" data-payload="${encodePayload(control)}" ${control.disabled ? "disabled" : ""}>${escapeHtml(control.label ?? control.id)}</button>`).join("")}
            </div>
          </article>
        `).join("")}
      </div>
    </div>
  `;
}

function agentTimeline(timeline = {}, sessionId) {
  const groups = timeline.groups ?? [];
  if (!groups.length) {
    const pane = state.screen?.workbench?.activePane;
    const requestCount = pane?.pendingRequestCount ?? 0;
  return `<div class="empty">Session ${escapeHtml(sessionId ?? "")} · ${requestCount} pending requests.</div>`;
  }
  return groups.map((group) => `
    <div class="section">
      <div class="section-title">${escapeHtml(group.role)}</div>
      <div class="list">
        ${(group.messages ?? []).map((message) => `
          <article class="item" id="agent-message-${escapeAttr(message.id)}">
            <div class="item-title">${escapeHtml(message.role)} · v${Number(message.version ?? 0)}</div>
            <div class="item-detail">${escapeHtml(message.text ?? "")}</div>
            ${(message.activities ?? []).map(agentActivity).join("")}
          </article>
        `).join("")}
      </div>
    </div>
  `).join("");
}

function agentActivity(activity) {
  return `
    <div class="meta">${escapeHtml(activity.type)} · ${escapeHtml(activity.title)} · ${escapeHtml(activity.status ?? "")}</div>
    ${activity.detail ? `<div class="item-detail">${escapeHtml(activity.detail)}</div>` : ""}
    <div class="actions">
      ${(activity.actions ?? []).map((action) => `<button data-action="agent-activity-command" data-payload="${encodePayload(action)}" ${action.disabled ? "disabled" : ""}>${escapeHtml(actionLabel(action.id))}</button>`).join("")}
    </div>
  `;
}

function taskPane(frame) {
  const task = frame.task ?? {};
  return `
    <section class="pane panel">
      <h2>${escapeHtml(task.title || "Task")}</h2>
      <p class="meta">${escapeHtml(task.status ?? "")}${task.agentSessionId ? ` · ${escapeHtml(task.agentSessionId)}` : ""}</p>
      ${task.body ? `<p>${escapeHtml(task.body)}</p>` : ""}
      <div class="actions">
        ${task.actions?.openAgent ? taskPaneButton(task.actions.openAgent, "Agent") : ""}
        ${taskPaneButton(task.actions?.startRun, "Run")}
        ${taskPaneButton(task.actions?.markBlocked, "Blocked")}
        ${taskPaneButton(task.actions?.markDone, "Done")}
      </div>
      <div class="list" style="margin-top:12px">
        ${(task.runs ?? []).length ? task.runs.map(taskPaneRun).join("") : `<div class="empty">No task runs yet.</div>`}
      </div>
    </section>
  `;
}

function taskPaneRun(run) {
  return `
    <article class="item">
      <div class="item-title">${escapeHtml(run.summary || run.id)}</div>
      <div class="item-detail">${escapeHtml(run.status)}${run.agentSessionId ? ` · ${escapeHtml(run.agentSessionId)}` : ""}</div>
      <div class="actions">
        ${taskPaneButton(run.actions?.openAgent, "Agent")}
        ${taskPaneButton(run.actions?.readLogs, "Logs")}
        ${taskPaneButton(run.actions?.appendLog, "Add log")}
        ${taskPaneButton(run.actions?.complete, "Complete")}
        ${taskPaneButton(run.actions?.retry, "Retry")}
      </div>
      ${(run.logs ?? []).length ? `<pre class="preview">${escapeHtml(run.logs.map((log) => `[${log.level}] ${log.message}`).join("\n"))}</pre>` : ""}
    </article>
  `;
}

function taskPaneButton(action, label) {
  if (!action) {
    return "";
  }
  return `<button data-action="task-command" data-payload="${encodePayload(action)}" ${action.disabled ? "disabled" : ""}>${escapeHtml(label)}</button>`;
}

function webPane(frame) {
  const pane = frame.pane ?? {};
  const src = state.webSurfaceFrame?.src ?? pane.runtimeUrl ?? pane.url ?? "";
  const sandbox = sandboxValue(state.webSurfaceFrame?.sandbox);
  return `
    <section class="pane panel">
      <div class="toolbar">
        <span class="badge">${escapeHtml(pane.title ?? "App")}</span>
        <button data-action="web-reload">Reload</button>
      </div>
      ${src ? `<iframe class="web-frame" src="${escapeAttr(src)}" sandbox="${escapeAttr(sandbox)}" data-web-surface-src="${escapeAttr(src)}"></iframe>` : `<div class="empty">No runtime URL.</div>`}
    </section>
  `;
}
function bindScreenEvents(screen) {
  appRoot.querySelectorAll("[data-action]").forEach((element) => {
    element.addEventListener("click", (event) => handleScreenAction(event, screen));
  });
}

function bindPaneEvents() {
  const host = document.querySelector("#pane-host");
  host?.querySelectorAll("[data-action]").forEach((element) => {
    element.addEventListener("click", handlePaneAction);
  });
  const terminalInput = host?.querySelector('[data-field="terminal-input"]');
  terminalInput?.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      emit("terminalInput", { data: `${terminalInput.value}\n` });
      terminalInput.value = "";
    }
  });
  bindWebSurfaceEvents(host);
}

async function handleScreenAction(event, screen) {
  const target = event.currentTarget;
  const action = target.dataset.action;
  try {
    switch (action) {
      case "refresh":
        await emit("refresh");
        return;
      case "show-diagnostics":
        await showDiagnostics();
        return;
      case "hide-diagnostics":
        state.diagnostics = null;
        renderScreen(screen);
        return;
      case "export-diagnostics":
        await exportDiagnostics();
        return;
      case "open-user-data":
        await openUserData();
        return;
      case "copy-diagnostics":
        await copyDiagnostics();
        return;
      case "open-diagnostics-db":
        await openDiagnosticsDatabase();
        return;
      case "open-update-manifest":
        await openUpdateManifest();
        return;
      case "open-release-archive":
        await openReleaseArchive();
        return;
      case "create-workspace":
        await createWorkspaceFromForm();
        return;
      case "choose-workspace-root":
        await chooseWorkspaceRoot();
        return;
      case "open-files":
        renderScreen(await state.controller.openFiles({ path: "" }));
        return;
      case "open-terminal":
        renderScreen(await state.controller.openTerminal({ columns: 100, rows: 30 }));
        return;
      case "new-agent":
        await createAgentSessionFromFirstTarget();
        return;
      case "new-task":
        focusField("task-title");
        return;
      case "create-task":
        await createTaskFromForm();
        return;
      case "open-task":
        renderScreen((await state.controller.openTask(target.dataset.taskId)).screen);
        return;
      case "start-task-run":
        await startTaskRunFromTask(target.dataset.taskId);
        return;
      case "mark-task-blocked":
        await updateTaskStatusFromList(target.dataset.taskId, "blocked");
        return;
      case "mark-task-done":
        await updateTaskStatusFromList(target.dataset.taskId, "done");
        return;
      case "read-task-run-logs":
        await readTaskRunLogsFromList(target.dataset.runId);
        return;
      case "append-task-run-log":
        await appendTaskRunLogFromPrompt(target.dataset.runId);
        return;
      case "complete-task-run":
        await completeTaskRunFromList(target.dataset.runId, target.dataset.taskId);
        return;
      case "control-center-action":
        await runControlCenterAction(decodePayload(target.dataset.payload));
        return;
      case "activate-tab":
        await emit("workbenchTabActivate", { nodeId: target.dataset.nodeId });
        return;
      case "move-tab":
        await emit("workbenchTabMove", { nodeId: target.dataset.nodeId, index: Number(target.dataset.index ?? 0) });
        return;
      case "close-tab":
        await emit("workbenchTabClose", { nodeId: target.dataset.nodeId });
        return;
      case "open-agent-session":
        renderScreen((await state.controller.selectAgentSession(target.dataset.sessionId, {})).screen);
        return;
      case "create-app-factory-job":
        await createAppFactoryJobFromForm();
        return;
      case "app-factory-action":
        await runAppFactoryAction(decodePayload(target.dataset.payload));
        return;
      case "app-center-action":
        await runAppCenterAction(decodePayload(target.dataset.payload));
        return;
      case "install-app":
        await installAppFromDialog();
        return;
      default:
        return;
    }
  } catch (error) {
    showToast(error.message);
  }
}

async function handlePaneAction(event) {
  const target = event.currentTarget;
  const action = target.dataset.action;
  try {
    switch (action) {
      case "files-up":
      case "files-open":
        await emit("filesOpenPath", { path: target.dataset.path ?? "" });
        return;
      case "files-preview":
        await emit("filesPreview", { path: target.dataset.path ?? "" });
        return;
      case "files-search":
        await emit("filesSearch", { query: fieldValue("files-search") });
        return;
      case "files-new-file":
        await createFileFromPrompt();
        return;
      case "files-new-directory":
        await createDirectoryFromPrompt();
        return;
      case "files-edit":
        await editFileFromPrompt(target.dataset.path ?? "");
        return;
      case "files-copy":
        await copyFileFromPrompt(target.dataset.path ?? "");
        return;
      case "files-move":
        await moveFileFromPrompt(target.dataset.path ?? "");
        return;
      case "files-delete":
        await deleteFileFromPrompt(target.dataset.path ?? "");
        return;
      case "terminal-send": {
        const input = field("terminal-input");
        await emit("terminalInput", { data: `${input?.value ?? ""}\n` });
        if (input) {
          input.value = "";
        }
        return;
      }
      case "terminal-snapshot":
        await emit("terminalSnapshot");
        return;
      case "terminal-close":
        await emit("terminalClose");
        return;
      case "agent-send":
        await sendAgentTextFromPane();
        return;
      case "agent-header-command":
        await emit("headerCommand", { command: decodePayload(target.dataset.payload) });
        return;
      case "agent-request-focus":
        await emit("requestFocus", { focus: decodePayload(target.dataset.payload) });
        return;
      case "agent-request-control":
        await runAgentRequestControl(decodePayload(target.dataset.payload));
        return;
      case "agent-activity-command":
        await emit("agentActivityCommand", { command: decodePayload(target.dataset.payload) });
        return;
      case "task-command":
        await runTaskCommandFromPane(decodePayload(target.dataset.payload));
        return;
      case "task-open-agent":
        await emit("taskCommand", { action: { id: "open-agent-session", sessionId: target.dataset.sessionId } });
        return;
      case "web-reload":
        await emit("webPaneCommand", { action: { id: state.screen?.workbench?.activePane?.kind === "browser" ? "reload-browser" : "reload-app" } });
        return;
      default:
        return;
    }
  } catch (error) {
    showToast(error.message);
  }
}

async function createWorkspaceFromForm() {
  const name = fieldValue("workspace-name").trim();
  const root = fieldValue("workspace-root").trim();
  if (!name || !root) {
    throw new Error("Workspace name and root are required");
  }
  const workspace = await state.writeJson({ path: "/workspaces", method: "POST", body: { name, root } });
  renderScreen(await state.controller.load(workspace.id));
}

async function createWorkspaceFromDialog() {
  const name = await askText({ title: "New Workspace", label: "Name", required: true });
  if (!name) {
    return;
  }
  const root = await window.mavryHost.files.chooseWorkspaceRoot();
  if (!root) {
    return;
  }
  const workspace = await state.writeJson({
    path: "/workspaces",
    method: "POST",
    body: { name: name.trim(), root },
  });
  state.store.replaceWorkspaces(await state.readJson({ path: "/workspaces", method: "GET" }));
  renderScreen(await state.controller.load(workspace.id));
}

async function showDiagnostics() {
  state.diagnostics = await window.mavryHost.runtime.getDiagnostics();
  renderScreen(state.screen);
}

async function exportDiagnostics() {
  const result = await window.mavryHost.runtime.exportDiagnostics();
  state.diagnostics = result.diagnostics ?? state.diagnostics;
  renderScreen(state.screen);
  showToast(`Diagnostics exported: ${result.path}`);
}

async function openUserData() {
  const result = await window.mavryHost.runtime.openUserData();
  showToast(`Opened: ${result.path}`);
}

async function copyDiagnostics() {
  const diagnostics = state.diagnostics ?? await window.mavryHost.runtime.getDiagnostics();
  await window.mavryHost.runtime.copyText(JSON.stringify(diagnostics, null, 2));
  state.diagnostics = diagnostics;
  renderScreen(state.screen);
  showToast("Diagnostics copied");
}

async function openDiagnosticsDatabase() {
  const diagnostics = state.diagnostics ?? await window.mavryHost.runtime.getDiagnostics();
  state.diagnostics = diagnostics;
  renderScreen(state.screen);
  const dbPath = diagnostics.paths?.dbPath ?? "";
  if (!dbPath) {
    return;
  }
  await window.mavryHost.runtime.openPath(dbPath);
}

async function openUpdateManifest() {
  const diagnostics = state.diagnostics ?? await window.mavryHost.runtime.getDiagnostics();
  state.diagnostics = diagnostics;
  renderScreen(state.screen);
  const manifestPath = diagnostics.release?.paths?.updateManifestPath ?? diagnostics.paths?.updateManifestPath ?? "";
  if (!manifestPath) {
    return;
  }
  await window.mavryHost.runtime.openPath(manifestPath);
}

async function openReleaseArchive() {
  const diagnostics = state.diagnostics ?? await window.mavryHost.runtime.getDiagnostics();
  state.diagnostics = diagnostics;
  renderScreen(state.screen);
  const archivePath = diagnostics.release?.paths?.archivePath ?? "";
  if (!archivePath) {
    return;
  }
  await window.mavryHost.runtime.openPath(archivePath);
}

async function runHostCommand(command) {
  try {
    switch (command) {
      case "new-workspace":
        await createWorkspaceFromDialog();
        return;
      case "open-files":
        if (state.controller) {
          renderScreen(await state.controller.openFiles({ path: "" }));
        }
        return;
      case "open-terminal":
        if (state.controller) {
          renderScreen(await state.controller.openTerminal({ columns: 100, rows: 30 }));
        }
        return;
      case "export-diagnostics":
        await exportDiagnostics();
        return;
      case "open-user-data":
        await openUserData();
        return;
      default:
        return;
    }
  } catch (error) {
    showToast(error.message);
  }
}

async function chooseWorkspaceRoot() {
  const root = await window.mavryHost.files.chooseWorkspaceRoot();
  if (root) {
    const input = field("workspace-root");
    if (input) {
      input.value = root;
    }
  }
}

async function createTaskFromForm() {
  const title = fieldValue("task-title").trim();
  const body = fieldValue("task-body").trim();
  if (!title) {
    throw new Error("Task title is required");
  }
  renderScreen((await state.controller.createTask({ title, body })).screen);
}

async function updateTaskStatusFromList(taskId, status) {
  const task = findTask(taskId);
  const result = await state.controller.updateTaskStatus(taskId, {
    status,
    agentSessionId: task?.agentSessionId ?? "",
  });
  renderScreen(result.screen);
}

async function startTaskRunFromTask(taskId) {
  const task = findTask(taskId);
  if (!task) {
    throw new Error("Task was not found");
  }
  let agentSessionId = task.agentSessionId ?? "";
  if (!agentSessionId) {
    const created = await createAgentSessionForTask(task);
    agentSessionId = created.view?.selected?.header?.sessionId ?? "";
  }
  if (!agentSessionId) {
    throw new Error("Agent session is required");
  }
  const result = await state.controller.startTaskRun(taskId, {
    agentSessionId,
    summary: task.title,
    openAgentSession: true,
    agentTitle: task.title,
  });
  renderScreen(result.screen);
}

async function readTaskRunLogsFromList(runId) {
  if (!runId) {
    return;
  }
  const result = await state.controller.readTaskRunLogs(runId);
  renderScreen(result.screen);
}

async function appendTaskRunLogFromPrompt(runId) {
  if (!runId) {
    return;
  }
  const message = await askText({ title: "Add Run Log", label: "Message", multiline: true, required: true });
  if (!message) {
    return;
  }
  const level = await askText({ title: "Add Run Log", label: "Level", value: "info" }) || "info";
  const result = await state.controller.appendTaskRunLog(runId, { level, message });
  renderScreen(result.screen);
}

async function completeTaskRunFromList(runId, taskId) {
  if (!runId) {
    return;
  }
  const status = await askText({ title: "Complete Run", label: "Status", value: "succeeded", required: true }) || "succeeded";
  const result = await state.controller.completeTaskRun(runId, { taskId, status });
  renderScreen(result.screen);
}

async function createAgentSessionForTask(task) {
  const target = await chooseAgentTarget({ title: "Run Task", label: "Agent target" });
  const created = await state.controller.createAgentSession({
    targetId: target.id,
    selectedTargetId: target.id,
    title: task.title,
  });
  const sessionId = created.view?.selected?.header?.sessionId ?? "";
  if (sessionId) {
    await state.controller.updateTaskStatus(task.id, {
      status: "in_progress",
      agentSessionId: sessionId,
    });
  }
  return created;
}

async function createAgentSessionFromFirstTarget() {
  const target = await chooseAgentTarget({ title: "New Agent Session", label: "Agent target" });
  const result = await state.controller.createAgentSession({ targetId: target.id, selectedTargetId: target.id });
  renderScreen(result.screen);
}

async function chooseAgentTarget(options = {}) {
  const targets = await loadAgentTargets();
  const available = targets.filter((item) => item.status !== "setup_required");
  const selectable = available.length ? available : targets;
  if (!selectable.length) {
    throw new Error("No agent target is available");
  }
  if (selectable.length === 1) {
    return selectable[0];
  }
  const selectedId = await askChoice({
    title: options.title ?? "Choose Agent Target",
    label: options.label ?? "Target",
    choices: selectable.map((target) => ({ value: target.id, label: agentTargetLabel(target) })),
    value: selectable[0].id,
    required: true,
  });
  if (!selectedId) {
    throw new Error("Agent target is required");
  }
  return selectable.find((target) => target.id === selectedId) ?? selectable[0];
}

async function loadAgentTargets() {
  let targets = Object.values(windowState().agentTargets ?? {});
  if (!targets.length) {
    targets = await state.readJson({ path: "/agent-targets", method: "GET" });
    state.store?.setAgentTargets?.(targets);
  }
  return targets;
}

function agentTargetLabel(target) {
  const label = target.label || `${target.provider ?? ""} ${target.target ?? ""}`.trim() || target.id;
  const status = target.status ? ` (${target.status})` : "";
  return `${label}${status}`;
}

function findTask(taskId) {
  return Object.values(windowState().workspaceTasks ?? {})
    .flat()
    .find((task) => task.id === taskId) ?? null;
}

async function sendAgentTextFromPane() {
  const pane = state.screen?.workbench?.activePane;
  const text = fieldValue("agent-text");
  if (!pane?.sessionId) {
    throw new Error("Agent session is required");
  }
  if (!text.trim()) {
    return;
  }
  const result = await state.controller.sendAgentText(pane.sessionId, text, pane.focus ?? {});
  renderScreen(result.screen);
}

async function createFileFromPrompt() {
  const path = await askText({
    title: "New File",
    label: "Path",
    value: state.screen?.files?.currentPath ? `${state.screen.files.currentPath}/` : "",
    required: true,
  });
  if (!path) {
    return;
  }
  const content = await askText({ title: "New File", label: "Content", multiline: true }) ?? "";
  await emit("filesWrite", { path, content });
}

async function createDirectoryFromPrompt() {
  const path = await askText({
    title: "New Folder",
    label: "Path",
    value: state.screen?.files?.currentPath ? `${state.screen.files.currentPath}/` : "",
    required: true,
  });
  if (!path) {
    return;
  }
  await emit("filesCreateDirectory", { path });
}

async function editFileFromPrompt(path) {
  if (!path) {
    return;
  }
  const current = state.screen?.files?.activePreview?.path === path ? state.screen.files.activePreview.content ?? "" : "";
  const content = await askText({ title: "Edit File", label: path, value: current, multiline: true });
  if (content === null) {
    return;
  }
  await emit("filesWrite", { path, content });
}

async function copyFileFromPrompt(fromPath) {
  const toPath = await askText({ title: "Copy", label: "Destination", value: fromPath, required: true });
  if (!fromPath || !toPath) {
    return;
  }
  await emit("filesCopy", { fromPath, toPath });
}

async function moveFileFromPrompt(fromPath) {
  const toPath = await askText({ title: "Move", label: "Destination", value: fromPath, required: true });
  if (!fromPath || !toPath) {
    return;
  }
  await emit("filesMove", { fromPath, toPath });
}

async function deleteFileFromPrompt(path) {
  if (!path || !await askConfirm({ title: "Delete", message: `Delete ${path}?`, confirmLabel: "Delete" })) {
    return;
  }
  await emit("filesDelete", { path });
}

async function runControlCenterAction(payload) {
  if (payload.action?.id === "answer") {
    const answer = await askText({
      title: "Answer",
      label: payload.action.question ?? "Response",
      value: payload.action.choices?.[0] ?? "",
      required: true,
    });
    if (answer === null) {
      return;
    }
    payload.action = { ...payload.action, answer };
  }
  const result = await state.controller.runControlCenterAction(payload.itemId, payload.action);
  renderScreen(result.screen);
}

async function runAgentRequestControl(control) {
  let answer = "";
  if (control?.id === "answer") {
    answer = await askText({
      title: "Answer",
      label: control.question ?? "Response",
      value: control.choices?.[0] ?? "",
      required: true,
    }) ?? "";
    if (!answer) {
      return;
    }
  }
  await emit("requestControl", { control, answer });
}

async function runTaskCommandFromPane(action = {}) {
  if (!action?.id) {
    return;
  }
  const nextAction = { ...action };
  if (nextAction.id === "start-task-run" && !nextAction.agentSessionId) {
    const task = findTask(nextAction.taskId);
    if (!task) {
      throw new Error("Task was not found");
    }
    const created = await createAgentSessionForTask(task);
    nextAction.agentSessionId = created.view?.selected?.header?.sessionId ?? "";
    nextAction.openAgentSession = true;
  }
  if (nextAction.id === "append-task-run-log") {
    const message = await askText({ title: "Add Run Log", label: "Message", multiline: true, required: true });
    if (!message) {
      return;
    }
    const level = await askText({ title: "Add Run Log", label: "Level", value: nextAction.level ?? "info" }) || "info";
    nextAction.message = message;
    nextAction.level = level;
  }
  if (nextAction.id === "complete-task-run") {
    const status = await askText({ title: "Complete Run", label: "Status", value: nextAction.status ?? "succeeded", required: true }) || "succeeded";
    nextAction.status = status;
  }
  await emit("taskCommand", { action: nextAction });
}

async function createAppFactoryJobFromForm() {
  const prompt = fieldValue("factory-prompt").trim();
  let provider = fieldValue("factory-provider").trim();
  let target = fieldValue("factory-target").trim();
  if (!prompt) {
    throw new Error("Prompt is required");
  }
  if (!provider || !target) {
    const selected = await chooseAgentTarget({ title: "App Factory", label: "Agent target" });
    provider = selected.provider ?? provider;
    target = selected.target ?? target;
  }
  await emit("appFactoryCreate", { prompt, provider, target });
}

async function runAppFactoryAction(payload) {
  await emit("appFactoryAction", { jobId: payload.jobId, action: payload.action });
}

async function runAppCenterAction(payload) {
  await emit("appCenterAction", { appId: payload.appId, action: payload.action });
}

async function installAppFromDialog() {
  const packageDir = await window.mavryHost.files.chooseAppPackage();
  if (!packageDir) {
    return;
  }
  const result = await state.controller.installApp({ packageDir });
  renderScreen(result.screen);
}

function bindWebSurfaceEvents(host) {
  const frame = host?.querySelector(".web-frame");
  if (!frame) {
    return;
  }
  frame.addEventListener("load", () => {
    const loadedUrl = webFrameUrl(frame);
    runWebSurfaceEvent("navigate", {
      url: loadedUrl,
      preventDefault() {
        frame.src = frame.dataset.webSurfaceSrc ?? "about:blank";
      },
    });
  });
  frame.addEventListener("error", () => {
    runWebSurfaceEvent("download", {
      url: frame.getAttribute("src") ?? "",
      preventDefault() {},
    });
  });
}

function webFrameUrl(frame) {
  try {
    return frame.contentWindow?.location?.href ?? frame.getAttribute("src") ?? "";
  } catch {
    return frame.getAttribute("src") ?? "";
  }
}

function runWebSurfaceEvent(name, event) {
  const handler = state.webSurfaceEvents?.[name];
  if (typeof handler !== "function") {
    return;
  }
  try {
    handler(event);
  } catch (error) {
    showToast(error.message);
  }
}

function sandboxValue(sandbox = {}) {
  const tokens = [];
  if (sandbox.allowScripts) {
    tokens.push("allow-scripts");
  }
  if (sandbox.allowForms) {
    tokens.push("allow-forms");
  }
  if (sandbox.allowModals) {
    tokens.push("allow-modals");
  }
  if (sandbox.allowPopups) {
    tokens.push("allow-popups");
  }
  return tokens.join(" ");
}

async function emit(name, payload = {}) {
  return emitter.emit(name, payload);
}

function createEmitter() {
  const handlers = new Map();
  return {
    on(name, handler) {
      const list = handlers.get(name) ?? new Set();
      list.add(handler);
      handlers.set(name, list);
      return () => list.delete(handler);
    },
    async emit(name, payload) {
      const list = [...(handlers.get(name) ?? [])];
      let result;
      for (const handler of list) {
        result = await handler(payload);
      }
      return result;
    },
  };
}

function field(name) {
  return document.querySelector(`[data-field="${name}"]`);
}

function fieldValue(name) {
  return field(name)?.value ?? "";
}

function windowState() {
  return state.store?.getState?.() ?? {};
}

function focusField(name) {
  field(name)?.focus();
}

function joinPath(parent, name) {
  const left = String(parent ?? "").replace(/\/+$/, "");
  const right = String(name ?? "").replace(/^\/+/, "");
  return left ? `${left}/${right}` : right;
}

function actionLabel(actionId) {
  switch (actionId) {
    case "approve":
      return "Approve";
    case "deny":
      return "Deny";
    case "answer":
      return "Answer";
    case "open-agent-session":
      return "Agent";
    case "resume-agent-session":
      return "Resume";
    case "read-task-run-logs":
    case "read-app-logs":
    case "read-app-factory-logs":
      return "Logs";
    case "retry-task-run":
      return "Retry";
    case "open-task":
      return "Task";
    case "open-app":
      return "Open";
    case "start-app":
      return "Start";
    case "stop-app":
      return "Stop";
    case "restart-app":
      return "Restart";
    case "uninstall-app":
      return "Uninstall";
    default:
      return String(actionId ?? "Action").replaceAll("-", " ");
  }
}

function encodePayload(value) {
  return escapeAttr(JSON.stringify(value));
}

function decodePayload(value) {
  try {
    return JSON.parse(value ?? "{}");
  } catch {
    return {};
  }
}

function showFatal(error) {
  appRoot.innerHTML = `
    <section class="boot-panel">
      <h1>Mavry</h1>
      <p>${escapeHtml(error?.message ?? String(error))}</p>
    </section>
  `;
}

function showToast(message) {
  const toast = document.createElement("div");
  toast.className = "toast";
  toast.textContent = message;
  document.body.appendChild(toast);
  setTimeout(() => toast.remove(), 7000);
}

function askText({ title, label, value = "", multiline = false, required = false }) {
  return requestModal({ kind: "text", title, label, value, multiline, required });
}

function askConfirm({ title, message, confirmLabel = "Confirm" }) {
  return requestModal({ kind: "confirm", title, message, confirmLabel });
}

function askChoice({ title, label, choices = [], value = "", required = false }) {
  return requestModal({ kind: "choice", title, label, choices, value, required });
}

function requestModal(options) {
  closeModal();
  return new Promise((resolve) => {
    const overlay = document.createElement("div");
    overlay.className = "modal-overlay";
    const fieldMarkup = options.kind === "confirm"
      ? `<p class="modal-message">${escapeHtml(options.message ?? "")}</p>`
      : modalField(options);
    overlay.innerHTML = `
      <form class="modal-panel">
        <div class="modal-title">${escapeHtml(options.title ?? "Input")}</div>
        ${fieldMarkup}
        <div class="modal-actions">
          <button type="button" data-modal-action="cancel">Cancel</button>
          <button class="primary" type="submit">${escapeHtml(options.confirmLabel ?? "OK")}</button>
        </div>
      </form>
    `;
    const form = overlay.querySelector("form");
    const input = overlay.querySelector("[data-modal-field]");
    const finish = (value) => {
      closeModal();
      resolve(value);
    };
    overlay.addEventListener("click", (event) => {
      if (event.target === overlay) {
        finish(null);
      }
    });
    overlay.querySelector('[data-modal-action="cancel"]')?.addEventListener("click", () => finish(null));
    form?.addEventListener("submit", (event) => {
      event.preventDefault();
      if (options.kind === "confirm") {
        finish(true);
        return;
      }
      const value = input?.value ?? "";
      if (options.required && !value.trim()) {
        input?.focus();
        return;
      }
      finish(value);
    });
    overlay.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        finish(null);
      }
    });
    document.body.appendChild(overlay);
    state.modal = overlay;
    input?.focus();
    input?.select?.();
  });
}

function modalField(options) {
  const label = `<label class="modal-label">${escapeHtml(options.label ?? "")}</label>`;
  if (options.kind === "choice") {
    return `${label}<select data-modal-field>${(options.choices ?? []).map((choice) => `
      <option value="${escapeAttr(choice.value)}" ${choice.value === options.value ? "selected" : ""}>${escapeHtml(choice.label)}</option>
    `).join("")}</select>`;
  }
  if (options.multiline) {
    return `${label}<textarea data-modal-field>${escapeHtml(options.value ?? "")}</textarea>`;
  }
  return `${label}<input data-modal-field value="${escapeAttr(options.value ?? "")}" />`;
}

function closeModal() {
  state.modal?.remove?.();
  state.modal = null;
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function escapeAttr(value) {
  return escapeHtml(value);
}
