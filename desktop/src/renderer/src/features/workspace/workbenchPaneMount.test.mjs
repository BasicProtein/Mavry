import assert from "node:assert/strict";
import test from "node:test";

import { attachWorkbenchPane } from "./workbenchPaneMount.mjs";

test("mounts the active agent pane and rerenders after host commands", async () => {
  const host = createFakeHost();
  const calls = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "agent-session:session_1",
          kind: "agent",
          title: "Agent",
          sessionId: "session_1",
          focus: { messageId: "message_2", version: 2 },
        },
      },
    },
    view: agentView("active", { items: [], pendingCount: 0 }),
    screenController: {
      async sendAgentText(sessionId, text, options) {
        calls.push(["sendAgentText", sessionId, text, options]);
        return { view: agentView("Waiting for user action", pendingRequests()) };
      },
      async resolveAgentApproval(sessionId, approvalId, status, options) {
        calls.push(["resolveAgentApproval", sessionId, approvalId, status, options]);
        return { view: agentView("active", { items: [], pendingCount: 0 }) };
      },
      async cancelAgentSession(sessionId, options) {
        calls.push(["cancelAgentSession", sessionId, options]);
        return { view: agentView("canceled", { items: [], pendingCount: 0 }) };
      },
      async runAgentActivityAction(action, options) {
        calls.push(["runAgentActivityAction", action, options]);
        return { screen: filesScreen("notes", [
          { name: "today.md", path: "notes/today.md", kind: "file", bytes: 11 },
        ], {
          path: action.path,
          content: "hello notes",
          bytes: 11,
          truncated: false,
        }) };
      },
    },
    host,
  });

  assert.equal(mount.mounted, true);
  assert.equal(host.frames.length, 1);
  assert.equal(host.frames[0].agent.header.subtitle, "active");

  await host.emit("submitText", { text: " Run checks " });
  assert.equal(host.frames.length, 2);
  assert.equal(host.frames[1].agent.requests.pendingCount, 1);

  await host.emit("requestControl", { control: host.frames[1].agent.requests.items[0].controls[0] });
  assert.equal(host.frames.length, 3);
  assert.equal(host.frames[2].agent.requests.pendingCount, 0);

  await host.emit("headerCommand", { command: host.frames[2].agent.header.commands[0] });
  assert.equal(host.frames.length, 4);
  assert.equal(host.frames[3].agent.header.subtitle, "canceled");

  await host.emit("agentActivityCommand", { command: { action: { id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" } } });
  assert.equal(host.frames.length, 5);
  assert.equal(host.frames[4].kind, "files");
  assert.equal(host.frames[4].files.activePreview.path, "notes/today.md");
  assert.deepEqual(calls, [
    ["sendAgentText", "session_1", "Run checks", { messageId: "message_2", version: 2 }],
    ["resolveAgentApproval", "session_1", "approval_1", "approved", { messageId: "message_2", version: 2 }],
    ["cancelAgentSession", "session_1", { messageId: "message_2", version: 2 }],
    ["runAgentActivityAction", { id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" }, { messageId: "message_2", version: 2 }],
  ]);

  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

test("routes interactive answers from the mounted agent pane", async () => {
  const host = createFakeHost();
  const calls = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "agent-session:session_1",
          kind: "agent",
          title: "Agent",
          sessionId: "session_1",
          focus: { messageId: "message_2", version: 2 },
        },
      },
    },
    view: agentView("Waiting for user action", interactiveRequests()),
    screenController: {
      async answerAgentInteractive(sessionId, promptId, answer, options) {
        calls.push(["answerAgentInteractive", sessionId, promptId, answer, options]);
        return { view: agentView("active", { items: [], pendingCount: 0 }) };
      },
    },
    host,
  });

  await host.emit("requestControl", {
    control: host.frames[0].agent.requests.items[0].controls[0],
    answer: "daemon",
  });

  assert.equal(host.frames.length, 2);
  assert.equal(host.frames[1].agent.requests.pendingCount, 0);
  assert.deepEqual(calls, [
    ["answerAgentInteractive", "session_1", "prompt_1", "daemon", { messageId: "message_2", version: 2 }],
  ]);

  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

test("mounts inert panes without agent event handlers", async () => {
  const host = createFakeHost();
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: { id: "terminal:term_1", kind: "terminal", title: "Shell", terminalId: "term_1" },
      },
    },
    host,
    screenController: {},
  });

  assert.equal(mount.mounted, true);
  assert.deepEqual(host.frames, [
    {
      kind: "terminal",
      pane: { id: "terminal:term_1", kind: "terminal", title: "Shell", terminalId: "term_1" },
      agent: null,
      terminal: {
        status: "",
        columns: 0,
        rows: 0,
        transcript: [],
        recentTranscript: [],
        actions: { close: null, snapshot: null },
      },
    },
  ]);
  await host.emit("submitText", { text: "ignored" });
  assert.equal(host.frames.length, 1);
  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

test("mounts active app web surfaces through the pane lifecycle", () => {
  const host = createFakeHost();
  const webSurfaceHost = createFakeWebSurfaceHost();
  const blocked = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "app:notes",
          kind: "app",
          title: "Notes",
          runtimeUrl: "http://127.0.0.1:49100/",
          webSurface: {
            kind: "app",
            ownerId: "notes",
            title: "Notes",
            url: "http://127.0.0.1:49100/",
            origin: "http://127.0.0.1:49100",
            allowedHosts: ["127.0.0.1"],
            navigation: "same-origin",
            popups: "blocked",
            downloads: "blocked",
            permissions: {
              clipboard: false,
              media: false,
              geolocation: false,
              notifications: false,
              filesystem: false,
            },
            sandbox: {
              scripts: true,
              forms: true,
              modals: false,
              newWindows: false,
              nodeIntegration: false,
              contextIsolation: true,
            },
          },
        },
      },
    },
    host,
    webSurfaceHost,
    onWebSurfaceBlocked(event) {
      blocked.push(event);
    },
    screenController: {},
  });

  assert.equal(mount.mounted, true);
  assert.equal(mount.webSurfaceMounted, true);
  assert.equal(webSurfaceHost.configs[0].src, "http://127.0.0.1:49100/");

  const sameOrigin = webSurfaceHost.emit("navigate", { url: "http://127.0.0.1:49100/today" });
  const otherOrigin = webSurfaceHost.emit("navigate", { url: "http://127.0.0.1:49101/today" });
  const popup = webSurfaceHost.emit("popup", { url: "http://127.0.0.1:49100/help" });
  const permission = webSurfaceHost.emit("permission", { permission: "clipboard" });

  assert.equal(sameOrigin.prevented, false);
  assert.equal(otherOrigin.prevented, true);
  assert.equal(popup.prevented, true);
  assert.equal(permission.denied, true);
  assert.deepEqual(blocked.map((event) => [event.type, event.reason, event.paneId]), [
    ["navigate", "origin-mismatch", "app:notes"],
    ["popup", "popups-blocked", "app:notes"],
    ["permission", "permission-disabled", "app:notes"],
  ]);

  mount.detach();
  assert.equal(webSurfaceHost.listenerCount(), 0);
});

test("mounts active terminal panes and routes terminal host commands", async () => {
  const host = createFakeHost();
  const calls = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "terminal:terminal_1",
          kind: "terminal",
          title: "Shell",
          terminalId: "terminal_1",
          terminalStatus: "running",
          columns: 80,
          rows: 24,
          output: "ready\n",
          transcript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
          recentTranscript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
          actions: {
            close: { id: "close-terminal", sessionId: "terminal_1", disabled: false },
            snapshot: { id: "snapshot-terminal", sessionId: "terminal_1", disabled: false },
          },
        },
      },
    },
    host,
    screenController: {
      attachTerminal(sessionId) {
        calls.push(["attachTerminal", sessionId]);
        return terminalScreen("terminal_1", "running", "ready\n");
      },
      sendTerminalInput(sessionId, data) {
        calls.push(["sendTerminalInput", sessionId, data]);
        return terminalScreen(sessionId, "running", "ready\npwd\n");
      },
      resizeTerminal(sessionId, size) {
        calls.push(["resizeTerminal", sessionId, size]);
        return terminalScreen(sessionId, "running", "ready\npwd\n");
      },
      requestTerminalSnapshot(sessionId) {
        calls.push(["requestTerminalSnapshot", sessionId]);
        return terminalScreen(sessionId, "running", "snapshot\n");
      },
      async closeTerminal(sessionId) {
        calls.push(["closeTerminal", sessionId]);
        return {
          workbench: {
            activePane: {
              id: "node_files",
              kind: "files",
              title: "Files",
              path: "",
            },
          },
        };
      },
    },
  });

  assert.equal(mount.mounted, true);
  assert.equal(mount.terminalMounted, true);
  assert.equal(host.frames[0].pane.output, "ready\n");
  assert.deepEqual(host.frames[0].terminal, {
    status: "running",
    columns: 80,
    rows: 24,
    transcript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
    recentTranscript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" }],
    actions: {
      close: { id: "close-terminal", sessionId: "terminal_1", disabled: false },
      snapshot: { id: "snapshot-terminal", sessionId: "terminal_1", disabled: false },
    },
  });

  await host.emit("terminalInput", { data: "pwd\n" });
  await host.emit("terminalResize", { columns: 120, rows: 40 });
  await host.emit("terminalSnapshot", {});
  await host.emit("terminalClose", {});

  assert.deepEqual(calls, [
    ["attachTerminal", "terminal_1"],
    ["sendTerminalInput", "terminal_1", "pwd\n"],
    ["resizeTerminal", "terminal_1", { columns: 120, rows: 40 }],
    ["requestTerminalSnapshot", "terminal_1"],
    ["closeTerminal", "terminal_1"],
  ]);
  assert.deepEqual(host.frames.map((frame) => [frame.kind, frame.pane.id, frame.pane.output ?? ""]), [
    ["terminal", "terminal:terminal_1", "ready\n"],
    ["terminal", "terminal:terminal_1", "ready\npwd\n"],
    ["terminal", "terminal:terminal_1", "ready\npwd\n"],
    ["terminal", "terminal:terminal_1", "snapshot\n"],
    ["files", "node_files", ""],
  ]);

  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

test("does not route terminal commands when terminal actions are disabled", async () => {
  const host = createFakeHost();
  const calls = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "terminal:terminal_1",
          kind: "terminal",
          title: "Shell",
          terminalId: "terminal_1",
          terminalStatus: "closed",
          columns: 80,
          rows: 24,
          output: "done\n",
          transcript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "done\n" }],
          recentTranscript: [{ sessionId: "terminal_1", sequence: 1, direction: "output", data: "done\n" }],
          actions: {
            close: { id: "close-terminal", sessionId: "terminal_1", disabled: true },
            snapshot: { id: "snapshot-terminal", sessionId: "terminal_1", disabled: true },
          },
        },
      },
    },
    host,
    screenController: {
      attachTerminal(sessionId) {
        calls.push(["attachTerminal", sessionId]);
      },
      sendTerminalInput(sessionId, data) {
        calls.push(["sendTerminalInput", sessionId, data]);
      },
      resizeTerminal(sessionId, size) {
        calls.push(["resizeTerminal", sessionId, size]);
      },
      requestTerminalSnapshot(sessionId) {
        calls.push(["requestTerminalSnapshot", sessionId]);
      },
      closeTerminal(sessionId) {
        calls.push(["closeTerminal", sessionId]);
      },
    },
  });

  await host.emit("terminalInput", { data: "pwd\n" });
  await host.emit("terminalResize", { columns: 120, rows: 40 });
  await host.emit("terminalSnapshot", {});
  await host.emit("terminalClose", {});

  assert.equal(mount.terminalMounted, true);
  assert.deepEqual(calls, [["attachTerminal", "terminal_1"]]);
  assert.equal(host.frames.length, 1);
  assert.equal(host.frames[0].terminal.status, "closed");
  mount.detach();
});

test("mounts active files panes and routes file host commands", async () => {
  const host = createFakeHost();
  const calls = [];
  const mount = attachWorkbenchPane({
    screen: {
      workbench: {
        activePane: {
          id: "node_files",
          kind: "files",
          title: "Files",
          path: "notes",
        },
      },
    },
    host,
    screenController: {
      async openFiles(options) {
        calls.push(["openFiles", options]);
        return filesScreen("notes/archive", [
          { name: "old.md", path: "notes/archive/old.md", kind: "file", bytes: 9 },
        ]);
      },
      async previewFile(path) {
        calls.push(["previewFile", path]);
        return filesScreen("notes/archive", [
          { name: "old.md", path: "notes/archive/old.md", kind: "file", bytes: 9 },
        ], {
          path,
          content: "archived note",
          bytes: 13,
          truncated: false,
        });
      },
      async writeFile(input) {
        calls.push(["writeFile", input]);
        return filesScreen("notes/archive", [
          { name: "draft.md", path: "notes/archive/draft.md", kind: "file", bytes: 5 },
        ]);
      },
      async createDirectory(input) {
        calls.push(["createDirectory", input]);
        return filesScreen("notes/archive", [
          { name: "draft.md", path: "notes/archive/draft.md", kind: "file", bytes: 5 },
          { name: "images", path: "notes/archive/images", kind: "directory" },
        ]);
      },
      async copyFile(input) {
        calls.push(["copyFile", input]);
        return filesScreen("notes/archive", [
          { name: "draft.md", path: "notes/archive/draft.md", kind: "file", bytes: 5 },
          { name: "copy.md", path: "notes/archive/copy.md", kind: "file", bytes: 5 },
          { name: "images", path: "notes/archive/images", kind: "directory" },
        ]);
      },
      async moveFile(input) {
        calls.push(["moveFile", input]);
        return filesScreen("notes/archive", [
          { name: "done.md", path: "notes/archive/done.md", kind: "file", bytes: 5 },
          { name: "copy.md", path: "notes/archive/copy.md", kind: "file", bytes: 5 },
          { name: "images", path: "notes/archive/images", kind: "directory" },
        ]);
      },
      async deleteFile(path) {
        calls.push(["deleteFile", path]);
        return filesScreen("notes/archive", [
          { name: "copy.md", path: "notes/archive/copy.md", kind: "file", bytes: 5 },
          { name: "images", path: "notes/archive/images", kind: "directory" },
        ]);
      },
    },
  });

  assert.equal(mount.mounted, true);
  assert.equal(mount.filesMounted, true);
  assert.equal(host.frames[0].pane.path, "notes");

  await host.emit("filesOpenPath", { path: "notes/archive", title: "Archive" });
  await host.emit("filesPreview", { path: "notes/archive/old.md" });
  await host.emit("filesWrite", { path: "notes/archive/draft.md", content: "draft" });
  await host.emit("filesCreateDirectory", { path: "notes/archive/images" });
  await host.emit("filesCopy", { fromPath: "notes/archive/draft.md", toPath: "notes/archive/copy.md" });
  await host.emit("filesMove", { fromPath: "notes/archive/draft.md", toPath: "notes/archive/done.md" });
  await host.emit("filesDelete", { path: "notes/archive/done.md" });

  assert.deepEqual(calls, [
    ["openFiles", { path: "notes/archive", title: "Archive" }],
    ["previewFile", "notes/archive/old.md"],
    ["writeFile", { path: "notes/archive/draft.md", content: "draft" }],
    ["createDirectory", { path: "notes/archive/images" }],
    ["copyFile", { fromPath: "notes/archive/draft.md", toPath: "notes/archive/copy.md" }],
    ["moveFile", { fromPath: "notes/archive/draft.md", toPath: "notes/archive/done.md" }],
    ["deleteFile", "notes/archive/done.md"],
  ]);
  assert.deepEqual(host.frames.map((frame) => [
    frame.kind,
    frame.pane.path,
    frame.files.parentPath,
    frame.files.breadcrumbs.map((item) => item.path),
    frame.files.entries.map((entry) => entry.path),
    frame.files.activePreview?.path ?? "",
  ]), [
    ["files", "notes", "", ["", "notes"], [], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/old.md"], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/old.md"], "notes/archive/old.md"],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/draft.md"], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/draft.md", "notes/archive/images"], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/draft.md", "notes/archive/copy.md", "notes/archive/images"], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/done.md", "notes/archive/copy.md", "notes/archive/images"], ""],
    ["files", "notes/archive", "notes", ["", "notes", "notes/archive"], ["notes/archive/copy.md", "notes/archive/images"], ""],
  ]);

  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

function createFakeHost() {
  const handlers = new Map();
  return {
    frames: [],
    render(frame) {
      this.frames.push(frame);
    },
    onSubmitText(handler) {
      return addHandler(handlers, "submitText", handler);
    },
    onRequestControl(handler) {
      return addHandler(handlers, "requestControl", handler);
    },
    onHeaderCommand(handler) {
      return addHandler(handlers, "headerCommand", handler);
    },
    onAgentActivityCommand(handler) {
      return addHandler(handlers, "agentActivityCommand", handler);
    },
    onTerminalInput(handler) {
      return addHandler(handlers, "terminalInput", handler);
    },
    onTerminalResize(handler) {
      return addHandler(handlers, "terminalResize", handler);
    },
    onTerminalSnapshot(handler) {
      return addHandler(handlers, "terminalSnapshot", handler);
    },
    onTerminalClose(handler) {
      return addHandler(handlers, "terminalClose", handler);
    },
    onFilesOpenPath(handler) {
      return addHandler(handlers, "filesOpenPath", handler);
    },
    onFilesPreview(handler) {
      return addHandler(handlers, "filesPreview", handler);
    },
    onFilesWrite(handler) {
      return addHandler(handlers, "filesWrite", handler);
    },
    onFilesCreateDirectory(handler) {
      return addHandler(handlers, "filesCreateDirectory", handler);
    },
    onFilesCopy(handler) {
      return addHandler(handlers, "filesCopy", handler);
    },
    onFilesMove(handler) {
      return addHandler(handlers, "filesMove", handler);
    },
    onFilesDelete(handler) {
      return addHandler(handlers, "filesDelete", handler);
    },
    async emit(type, payload) {
      const items = [...(handlers.get(type) ?? [])];
      for (const handler of items) {
        await handler(payload);
      }
    },
    listenerCount() {
      return [...handlers.values()].reduce((total, items) => total + items.size, 0);
    },
  };
}

function filesScreen(path, entries, activePreview = null) {
  return {
    workbench: {
      activePane: {
        id: "node_files",
        kind: "files",
        title: "Files",
        path,
      },
    },
    files: {
      workspaceId: "workspace_1",
      currentPath: path,
      parentPath: parentPath(path),
      breadcrumbs: breadcrumbsFor(path),
      entries,
      activePreview,
    },
  };
}

function parentPath(path) {
  const index = path.lastIndexOf("/");
  return index === -1 ? "" : path.slice(0, index);
}

function breadcrumbsFor(path) {
  const breadcrumbs = [{ label: "Files", path: "" }];
  if (!path) {
    return breadcrumbs;
  }
  let current = "";
  for (const part of path.split("/")) {
    current = current ? `${current}/${part}` : part;
    breadcrumbs.push({ label: part, path: current });
  }
  return breadcrumbs;
}

function terminalScreen(sessionId, status, output) {
  return {
    workbench: {
      activePane: {
        id: `terminal:${encodeURIComponent(sessionId)}`,
        kind: "terminal",
        title: "Shell",
        terminalId: sessionId,
        terminalStatus: status,
        columns: 120,
        rows: 40,
        output,
        transcript: terminalTranscript(sessionId, output),
        recentTranscript: terminalTranscript(sessionId, output),
        actions: {
          close: { id: "close-terminal", sessionId, disabled: status === "closed" },
          snapshot: { id: "snapshot-terminal", sessionId, disabled: status === "closed" },
        },
      },
    },
  };
}

function terminalTranscript(sessionId, output) {
  return output
    ? [{ sessionId, sequence: 1, direction: "output", data: output }]
    : [];
}

function createFakeWebSurfaceHost() {
  const handlers = new Map();
  return {
    configs: [],
    mount(config) {
      this.configs.push(config);
    },
    onNavigate(handler) {
      return addHandler(handlers, "navigate", handler);
    },
    onPopup(handler) {
      return addHandler(handlers, "popup", handler);
    },
    onDownload(handler) {
      return addHandler(handlers, "download", handler);
    },
    onPermission(handler) {
      return addHandler(handlers, "permission", handler);
    },
    emit(type, payload) {
      const event = {
        ...payload,
        prevented: false,
        denied: false,
        preventDefault() {
          this.prevented = true;
        },
        deny() {
          this.denied = true;
        },
      };
      for (const handler of handlers.get(type) ?? []) {
        handler(event);
      }
      return event;
    },
    listenerCount() {
      return [...handlers.values()].reduce((total, items) => total + items.size, 0);
    },
  };
}

function addHandler(handlers, type, handler) {
  const items = handlers.get(type) ?? new Set();
  items.add(handler);
  handlers.set(type, items);
  return () => {
    items.delete(handler);
  };
}

function pendingRequests() {
  return {
    pendingCount: 1,
    items: [
      {
        id: "approval_1",
        type: "approval",
        title: "Run checks",
        actions: [{ id: "approve", approvalId: "approval_1", status: "approved", disabled: false }],
      },
    ],
  };
}

function interactiveRequests() {
  return {
    pendingCount: 1,
    items: [
      {
        id: "prompt_1",
        type: "interactive",
        title: "Choose target",
        actions: [{ id: "answer", promptId: "prompt_1", choices: ["desktop", "daemon"], disabled: false }],
      },
    ],
  };
}

function agentView(status, requests) {
  return {
    selected: {
      header: {
        title: "generic / shell",
        subtitle: status,
        sessionId: "session_1",
        actions: status === "active"
          ? [{ id: "cancel", sessionId: "session_1", disabled: false }]
          : [{ id: "resume", sessionId: "session_1", disabled: false }],
      },
      timeline: {
        groups: [
          { role: "user", messages: [{ id: "message_1", text: "Start" }] },
          { role: "assistant", messages: [{ id: "message_2", text: "Ready" }] },
        ],
        latestVersion: 2,
      },
      requests,
      focus: null,
      empty: false,
    },
  };
}
