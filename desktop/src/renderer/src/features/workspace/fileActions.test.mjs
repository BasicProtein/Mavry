import assert from "node:assert/strict";
import test from "node:test";

import { createFileActions } from "./fileActions.mjs";
import { createWorkspaceStore } from "./workspaceStore.mjs";

test("reads file lists, previews, and search results through the daemon", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const actions = createFileActions({
    store,
    readJson: async (request) => {
      calls.push(request);
      if (request.path === "/workspaces/workspace%20%2F%201/files?path=notes%20%2F%20today") {
        return [{ name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 }];
      }
      if (request.path === "/workspaces/workspace%20%2F%201/files/preview?path=notes%2Ftoday.md") {
        return { path: "notes/today.md", content: "hello notes", bytes: 11, truncated: false };
      }
      if (request.path === "/workspaces/workspace%20%2F%201/files/search?q=hello%20notes") {
        return [{ path: "notes/today.md", score: 0.92 }];
      }
      throw new Error(`unexpected read: ${request.path}`);
    },
    writeJson: async () => {
      throw new Error("writeJson should not be called");
    },
  });

  const entries = await actions.listFiles("workspace / 1", "notes / today");
  const preview = await actions.previewFile("workspace / 1", "notes/today.md");
  const results = await actions.searchFiles("workspace / 1", "hello notes");

  assert.equal(entries[0].name, "today.md");
  assert.equal(preview.content, "hello notes");
  assert.equal(results[0].score, 0.92);
  assert.deepEqual(calls, [
    { path: "/workspaces/workspace%20%2F%201/files?path=notes%20%2F%20today", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/files/preview?path=notes%2Ftoday.md", method: "GET" },
    { path: "/workspaces/workspace%20%2F%201/files/search?q=hello%20notes", method: "GET" },
  ]);
  assert.equal(store.getState().fileEntries["workspace / 1"]["notes / today"][0].path, "notes/today.md");
  assert.equal(store.getState().filePreviews["workspace / 1"]["notes/today.md"].content, "hello notes");
});

test("runs file mutations and queues durable refreshes", async () => {
  const store = createWorkspaceStore();
  const calls = [];
  const responses = {
    "/workspaces/workspace_1/files/write": { name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 },
    "/workspaces/workspace_1/files/directory": { name: "archive", path: "notes/archive", kind: "directory" },
    "/workspaces/workspace_1/files/copy": { name: "today.md", path: "notes/archive/today.md", kind: "file", bytes: 11 },
    "/workspaces/workspace_1/files/move": { name: "done.md", path: "notes/done.md", kind: "file", bytes: 11 },
    "/workspaces/workspace_1/files?path=notes%2Fdone.md": { name: "done.md", path: "notes/done.md", kind: "file", bytes: 11 },
  };
  const actions = createFileActions({
    store,
    readJson: async () => {
      throw new Error("readJson should not be called");
    },
    writeJson: async (request) => {
      calls.push(request);
      const response = responses[request.path];
      if (!response) {
        throw new Error(`unexpected write: ${request.path}`);
      }
      return response;
    },
  });

  await actions.writeFile("workspace_1", { path: "notes/today.md", content: "hello notes" });
  await actions.createDirectory("workspace_1", { path: "notes/archive" });
  await actions.copyFile("workspace_1", { fromPath: "notes/today.md", toPath: "notes/archive/today.md" });
  await actions.moveFile("workspace_1", { fromPath: "notes/today.md", toPath: "notes/done.md" });
  await actions.deleteFile("workspace_1", "notes/done.md");

  assert.deepEqual(calls, [
    { path: "/workspaces/workspace_1/files/write", method: "POST", body: { path: "notes/today.md", content: "hello notes" } },
    { path: "/workspaces/workspace_1/files/directory", method: "POST", body: { path: "notes/archive" } },
    { path: "/workspaces/workspace_1/files/copy", method: "POST", body: { fromPath: "notes/today.md", toPath: "notes/archive/today.md" } },
    { path: "/workspaces/workspace_1/files/move", method: "POST", body: { fromPath: "notes/today.md", toPath: "notes/done.md" } },
    { path: "/workspaces/workspace_1/files?path=notes%2Fdone.md", method: "DELETE", body: {} },
  ]);

  assert.deepEqual(
    store.getState().pendingSync.map((item) => item.key),
    [
      "file-entries:workspace_1:notes",
      "file-preview:workspace_1:notes/today.md",
      "file-entries:workspace_1:notes/archive",
      "file-preview:workspace_1:notes/archive/today.md",
      "file-preview:workspace_1:notes/done.md",
    ],
  );
});
