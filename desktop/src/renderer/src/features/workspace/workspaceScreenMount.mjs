export function attachWorkspaceScreen({
  controller,
  host,
}) {
  if (!host) {
    throw new Error("workspace screen host is required");
  }
  if (!controller) {
    throw new Error("workspace screen controller is required");
  }

  const disposers = [];
  render(host, controller.getScreen?.());

  addHandler(disposers, host.onRefresh, async () => {
    render(host, await controller.refresh());
  });
  addHandler(disposers, host.onAppFactoryCreate, async (event) => {
    render(host, frameFromResult(await controller.createAppFactoryJob(event ?? {})));
  });
  addHandler(disposers, host.onAppFactoryPrimaryAction, async (event) => {
    render(host, frameFromResult(await controller.runAppFactoryPrimaryAction(requiredValue(event?.jobId ?? event?.id, "app factory job id is required"))));
  });
  addHandler(disposers, host.onAppFactorySecondaryAction, async (event) => {
    render(host, frameFromResult(await controller.runAppFactorySecondaryAction(requiredValue(event?.jobId ?? event?.id, "app factory job id is required"))));
  });
  addHandler(disposers, host.onAppFactoryAction, async (event) => {
    const jobId = requiredValue(event?.jobId ?? event?.id, "app factory job id is required");
    render(host, frameFromResult(await controller.runAppFactoryAction(jobId, event?.action ?? event?.command ?? event)));
  });
  addHandler(disposers, host.onAppCenterAction, async (event) => {
    const appId = requiredValue(event?.appId ?? event?.id, "workspace app id is required");
    render(host, frameFromResult(await controller.runAppCenterAction(appId, event?.action ?? event?.command ?? event)));
  });

  return {
    mounted: true,
    detach() {
      while (disposers.length) {
        disposers.pop()?.();
      }
    },
  };
}

function frameFromResult(result) {
  return result?.screen ?? result;
}

function addHandler(disposers, register, handler) {
  if (typeof register !== "function") {
    return;
  }
  const dispose = register(handler);
  if (typeof dispose === "function") {
    disposers.push(dispose);
  }
}

function render(host, screen) {
  if (screen) {
    host.render?.(screen);
  }
}

function requiredValue(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}
