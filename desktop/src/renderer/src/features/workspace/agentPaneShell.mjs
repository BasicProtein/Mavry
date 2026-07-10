import { createAgentPaneController } from "./agentPaneController.mjs";
import { buildAgentPaneViewModel } from "./agentPaneViewModel.mjs";

export function createAgentPaneShell({
  paneId = "",
  view,
  screenController,
  nodeState = {},
}) {
  let currentView = view;
  let currentModel = buildAgentPaneViewModel(currentView);

  return {
    render() {
      return buildFrame(paneId, currentModel);
    },
    async submitText(text) {
      const controller = controllerFor(screenController, currentModel, nodeState);
      const result = await controller.sendText(text);
      updateView(result?.view);
      return buildFrame(paneId, currentModel);
    },
    async runHeaderCommand(command) {
      const controller = controllerFor(screenController, currentModel, nodeState);
      const result = await controller.runHeaderAction(command?.action ?? command?.run?.action ?? command);
      updateView(result?.view);
      return buildFrame(paneId, currentModel);
    },
    async runConversationCommand(command) {
      const controller = controllerFor(screenController, currentModel, nodeState);
      const result = await controller.runConversationAction(command?.action ?? command?.run?.action ?? command);
      updateView(result?.view);
      return buildFrame(paneId, currentModel);
    },
    async runRequestControl(control, answer = "") {
      const controller = controllerFor(screenController, currentModel, nodeState);
      const run = control?.run ?? {};
      const result = await controller.runRequestAction({
        type: run.type,
        action: run.action,
        answer,
      });
      updateView(result?.view);
      return buildFrame(paneId, currentModel);
    },
    async runRequestFocus(focus) {
      const controller = controllerFor(screenController, currentModel, nodeState);
      const result = await controller.runRequestFocus(focus?.run?.action ?? focus);
      updateView(result?.view);
      return buildFrame(paneId, currentModel);
    },
    async runActivityCommand(command) {
      const controller = controllerFor(screenController, currentModel, nodeState);
      return controller.runActivityAction(command?.action ?? command?.run?.action ?? command);
    },
  };

  function updateView(nextView) {
    if (nextView) {
      currentView = nextView;
      currentModel = buildAgentPaneViewModel(currentView);
    }
  }
}

function buildFrame(paneId, model) {
  const requestsVisible = (model.requests?.pendingCount ?? 0) > 0;
  return {
    paneId,
    empty: Boolean(model.empty),
    regions: [
      { id: "header", kind: "agent-header", visible: Boolean(model.header) },
      { id: "requests", kind: "agent-requests", visible: requestsVisible },
      { id: "timeline", kind: "agent-timeline", visible: !model.empty },
      { id: "composer", kind: "agent-composer", visible: !model.empty },
    ],
    header: model.header ? buildHeader(model.header) : null,
    conversations: buildConversations(model.conversations),
    requests: buildRequests(model.requests),
    timeline: cloneTimeline(model.timeline),
    composer: buildComposer(model.composer),
    effects: model.focusEffect ? [{ ...model.focusEffect }] : [],
  };
}

function buildConversations(conversations) {
  return {
    items: (conversations?.items ?? []).map((item) => ({
      ...item,
      actions: (item.actions ?? []).map((action) => ({
        ...action,
        run: {
          type: action.run?.type,
          action: cloneAction(action.run?.action),
        },
      })),
    })),
  };
}

function buildHeader(header) {
  return {
    ...header,
    commands: (header.commands ?? []).map((command) => ({
      id: command.id,
      label: command.label,
      disabled: Boolean(command.disabled),
      run: {
        type: "agent.header",
        action: cloneAction(command.action),
      },
    })),
  };
}

function buildRequests(requests) {
  const items = (requests?.items ?? []).map((item) => ({
    ...item,
    focus: item.focus ? {
      ...item.focus,
      run: {
        type: item.focus.run?.type,
        action: cloneAction(item.focus.run?.action),
      },
    } : undefined,
    controls: (item.controls ?? []).map((control) => ({
      ...control,
      run: {
        type: control.run?.type,
        action: cloneAction(control.run?.action),
      },
      choices: control.choices ? [...control.choices] : control.choices,
    })),
  }));
  return {
    items,
    pendingCount: Number(requests?.pendingCount ?? items.length),
  };
}

function buildComposer(composer) {
  const sendAction = cloneAction(composer?.sendAction);
  return {
    sessionId: composer?.sessionId ?? "",
    placeholder: composer?.placeholder ?? "",
    sendAction,
    submit: {
      type: "agent.composer",
      action: sendAction,
    },
  };
}

function controllerFor(screenController, model, nodeState) {
  return createAgentPaneController({
    screenController,
    sessionId: model.header?.sessionId ?? model.composer?.sessionId ?? "",
    nodeState,
  });
}

function cloneTimeline(timeline) {
  return {
    groups: (timeline?.groups ?? []).map((group) => ({
      ...group,
      messages: (group.messages ?? []).map((message) => ({ ...message })),
    })),
    latestVersion: Number(timeline?.latestVersion ?? 0),
  };
}

function cloneAction(action) {
  const cloned = { ...(action ?? {}) };
  if (action?.choices) {
    cloned.choices = [...action.choices];
  }
  return cloned;
}
