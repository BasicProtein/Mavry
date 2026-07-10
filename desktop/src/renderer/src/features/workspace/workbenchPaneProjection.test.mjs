import assert from "node:assert/strict";
import test from "node:test";

import { buildWorkbenchPaneProjection } from "./workbenchPaneProjection.mjs";

test("projects the active agent node with session state and focus", () => {
  const state = {
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 4,
        activeNode: "agent-session:agent_session_1",
        nodes: [
          { id: "node_files", kind: "files", title: "Files" },
          {
            id: "agent-session:agent_session_1",
            kind: "agent",
            title: "Agent",
            state: { messageId: "message_2", version: "2" },
          },
        ],
      },
    },
    agentSessions: {
      agent_session_1: { id: "agent_session_1", status: "waiting", provider: "generic", target: "shell" },
    },
    agentMessages: {
      agent_session_1: [
        { id: "message_1", sessionId: "agent_session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "agent_session_1", version: 2, role: "assistant", text: "Approve command?" },
      ],
    },
    agentRequests: {
      agent_session_1: {
        approvals: [{ id: "approval_1", messageId: "message_2", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [{ id: "prompt_1", messageId: "message_2", question: "Continue?", choices: ["yes"], status: "pending" }],
      },
    },
  };

  const projection = buildWorkbenchPaneProjection(state, "workspace_1");

  assert.deepEqual(projection.tabs.map((tab) => [tab.id, tab.kind, tab.active]), [
    ["node_files", "files", false],
    ["agent-session:agent_session_1", "agent", true],
  ]);
  assert.deepEqual(projection.activePane, {
    id: "agent-session:agent_session_1",
    kind: "agent",
    title: "Agent",
    closable: true,
    sessionId: "agent_session_1",
    sessionStatus: "waiting",
    pendingRequestCount: 2,
    focus: { messageId: "message_2", version: 2 },
    agentPane: {
      header: {
        title: "generic / shell",
        subtitle: "Waiting for user action",
        sessionId: "agent_session_1",
        commands: [{ id: "resume", label: "Resume", action: { id: "resume", sessionId: "agent_session_1", disabled: false }, disabled: false }],
      },
      composer: {
        sessionId: "agent_session_1",
        placeholder: "Message generic / shell",
        sendAction: { id: "send-text", sessionId: "agent_session_1", disabled: true },
      },
      requestCount: 2,
      requestControls: [
        ["approval_1", ["approve", "deny"]],
        ["prompt_1", ["answer"]],
      ],
      focusEffect: {
        id: "focus-message",
        targetId: "agent-message-message_2",
        behavior: "scroll-into-view",
        block: "center",
        highlight: "agent-message-focus-message_2-v2",
      },
    },
  });
});

test("projects terminal, file, app, and browser panes from node state", () => {
  const state = {
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 2,
        activeNode: "terminal:terminal_1",
        nodes: [
          { id: "terminal:terminal_1", kind: "terminal", title: "Shell" },
          { id: "node_files", kind: "files", title: "Files", state: { path: "src" } },
          { id: "app:app_1", kind: "app", title: "Notes", state: { runtimeUrl: "http://127.0.0.1:49100" } },
          { id: "browser:preview_1", kind: "browser", title: "Preview", state: { url: "http://localhost:5173" } },
        ],
      },
    },
    terminalSessions: {
      terminal_1: {
        id: "terminal_1",
        status: "running",
        columns: 120,
        rows: 40,
        output: "ready\npwd\nE:/Project\n",
        transcript: [
          { sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" },
          { sessionId: "terminal_1", sequence: 2, direction: "input", data: "pwd\n" },
          { sessionId: "terminal_1", sequence: 3, direction: "output", data: "E:/Project\n" },
        ],
      },
    },
  };

  const projection = buildWorkbenchPaneProjection(state, "workspace_1");

  assert.deepEqual(projection.activePane, {
    id: "terminal:terminal_1",
    kind: "terminal",
    title: "Shell",
    closable: true,
    terminalId: "terminal_1",
    terminalStatus: "running",
    columns: 120,
    rows: 40,
    output: "ready\npwd\nE:/Project\n",
    transcript: [
      { sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" },
      { sessionId: "terminal_1", sequence: 2, direction: "input", data: "pwd\n" },
      { sessionId: "terminal_1", sequence: 3, direction: "output", data: "E:/Project\n" },
    ],
    recentTranscript: [
      { sessionId: "terminal_1", sequence: 1, direction: "output", data: "ready\n" },
      { sessionId: "terminal_1", sequence: 2, direction: "input", data: "pwd\n" },
      { sessionId: "terminal_1", sequence: 3, direction: "output", data: "E:/Project\n" },
    ],
    actions: {
      close: { id: "close-terminal", sessionId: "terminal_1", disabled: false },
      snapshot: { id: "snapshot-terminal", sessionId: "terminal_1", disabled: false },
    },
  });
  assert.deepEqual(projection.tabs.map((tab) => tab.title), ["Shell", "Files", "Notes", "Preview"]);
  assert.deepEqual(projection.panesById.node_files, {
    id: "node_files",
    kind: "files",
    title: "Files",
    closable: true,
    path: "src",
  });
  assert.equal(projection.panesById["app:app_1"].runtimeUrl, "http://127.0.0.1:49100");
  assert.deepEqual(projection.panesById["app:app_1"].webSurface, {
    kind: "app",
    ownerId: "app_1",
    title: "Notes",
    url: "http://127.0.0.1:49100/",
    origin: "http://127.0.0.1:49100",
    allowedHosts: ["127.0.0.1"],
    navigation: "same-origin",
    popups: "blocked",
    downloads: "blocked",
    devtools: "disabled",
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
  });
  assert.equal(projection.panesById["browser:preview_1"].url, "http://localhost:5173");
  assert.equal(projection.panesById["browser:preview_1"].webSurface.origin, "http://localhost:5173");
});

test("returns an empty pane projection when the active node is missing", () => {
  const projection = buildWorkbenchPaneProjection({
    workbenchSnapshots: {
      workspace_1: {
        workspaceId: "workspace_1",
        version: 1,
        activeNode: "missing_node",
        nodes: [{ id: "node_files", kind: "files", title: "Files" }],
      },
    },
  }, "workspace_1");

  assert.equal(projection.activePane, null);
  assert.deepEqual(projection.tabs, [{ id: "node_files", kind: "files", title: "Files", active: false, closable: true }]);
});
