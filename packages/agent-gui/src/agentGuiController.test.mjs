import assert from "node:assert/strict";
import test from "node:test";

import { createAgentGuiController } from "./agentGuiController.mjs";

test("loads targets, sessions, messages, and requests into a complete view model", async () => {
  const calls = [];
  const api = createApi({
    calls,
    targets: [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }],
    sessions: [
      { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting", updatedAt: "2026-07-08T09:00:00.000Z" },
    ],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Build notes" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ],
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [{ id: "interactive_1", sessionId: "session_1", question: "Continue?", choices: ["yes"], status: "pending" }],
      },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });

  const view = await controller.load();

  assert.deepEqual(calls, [
    ["listTargets"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 0],
    ["listRequests", "session_1"],
  ]);
  assert.equal(view.targets.availableCount, 1);
  assert.equal(view.conversations.items[0].id, "session_1");
  assert.equal(view.selected.header.subtitle, "Waiting for user action");
  assert.equal(view.selected.requests.pendingCount, 2);
});


test("exposes focused message state for the selected session", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Approve command?" },
      ],
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", messageId: "message_2", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createAgentGuiController({
    api,
    workspaceId: "workspace_1",
    activeSessionId: "session_1",
    focusMessageId: "message_2",
    focusVersion: 2,
  });

  const view = await controller.load();

  assert.deepEqual(
    pickFocusPosition(view.selected.focus),
    {
      messageId: "message_2",
      version: 2,
      loaded: true,
      groupIndex: 1,
      messageIndex: 0,
    },
  );
  assert.equal(view.selected.focus.effect.targetId, "agent-message-message_2");
  assert.equal(view.selected.requests.items[0].focus.messageId, "message_2");
});

test("creates a session from the selected target and selects the new conversation", async () => {
  const calls = [];
  const api = createApi({
    calls,
    targets: [{ id: "generic.shell", provider: "generic", target: "shell", label: "Shell", status: "available" }],
    sessions: [],
    createdSession: { id: "session_new", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.createSessionFromSelectedTarget();

  assert.deepEqual(calls[2], ["createSession", "workspace_1", { provider: "generic", target: "shell" }]);
  assert.deepEqual(calls.slice(3), [
    ["listMessages", "session_new", 0],
    ["listRequests", "session_new"],
  ]);
  assert.equal(view.selected.header.sessionId, "session_new");
  assert.equal(view.conversations.items[0].id, "session_new");
});

test("sends composer input, merges returned messages, and refreshes pending requests", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    messagesBySession: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Existing" }],
    },
    sentMessages: [
      { id: "message_2", sessionId: "session_1", version: 2, role: "user", text: "Continue" },
      { id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Waiting for user action." },
    ],
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.sendText("session_1", "Continue");

	assert.deepEqual(calls.slice(-4), [
		["sendInput", "session_1", "Continue"],
		["listSessions", "workspace_1"],
		["listMessages", "session_1", 3],
		["listRequests", "session_1"],
	]);
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(view.selected.requests.pendingCount, 1);
});

test("rejects composer input when the session is not active before calling api", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ],
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  await assert.rejects(
    () => controller.sendText("session_1", "Continue"),
    /agent session is not active/,
  );

  assert.deepEqual(calls, [
    ["listTargets"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 0],
    ["listRequests", "session_1"],
  ]);
});

test("refreshes session status after input creates pending user actions", async () => {
	const calls = [];
	const api = createApi({
		calls,
		sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Existing" }],
    },
    sentMessages: [
      { id: "message_2", sessionId: "session_1", version: 2, role: "user", text: "Continue" },
      { id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Waiting for user action." },
    ],
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.sendText("session_1", "Continue");

	assert.deepEqual(calls.slice(-4), [
		["sendInput", "session_1", "Continue"],
		["listSessions", "workspace_1"],
		["listMessages", "session_1", 3],
		["listRequests", "session_1"],
	]);
	assert.equal(view.selected.header.subtitle, "Waiting for user action");
	assert.deepEqual(view.selected.header.actions, [{ id: "resume", sessionId: "session_1", disabled: false }]);
});

test("loads message increments after sending composer input", async () => {
	const calls = [];
	const api = createApi({
		calls,
		sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
		messagesBySession: {
			session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Existing" }],
		},
		sentMessages: [
			{ id: "message_2", sessionId: "session_1", version: 2, role: "user", text: "Continue" },
			{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Working." },
		],
		messagesForList(sessionId, afterVersion) {
			if (sessionId === "session_1" && afterVersion === 3) {
				return [{ id: "message_4", sessionId: "session_1", version: 4, role: "assistant", text: "Finished." }];
			}
			return this.messagesBySession?.[sessionId] ?? [];
		},
		requestsBySession: {
			session_1: { approvals: [], interactive: [] },
		},
	});
	const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
	await controller.load();

	const view = await controller.sendText("session_1", "Continue");

	assert.deepEqual(calls.slice(-4), [
		["sendInput", "session_1", "Continue"],
		["listSessions", "workspace_1"],
		["listMessages", "session_1", 3],
		["listRequests", "session_1"],
	]);
	assert.deepEqual(
		view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
		["message_1", "message_2", "message_3", "message_4"],
	);
});

test("resolves approvals and answers prompts, then refreshes session details", async () => {
	const calls = [];
	let continuationLoads = 0;
	const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesForList(sessionId, afterVersion) {
      if (sessionId !== "session_1") {
        return [];
      }
      if (afterVersion === 0) {
        return [
          { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
          { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
        ];
      }
      continuationLoads += 1;
      return continuationLoads === 2
        ? [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued." }]
        : [];
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [{ id: "interactive_1", sessionId: "session_1", question: "Continue?", choices: ["yes"], status: "pending" }],
      },
    },
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    refreshedRequests: { approvals: [], interactive: [] },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  let view = await controller.resolveApproval("session_1", "approval_1", "approved");
  view = await controller.answerInteractive("session_1", "interactive_1", "yes");

  assert.deepEqual(calls.slice(-8), [
    ["resolveApproval", "approval_1", "approved"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 2],
    ["listRequests", "session_1"],
    ["answerInteractive", "interactive_1", "yes"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 2],
    ["listRequests", "session_1"],
  ]);
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
	assert.equal(view.selected.header.subtitle, "active");
	assert.equal(view.selected.requests.pendingCount, 0);
});

test("rejects invalid approval status before calling api", async () => {
	const calls = [];
	const api = createApi({
		calls,
		sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
		messagesBySession: {
			session_1: [
				{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
				{ id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Approve command?" },
			],
		},
		requestsBySession: {
			session_1: {
				approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
				interactive: [],
			},
		},
	});
	const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
	await controller.load();
	const beforeCalls = calls.length;

	await assert.rejects(
		() => controller.resolveApproval("session_1", "approval_1", "maybe"),
		/approval status must be approved or denied/,
	);

	assert.equal(calls.length, beforeCalls);
	assert.equal(controller.getView().selected.requests.pendingCount, 1);
});

test("rejects interactive answers outside available choices before calling api", async () => {
	const calls = [];
	const api = createApi({
		calls,
		sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
		messagesBySession: {
			session_1: [
				{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
				{ id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Choose target." },
			],
		},
		requestsBySession: {
			session_1: {
				approvals: [],
				interactive: [{ id: "interactive_1", sessionId: "session_1", question: "Choose target", choices: ["desktop", "daemon"], status: "pending" }],
			},
		},
	});
	const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
	await controller.load();
	const beforeCalls = calls.length;

	await assert.rejects(
		() => controller.answerInteractive("session_1", "interactive_1", "mobile"),
		/interactive answer must match one of the choices/,
	);

	assert.equal(calls.length, beforeCalls);
	assert.equal(controller.getView().selected.requests.pendingCount, 1);
});

test("cancels an active session and refreshes the selected view", async () => {
	const calls = [];
	const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    messagesBySession: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }],
    },
    canceledSession: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "canceled" },
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "canceled" }],
    refreshedRequests: { approvals: [], interactive: [] },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.cancelSession("session_1");

  assert.deepEqual(calls.slice(-4), [
    ["cancelSession", "session_1"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 1],
    ["listRequests", "session_1"],
  ]);
  assert.equal(view.selected.header.subtitle, "canceled");
  assert.deepEqual(view.selected.header.actions, [{ id: "resume", sessionId: "session_1", disabled: false }]);
});

test("resumes a stopped session and refreshes the selected view", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "canceled" }],
    messagesBySession: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }],
    },
    resumedSession: { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" },
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    refreshedRequests: { approvals: [], interactive: [] },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.resumeSession("session_1");

  assert.deepEqual(calls.slice(-4), [
    ["resumeSession", "session_1"],
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 1],
    ["listRequests", "session_1"],
  ]);
  assert.equal(view.selected.header.subtitle, "active");
  assert.deepEqual(view.selected.header.actions, [{ id: "cancel", sessionId: "session_1", disabled: false }]);
});

test("runs conversation row actions and refreshes the selected view", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [
      { id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active", pinned: false, updatedAt: "2026-07-08T09:30:00.000Z" },
      { id: "session_2", workspaceId: "workspace_1", provider: "codex", target: "local", status: "canceled", pinned: true, updatedAt: "2026-07-08T09:20:00.000Z" },
    ],
    messagesBySession: {
      session_1: [{ id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" }],
      session_2: [{ id: "message_2", sessionId: "session_2", version: 1, role: "assistant", text: "Paused" }],
    },
    requestsBySession: {
      session_1: { approvals: [], interactive: [] },
      session_2: { approvals: [], interactive: [] },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1", activeSessionId: "session_1" });
  await controller.load();

  let view = await controller.runConversationAction({ id: "pin", sessionId: "session_1" });
  assert.equal(view.conversations.items.find((item) => item.id === "session_1").pinned, true);

  view = await controller.runConversationAction({ id: "unpin", sessionId: "session_2" });
  assert.equal(view.conversations.items.find((item) => item.id === "session_2").pinned, false);

  view = await controller.runConversationAction({ id: "resume", sessionId: "session_2" });
  assert.equal(view.conversations.items.find((item) => item.id === "session_2").status, "active");

  view = await controller.runConversationAction({ id: "open_window", sessionId: "session_2" });
  assert.equal(view.selected.header.sessionId, "session_2");

  view = await controller.runConversationAction({ id: "hide", sessionId: "session_2" });
  assert.equal(view.conversations.items.some((item) => item.id === "session_2"), false);
  assert.equal(view.selected.header.sessionId, "session_1");

  view = await controller.runConversationAction({ id: "delete", sessionId: "session_2" });
  assert.equal(view.conversations.items.some((item) => item.id === "session_2"), false);
  assert.equal(view.selected.header.sessionId, "session_1");
  assert.deepEqual(
    calls.filter((call) => ["pinSession", "unpinSession", "resumeSession", "hideSession", "deleteSession"].includes(call[0])),
    [
      ["pinSession", "session_1"],
      ["unpinSession", "session_2"],
      ["resumeSession", "session_2"],
      ["hideSession", "session_2"],
      ["deleteSession", "session_2"],
    ],
  );
});

test("refreshes the active session after live workspace updates", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ],
    },
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    messagesForList(sessionId, afterVersion) {
      if (sessionId === "session_1" && afterVersion === 2) {
        return [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued." }];
      }
      return [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ];
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
    refreshedRequests: { approvals: [], interactive: [] },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.refreshActiveSession();

  assert.deepEqual(calls.slice(-3), [
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 2],
    ["listRequests", "session_1"],
  ]);
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(view.selected.header.subtitle, "active");
  assert.equal(view.selected.requests.pendingCount, 0);
});

test("refreshes the selected session when a matching agent event arrives", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ],
    },
    refreshedSessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "active" }],
    messagesForList(sessionId, afterVersion) {
      if (sessionId === "session_1" && afterVersion === 2) {
        return [{ id: "message_3", sessionId: "session_1", version: 3, role: "assistant", text: "Continued." }];
      }
      return this.messagesBySession?.[sessionId] ?? [];
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
    refreshedRequests: { approvals: [], interactive: [] },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();

  const view = await controller.handleWorkspaceEvent({
    topic: "agent.message.changed",
    workspaceId: "workspace_1",
    payload: { sessionId: "session_1", version: 3 },
  });

  assert.deepEqual(calls.slice(-3), [
    ["listSessions", "workspace_1"],
    ["listMessages", "session_1", 2],
    ["listRequests", "session_1"],
  ]);
  assert.deepEqual(
    view.selected.timeline.groups.flatMap((group) => group.messages.map((message) => message.id)),
    ["message_1", "message_2", "message_3"],
  );
  assert.equal(view.selected.header.subtitle, "active");
  assert.equal(view.selected.requests.pendingCount, 0);
});

test("ignores unrelated workspace events without refreshing", async () => {
  const calls = [];
  const api = createApi({
    calls,
    sessions: [{ id: "session_1", workspaceId: "workspace_1", provider: "generic", target: "shell", status: "waiting" }],
    messagesBySession: {
      session_1: [
        { id: "message_1", sessionId: "session_1", version: 1, role: "user", text: "Start" },
        { id: "message_2", sessionId: "session_1", version: 2, role: "assistant", text: "Waiting for user action." },
      ],
    },
    requestsBySession: {
      session_1: {
        approvals: [{ id: "approval_1", sessionId: "session_1", kind: "command", summary: "Run tests", status: "pending" }],
        interactive: [],
      },
    },
  });
  const controller = createAgentGuiController({ api, workspaceId: "workspace_1" });
  await controller.load();
  const beforeCalls = calls.length;

  const view = await controller.handleWorkspaceEvent({
    topic: "agent.request.changed",
    workspaceId: "workspace_2",
    payload: { sessionId: "session_1" },
  });

  assert.equal(calls.length, beforeCalls);
  assert.equal(view.selected.requests.pendingCount, 1);
});

function createApi(config) {
  const state = {
    sessions: config.sessions ?? [],
    requestsBySession: config.requestsBySession ?? {},
    listSessionsCount: 0,
  };
  return {
    async listTargets() {
      config.calls.push(["listTargets"]);
      return config.targets ?? [];
    },
    async listSessions(workspaceId) {
      config.calls.push(["listSessions", workspaceId]);
      state.listSessionsCount += 1;
      if (state.listSessionsCount > 1 && config.refreshedSessions) {
        return config.refreshedSessions;
      }
      return state.sessions;
    },
    async listMessages(sessionId, afterVersion) {
      config.calls.push(["listMessages", sessionId, afterVersion]);
      if (config.messagesForList) {
        return config.messagesForList(sessionId, afterVersion);
      }
      return config.messagesBySession?.[sessionId] ?? [];
    },
    async listRequests(sessionId) {
      config.calls.push(["listRequests", sessionId]);
      return config.refreshedRequests ?? state.requestsBySession[sessionId] ?? { approvals: [], interactive: [] };
    },
    async createSession(workspaceId, input) {
      config.calls.push(["createSession", workspaceId, input]);
      state.sessions = [config.createdSession, ...state.sessions];
      return config.createdSession;
    },
    async sendInput(sessionId, text) {
      config.calls.push(["sendInput", sessionId, text]);
      return config.sentMessages ?? [];
    },
    async resolveApproval(approvalId, status) {
      config.calls.push(["resolveApproval", approvalId, status]);
      return { id: approvalId, status };
    },
    async answerInteractive(promptId, answer) {
      config.calls.push(["answerInteractive", promptId, answer]);
      return { id: promptId, status: "answered", answer };
    },
    async cancelSession(sessionId) {
      config.calls.push(["cancelSession", sessionId]);
      return config.canceledSession;
    },
    async resumeSession(sessionId) {
      config.calls.push(["resumeSession", sessionId]);
      if (config.resumedSession) {
        state.sessions = upsertSession(state.sessions, config.resumedSession);
        return config.resumedSession;
      }
      const session = updateSession(state, sessionId, { status: "active" });
      return session;
    },
    async pinSession(sessionId) {
      config.calls.push(["pinSession", sessionId]);
      return updateSession(state, sessionId, { pinned: true });
    },
    async unpinSession(sessionId) {
      config.calls.push(["unpinSession", sessionId]);
      return updateSession(state, sessionId, { pinned: false });
    },
    async hideSession(sessionId) {
      config.calls.push(["hideSession", sessionId]);
      return updateSession(state, sessionId, { status: "hidden" });
    },
    async deleteSession(sessionId) {
      config.calls.push(["deleteSession", sessionId]);
      const session = state.sessions.find((item) => item.id === sessionId) ?? { id: sessionId, status: "deleted" };
      state.sessions = state.sessions.filter((item) => item.id !== sessionId);
      return { ...session, status: "deleted" };
    },
  };
}

function updateSession(state, sessionId, patch) {
  const current = state.sessions.find((session) => session.id === sessionId);
  if (!current) {
    throw new Error("session was not found");
  }
  const next = { ...current, ...patch };
  state.sessions = upsertSession(state.sessions, next);
  return next;
}

function upsertSession(sessions, session) {
  const byId = new Map(sessions.map((item) => [item.id, item]));
  byId.set(session.id, session);
  return [...byId.values()];
}

function pickFocusPosition(focus) {
  return {
    messageId: focus.messageId,
    version: focus.version,
    loaded: focus.loaded,
    groupIndex: focus.groupIndex,
    messageIndex: focus.messageIndex,
  };
}
