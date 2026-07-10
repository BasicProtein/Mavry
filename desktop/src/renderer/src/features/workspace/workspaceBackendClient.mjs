export function createWorkspaceBackendReader({ endpoint, token, fetchImpl = globalThis.fetch }) {
  return async function readJson(request) {
    const path = validateDaemonPath(request.path);
    const response = await fetchImpl(joinEndpoint(endpoint, path), {
      method: request.method ?? "GET",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`,
      },
    });
    const body = await readResponseJson(response);
    if (!response.ok) {
      throw daemonResponseError(response.status, body);
    }
    return body;
  };
}

export function createWorkspaceBackendWriter({ endpoint, token, fetchImpl = globalThis.fetch }) {
  return async function writeJson(request) {
    const path = validateDaemonPath(request.path);
    const response = await fetchImpl(joinEndpoint(endpoint, path), {
      method: request.method ?? "POST",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(request.body ?? {}),
    });
    const body = await readResponseJson(response);
    if (!response.ok) {
      throw daemonResponseError(response.status, body);
    }
    return body;
  };
}

async function readResponseJson(response) {
  try {
    return await response.json();
  } catch {
    throw new Error("daemon response was not valid JSON");
  }
}

function validateDaemonPath(path) {
  if (typeof path !== "string" || !path.startsWith("/") || path.startsWith("//") || path.includes("/../") || path.endsWith("/..")) {
    throw new Error("request path must be a daemon relative path");
  }
  return path;
}

function joinEndpoint(endpoint, path) {
  return `${endpoint.replace(/\/+$/, "")}${path}`;
}

function errorMessageForBody(status, body) {
  if (body?.code && body?.message) {
    return `${body.code}: ${body.message}`;
  }
  if (body?.message) {
    return body.message;
  }
  return `daemon request failed with status ${status}`;
}

function daemonResponseError(status, body) {
  const error = new Error(errorMessageForBody(status, body));
  error.status = status;
  error.body = body;
  return error;
}
