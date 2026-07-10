import { createAgentPaneShell } from "./agentPaneShell.mjs";

export function createWorkbenchPaneShell({
  screen,
  view,
  screenController,
}) {
  const activePane = screen?.workbench?.activePane ?? null;
  if (activePane?.kind !== "agent") {
    return inertPaneShell(activePane);
  }

  const agentShell = createAgentPaneShell({
    paneId: activePane.id ?? "",
    view,
    screenController,
    nodeState: activePane.focus ?? {},
  });

  return {
    get agent() {
      return {
        submitText: async (text) => {
          await agentShell.submitText(text);
          return buildAgentFrame(activePane, agentShell);
        },
        runHeaderCommand: async (command) => {
          await agentShell.runHeaderCommand(command);
          return buildAgentFrame(activePane, agentShell);
        },
        runConversationCommand: async (command) => {
          await agentShell.runConversationCommand(command);
          return buildAgentFrame(activePane, agentShell);
        },
        runRequestControl: async (control, answer = "") => {
          await agentShell.runRequestControl(control, answer);
          return buildAgentFrame(activePane, agentShell);
        },
        runRequestFocus: async (focus) => {
          await agentShell.runRequestFocus(focus);
          return buildAgentFrame(activePane, agentShell);
        },
        runActivityCommand: async (command) => agentShell.runActivityCommand(command),
      };
    },
    render() {
      return buildAgentFrame(activePane, agentShell);
    },
  };
}

function buildAgentFrame(pane, agentShell) {
  return {
    kind: "agent",
    pane: clonePane(pane),
    agent: agentShell.render(),
  };
}

function inertPaneShell(pane) {
  return {
    agent: null,
    render() {
      return {
        kind: pane?.kind ?? "",
        pane: clonePane(pane),
        agent: null,
      };
    },
  };
}

function clonePane(pane) {
  if (!pane) {
    return null;
  }
  const cloned = { ...pane };
  if (pane.focus) {
    cloned.focus = { ...pane.focus };
  }
  if (pane.agentPane) {
    cloned.agentPane = { ...pane.agentPane };
  }
  if (pane.webSurface) {
    cloned.webSurface = { ...pane.webSurface };
  }
  return cloned;
}
