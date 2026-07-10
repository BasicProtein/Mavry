import { createWorkbenchPaneShell } from "./workbenchPaneShell.mjs";
import { attachWebSurface } from "./webSurfaceMount.mjs";

export function attachWorkbenchPane({
  screen,
  view,
  screenController,
  host,
  webSurfaceHost,
  onWebSurfaceBlocked = () => {},
}) {
  if (!host) {
    throw new Error("workbench pane host is required");
  }

  const shell = createWorkbenchPaneShell({ screen, view, screenController });
  const activePane = screen?.workbench?.activePane ?? null;
  const disposers = [];
  const webSurfaceMount = activePane?.webSurface && webSurfaceHost
    ? attachWebSurface({ pane: activePane, host: webSurfaceHost, onBlocked: onWebSurfaceBlocked })
    : null;
  const terminal = activePane?.kind === "terminal" ? terminalRuntime(activePane, screenController) : null;
  const files = activePane?.kind === "files" ? filesRuntime(activePane, screenController) : null;
  const task = activePane?.kind === "task" ? taskRuntime(activePane, screenController) : null;
  const webPane = activePane?.kind === "app" || activePane?.kind === "browser"
    ? webPaneRuntime(activePane, screenController)
    : null;
  const tabs = tabsRuntime(screen, screenController);
  if (terminal) {
    terminal.attach();
  }
  render(host, initialFrame({ shell, terminal, files, task }));

  addHandler(disposers, host.onWorkbenchTabActivate, async (event) => {
    render(host, frameForScreen(screen, await tabs.activate(event?.nodeId ?? event?.id)));
  });
  addHandler(disposers, host.onWorkbenchTabMove, async (event) => {
    render(host, frameForScreen(screen, await tabs.move(event?.nodeId ?? event?.id, event?.targetIndex ?? event?.index)));
  });
  addHandler(disposers, host.onWorkbenchTabClose, async (event) => {
    render(host, frameForScreen(screen, await tabs.close(event?.nodeId ?? event?.id)));
  });

  if (shell.agent) {
    addHandler(disposers, host.onSubmitText, async (event) => {
      render(host, await shell.agent.submitText(event?.text ?? ""));
    });
    addHandler(disposers, host.onRequestControl, async (event) => {
      render(host, await shell.agent.runRequestControl(event?.control, event?.answer ?? ""));
    });
    addHandler(disposers, host.onRequestFocus, async (event) => {
      render(host, await shell.agent.runRequestFocus(event?.focus ?? event?.control ?? event));
    });
    addHandler(disposers, host.onHeaderCommand, async (event) => {
      render(host, await shell.agent.runHeaderCommand(event?.command));
    });
    addHandler(disposers, host.onAgentConversationCommand, async (event) => {
      render(host, await shell.agent.runConversationCommand(event?.command ?? event?.action ?? event));
    });
    addHandler(disposers, host.onAgentActivityCommand, async (event) => {
      render(host, frameForScreen(screen, await shell.agent.runActivityCommand(event?.command)));
    });
  }
  if (terminal) {
    addHandler(disposers, host.onTerminalInput, async (event) => {
      renderTerminalResult(host, terminal, terminal.sendInput(event?.data ?? ""));
    });
    addHandler(disposers, host.onTerminalResize, async (event) => {
      renderTerminalResult(host, terminal, terminal.resize(event));
    });
    addHandler(disposers, host.onTerminalSnapshot, async () => {
      renderTerminalResult(host, terminal, terminal.requestSnapshot());
    });
    addHandler(disposers, host.onTerminalClose, async () => {
      renderTerminalResult(host, terminal, await terminal.close());
    });
  }
  if (files) {
    addHandler(disposers, host.onFilesOpenPath, async (event) => {
      render(host, files.frame(await files.openPath(event)));
    });
    addHandler(disposers, host.onFilesPreview, async (event) => {
      render(host, files.frame(await files.preview(event?.path ?? "")));
    });
    addHandler(disposers, host.onFilesSearch, async (event) => {
      render(host, files.frame(await files.search(event?.query ?? "")));
    });
    addHandler(disposers, host.onFilesWrite, async (event) => {
      render(host, files.frame(await files.write(event)));
    });
    addHandler(disposers, host.onFilesCreateDirectory, async (event) => {
      render(host, files.frame(await files.createDirectory(event)));
    });
    addHandler(disposers, host.onFilesCopy, async (event) => {
      render(host, files.frame(await files.copy(event)));
    });
    addHandler(disposers, host.onFilesMove, async (event) => {
      render(host, files.frame(await files.move(event)));
    });
    addHandler(disposers, host.onFilesDelete, async (event) => {
      render(host, files.frame(await files.delete(event?.path ?? "")));
    });
  }
  if (task) {
    addHandler(disposers, host.onTaskCommand, async (event) => {
      render(host, frameForScreen(screen, await task.runCommand(event?.command ?? event?.action ?? event)));
    });
  }
  if (webPane) {
    addHandler(disposers, host.onWebPaneCommand, async (event) => {
      render(host, webPane.frame(await webPane.runCommand(event?.command ?? event?.action ?? event)));
    });
  }

  return {
    mounted: true,
    webSurfaceMounted: Boolean(webSurfaceMount?.mounted),
    terminalMounted: Boolean(terminal),
    filesMounted: Boolean(files),
    taskMounted: Boolean(task),
    webPaneMounted: Boolean(webPane),
    detach() {
      while (disposers.length) {
        disposers.pop()?.();
      }
      webSurfaceMount?.detach();
    },
  };
}

function tabsRuntime(screen, screenController) {
  return {
    async activate(nodeId) {
      return screenController?.activateNode?.(requiredValue(nodeId, "workbench node id is required"));
    },
    async move(nodeId, targetIndex) {
      return screenController?.moveNode?.(
        requiredValue(nodeId, "workbench node id is required"),
        Number(targetIndex ?? 0),
      );
    },
    async close(nodeId) {
      return screenController?.closeNode?.(requiredValue(nodeId, "workbench node id is required"));
    },
    frame(nextScreen) {
      return frameForScreen(screen, { screen: nextScreen ?? screen });
    },
  };
}

function taskRuntime(activePane, screenController) {
  return {
    async runCommand(command = {}) {
      const action = command?.action ?? command?.run?.action ?? command;
      if (action?.id === "open-agent-session") {
        const sessionId = requiredValue(action.sessionId ?? activePane.agentSessionId, "agent session id is required");
        return screenController?.selectAgentSession?.(sessionId, {
          title: activePane.taskTitle ?? activePane.title ?? "Agent",
          messageId: action.messageId,
          version: action.version,
        });
      }
      if (action?.id === "start-task-run") {
        return screenController?.startTaskRun?.(
          requiredValue(action.taskId ?? activePane.taskId, "task id is required"),
          {
            agentSessionId: action.agentSessionId ?? activePane.agentSessionId,
            summary: action.summary ?? activePane.taskTitle ?? activePane.title ?? "",
            openAgentSession: Boolean(action.openAgentSession),
            agentTitle: action.agentTitle ?? activePane.taskTitle ?? activePane.title ?? "Agent",
          },
        );
      }
      if (action?.id === "update-task-status") {
        return screenController?.updateTaskStatus?.(
          requiredValue(action.taskId ?? activePane.taskId, "task id is required"),
          {
            status: requiredValue(action.status, "task status is required"),
            agentSessionId: action.agentSessionId ?? activePane.agentSessionId,
          },
        );
      }
      if (action?.id === "read-task-run-logs") {
        return screenController?.readTaskRunLogs?.(requiredValue(action.runId, "task run id is required"));
      }
      if (action?.id === "append-task-run-log") {
        return screenController?.appendTaskRunLog?.(
          requiredValue(action.runId, "task run id is required"),
          {
            level: action.level ?? "info",
            message: requiredValue(action.message, "task run log message is required"),
          },
        );
      }
      if (action?.id === "complete-task-run") {
        return screenController?.completeTaskRun?.(
          requiredValue(action.runId, "task run id is required"),
          {
            taskId: action.taskId ?? activePane.taskId,
            status: action.status ?? "succeeded",
          },
        );
      }
      if (action?.id === "retry-task-run") {
        return screenController?.retryTaskRun?.(requiredValue(action.runId, "task run id is required"));
      }
      throw new Error("task pane action is not supported");
    },
    frame(screen) {
      const pane = screen?.workbench?.activePane ?? activePane;
      return {
        kind: pane?.kind ?? "",
        pane: pane ? { ...pane } : null,
        agent: null,
        task: cloneTask(pane),
      };
    },
  };
}

function webPaneRuntime(activePane, screenController) {
  return {
    async runCommand(command = {}) {
      const action = command?.action ?? command?.run?.action ?? command;
      if (action?.id === "reload-app" && activePane.kind === "app") {
        return screenController?.reloadApp?.(paneResourceId(activePane, "app:"), {
          runtimeUrl: action.runtimeUrl ?? activePane.runtimeUrl,
        });
      }
      if (action?.id === "reload-browser" && activePane.kind === "browser") {
        return screenController?.reloadBrowser?.(paneResourceId(activePane, "browser:"), {
          url: action.url ?? activePane.url,
        });
      }
      if (action?.id === "close-pane") {
        return screenController?.closeNode?.(activePane.id);
      }
      throw new Error("web pane action is not supported");
    },
    frame(screen) {
      const pane = screen ? (screen.workbench?.activePane ?? null) : activePane;
      return {
        kind: pane?.kind ?? "",
        pane: pane ? cloneWebPane(pane) : null,
        agent: null,
      };
    },
  };
}

function filesRuntime(activePane, screenController) {
  let searchState = { query: "", results: [] };
  return {
    openPath(event) {
      return screenController?.openFiles?.({
        path: event?.path ?? "",
        title: event?.title,
        fileScope: event?.fileScope ?? activePane.fileScope,
        jobId: event?.jobId ?? activePane.jobId,
      });
    },
    preview(path) {
      return screenController?.previewFile?.(path);
    },
    async search(query) {
      const result = await screenController?.searchFiles?.(query, {
        fileScope: activePane.fileScope,
        jobId: activePane.jobId,
      });
      searchState = {
        query: String(query ?? ""),
        results: (result?.results ?? []).map((item) => ({ ...item })),
      };
      return result?.screen ?? screenController?.getScreen?.();
    },
    write(event) {
      return screenController?.writeFile?.({
        path: event?.path ?? "",
        content: event?.content ?? "",
      });
    },
    createDirectory(event) {
      return screenController?.createDirectory?.({
        path: event?.path ?? "",
      });
    },
    copy(event) {
      return screenController?.copyFile?.({
        fromPath: event?.fromPath ?? "",
        toPath: event?.toPath ?? "",
      });
    },
    move(event) {
      return screenController?.moveFile?.({
        fromPath: event?.fromPath ?? "",
        toPath: event?.toPath ?? "",
      });
    },
    delete(path) {
      return screenController?.deleteFile?.(path);
    },
    frame(screen) {
      const pane = screen?.workbench?.activePane ?? activePane;
      return {
        kind: pane?.kind ?? "",
        pane: pane ? { ...pane } : null,
        agent: null,
        files: cloneFiles(screen?.files, pane),
        search: {
          query: searchState.query,
          results: searchState.results.map((item) => ({ ...item })),
        },
      };
    },
  };
}

function initialFrame({ shell, terminal, files, task }) {
  if (files) {
    return files.frame();
  }
  if (terminal) {
    return terminal.frame();
  }
  if (task) {
    return task.frame();
  }
  return shell.render();
}

function terminalRuntime(activePane, screenController) {
  const terminalId = activePane.terminalId ?? "";
  return {
    attach() {
      screenController?.attachTerminal?.(terminalId);
    },
    sendInput(data) {
      if (!canUseTerminal(activePane, "input")) {
        return null;
      }
      return screenController?.sendTerminalInput?.(terminalId, data);
    },
    resize(size) {
      if (!canUseTerminal(activePane, "resize")) {
        return null;
      }
      return screenController?.resizeTerminal?.(terminalId, {
        columns: Number(size?.columns ?? 0),
        rows: Number(size?.rows ?? 0),
      });
    },
    requestSnapshot() {
      if (!canUseTerminal(activePane, "snapshot")) {
        return null;
      }
      return screenController?.requestTerminalSnapshot?.(terminalId);
    },
    close() {
      if (!canUseTerminal(activePane, "close")) {
        return null;
      }
      return screenController?.closeTerminal?.(terminalId);
    },
    frame(screen) {
      const pane = screen?.workbench?.activePane ?? activePane;
      return {
        kind: pane?.kind ?? "",
        pane: pane ? { ...pane } : null,
        agent: null,
        terminal: cloneTerminal(pane),
      };
    },
  };
}

function renderTerminalResult(host, terminal, screen) {
  if (screen === null) {
    return;
  }
  render(host, terminal.frame(screen));
}

function frameForScreen(currentScreen, result) {
  const nextScreen = result?.screen ?? currentScreen;
  const pane = nextScreen?.workbench?.activePane ?? null;
  if (pane?.kind === "files") {
    return filesRuntime(pane, null).frame(nextScreen);
  }
  if (pane?.kind === "terminal") {
    return terminalRuntime(pane, null).frame(nextScreen);
  }
  if (pane?.kind === "task") {
    return taskRuntime(pane, null).frame(nextScreen);
  }
  if (pane?.kind === "app" || pane?.kind === "browser") {
    return webPaneRuntime(pane, null).frame(nextScreen);
  }
  return createWorkbenchPaneShell({ screen: nextScreen, view: result?.view, screenController: {} }).render();
}

function canUseTerminal(pane, action) {
  if (pane?.terminalStatus === "closed") {
    return false;
  }
  if (action === "close" && pane?.actions?.close?.disabled) {
    return false;
  }
  if (action === "snapshot" && pane?.actions?.snapshot?.disabled) {
    return false;
  }
  return true;
}

function cloneTerminal(pane) {
  if (pane?.kind !== "terminal") {
    return null;
  }
  return {
    status: pane.terminalStatus ?? "",
    columns: pane.columns ?? 0,
    rows: pane.rows ?? 0,
    transcript: (pane.transcript ?? []).map((entry) => ({ ...entry })),
    recentTranscript: (pane.recentTranscript ?? pane.transcript ?? []).map((entry) => ({ ...entry })),
    actions: pane.actions
      ? {
          close: pane.actions.close ? { ...pane.actions.close } : null,
          snapshot: pane.actions.snapshot ? { ...pane.actions.snapshot } : null,
        }
      : { close: null, snapshot: null },
  };
}

function cloneFiles(files, pane = null) {
  const currentPath = files?.currentPath ?? pane?.path ?? "";
  return {
    workspaceId: files?.workspaceId ?? "",
    fileScope: files?.fileScope ?? pane?.fileScope ?? "workspace",
    jobId: files?.jobId ?? pane?.jobId ?? "",
    currentPath,
    parentPath: files?.parentPath ?? parentPath(currentPath),
    breadcrumbs: (files?.breadcrumbs ?? breadcrumbsFor(currentPath)).map((item) => ({ ...item })),
    entries: (files?.entries ?? []).map((entry) => ({ ...entry })),
    activePreview: files?.activePreview ? { ...files.activePreview } : null,
  };
}

function cloneTask(pane) {
  if (pane?.kind !== "task") {
    return null;
  }
  return {
    taskId: pane.taskId ?? "",
    title: pane.taskTitle ?? pane.title ?? "",
    body: pane.taskBody ?? "",
    status: pane.taskStatus ?? "",
    agentSessionId: pane.agentSessionId ?? "",
    runs: (pane.runs ?? []).map((run) => ({
      ...run,
      logs: (run.logs ?? []).map((log) => ({ ...log })),
      actions: cloneTaskRunActions(run.actions),
    })),
    actions: {
      openAgent: pane.actions?.openAgent ? { ...pane.actions.openAgent } : null,
      startRun: pane.actions?.startRun ? { ...pane.actions.startRun } : null,
      markBlocked: pane.actions?.markBlocked ? { ...pane.actions.markBlocked } : null,
      markDone: pane.actions?.markDone ? { ...pane.actions.markDone } : null,
    },
  };
}

function cloneTaskRunActions(actions = {}) {
  return {
    openAgent: actions.openAgent ? { ...actions.openAgent } : null,
    readLogs: actions.readLogs ? { ...actions.readLogs } : null,
    appendLog: actions.appendLog ? { ...actions.appendLog } : null,
    complete: actions.complete ? { ...actions.complete } : null,
    retry: actions.retry ? { ...actions.retry } : null,
  };
}

function cloneWebPane(pane) {
  if (pane?.kind !== "app" && pane?.kind !== "browser") {
    return null;
  }
  const cloned = { ...pane };
  if (pane.webSurface) {
    cloned.webSurface = { ...pane.webSurface };
  }
  return cloned;
}

function paneResourceId(pane, prefix) {
  if (!pane?.id?.startsWith(prefix)) {
    return "";
  }
  try {
    return decodeURIComponent(pane.id.slice(prefix.length));
  } catch {
    return "";
  }
}

function parentPath(path) {
  const normalized = String(path ?? "").replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
  const index = normalized.lastIndexOf("/");
  return index === -1 ? "" : normalized.slice(0, index);
}

function breadcrumbsFor(path) {
  const normalized = String(path ?? "").replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
  const breadcrumbs = [{ label: "Files", path: "" }];
  if (!normalized) {
    return breadcrumbs;
  }
  let current = "";
  for (const part of normalized.split("/").filter(Boolean)) {
    current = current ? `${current}/${part}` : part;
    breadcrumbs.push({ label: part, path: current });
  }
  return breadcrumbs;
}

function addHandler(disposers, register, handler) {
  if (typeof register !== "function") {
    return;
  }
  const dispose = register(handler);
  if (typeof dispose === "function") {
    disposers.push(dispose);
  }
}

function render(host, frame) {
  host.render?.(frame);
}

function requiredValue(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}
