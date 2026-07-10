import { createWebSurfaceController } from "./webSurfaceController.mjs";

export function attachWebSurface({ pane, host, onBlocked = () => {} }) {
  if (!pane?.webSurface) {
    return inertMount();
  }
  if (!host) {
    throw new Error("web surface host is required");
  }

  const controller = createWebSurfaceController({ webSurface: pane.webSurface });
  const disposers = [];
  host.mount?.(controller.mountConfig());

  addHandler(disposers, host.onNavigate, (event) => {
    const decision = controller.decideNavigation(event.url);
    if (decision.action === "block") {
      prevent(event);
      reportBlocked(onBlocked, pane, "navigate", event, decision);
    }
  });
  addHandler(disposers, host.onPopup, (event) => {
    const decision = controller.decidePopup(event.url);
    if (decision.action === "block") {
      prevent(event);
      reportBlocked(onBlocked, pane, "popup", event, decision);
    }
  });
  addHandler(disposers, host.onDownload, (event) => {
    const decision = controller.decideDownload(event.url);
    if (decision.action === "block") {
      prevent(event);
      reportBlocked(onBlocked, pane, "download", event, decision);
    }
  });
  addHandler(disposers, host.onPermission, (event) => {
    const decision = controller.decidePermission(event.permission);
    if (decision.action === "deny") {
      deny(event);
      reportBlocked(onBlocked, pane, "permission", event, decision);
    }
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

function addHandler(disposers, register, handler) {
  if (typeof register !== "function") {
    return;
  }
  const dispose = register(handler);
  if (typeof dispose === "function") {
    disposers.push(dispose);
  }
}

function reportBlocked(onBlocked, pane, type, event, decision) {
  onBlocked({
    type,
    paneId: pane.id ?? "",
    kind: pane.kind ?? "",
    ownerId: pane.webSurface?.ownerId ?? "",
    url: event.url ?? "",
    permission: event.permission ?? "",
    reason: decision.reason,
  });
}

function prevent(event) {
  event.preventDefault?.();
}

function deny(event) {
  event.deny?.();
  prevent(event);
}

function inertMount() {
  return {
    mounted: false,
    detach() {},
  };
}
