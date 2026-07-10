export function createWebSurfaceController({ webSurface }) {
  const surface = webSurface ?? {};

  return {
    decideNavigation(url) {
      const parsed = parseUrl(url);
      if (!parsed) {
        return { action: "block", reason: "invalid-url" };
      }
      if (!hostAllowed(surface, parsed.hostname)) {
        return { action: "block", reason: "host-not-allowed" };
      }
      if (surface.navigation === "same-origin" && parsed.origin !== surface.origin) {
        return { action: "block", reason: "origin-mismatch" };
      }
      return { action: "allow", reason: "same-origin" };
    },
    decidePopup() {
      if (surface.popups === "blocked" || surface.sandbox?.newWindows === false) {
        return { action: "block", reason: "popups-blocked" };
      }
      return { action: "allow", reason: "popups-allowed" };
    },
    decideDownload() {
      if (surface.downloads === "blocked") {
        return { action: "block", reason: "downloads-blocked" };
      }
      return { action: "allow", reason: "downloads-allowed" };
    },
    decidePermission(permission) {
      if (!Object.hasOwn(surface.permissions ?? {}, permission)) {
        return { action: "deny", reason: "permission-unknown" };
      }
      if (!surface.permissions[permission]) {
        return { action: "deny", reason: "permission-disabled" };
      }
      return { action: "allow", reason: "permission-enabled" };
    },
    mountConfig() {
      return {
        kind: surface.kind ?? "",
        ownerId: surface.ownerId ?? "",
        title: surface.title ?? "",
        src: surface.url ?? "",
        sandbox: {
          allowScripts: Boolean(surface.sandbox?.scripts),
          allowForms: Boolean(surface.sandbox?.forms),
          allowModals: Boolean(surface.sandbox?.modals),
          allowPopups: Boolean(surface.sandbox?.newWindows),
        },
        webPreferences: {
          nodeIntegration: Boolean(surface.sandbox?.nodeIntegration),
          contextIsolation: surface.sandbox?.contextIsolation !== false,
        },
      };
    },
  };
}

function parseUrl(url) {
  try {
    return new URL(url);
  } catch {
    return null;
  }
}

function hostAllowed(surface, hostname) {
  return (surface.allowedHosts ?? []).includes(hostname);
}
