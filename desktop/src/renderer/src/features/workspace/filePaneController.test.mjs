import assert from "node:assert/strict";
import test from "node:test";

import { createFilePaneController } from "./filePaneController.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("opens a files pane, loads entries, and saves the workbench node", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      "workspace / 1": {
        workspaceId: "workspace / 1",
        version: 2,
        activeNode: "node_terminal",
        nodes: [{ id: "node_terminal", kind: "terminal", title: "Shell" }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const controller = createFilePaneController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/files?path=notes") {
        return [
          { name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 },
          { name: "archive", path: "notes/archive", kind: "directory" },
        ];
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/workbench") {
        return { workspaceId: "workspace / 1", updatedAt: "2026-07-08T00:06:00Z", ...request.body };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const pane = await controller.openFiles("workspace / 1", { path: "notes", title: "Project Files" });

  assert.deepEqual(reads, [{ path: "/workspaces/workspace%20%2F%201/files?path=notes", method: "GET" }]);
  assert.deepEqual(writes.map((request) => [request.path, request.method]), [["/workspaces/workspace%20%2F%201/workbench", "PUT"]]);
  assert.equal(store.getState().workbenchSnapshots["workspace / 1"].activeNode, "node_files");
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/today.md", "notes/archive"]);
  assert.equal(pane.currentPath, "notes");
  assert.equal(pane.activePreview, null);
});

test("projects directory navigation for the active files path", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "notes/archive" } }],
      },
    },
    fileEntries: {
      workspace_1: {
        "notes/archive": [{ name: "week-01.md", path: "notes/archive/week-01.md", kind: "file", bytes: 12 }],
      },
    },
  });
  const controller = createFilePaneController({
    store,
    readJson: async () => {
      throw new Error("unexpected read");
    },
    writeJson: async () => {
      throw new Error("unexpected write");
    },
  });

  const pane = controller.getPane("workspace_1");

  assert.equal(pane.currentPath, "notes/archive");
  assert.equal(pane.parentPath, "notes");
  assert.deepEqual(pane.breadcrumbs, [
    { label: "Files", path: "" },
    { label: "notes", path: "notes" },
    { label: "archive", path: "notes/archive" },
  ]);
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/archive/week-01.md"]);
});

test("opens a directory and updates the files node path", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "notes" } }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const controller = createFilePaneController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files?path=notes%2Farchive") {
        return [{ name: "week-01.md", path: "notes/archive/week-01.md", kind: "file", bytes: 12 }];
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/workbench") {
        return { workspaceId: "workspace_1", updatedAt: "2026-07-09T00:05:00Z", ...request.body };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  const pane = await controller.openDirectory("workspace_1", "notes/archive");

  assert.deepEqual(reads, [{ path: "/workspaces/workspace_1/files?path=notes%2Farchive", method: "GET" }]);
  assert.equal(writes[0].body.activeNode, "node_files");
  assert.deepEqual(writes[0].body.nodes[0].state, { path: "notes/archive" });
  assert.equal(pane.currentPath, "notes/archive");
  assert.equal(pane.parentPath, "notes");
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/archive/week-01.md"]);
});

test("refreshes the active directory after file mutations", async () => {
  const store = createWorkspaceStore({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "notes" } }],
      },
    },
    fileEntries: {
      workspace_1: {
        notes: [{ name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const listings = [
    [{ name: "draft.md", path: "notes/draft.md", kind: "file", bytes: 5 }],
    [
      { name: "draft.md", path: "notes/draft.md", kind: "file", bytes: 5 },
      { name: "archive", path: "notes/archive", kind: "directory" },
    ],
    [
      { name: "draft.md", path: "notes/draft.md", kind: "file", bytes: 5 },
      { name: "copy.md", path: "notes/copy.md", kind: "file", bytes: 5 },
      { name: "archive", path: "notes/archive", kind: "directory" },
    ],
    [
      { name: "done.md", path: "notes/done.md", kind: "file", bytes: 5 },
      { name: "copy.md", path: "notes/copy.md", kind: "file", bytes: 5 },
      { name: "archive", path: "notes/archive", kind: "directory" },
    ],
    [
      { name: "copy.md", path: "notes/copy.md", kind: "file", bytes: 5 },
      { name: "archive", path: "notes/archive", kind: "directory" },
    ],
  ];
  const controller = createFilePaneController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files?path=notes") {
        return listings.shift();
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      if (request.path === "/workspaces/workspace_1/files/write") {
        return { name: "draft.md", path: request.body.path, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files/directory") {
        return { name: "archive", path: request.body.path, kind: "directory" };
      }
      if (request.path === "/workspaces/workspace_1/files/copy") {
        return { name: "copy.md", path: request.body.toPath, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files/move") {
        return { name: "done.md", path: request.body.toPath, kind: "file", bytes: 5 };
      }
      if (request.path === "/workspaces/workspace_1/files?path=notes%2Fdone.md") {
        return { name: "done.md", path: "notes/done.md", kind: "file", bytes: 5 };
      }
      throw new Error(`unexpected write: ${request.path}`);
    },
  });

  let pane = await controller.writeFile("workspace_1", { path: "notes\\draft.md", content: "draft" });
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/draft.md"]);

  pane = await controller.createDirectory("workspace_1", { path: "notes/archive" });
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/draft.md", "notes/archive"]);

  pane = await controller.copyFile("workspace_1", { fromPath: "notes/draft.md", toPath: "notes/copy.md" });
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/draft.md", "notes/copy.md", "notes/archive"]);

  pane = await controller.moveFile("workspace_1", { fromPath: "notes/draft.md", toPath: "notes/done.md" });
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/done.md", "notes/copy.md", "notes/archive"]);

  pane = await controller.deleteFile("workspace_1", "notes/done.md");
  assert.deepEqual(pane.entries.map((entry) => entry.path), ["notes/copy.md", "notes/archive"]);

  assert.deepEqual(reads, [
    { path: "/workspaces/workspace_1/files?path=notes", method: "GET" },
    { path: "/workspaces/workspace_1/files?path=notes", method: "GET" },
    { path: "/workspaces/workspace_1/files?path=notes", method: "GET" },
    { path: "/workspaces/workspace_1/files?path=notes", method: "GET" },
    { path: "/workspaces/workspace_1/files?path=notes", method: "GET" },
  ]);
  assert.deepEqual(writes, [
    { path: "/workspaces/workspace_1/files/write", method: "POST", body: { path: "notes/draft.md", content: "draft" } },
    { path: "/workspaces/workspace_1/files/directory", method: "POST", body: { path: "notes/archive" } },
    { path: "/workspaces/workspace_1/files/copy", method: "POST", body: { fromPath: "notes/draft.md", toPath: "notes/copy.md" } },
    { path: "/workspaces/workspace_1/files/move", method: "POST", body: { fromPath: "notes/draft.md", toPath: "notes/done.md" } },
    { path: "/workspaces/workspace_1/files?path=notes%2Fdone.md", method: "DELETE", body: {} },
  ]);
});

test("previews a selected file and keeps the files pane active", async () => {
  const store = createWorkspaceStore({
    fileEntries: {
      workspace_1: {
        notes: [{ name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 }],
      },
    },
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 3,
        activeNode: "node_files",
        nodes: [{ id: "node_files", kind: "files", title: "Files", state: { path: "notes" } }],
      },
    },
  });
  const reads = [];
  const writes = [];
  const controller = createFilePaneController({
    store,
    readJson: async (request) => {
      reads.push(request);
      if (request.path === "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md") {
        return { path: "notes/today.md", content: "hello notes", bytes: 11, truncated: false };
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async (request) => {
      writes.push(request);
      return { workspaceId: "workspace_1", updatedAt: "2026-07-08T00:06:30Z", ...request.body };
    },
  });

  const pane = await controller.previewFile("workspace_1", "notes/today.md");

  assert.deepEqual(reads, [{ path: "/workspaces/workspace_1/files/preview?path=notes%2Ftoday.md", method: "GET" }]);
  assert.deepEqual(writes, []);
  assert.equal(pane.currentPath, "notes");
  assert.equal(pane.activePreview.path, "notes/today.md");
  assert.equal(pane.activePreview.content, "hello notes");
  assert.equal(pane.entries[0].name, "today.md");
});
