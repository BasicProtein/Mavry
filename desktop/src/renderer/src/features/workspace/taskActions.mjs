export function createTaskActions({ store, readJson, writeJson }) {
  async function createTaskRun(taskId, input) {
    const run = await writeJson({
      path: `/tasks/${encodeSegment(taskId)}/runs`,
      method: "POST",
      body: { agentSessionId: input.agentSessionId, summary: input.summary },
    });
    mergeTaskRun(store, taskId, run);
    return run;
  }

  async function finishTaskRun(runId, input) {
    const run = await writeJson({
      path: `/task-runs/${encodeSegment(runId)}/complete`,
      method: "POST",
      body: { status: input.status },
    });
    if (input.taskId) {
      mergeTaskRun(store, input.taskId, run);
    }
    return run;
  }

  return {
    async listTasks(workspaceId) {
      const tasks = await readJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/tasks`,
        method: "GET",
      });
      store.setWorkspaceTasks(workspaceId, tasks);
      return tasks;
    },
    async createTask(workspaceId, input) {
      const task = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/tasks`,
        method: "POST",
        body: { title: input.title, body: input.body },
      });
      mergeWorkspaceTask(store, workspaceId, task);
      return task;
    },
    async updateTaskStatus(taskId, input) {
      const task = await writeJson({
        path: `/tasks/${encodeSegment(taskId)}/status`,
        method: "POST",
        body: { status: input.status, agentSessionId: input.agentSessionId },
      });
      if (input.workspaceId) {
        mergeWorkspaceTask(store, input.workspaceId, task);
      }
      return task;
    },
    async listTaskRuns(taskId) {
      const runs = await readJson({
        path: `/tasks/${encodeSegment(taskId)}/runs`,
        method: "GET",
      });
      store.setTaskRuns(taskId, runs);
      return runs;
    },
    async startTaskRun(taskId, input) {
      const run = await createTaskRun(taskId, input);
      markTaskInProgress(store, run);
      return run;
    },
    async completeTaskRun(runId, input) {
      const run = await finishTaskRun(runId, input);
      updateTaskFromRun(store, run);
      return run;
    },
    async retryTaskRun(runId) {
      const failedRun = findTaskRun(store, runId);
      if (!failedRun) {
        throw new Error("task run was not found");
      }
      if (failedRun.status !== "failed") {
        throw new Error("only failed task runs can be retried");
      }
      const previousRun = await finishTaskRun(runId, {
        taskId: failedRun.taskId,
        status: "canceled",
      });
      const run = await createTaskRun(failedRun.taskId, {
        agentSessionId: failedRun.agentSessionId,
        summary: failedRun.summary,
      });
      markTaskInProgress(store, run);
      return { previousRun, run };
    },
    async appendTaskRunLog(runId, input) {
      const log = await writeJson({
        path: `/task-runs/${encodeSegment(runId)}/logs`,
        method: "POST",
        body: { level: input.level, message: input.message },
      });
      mergeTaskRunLog(store, runId, log);
      return log;
    },
    async listTaskRunLogs(runId) {
      const logs = await readJson({
        path: `/task-runs/${encodeSegment(runId)}/logs`,
        method: "GET",
      });
      store.setTaskRunLogs(runId, logs);
      return logs;
    },
  };
}

function mergeWorkspaceTask(store, workspaceId, task) {
  const current = store.getState().workspaceTasks[workspaceId] ?? [];
  const byId = new Map(current.map((item) => [item.id, item]));
  byId.set(task.id, task);
  store.setWorkspaceTasks(workspaceId, [...byId.values()]);
}

function markTaskInProgress(store, run) {
  if (!run.workspaceId || !run.taskId) {
    return;
  }
  const current = store.getState().workspaceTasks[run.workspaceId] ?? [];
  const next = current.map((task) => {
    if (task.id !== run.taskId) {
      return task;
    }
    return {
      ...task,
      status: "in_progress",
      agentSessionId: run.agentSessionId ?? task.agentSessionId,
    };
  });
  store.setWorkspaceTasks(run.workspaceId, next);
}

function updateTaskFromRun(store, run) {
  if (!run.workspaceId || !run.taskId) {
    return;
  }
  const current = store.getState().workspaceTasks[run.workspaceId] ?? [];
  const next = current.map((task) => {
    if (task.id !== run.taskId) {
      return task;
    }
    return {
      ...task,
      status: taskStatusForRun(run.status),
      agentSessionId: run.agentSessionId ?? task.agentSessionId,
    };
  });
  store.setWorkspaceTasks(run.workspaceId, next);
}

function taskStatusForRun(status) {
  if (status === "succeeded") {
    return "done";
  }
  if (status === "failed") {
    return "blocked";
  }
  if (status === "running") {
    return "in_progress";
  }
  return "todo";
}

function findTaskRun(store, runId) {
  return Object.values(store.getState().taskRuns ?? {}).flat().find((run) => run.id === runId);
}

function mergeTaskRun(store, taskId, run) {
  const current = store.getState().taskRuns[taskId] ?? [];
  const byId = new Map(current.map((item) => [item.id, item]));
  byId.set(run.id, run);
  store.setTaskRuns(taskId, [...byId.values()]);
}

function mergeTaskRunLog(store, runId, log) {
  const current = store.getState().taskRunLogs[runId] ?? [];
  const byId = new Map(current.map((item) => [item.id, item]));
  byId.set(log.id, log);
  store.setTaskRunLogs(runId, [...byId.values()].sort((left, right) => left.sequence - right.sequence));
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
