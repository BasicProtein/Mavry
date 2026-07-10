import { createAgentActions } from "./agentActions.mjs";
import { createAgentGuiWorkspaceController } from "./agentGuiWorkspaceController.mjs";
import { createAppCenterActions } from "./appCenterActions.mjs";
import { createAppFactoryActions } from "./appFactoryActions.mjs";
import { runAppFactoryPrimaryAction, runAppFactorySecondaryAction } from "./appFactoryPrimaryAction.mjs";
import { runAppPrimaryAction as runWorkspaceAppPrimaryAction } from "./appLaunchIntent.mjs";
import { createFilePaneController } from "./filePaneController.mjs";
import { createTaskActions } from "./taskActions.mjs";
import { createTerminalPaneController } from "./terminalPaneController.mjs";
import { createWorkbenchActions } from "./workbenchActions.mjs";
import { runWorkspaceSync } from "./workspaceSyncService.mjs";
import { buildWorkspaceScreenProjection } from "./workspaceScreenProjection.mjs";

export function createWorkspaceScreenController({
  store,
  backendConfig,
  readJson,
  writeJson,
  WebSocketImpl = globalThis.WebSocket,
  onError = () => {},
  onChange = () => {},
}) {
  const agentActions = writeJson ? createAgentActions({ store, readJson, writeJson }) : null;
  const filePaneController = writeJson ? createFilePaneController({ store, readJson, writeJson }) : null;
  const taskActions = writeJson ? createTaskActions({ store, readJson, writeJson }) : null;
  const terminalPaneController = writeJson ? createTerminalPaneController({
    store,
    backendConfig: backendConfig ?? {},
    readJson,
    writeJson,
    WebSocketImpl,
    onError,
    onFrame: () => onChange(buildWorkspaceScreenProjection(store.getState())),
  }) : null;
  const workbenchActions = writeJson ? createWorkbenchActions({ store, readJson, writeJson }) : null;
  const appActions = writeJson ? createAppCenterActions({ store, readJson, writeJson }) : null;
  const appFactoryActions = writeJson ? createAppFactoryActions({ store, readJson, writeJson }) : null;

  async function resolveAgentApprovalFromScreen(sessionId, approvalId, status, options = {}) {
    const workspaceId = activeWorkspaceId(store);
    const controller = await loadedAgentGuiController({
      store,
      agentActions,
      workspaceId,
      sessionId,
      options,
    });
    const view = await controller.resolveApproval(sessionId, approvalId, status);
    await openAgentPane(workbenchActions, workspaceId, sessionId, options);
    return agentScreenResult(store, view);
  }

  async function answerAgentInteractiveFromScreen(sessionId, promptId, answer, options = {}) {
    const workspaceId = activeWorkspaceId(store);
    const controller = await loadedAgentGuiController({
      store,
      agentActions,
      workspaceId,
      sessionId,
      options,
    });
    const view = await controller.answerInteractive(sessionId, promptId, answer);
    await openAgentPane(workbenchActions, workspaceId, sessionId, options);
    return agentScreenResult(store, view);
  }

  async function resumeAgentSessionFromScreen(sessionId, options = {}) {
    const workspaceId = activeWorkspaceId(store);
    const controller = await loadedAgentGuiController({
      store,
      agentActions,
      workspaceId,
      sessionId,
      options,
    });
    const view = await controller.resumeSession(sessionId);
    await openAgentPane(workbenchActions, workspaceId, sessionId, options);
    return agentScreenResult(store, view);
  }

  return {
    getScreen() {
      return buildWorkspaceScreenProjection(store.getState());
    },
    async load(workspaceId) {
      store.setActiveWorkspace(workspaceId);
      const workspaces = await readJson({ path: "/workspaces", method: "GET" });
      store.replaceWorkspaces(workspaces);
      await loadWorkspaceData({ store, readJson, workspaceId });
      return buildWorkspaceScreenProjection(store.getState());
    },
    async refresh() {
      await runWorkspaceSync({ store, readJson });
      return buildWorkspaceScreenProjection(store.getState());
    },
    async handleWorkspaceEvent(event) {
      const workspaceId = activeWorkspaceId(store);
      const activeAgentPane = activeAgentPaneFor(store, workspaceId);
      if (!activeAgentPane) {
        store.recordDirtyEvent(event);
        await runWorkspaceSync({ store, readJson });
        return { screen: buildWorkspaceScreenProjection(store.getState()) };
      }
      if (!eventTargetsActiveAgentPane(event, workspaceId, activeAgentPane.sessionId)) {
        store.recordDirtyEvent(event);
        await runWorkspaceSync({ store, readJson });
        return { screen: buildWorkspaceScreenProjection(store.getState()) };
      }
      const controller = agentGuiControllerFor({
        store,
        agentActions,
        workspaceId,
        activeSessionId: activeAgentPane.sessionId,
        nodeState: activeAgentPane.focus,
      });
      const view = await controller.handleWorkspaceEvent(event);
      return agentScreenResult(store, view);
    },
    async openFiles(options = {}) {
      ensureWritable(filePaneController);
      await filePaneController.openFiles(activeWorkspaceId(store), options);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async previewFile(path) {
      ensureWritable(filePaneController);
      await filePaneController.previewFile(activeWorkspaceId(store), path);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async searchFiles(query, options = {}) {
      ensureWritable(filePaneController);
      const results = await filePaneController.searchFiles(activeWorkspaceId(store), query, options);
      return {
        results,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async writeFile(input) {
      ensureWritable(filePaneController);
      await filePaneController.writeFile(activeWorkspaceId(store), input);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async createDirectory(input) {
      ensureWritable(filePaneController);
      await filePaneController.createDirectory(activeWorkspaceId(store), input);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async copyFile(input) {
      ensureWritable(filePaneController);
      await filePaneController.copyFile(activeWorkspaceId(store), input);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async moveFile(input) {
      ensureWritable(filePaneController);
      await filePaneController.moveFile(activeWorkspaceId(store), input);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async deleteFile(path) {
      ensureWritable(filePaneController);
      await filePaneController.deleteFile(activeWorkspaceId(store), path);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async openBrowser(browserId, options = {}) {
      ensureWritable(workbenchActions);
      await workbenchActions.openBrowser(activeWorkspaceId(store), browserId, options);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async reloadBrowser(browserId, options = {}) {
      ensureWritable(workbenchActions);
      await workbenchActions.reloadBrowser(activeWorkspaceId(store), browserId, options);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async reloadApp(appId, options = {}) {
      ensureWritable(workbenchActions);
      await workbenchActions.reloadApp(activeWorkspaceId(store), appId, options);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async createAgentSession(options = {}) {
      const workspaceId = activeWorkspaceId(store);
      const controller = agentGuiControllerFor({
        store,
        agentActions,
        workspaceId,
        selectedTargetId: options.targetId ?? options.selectedTargetId ?? "",
      });
      await controller.load();
      if (options.targetId || options.selectedTargetId) {
        controller.setSelectedTarget(options.targetId ?? options.selectedTargetId);
      }
      const view = await controller.createSessionFromSelectedTarget();
      await openAgentPane(workbenchActions, workspaceId, view.selected.header?.sessionId, options);
      return agentScreenResult(store, view);
    },
    async selectAgentSession(sessionId, options = {}) {
      const workspaceId = activeWorkspaceId(store);
      const controller = agentGuiControllerFor({
        store,
        agentActions,
        workspaceId,
        activeSessionId: sessionId,
        nodeState: options,
      });
      let view = await controller.load();
      if (view.selected.header?.sessionId !== sessionId) {
        view = await controller.selectSession(sessionId);
      }
      await openAgentPane(workbenchActions, workspaceId, sessionId, options);
      return agentScreenResult(store, view);
    },
    async sendAgentText(sessionId, text, options = {}) {
      const workspaceId = activeWorkspaceId(store);
      const controller = await loadedAgentGuiController({
        store,
        agentActions,
        workspaceId,
        sessionId,
        options,
      });
      const view = await controller.sendText(sessionId, text);
      await openAgentPane(workbenchActions, workspaceId, sessionId, options);
      return agentScreenResult(store, view);
    },
    async resolveAgentApproval(sessionId, approvalId, status, options = {}) {
      return resolveAgentApprovalFromScreen(sessionId, approvalId, status, options);
    },
    async answerAgentInteractive(sessionId, promptId, answer, options = {}) {
      return answerAgentInteractiveFromScreen(sessionId, promptId, answer, options);
    },
    async cancelAgentSession(sessionId, options = {}) {
      const workspaceId = activeWorkspaceId(store);
      const controller = await loadedAgentGuiController({
        store,
        agentActions,
        workspaceId,
        sessionId,
        options,
      });
      const view = await controller.cancelSession(sessionId);
      await openAgentPane(workbenchActions, workspaceId, sessionId, options);
      return agentScreenResult(store, view);
    },
    async resumeAgentSession(sessionId, options = {}) {
      return resumeAgentSessionFromScreen(sessionId, options);
    },
    async runAgentConversationAction(action = {}) {
      const workspaceId = activeWorkspaceId(store);
      const activeAgentPane = activeAgentPaneFor(store, workspaceId);
      const controller = agentGuiControllerFor({
        store,
        agentActions,
        workspaceId,
        activeSessionId: activeAgentPane?.sessionId ?? "",
        nodeState: activeAgentPane?.focus ?? {},
      });
      await controller.load();
      const view = await controller.runConversationAction(action);
      if (action.id === "open_window") {
        await openAgentPane(workbenchActions, workspaceId, requiredActionValue(action.sessionId, "agent session id is required"));
      }
      return agentScreenResult(store, view);
    },
    async runAgentActivityAction(action = {}) {
      const workspaceId = activeWorkspaceId(store);
      if (action.id === "open_file") {
        ensureWritable(filePaneController);
        const path = requiredActionValue(action.path, "file path is required");
        await filePaneController.previewFile(workspaceId, path, {
          activatePane: true,
          fileScope: action.fileScope,
          jobId: action.jobId,
        });
        return {
          action: "open_file",
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (action.id === "open_terminal") {
        ensureWritable(workbenchActions);
        ensureWritable(terminalPaneController);
        const terminalId = requiredActionValue(action.terminalId, "terminal session id is required");
        await workbenchActions.openTerminal(workspaceId, terminalId, { title: action.title ?? "Shell" });
        terminalPaneController.attachTerminal(terminalId);
        return {
          action: "open_terminal",
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      throw new Error("agent activity action is not supported");
    },
    async runControlCenterAction(itemId, action = {}) {
      const workspaceId = activeWorkspaceId(store);
      const item = controlCenterItemFor(store, workspaceId, itemId);
      const focusOptions = focusOptionsForControlCenterItem(item);
      if (action.id === "open-agent-message") {
        return openAgentSessionFromControlCenterItem(item, {
          ...action,
          sessionId: action.sessionId ?? item.focus?.sessionId ?? item.sessionId,
          title: action.title ?? item.title,
        }, {
          messageId: action.messageId ?? item.focus?.messageId,
          version: action.version ?? item.focus?.version,
        });
      }
      if (item.type === "approval" && (action.id === "approve" || action.id === "deny")) {
        return resolveAgentApprovalFromScreen(
          requiredActionValue(item.sessionId, "agent session id is required"),
          action.approvalId ?? item.id,
          action.status ?? statusForApprovalAction(action.id),
          focusOptions,
        );
      }
      if (item.type === "interactive" && action.id === "answer") {
        return answerAgentInteractiveFromScreen(
          requiredActionValue(item.sessionId, "agent session id is required"),
          action.promptId ?? item.id,
          action.answer,
          focusOptions,
        );
      }
      if (item.type === "agent" && action.id === "resume-agent-session") {
        return resumeAgentSessionFromScreen(
          requiredActionValue(action.sessionId ?? item.sessionId ?? item.id, "agent session id is required"),
          focusOptions,
        );
      }
      if (item.type === "agent" && action.id === "open-agent-session") {
        return openAgentSessionFromControlCenterItem(item, action, focusOptions);
      }
      if (item.type === "app_factory_job" && action.id === "open-agent-session") {
        return openAgentSessionFromControlCenterItem(item, action, {
          ...focusOptions,
          fileScope: "app_factory_draft",
          jobId: action.jobId ?? item.id,
        });
      }
      if (item.type === "app_factory_job" && action.id === "repair-app-factory-job") {
        ensureWritable(appFactoryActions);
        const job = await appFactoryActions.repairJob(action.jobId ?? item.id);
        if (job.agentSessionId) {
          await agentActions.refreshSession(job.agentSessionId);
          await openAgentPane(workbenchActions, workspaceId, job.agentSessionId, {
            title: item.title ?? "Agent",
            fileScope: "app_factory_draft",
            jobId: job.id,
          });
        }
        return {
          action: "repair",
          job,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (item.type === "app_factory_job" && action.id === "validate-app-factory-job") {
        ensureWritable(appFactoryActions);
        const job = await appFactoryActions.validateJob(action.jobId ?? item.id);
        return {
          action: "validate",
          job,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (item.type === "task" && action.id === "open-task") {
        ensureWritable(workbenchActions);
        const snapshot = await workbenchActions.openTask(workspaceId, action.taskId ?? item.id, { title: item.title });
        return {
          action: "open_task",
          snapshot,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (item.type === "task" && action.id === "open-agent-session") {
        return openAgentSessionFromControlCenterItem(item, action, focusOptions);
      }
      if (item.type === "task_run" && action.id === "open-agent-session") {
        return openAgentSessionFromControlCenterItem(item, action, focusOptions);
      }
      if (item.type === "task_run" && action.id === "read-task-run-logs") {
        ensureWritable(taskActions);
        const logs = await taskActions.listTaskRunLogs(action.runId ?? item.id);
        return {
          action: "read_logs",
          logs,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (item.type === "task_run" && action.id === "retry-task-run") {
        ensureWritable(taskActions);
        const result = await taskActions.retryTaskRun(action.runId ?? item.id);
        return {
          action: "retry",
          ...result,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      throw new Error("control center action is not supported");
    },
    async createTask(input = {}) {
      ensureWritable(taskActions);
      const task = await taskActions.createTask(activeWorkspaceId(store), input);
      return {
        task,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async updateTaskStatus(taskId, input = {}) {
      ensureWritable(taskActions);
      const task = await taskActions.updateTaskStatus(taskId, {
        ...input,
        workspaceId: input.workspaceId ?? activeWorkspaceId(store),
      });
      return {
        task,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async openTask(taskId, options = {}) {
      ensureWritable(workbenchActions);
      const task = findWorkspaceTask(store, activeWorkspaceId(store), taskId);
      const snapshot = await workbenchActions.openTask(activeWorkspaceId(store), taskId, {
        title: options.title ?? task.title,
      });
      return {
        task,
        snapshot,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async startTaskRun(taskId, input = {}) {
      ensureWritable(taskActions);
      const run = await taskActions.startTaskRun(taskId, input);
      const result = {
        run,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
      if (!input.openAgentSession || !run.agentSessionId) {
        return result;
      }
      const workspaceId = activeWorkspaceId(store);
      await agentActions.refreshSession(run.agentSessionId);
      const controller = agentGuiControllerFor({
        store,
        agentActions,
        workspaceId,
        activeSessionId: run.agentSessionId,
      });
      const view = await controller.load();
      await openAgentPane(workbenchActions, workspaceId, run.agentSessionId, {
        title: input.agentTitle ?? input.summary ?? "Agent",
      });
      return {
        ...result,
        view,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async readTaskRunLogs(runId) {
      ensureWritable(taskActions);
      const logs = await taskActions.listTaskRunLogs(runId);
      return {
        logs,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async appendTaskRunLog(runId, input = {}) {
      ensureWritable(taskActions);
      const log = await taskActions.appendTaskRunLog(runId, input);
      return {
        log,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async completeTaskRun(runId, input = {}) {
      ensureWritable(taskActions);
      const run = await taskActions.completeTaskRun(runId, input);
      return {
        run,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async retryTaskRun(runId) {
      ensureWritable(taskActions);
      const result = await taskActions.retryTaskRun(runId);
      return {
        ...result,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async openTerminal(options = {}) {
      ensureWritable(terminalPaneController);
      await terminalPaneController.openTerminal(activeWorkspaceId(store), options);
      return buildWorkspaceScreenProjection(store.getState());
    },
    attachTerminal(sessionId) {
      ensureWritable(terminalPaneController);
      if (sessionId) {
        terminalPaneController.attachTerminal(sessionId);
      } else {
        terminalPaneController.attachActiveTerminal(activeWorkspaceId(store));
      }
      return buildWorkspaceScreenProjection(store.getState());
    },
    sendTerminalInput(sessionId, data) {
      ensureWritable(terminalPaneController);
      terminalPaneController.sendInput(sessionId, data);
      return buildWorkspaceScreenProjection(store.getState());
    },
    resizeTerminal(sessionId, size) {
      ensureWritable(terminalPaneController);
      terminalPaneController.resize(sessionId, size);
      return buildWorkspaceScreenProjection(store.getState());
    },
    requestTerminalSnapshot(sessionId) {
      ensureWritable(terminalPaneController);
      terminalPaneController.requestSnapshot(sessionId);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async closeTerminal(sessionId) {
      ensureWritable(terminalPaneController);
      await terminalPaneController.closeTerminal(activeWorkspaceId(store), sessionId);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async closeNode(nodeId) {
      ensureWritable(workbenchActions);
      await workbenchActions.closeNode(activeWorkspaceId(store), nodeId);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async activateNode(nodeId) {
      ensureWritable(workbenchActions);
      await workbenchActions.activateNode(activeWorkspaceId(store), nodeId);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async moveNode(nodeId, targetIndex) {
      ensureWritable(workbenchActions);
      await workbenchActions.moveNode(activeWorkspaceId(store), nodeId, targetIndex);
      return buildWorkspaceScreenProjection(store.getState());
    },
    async createAppFactoryJob(input = {}) {
      ensureWritable(appFactoryActions);
      const workspaceId = activeWorkspaceId(store);
      const job = await appFactoryActions.createJob(workspaceId, input);
      if (job.agentSessionId) {
        await agentActions.refreshSession(job.agentSessionId);
        await openAgentPane(workbenchActions, workspaceId, job.agentSessionId, {
          title: job.manifest?.name ?? job.prompt ?? "Agent",
          fileScope: "app_factory_draft",
          jobId: job.id,
        });
      }
      return {
        job,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async runAppFactoryPrimaryAction(jobId) {
      return runAppFactoryPrimaryFromScreen(jobId);
    },
    async runAppFactorySecondaryAction(jobId) {
      return runAppFactorySecondaryFromScreen(jobId);
    },
    async readAppFactoryJobLogs(jobId) {
      ensureWritable(appFactoryActions);
      const logs = await appFactoryActions.readJobLogs(jobId);
      return {
        logs,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async runAppFactoryAction(jobId, action = {}) {
      const actionId = typeof action === "string" ? action : action?.id;
      if (actionId === "open-app-factory-draft") {
        return runAppFactoryPrimaryFromScreen(jobId);
      }
      if (actionId === "open-app-factory-app") {
        return openAppFactoryInstallationFromScreen(jobId, action);
      }
      if (actionId === "publish-app-factory-job") {
        return publishAppFactoryJobFromScreen(jobId);
      }
      if (actionId === "validate-app-factory-job") {
        return validateAppFactoryJobFromScreen(jobId);
      }
      if (actionId === "repair-app-factory-job") {
        return repairAppFactoryJobFromScreen(jobId);
      }
      if (actionId === "rollback-app-factory-job") {
        return rollbackAppFactoryJobFromScreen(jobId);
      }
      if (actionId === "read-app-factory-logs") {
        ensureWritable(appFactoryActions);
        const logs = await appFactoryActions.readJobLogs(jobId);
        return {
          logs,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "open-agent-session") {
        const screen = buildWorkspaceScreenProjection(store.getState());
        const item = findAppFactoryItem(screen, jobId);
        return openAgentSessionFromControlCenterItem(item, { sessionId: action.sessionId ?? item.agentSessionId, title: item.name }, {
          fileScope: "app_factory_draft",
          jobId,
        });
      }
      throw new Error("app factory action is not supported");
    },
    async installApp(input = {}) {
      ensureWritable(appActions);
      const app = await appActions.installApp(activeWorkspaceId(store), input);
      return {
        action: "install",
        app,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async openApp(appId) {
      ensureWritable(appActions);
      ensureWritable(workbenchActions);
      const workspaceId = activeWorkspaceId(store);
      const app = findWorkspaceApp(store, workspaceId, appId);
      const result = await runWorkspaceAppPrimaryAction({
        workspaceId,
        app,
        action: "open",
        appActions,
        workbenchActions,
      });
      return {
        ...result,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async startApp(appId, options = {}) {
      ensureWritable(appActions);
      ensureWritable(workbenchActions);
      const workspaceId = activeWorkspaceId(store);
      const app = await appActions.startApp(appId);
      const opened = options.open === false ? { opened: false } : await openWorkspaceApp(workbenchActions, workspaceId, app);
      return {
        action: "start",
        app,
        ...opened,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async stopApp(appId) {
      ensureWritable(appActions);
      ensureWritable(workbenchActions);
      const workspaceId = activeWorkspaceId(store);
      const app = await appActions.stopApp(appId);
      const snapshot = await workbenchActions.closeApp(workspaceId, appId);
      return {
        action: "stop",
        app,
        snapshot,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async restartApp(appId, options = {}) {
      ensureWritable(appActions);
      ensureWritable(workbenchActions);
      const workspaceId = activeWorkspaceId(store);
      const app = await appActions.restartApp(appId);
      const opened = options.open === false ? { opened: false } : await openWorkspaceApp(workbenchActions, workspaceId, app);
      return {
        action: "restart",
        app,
        ...opened,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async uninstallApp(appId) {
      ensureWritable(appActions);
      ensureWritable(workbenchActions);
      const workspaceId = activeWorkspaceId(store);
      const app = await appActions.uninstallApp(appId);
      const snapshot = await workbenchActions.closeApp(workspaceId, appId);
      return {
        action: "uninstall",
        app,
        snapshot,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async runAppCenterAction(appId, action = {}) {
      const actionId = typeof action === "string" ? action : action?.id;
      const targetAppId = action?.appId ?? appId;
      if (actionId === "open-app") {
        ensureWritable(appActions);
        ensureWritable(workbenchActions);
        const workspaceId = activeWorkspaceId(store);
        const app = findWorkspaceApp(store, workspaceId, targetAppId);
        const result = await runWorkspaceAppPrimaryAction({
          workspaceId,
          app,
          action: "open",
          appActions,
          workbenchActions,
        });
        return {
          ...result,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "start-app") {
        ensureWritable(appActions);
        ensureWritable(workbenchActions);
        const workspaceId = activeWorkspaceId(store);
        const app = await appActions.startApp(targetAppId);
        const opened = await openWorkspaceApp(workbenchActions, workspaceId, app);
        return {
          action: "start",
          app,
          ...opened,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "stop-app") {
        ensureWritable(appActions);
        ensureWritable(workbenchActions);
        const workspaceId = activeWorkspaceId(store);
        const app = await appActions.stopApp(targetAppId);
        const snapshot = await workbenchActions.closeApp(workspaceId, targetAppId);
        return {
          action: "stop",
          app,
          snapshot,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "restart-app") {
        ensureWritable(appActions);
        ensureWritable(workbenchActions);
        const workspaceId = activeWorkspaceId(store);
        const app = await appActions.restartApp(targetAppId);
        const opened = await openWorkspaceApp(workbenchActions, workspaceId, app);
        return {
          action: "restart",
          app,
          ...opened,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "read-app-logs") {
        ensureWritable(appActions);
        const logs = await appActions.readLogs(targetAppId);
        return {
          logs,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      if (actionId === "uninstall-app") {
        ensureWritable(appActions);
        ensureWritable(workbenchActions);
        const workspaceId = activeWorkspaceId(store);
        const app = await appActions.uninstallApp(targetAppId);
        const snapshot = await workbenchActions.closeApp(workspaceId, targetAppId);
        return {
          action: "uninstall",
          app,
          snapshot,
          screen: buildWorkspaceScreenProjection(store.getState()),
        };
      }
      throw new Error("app center action is not supported");
    },
    async runAppPrimaryAction(appId, action = "") {
      ensureWritable(appActions);
      const workspaceId = activeWorkspaceId(store);
      const app = findWorkspaceApp(store, workspaceId, appId);
      const result = await runWorkspaceAppPrimaryAction({
        workspaceId,
        app,
        action,
        appActions,
        workbenchActions,
      });
      return {
        ...result,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
    async readAppLogs(appId) {
      ensureWritable(appActions);
      const logs = await appActions.readLogs(appId);
      return {
        logs,
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    },
  };

  async function openAgentSessionFromControlCenterItem(item, action = {}, options = {}) {
    const workspaceId = activeWorkspaceId(store);
    const sessionId = requiredActionValue(action.sessionId ?? item.sessionId, "agent session id is required");
    const controller = agentGuiControllerFor({
      store,
      agentActions,
      workspaceId,
      activeSessionId: sessionId,
      nodeState: options,
    });
    let view = await controller.load();
    if (view.selected.header?.sessionId !== sessionId) {
      view = await controller.selectSession(sessionId);
    }
    await openAgentPane(workbenchActions, workspaceId, sessionId, {
      ...options,
      title: action.title ?? item.title ?? "Agent",
    });
    return {
      action: "open_agent_session",
      view,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function runAppFactoryPrimaryFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    ensureWritable(appActions);
    ensureWritable(workbenchActions);
    const workspaceId = activeWorkspaceId(store);
    const screen = buildWorkspaceScreenProjection(store.getState());
    const item = findAppFactoryItem(screen, jobId);
    let result = await runAppFactoryPrimaryAction({
      workspaceId,
      item,
      installations: store.getState().workspaceApps[workspaceId] ?? [],
      appFactoryActions,
      appActions,
      workbenchActions,
    });
    if (result.action === "open_app" && result.reason === "app_missing" && item.installationId) {
      await appActions.listApps(workspaceId);
      result = await runAppFactoryPrimaryAction({
        workspaceId,
        item,
        installations: store.getState().workspaceApps[workspaceId] ?? [],
        appFactoryActions,
        appActions,
        workbenchActions,
      });
    }
    if (result.action === "open_draft") {
      ensureWritable(filePaneController);
      await filePaneController.openFiles(workspaceId, {
        title: item.name || item.id,
        path: "",
        fileScope: "app_factory_draft",
        jobId: item.id,
      });
    }
    return {
      ...result,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function runAppFactorySecondaryFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    const screen = buildWorkspaceScreenProjection(store.getState());
    const item = findAppFactoryItem(screen, jobId);
    const result = await runAppFactorySecondaryAction({
      item,
      appFactoryActions,
    });
    return {
      ...result,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function publishAppFactoryJobFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    ensureWritable(appActions);
    ensureWritable(workbenchActions);
    const workspaceId = activeWorkspaceId(store);
    const publishResult = await appFactoryActions.publishJob(jobId);
    const appResult = await runWorkspaceAppPrimaryAction({
      workspaceId,
      app: publishResult.installation,
      appActions,
      workbenchActions,
    });
    return {
      action: "publish",
      publishResult,
      appResult,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function validateAppFactoryJobFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    const job = await appFactoryActions.validateJob(jobId);
    return {
      action: "validate",
      job,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function repairAppFactoryJobFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    const job = await appFactoryActions.repairJob(jobId);
    if (job.agentSessionId) {
      await agentActions.refreshSession(job.agentSessionId);
      await openAgentPane(workbenchActions, activeWorkspaceId(store), job.agentSessionId, {
        title: job.manifest?.name ?? job.prompt ?? "Agent",
        fileScope: "app_factory_draft",
        jobId: job.id,
      });
    }
    return {
      action: "repair",
      job,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function rollbackAppFactoryJobFromScreen(jobId) {
    ensureWritable(appFactoryActions);
    ensureWritable(appActions);
    ensureWritable(workbenchActions);
    const workspaceId = activeWorkspaceId(store);
    const rollbackResult = await appFactoryActions.rollbackJob(jobId);
    await appActions.listApps(workspaceId);
    const appResult = await runWorkspaceAppPrimaryAction({
      workspaceId,
      app: rollbackResult.installation,
      appActions,
      workbenchActions,
    });
    return {
      action: "rollback",
      rollbackResult,
      appResult,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }

  async function openAppFactoryInstallationFromScreen(jobId, action = {}) {
    ensureWritable(appActions);
    ensureWritable(workbenchActions);
    const workspaceId = activeWorkspaceId(store);
    const screen = buildWorkspaceScreenProjection(store.getState());
    const item = findAppFactoryItem(screen, jobId);
    const appId = requiredActionValue(action.installationId ?? item.installationId, "workspace app id is required");
    let app = findWorkspaceAppOrNull(store, workspaceId, appId);
    if (!app) {
      await appActions.listApps(workspaceId);
      app = findWorkspaceAppOrNull(store, workspaceId, appId);
    }
    if (!app) {
      return {
        action: "open_app",
        opened: false,
        reason: "app_missing",
        screen: buildWorkspaceScreenProjection(store.getState()),
      };
    }
    if (app.status !== "running") {
      app = await appActions.startApp(app.id);
    }
    const opened = await openWorkspaceApp(workbenchActions, workspaceId, app);
    return {
      action: "open_app",
      app,
      ...opened,
      screen: buildWorkspaceScreenProjection(store.getState()),
    };
  }
}

function activeWorkspaceId(store) {
  const workspaceId = store.getState().activeWorkspaceId;
  if (!workspaceId) {
    throw new Error("active workspace is required");
  }
  return workspaceId;
}

function ensureWritable(dependency) {
  if (!dependency) {
    throw new Error("workspace screen controller requires write access for this action");
  }
}

function controlCenterItemFor(store, workspaceId, itemId) {
  const item = buildWorkspaceScreenProjection(store.getState()).controlCenter.items
    .find((candidate) => candidate.id === itemId);
  if (!item) {
    throw new Error("control center item was not found");
  }
  return item;
}

function focusOptionsForControlCenterItem(item) {
  if (!item.focus || item.focus.disabled) {
    return {};
  }
  return {
    messageId: item.focus.messageId,
    version: item.focus.version,
  };
}

function statusForApprovalAction(actionId) {
  return actionId === "deny" ? "denied" : "approved";
}

function requiredActionValue(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}

function agentGuiControllerFor({ store, agentActions, workspaceId, activeSessionId = "", selectedTargetId = "", nodeState = {} }) {
  ensureWritable(agentActions);
  return createAgentGuiWorkspaceController({
    store,
    actions: agentActions,
    workspaceId,
    activeSessionId,
    selectedTargetId,
    nodeState,
  });
}

async function loadedAgentGuiController({ store, agentActions, workspaceId, sessionId, options }) {
  const controller = agentGuiControllerFor({
    store,
    agentActions,
    workspaceId,
    activeSessionId: sessionId,
    nodeState: options,
  });
  await controller.load();
  return controller;
}

async function openAgentPane(workbenchActions, workspaceId, sessionId, options = {}) {
  ensureWritable(workbenchActions);
  if (!sessionId) {
    throw new Error("agent session id is required");
  }
  await workbenchActions.openAgentSession(workspaceId, sessionId, {
    title: options.title ?? "Agent",
    messageId: options.messageId,
    version: options.version,
    fileScope: options.fileScope,
    jobId: options.jobId,
  });
}

function agentScreenResult(store, view) {
  return {
    view,
    screen: buildWorkspaceScreenProjection(store.getState()),
  };
}

function activeAgentPaneFor(store, workspaceId) {
  const pane = buildWorkspaceScreenProjection(store.getState()).workbench.activePane;
  if (pane?.kind !== "agent" || !pane.sessionId) {
    return null;
  }
  return pane;
}

function eventTargetsActiveAgentPane(event, workspaceId, sessionId) {
  if (!event || event.workspaceId !== workspaceId || !sessionId) {
    return false;
  }
  if (event.topic === "agent.session.changed") {
    const eventSessionId = event.payload?.sessionId;
    return !eventSessionId || eventSessionId === sessionId;
  }
  if (event.topic === "agent.message.changed" || event.topic === "agent.request.changed") {
    return event.payload?.sessionId === sessionId;
  }
  return false;
}

function findWorkspaceApp(store, workspaceId, appId) {
  const app = findWorkspaceAppOrNull(store, workspaceId, appId);
  if (!app) {
    throw new Error("workspace app was not found");
  }
  return app;
}

function findWorkspaceAppOrNull(store, workspaceId, appId) {
  return (store.getState().workspaceApps[workspaceId] ?? []).find((item) => item.id === appId) ?? null;
}

function findWorkspaceTask(store, workspaceId, taskId) {
  const task = (store.getState().workspaceTasks[workspaceId] ?? []).find((item) => item.id === taskId);
  if (!task) {
    throw new Error("workspace task was not found");
  }
  return task;
}

async function openWorkspaceApp(workbenchActions, workspaceId, app) {
  if (!canOpenWorkspaceApp(app)) {
    return { opened: false };
  }
  const snapshot = await workbenchActions.openApp(workspaceId, app.id, {
    title: app.manifest?.name ?? app.id,
    runtimeUrl: app.runtimeUrl,
  });
  return { opened: true, snapshot };
}

function canOpenWorkspaceApp(app) {
  return app?.status === "running"
    && Boolean(app.runtimeUrl)
    && Array.isArray(app.manifest?.permissions)
    && app.manifest.permissions.includes("network.loopback");
}

function findAppFactoryItem(screen, jobId) {
  const item = (screen?.appFactory?.items ?? []).find((candidate) => candidate.id === jobId);
  if (!item) {
    throw new Error("app factory job was not found");
  }
  return item;
}

async function loadWorkspaceData({ store, readJson, workspaceId }) {
  const [
    workbench,
    targets,
    sessions,
    tasks,
    apps,
    jobs,
  ] = await Promise.all([
    readJson({ path: `/workspaces/${encodeSegment(workspaceId)}/workbench`, method: "GET" }),
    readJson({ path: "/agent-targets", method: "GET" }),
    readJson({ path: `/workspaces/${encodeSegment(workspaceId)}/agent-sessions`, method: "GET" }),
    readJson({ path: `/workspaces/${encodeSegment(workspaceId)}/tasks`, method: "GET" }),
    readJson({ path: `/workspaces/${encodeSegment(workspaceId)}/apps`, method: "GET" }),
    readOptionalJson(readJson, { path: `/workspaces/${encodeSegment(workspaceId)}/app-factory/jobs`, method: "GET" }, []),
  ]);

  store.setWorkbenchSnapshot(workbench);
  store.setAgentTargets(targets);
  for (const session of sessions) {
    store.setAgentSession(session);
  }
  await loadSessionRequests({ store, readJson, sessions });
  store.setWorkspaceTasks(workspaceId, tasks);
  await loadTaskRuns({ store, readJson, tasks });
  store.setWorkspaceApps(workspaceId, apps);
  store.setAppFactoryJobs(workspaceId, jobs);
}

async function readOptionalJson(readJson, request, fallback) {
  try {
    return await readJson(request);
  } catch {
    return fallback;
  }
}

async function loadSessionRequests({ store, readJson, sessions }) {
  await Promise.all(sessions.map(async (session) => {
    const requests = await readJson({
      path: `/agent-sessions/${encodeSegment(session.id)}/requests`,
      method: "GET",
    });
    store.setAgentRequests(session.id, requests);
  }));
}

async function loadTaskRuns({ store, readJson, tasks }) {
  await Promise.all(tasks.filter(shouldLoadTaskRuns).map(async (task) => {
    const runs = await readJson({
      path: `/tasks/${encodeSegment(task.id)}/runs`,
      method: "GET",
    });
    store.setTaskRuns(task.id, runs);
  }));
}

function shouldLoadTaskRuns(task) {
  return task.status === "in_progress" || task.status === "blocked";
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
