export function createFileActions({ store, readJson, writeJson }) {
  return {
    async listFiles(workspaceId, path = "") {
      const entries = await readJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files?path=${encodeQuery(path)}`,
        method: "GET",
      });
      store.setFileEntries(workspaceId, path, entries);
      return entries;
    },
    async previewFile(workspaceId, path) {
      const preview = await readJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/preview?path=${encodeQuery(path)}`,
        method: "GET",
      });
      store.setFilePreview(workspaceId, preview);
      return preview;
    },
    async searchFiles(workspaceId, query) {
      return readJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/search?q=${encodeQuery(query)}`,
        method: "GET",
      });
    },
    async writeFile(workspaceId, input) {
      const entry = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/write`,
        method: "POST",
        body: { path: input.path, content: input.content },
      });
      recordFileDirty(store, workspaceId, entry, true);
      return entry;
    },
    async createDirectory(workspaceId, input) {
      const entry = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/directory`,
        method: "POST",
        body: { path: input.path },
      });
      recordFileDirty(store, workspaceId, entry, false);
      return entry;
    },
    async copyFile(workspaceId, input) {
      const entry = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/copy`,
        method: "POST",
        body: { fromPath: input.fromPath, toPath: input.toPath },
      });
      recordFileDirty(store, workspaceId, entry, true);
      return entry;
    },
    async moveFile(workspaceId, input) {
      const entry = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files/move`,
        method: "POST",
        body: { fromPath: input.fromPath, toPath: input.toPath },
      });
      recordFileDirty(store, workspaceId, entry, true, input.fromPath);
      return entry;
    },
    async deleteFile(workspaceId, path) {
      const entry = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/files?path=${encodeQuery(path)}`,
        method: "DELETE",
        body: {},
      });
      recordFileDirty(store, workspaceId, entry, false);
      return entry;
    },
  };
}

function recordFileDirty(store, workspaceId, entry, includePreview, ...relatedPaths) {
  if (!entry?.path) {
    return;
  }
  const parentPaths = parentPathsFor([entry.path, ...relatedPaths]);
  const payload = {
    path: entry.path,
    parentPath: parentPaths[0] ?? "",
    parentPaths,
  };
  if (includePreview && entry.kind === "file") {
    payload.previewPath = entry.path;
  }
  store.recordDirtyEvent({ topic: "file.changed", workspaceId, payload });
}

function parentPathsFor(paths) {
  const seen = new Set();
  const result = [];
  for (const path of paths) {
    const parent = parentPath(path);
    if (seen.has(parent)) {
      continue;
    }
    seen.add(parent);
    result.push(parent);
  }
  return result;
}

function parentPath(path) {
  const normalized = String(path ?? "").replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
  const index = normalized.lastIndexOf("/");
  return index === -1 ? "" : normalized.slice(0, index);
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}

function encodeQuery(value) {
  return encodeURIComponent(String(value ?? ""));
}
