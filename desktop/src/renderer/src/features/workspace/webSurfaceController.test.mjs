import assert from "node:assert/strict";
import test from "node:test";

import { createWebSurfaceController } from "./webSurfaceController.mjs";

test("allows same-origin navigation and blocks cross-origin navigation", () => {
  const controller = createWebSurfaceController({
    webSurface: {
      origin: "http://127.0.0.1:49100",
      allowedHosts: ["127.0.0.1"],
      navigation: "same-origin",
    },
  });

  assert.deepEqual(
    controller.decideNavigation("http://127.0.0.1:49100/app?screen=home"),
    { action: "allow", reason: "same-origin" },
  );
  assert.deepEqual(
    controller.decideNavigation("http://127.0.0.1:49101/app"),
    { action: "block", reason: "origin-mismatch" },
  );
  assert.deepEqual(
    controller.decideNavigation("https://example.com"),
    { action: "block", reason: "host-not-allowed" },
  );
});

test("blocks popups and downloads from locked web surfaces", () => {
  const controller = createWebSurfaceController({
    webSurface: {
      origin: "http://localhost:5173",
      allowedHosts: ["localhost"],
      popups: "blocked",
      downloads: "blocked",
    },
  });

  assert.deepEqual(
    controller.decidePopup("http://localhost:5173/help"),
    { action: "block", reason: "popups-blocked" },
  );
  assert.deepEqual(
    controller.decideDownload("http://localhost:5173/export.zip"),
    { action: "block", reason: "downloads-blocked" },
  );
});

test("denies disabled permission requests", () => {
  const controller = createWebSurfaceController({
    webSurface: {
      origin: "http://localhost:5173",
      allowedHosts: ["localhost"],
      permissions: {
        clipboard: false,
        media: false,
        geolocation: false,
        notifications: false,
        filesystem: false,
      },
    },
  });

  assert.deepEqual(
    controller.decidePermission("clipboard"),
    { action: "deny", reason: "permission-disabled" },
  );
  assert.deepEqual(
    controller.decidePermission("unknown"),
    { action: "deny", reason: "permission-unknown" },
  );
});

test("returns a renderer-safe mount configuration", () => {
  const controller = createWebSurfaceController({
    webSurface: {
      kind: "app",
      ownerId: "app_1",
      title: "Notes",
      url: "http://127.0.0.1:49100/",
      origin: "http://127.0.0.1:49100",
      allowedHosts: ["127.0.0.1"],
      sandbox: {
        scripts: true,
        forms: true,
        modals: false,
        newWindows: false,
        nodeIntegration: false,
        contextIsolation: true,
      },
    },
  });

  assert.deepEqual(controller.mountConfig(), {
    kind: "app",
    ownerId: "app_1",
    title: "Notes",
    src: "http://127.0.0.1:49100/",
    sandbox: {
      allowScripts: true,
      allowForms: true,
      allowModals: false,
      allowPopups: false,
    },
    webPreferences: {
      nodeIntegration: false,
      contextIsolation: true,
    },
  });
});
