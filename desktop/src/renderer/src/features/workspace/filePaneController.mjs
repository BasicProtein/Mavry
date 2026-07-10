import { createFileActions } from "./fileActions.mjs";
import { createAppFactoryActions } from "./appFactoryActions.mjs";
import { createWorkbenchActions } from "./workbenchActions.mjs";

export function createFilePaneController({ store, readJson, writeJson }) {
  const fileActions = createFileActions({ store, readJson, writeJson });
  const appFactoryActions = createAppFactoryActions({ store, readJson, writeJson });
  const workbenchActions = createWorkbenchActions({ store, readJson, writeJson });

  return {
    async openFiles(workspaceId, options = {}) {
      const currentPath = normalizePath(options.path ?? "");
      const scope = fileScopeForOptions(options);
      await workbenchActions.openFiles(workspaceId, {
        title: options.title ?? "Files",
        path: currentPath,
        fileScope: scope.fileScope,
        jobId: scope.jobId,
      });
      await listFilesForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: currentPath });
      return filePaneProjection(store, workspaceId, currentPath, "", scope);
    },
    async listFiles(workspaceId, path = "") {
      const currentPath = normalizePath(path);
      const scope = activeFileScope(store, workspaceId);
      await listFilesForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: currentPath });
      return filePaneProjection(store, workspaceId, currentPath, activePreviewPath(store, workspaceId, scope), scope);
    },
    async openDirectory(workspaceId, path = "") {
      const currentPath = normalizePath(path);
      const scope = activeFileScope(store, workspaceId);
      await workbenchActions.openFiles(workspaceId, {
        title: "Files",
        path: currentPath,
        fileScope: scope.fileScope,
        jobId: scope.jobId,
      });
      await listFilesForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: currentPath });
      return filePaneProjection(store, workspaceId, currentPath, "", scope);
    },
    async previewFile(workspaceId, path, options = {}) {
      const previewPath = normalizePath(path);
      const scope = fileScopeForOptions(options, activeFileScope(store, workspaceId));
      if (options.activatePane) {
        await workbenchActions.openFiles(workspaceId, {
          title: options.title ?? "Files",
          path: parentPath(previewPath),
          fileScope: scope.fileScope,
          jobId: scope.jobId,
        });
      }
      await previewFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: previewPath });
      return filePaneProjection(store, workspaceId, parentPath(previewPath), previewPath, scope);
    },
    async searchFiles(workspaceId, query, options = {}) {
      const scope = fileScopeForOptions(options, activeFileScope(store, workspaceId));
      return searchFilesForScope({ fileActions, appFactoryActions, workspaceId, scope, query });
    },
    async writeFile(workspaceId, input) {
      const scope = activeFileScope(store, workspaceId);
      await writeFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input: {
        path: normalizePath(input?.path),
        content: input?.content ?? "",
      } });
      return refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope });
    },
    async createDirectory(workspaceId, input) {
      const scope = activeFileScope(store, workspaceId);
      await createDirectoryForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input: {
        path: normalizePath(input?.path),
      } });
      return refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope });
    },
    async copyFile(workspaceId, input) {
      const scope = activeFileScope(store, workspaceId);
      await copyFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input: {
        fromPath: normalizePath(input?.fromPath),
        toPath: normalizePath(input?.toPath),
      } });
      return refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope });
    },
    async moveFile(workspaceId, input) {
      const scope = activeFileScope(store, workspaceId);
      await moveFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input: {
        fromPath: normalizePath(input?.fromPath),
        toPath: normalizePath(input?.toPath),
      } });
      return refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope });
    },
    async deleteFile(workspaceId, path) {
      const scope = activeFileScope(store, workspaceId);
      await deleteFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: normalizePath(path) });
      return refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope });
    },
    getPane(workspaceId) {
      const currentPath = activeFilesPath(store, workspaceId);
      const scope = activeFileScope(store, workspaceId);
      return filePaneProjection(store, workspaceId, currentPath, activePreviewPath(store, workspaceId, scope), scope);
    },
  };
}

async function refreshActiveDirectory({ store, fileActions, appFactoryActions, workspaceId, scope = activeFileScope(store, workspaceId) }) {
  const currentPath = activeFilesPath(store, workspaceId);
  await listFilesForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path: currentPath });
  return filePaneProjection(store, workspaceId, currentPath, activePreviewPath(store, workspaceId, scope), scope);
}

function filePaneProjection(store, workspaceId, currentPath, previewPath, scope = workspaceFileScope()) {
  const state = store.getState();
  const ownerKey = fileOwnerKey(workspaceId, scope);
  const entries = state.fileEntries[ownerKey]?.[currentPath] ?? [];
  const preview = previewPath ? state.filePreviews[ownerKey]?.[previewPath] ?? null : null;
  return {
    workspaceId,
    fileScope: scope.fileScope,
    jobId: scope.jobId,
    currentPath,
    parentPath: parentPath(currentPath),
    breadcrumbs: breadcrumbsFor(currentPath),
    entries: entries.map((entry) => ({ ...entry })),
    activePreview: preview ? { ...preview } : null,
  };
}

function activeFilesPath(store, workspaceId) {
  const snapshot = store.getState().workbenchSnapshots[workspaceId];
  const node = snapshot?.nodes?.find((item) => item.id === "node_files");
  return normalizePath(node?.state?.path ?? "");
}

function activePreviewPath(store, workspaceId, scope = activeFileScope(store, workspaceId)) {
  const previews = store.getState().filePreviews[fileOwnerKey(workspaceId, scope)] ?? {};
  return Object.keys(previews).sort().at(-1) ?? "";
}

function activeFileScope(store, workspaceId) {
  const snapshot = store.getState().workbenchSnapshots[workspaceId];
  const node = snapshot?.nodes?.find((item) => item.id === "node_files");
  return fileScopeForOptions(node?.state);
}

function fileScopeForOptions(options = {}, fallback = workspaceFileScope()) {
  const fileScope = String(options?.fileScope ?? fallback.fileScope ?? "workspace");
  const jobId = String(options?.jobId ?? fallback.jobId ?? "").trim();
  if (fileScope === "app_factory_draft" && jobId) {
    return { fileScope, jobId };
  }
  return workspaceFileScope();
}

function workspaceFileScope() {
  return { fileScope: "workspace", jobId: "" };
}

function fileOwnerKey(workspaceId, scope) {
  if (scope.fileScope === "app_factory_draft" && scope.jobId) {
    return `${workspaceId}::app_factory_draft::${scope.jobId}`;
  }
  return workspaceId;
}

async function listFilesForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.listFiles(workspaceId, path);
  }
  const entries = await appFactoryActions.listDraftFiles(scope.jobId, path);
  store.setFileEntries(fileOwnerKey(workspaceId, scope), path, entries);
  return entries;
}

async function previewFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.previewFile(workspaceId, path);
  }
  const preview = await appFactoryActions.previewDraftFile(scope.jobId, path);
  store.setFilePreview(fileOwnerKey(workspaceId, scope), preview);
  return preview;
}

async function searchFilesForScope({ fileActions, appFactoryActions, workspaceId, scope, query }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.searchFiles(workspaceId, query);
  }
  return appFactoryActions.searchDraftFiles(scope.jobId, query);
}

async function writeFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.writeFile(workspaceId, input);
  }
  return recordScopedEntry(store, workspaceId, scope, await appFactoryActions.writeDraftFile(scope.jobId, input), true);
}

async function createDirectoryForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.createDirectory(workspaceId, input);
  }
  return recordScopedEntry(store, workspaceId, scope, await appFactoryActions.createDraftDirectory(scope.jobId, input), false);
}

async function copyFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.copyFile(workspaceId, input);
  }
  return recordScopedEntry(store, workspaceId, scope, await appFactoryActions.copyDraftFile(scope.jobId, input), true);
}

async function moveFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, input }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.moveFile(workspaceId, input);
  }
  return recordScopedEntry(store, workspaceId, scope, await appFactoryActions.moveDraftFile(scope.jobId, input), true);
}

async function deleteFileForScope({ store, fileActions, appFactoryActions, workspaceId, scope, path }) {
  if (scope.fileScope !== "app_factory_draft") {
    return fileActions.deleteFile(workspaceId, path);
  }
  return recordScopedEntry(store, workspaceId, scope, await appFactoryActions.deleteDraftFile(scope.jobId, path), false);
}

function recordScopedEntry(store, workspaceId, scope, entry, includePreview) {
  if (!entry?.path) {
    return entry;
  }
  const ownerKey = fileOwnerKey(workspaceId, scope);
  store.recordDirtyEvent({
    topic: "file.changed",
    workspaceId,
    payload: {
      path: entry.path,
      parentPaths: [parentPath(entry.path)],
      ...(scope.fileScope !== "workspace" ? { fileScope: scope.fileScope, jobId: scope.jobId } : {}),
      ...(includePreview && entry.kind === "file" ? { previewPath: entry.path } : {}),
    },
  });
  return entry;
}

function parentPath(path) {
  const normalized = normalizePath(path);
  const index = normalized.lastIndexOf("/");
  return index === -1 ? "" : normalized.slice(0, index);
}

function breadcrumbsFor(path) {
  const normalized = normalizePath(path);
  const breadcrumbs = [{ label: "Files", path: "" }];
  if (!normalized) {
    return breadcrumbs;
  }
  const parts = normalized.split("/").filter(Boolean);
  let current = "";
  for (const part of parts) {
    current = current ? `${current}/${part}` : part;
    breadcrumbs.push({ label: part, path: current });
  }
  return breadcrumbs;
}

function normalizePath(path) {
  return String(path ?? "").replaceAll("\\", "/").replace(/^\.\/+/, "").replace(/^\/+/, "").replace(/\/+$/, "");
}
