import assert from "node:assert/strict";
import test from "node:test";

import { createAgentPaneController } from "./agentPaneController.mjs";

test("routes agent pane text and request actions through the workspace screen controller", async () => {
  const calls = [];
  const screenController = {
    async sendAgentText(sessionId, text, options) {
      calls.push(["sendAgentText", sessionId, text, options]);
      return agentResult("active", 0);
    },
    async resolveAgentApproval(sessionId, approvalId, status, options) {
      calls.push(["resolveAgentApproval", sessionId, approvalId, status, options]);
      return agentResult("waiting", 1);
    },
    async answerAgentInteractive(sessionId, promptId, answer, options) {
      calls.push(["answerAgentInteractive", sessionId, promptId, answer, options]);
      return agentResult("active", 0);
    },
    async runAgentActivityAction(action, options) {
      calls.push(["runAgentActivityAction", action, options]);
      if (action.id === "open_terminal") {
        return {
          screen: {
            workbench: { activePane: { kind: "terminal", terminalId: action.terminalId } },
          },
        };
      }
      return {
        screen: {
          workbench: { activePane: { kind: "files", path: "notes" } },
          files: { activePreview: { path: action.path } },
        },
      };
    },
  };
  const controller = createAgentPaneController({
    screenController,
    sessionId: "session_1",
    nodeState: { messageId: "message_2", version: 2 },
  });

  let result = await controller.sendText("Run checks");
  assert.equal(result.view.selected.header.subtitle, "active");

  result = await controller.runRequestAction({
    type: "approval",
    action: { id: "approve", approvalId: "approval_1", status: "approved" },
  });
  assert.equal(result.view.selected.requests.pendingCount, 1);

  result = await controller.runRequestAction({
    type: "interactive",
    action: { id: "answer", promptId: "prompt_1" },
    answer: "yes",
  });
  assert.equal(result.view.selected.requests.pendingCount, 0);

  result = await controller.runActivityAction({ id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" });
  assert.equal(result.screen.workbench.activePane.kind, "files");
  assert.equal(result.screen.files.activePreview.path, "notes/today.md");

  result = await controller.runActivityAction({ id: "open_terminal", terminalId: "terminal_1", sessionId: "session_1", messageId: "message_2" });
  assert.equal(result.screen.workbench.activePane.kind, "terminal");
  assert.equal(result.screen.workbench.activePane.terminalId, "terminal_1");
  assert.deepEqual(calls, [
    ["sendAgentText", "session_1", "Run checks", { messageId: "message_2", version: 2 }],
    ["resolveAgentApproval", "session_1", "approval_1", "approved", { messageId: "message_2", version: 2 }],
    ["answerAgentInteractive", "session_1", "prompt_1", "yes", { messageId: "message_2", version: 2 }],
    ["runAgentActivityAction", { id: "open_file", path: "notes/today.md", sessionId: "session_1", messageId: "message_2" }, { messageId: "message_2", version: 2 }],
    ["runAgentActivityAction", { id: "open_terminal", terminalId: "terminal_1", sessionId: "session_1", messageId: "message_2" }, { messageId: "message_2", version: 2 }],
  ]);
});

test("routes lifecycle actions through the workspace screen controller", async () => {
  const calls = [];
  const screenController = {
    async cancelAgentSession(sessionId, options) {
      calls.push(["cancelAgentSession", sessionId, options]);
      return agentResult("canceled", 0);
    },
    async resumeAgentSession(sessionId, options) {
      calls.push(["resumeAgentSession", sessionId, options]);
      return agentResult("active", 0);
    },
  };
  const controller = createAgentPaneController({
    screenController,
    sessionId: "session_1",
    nodeState: { messageId: "message_3", version: "3" },
  });

  let result = await controller.runHeaderAction({ id: "cancel" });
  assert.equal(result.view.selected.header.subtitle, "canceled");

  result = await controller.runHeaderAction({ id: "resume" });
  assert.equal(result.view.selected.header.subtitle, "active");
  assert.deepEqual(calls, [
    ["cancelAgentSession", "session_1", { messageId: "message_3", version: 3 }],
    ["resumeAgentSession", "session_1", { messageId: "message_3", version: 3 }],
  ]);
});

test("rejects unsupported pane actions before calling the workspace screen controller", async () => {
  const screenController = {
    async sendAgentText() {
      throw new Error("send should not be called");
    },
    async resolveAgentApproval() {
      throw new Error("approval should not be called");
    },
  };
  const controller = createAgentPaneController({ screenController, sessionId: "session_1" });

  await assert.rejects(
    () => controller.sendText("   "),
    /agent text is required/,
  );
  await assert.rejects(
    () => controller.runRequestAction({ type: "approval", action: { id: "archive" } }),
    /agent request action is not supported/,
  );
  await assert.rejects(
    () => controller.runHeaderAction({ id: "delete" }),
    /agent header action is not supported/,
  );
});

function agentResult(status, pendingCount) {
  return {
    view: {
      selected: {
        header: { sessionId: "session_1", subtitle: status },
        requests: { pendingCount },
      },
    },
    screen: {
      workbench: { activePane: { kind: "agent", sessionId: "session_1" } },
    },
  };
}
