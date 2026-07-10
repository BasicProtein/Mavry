import assert from "node:assert/strict";
import test from "node:test";

import { buildWebSurfacePolicy } from "./webSurfacePolicy.mjs";

test("builds a locked policy for loopback app surfaces", () => {
  const policy = buildWebSurfacePolicy({
    kind: "app",
    url: "http://127.0.0.1:49100",
    ownerId: "app_1",
    title: "Notes",
  });

  assert.deepEqual(policy, {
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
});

test("normalizes localhost browser surfaces without broadening host access", () => {
  const policy = buildWebSurfacePolicy({
    kind: "browser",
    url: "http://localhost:5173/path?q=1",
    ownerId: "preview_1",
    title: "Preview",
  });

  assert.equal(policy.url, "http://localhost:5173/path?q=1");
  assert.equal(policy.origin, "http://localhost:5173");
  assert.deepEqual(policy.allowedHosts, ["localhost"]);
  assert.equal(policy.navigation, "same-origin");
});

test("rejects non-loopback or non-http web surfaces", () => {
  assert.throws(
    () => buildWebSurfacePolicy({ kind: "browser", url: "https://example.com" }),
    /loopback/,
  );
  assert.throws(
    () => buildWebSurfacePolicy({ kind: "app", url: "file:///C:/Project/index.html" }),
    /http or https/,
  );
});
