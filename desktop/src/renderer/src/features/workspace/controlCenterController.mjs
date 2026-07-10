import { createAgentActions } from "./agentActions.mjs";
import { buildControlCenterProjection } from "./controlCenterProjection.mjs";
import { createTaskActions } from "./taskActions.mjs";
import { createWorkbenchActions } from "./workbenchActions.mjs";

export function createControlCenterController({ store, readJson, writeJson }) {
  const agentActions = createAgentActions({ store, readJson, writeJson });
  const taskActions = createTaskActions({ store, readJson, writeJson });
  const workbenchActions = createWorkbenchActions({ store, readJson, writeJson });

  return {
    async load(workspaceId) {
      const [, sessions, tasks] = await Promise.all([
        agentActions.loadTargets(),
        agentActions.loadSessions(workspaceId),
        taskActions.listTasks(workspaceId),
        listAppFactoryJobs(store, readJson, workspaceId),
      ]);

      await Promise.all(sessions.filter(shouldLoadRequests).map((session) => agentActions.loadRequests(session.id)));
      const runGroups = await Promise.all(tasks.filter(shouldLoadRuns).map((task) => taskActions.listTaskRuns(task.id)));
      await Promise.all(runGroups.flat().filter(shouldLoadRunLogs).map((run) => taskActions.listTaskRunLogs(run.id)));

      return buildProjectionFromStore(store, workspaceId);
    },
    getProjection(workspaceId) {
      return buildProjectionFromStore(store, workspaceId);
    },
    async createTask(workspaceId, input = {}) {
      const task = await taskActions.createTask(workspaceId, input);
      return {
        task,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async updateTaskStatus(workspaceId, taskId, input = {}) {
      const task = await taskActions.updateTaskStatus(taskId, {
        ...input,
        workspaceId,
      });
      return {
        task,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async startTaskRun(workspaceId, taskId, input = {}) {
      const run = await taskActions.startTaskRun(taskId, input);
      const result = {
        run,
        projection: buildProjectionFromStore(store, workspaceId),
      };
      if (!input.openAgentSession || !run.agentSessionId) {
        return result;
      }
      await agentActions.refreshSession(run.agentSessionId);
      const snapshot = await workbenchActions.openAgentSession(workspaceId, run.agentSessionId, {
        title: input.agentTitle ?? input.summary ?? "Agent",
      });
      return {
        ...result,
        snapshot,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async completeTaskRun(workspaceId, runId, input = {}) {
      const run = await taskActions.completeTaskRun(runId, input);
      return {
        run,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async retryTaskRun(workspaceId, runId) {
      const result = await taskActions.retryTaskRun(runId);
      return {
        ...result,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async resumeAgentSession(workspaceId, sessionId) {
      const session = await agentActions.resumeSession(sessionId);
      await agentActions.loadMessages(sessionId);
      await agentActions.loadRequests(sessionId);
      const snapshot = await workbenchActions.openAgentSession(workspaceId, sessionId, {
        title: `${session.provider} / ${session.target}`,
      });
      return {
        session,
        snapshot,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async resolveApproval(workspaceId, sessionId, approvalId, status) {
      const approval = await agentActions.resolveApproval(approvalId, { sessionId, status });
      return {
        approval,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async answerInteractive(workspaceId, sessionId, promptId, answer) {
      const prompt = await agentActions.answerInteractive(promptId, { sessionId, answer });
      return {
        prompt,
        projection: buildProjectionFromStore(store, workspaceId),
      };
    },
    async focusItem(workspaceId, itemId) {
      const item = buildProjectionFromStore(store, workspaceId).items.find((candidate) => candidate.id === itemId);
      if (!item?.focus || item.focus.disabled) {
        throw new Error("control center item cannot be focused");
      }
      if (item.focus.id === "open-agent-message") {
        return workbenchActions.openAgentSession(workspaceId, item.focus.sessionId, {
          title: item.title,
          messageId: item.focus.messageId,
          version: item.focus.version,
        });
      }
      if (item.focus.id === "open-agent-session") {
        return workbenchActions.openAgentSession(workspaceId, item.focus.sessionId, {
          title: item.title,
        });
      }
      throw new Error("control center focus action is not supported");
    },
  };
}

async function listAppFactoryJobs(store, readJson, workspaceId) {
  const jobs = await readJson({
    path: `/workspaces/${encodeSegment(workspaceId)}/app-factory/jobs`,
    method: "GET",
  });
  store.setAppFactoryJobs(workspaceId, jobs);
  return jobs;
}

function buildProjectionFromStore(store, workspaceId) {
  const state = store.getState();
  const tasks = state.workspaceTasks[workspaceId] ?? [];
  const taskIds = new Set(tasks.map((task) => task.id));
  const sessions = Object.values(state.agentSessions).filter((session) => session.workspaceId === workspaceId);
  const sessionIds = new Set(sessions.map((session) => session.id));

  return buildControlCenterProjection({
    agentTargets: state.agentTargets,
    agentSessions: Object.fromEntries(sessions.map((session) => [session.id, session])),
    agentRequests: Object.fromEntries(Object.entries(state.agentRequests).filter(([sessionId]) => sessionIds.has(sessionId))),
    agentMessages: Object.fromEntries(Object.entries(state.agentMessages).filter(([sessionId]) => sessionIds.has(sessionId))),
    tasks,
    taskRuns: Object.values(state.taskRuns)
      .flat()
      .filter((run) => taskIds.has(run.taskId)),
    taskRunLogs: state.taskRunLogs,
    appFactoryJobs: state.appFactoryJobs[workspaceId] ?? [],
  });
}

function shouldLoadRequests(session) {
  return session.status === "active" || session.status === "running" || session.status === "waiting" || session.status === "failed";
}

function shouldLoadRuns(task) {
  return task.status === "in_progress" || task.status === "blocked";
}

function shouldLoadRunLogs(run) {
  return run.status === "running" || run.status === "failed";
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
