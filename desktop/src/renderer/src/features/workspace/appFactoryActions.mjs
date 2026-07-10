export function createAppFactoryActions({ store, readJson, writeJson }) {
  return {
    async createJob(workspaceId, input) {
      const job = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/app-factory/jobs`,
        method: "POST",
        body: createJobBody(input),
      });
      upsertJob(store, job);
      return job;
    },
    async validateJob(jobId) {
      const job = await runJobActionWithJobError(writeJson, jobId, "validate");
      upsertJob(store, job);
      return job;
    },
    async publishJob(jobId) {
      const result = await runJobAction(writeJson, jobId, "publish");
      upsertJob(store, result.job);
      upsertInstallation(store, result.installation);
      return result;
    },
    async rollbackJob(jobId) {
      const result = await runJobAction(writeJson, jobId, "rollback");
      upsertJob(store, result.job);
      upsertInstallation(store, result.installation);
      return result;
    },
    async repairJob(jobId) {
      const job = await runJobAction(writeJson, jobId, "repair");
      upsertJob(store, job);
      return job;
    },
    async readJobLogs(jobId) {
      const logs = await readJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/logs`,
        method: "GET",
      });
      store.setAppFactoryJobLogs(jobId, logs);
      return logs;
    },
    async listDraftFiles(jobId, path = "") {
      const entries = await readJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files?path=${encodeQuery(path)}`,
        method: "GET",
      });
      return entries;
    },
    async previewDraftFile(jobId, path) {
      return readJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/preview?path=${encodeQuery(path)}`,
        method: "GET",
      });
    },
    async searchDraftFiles(jobId, query) {
      return readJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/search?q=${encodeQuery(query)}`,
        method: "GET",
      });
    },
    async writeDraftFile(jobId, input) {
      return writeJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/write`,
        method: "POST",
        body: { path: input.path, content: input.content },
      });
    },
    async createDraftDirectory(jobId, input) {
      return writeJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/directory`,
        method: "POST",
        body: { path: input.path },
      });
    },
    async copyDraftFile(jobId, input) {
      return writeJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/copy`,
        method: "POST",
        body: { fromPath: input.fromPath, toPath: input.toPath },
      });
    },
    async moveDraftFile(jobId, input) {
      return writeJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files/move`,
        method: "POST",
        body: { fromPath: input.fromPath, toPath: input.toPath },
      });
    },
    async deleteDraftFile(jobId, path) {
      return writeJson({
        path: `/app-factory/jobs/${encodeSegment(jobId)}/draft/files?path=${encodeQuery(path)}`,
        method: "DELETE",
        body: {},
      });
    },
  };
}

function createJobBody(input) {
  const body = { prompt: input.prompt };
  if (input.provider) {
    body.provider = input.provider;
  }
  if (input.target) {
    body.target = input.target;
  }
  return body;
}

async function runJobAction(writeJson, jobId, action) {
  return writeJson({
    path: `/app-factory/jobs/${encodeSegment(jobId)}/${action}`,
    method: "POST",
    body: {},
  });
}

async function runJobActionWithJobError(writeJson, jobId, action) {
  try {
    return await runJobAction(writeJson, jobId, action);
  } catch (error) {
    if (error?.body?.job) {
      return error.body.job;
    }
    throw error;
  }
}

function upsertJob(store, job) {
  if (!job?.workspaceId) {
    return;
  }
  const state = store.getState();
  const existing = state.appFactoryJobs[job.workspaceId] ?? [];
  const byId = new Map(existing.map((item) => [item.id, item]));
  byId.set(job.id, job);
  store.setAppFactoryJobs(job.workspaceId, [...byId.values()]);
}

function upsertInstallation(store, installation) {
  if (!installation?.workspaceId) {
    return;
  }
  const state = store.getState();
  const existing = state.workspaceApps[installation.workspaceId] ?? [];
  const byId = new Map(existing.map((item) => [item.id, item]));
  byId.set(installation.id, installation);
  store.setWorkspaceApps(installation.workspaceId, [...byId.values()]);
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}

function encodeQuery(value) {
  return encodeURIComponent(String(value ?? ""));
}
