export function buildWebSurfacePolicy({ kind, url, ownerId = "", title = "" }) {
  const parsed = parseLoopbackUrl(url);
  return {
    kind,
    ownerId,
    title,
    url: parsed.href,
    origin: parsed.origin,
    allowedHosts: [parsed.hostname],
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
  };
}

function parseLoopbackUrl(rawUrl) {
  let parsed;
  try {
    parsed = new URL(rawUrl);
  } catch {
    throw new Error("web surface URL must be a valid loopback URL");
  }
  if (!["http:", "https:"].includes(parsed.protocol)) {
    throw new Error("web surface URL must use http or https");
  }
  if (!isLoopbackHost(parsed.hostname)) {
    throw new Error("web surface URL must use a loopback host");
  }
  return parsed;
}

function isLoopbackHost(hostname) {
  const normalized = String(hostname ?? "").toLowerCase();
  return normalized === "localhost" || normalized === "127.0.0.1" || normalized === "::1";
}
