import assert from "node:assert/strict";
import test from "node:test";

import { attachWebSurface } from "./webSurfaceMount.mjs";

test("mounts a web surface and routes host events through safety decisions", () => {
  const host = createFakeHost();
  const blocked = [];

  const mount = attachWebSurface({
    pane: {
      id: "app:notes",
      kind: "app",
      webSurface: {
        kind: "app",
        ownerId: "notes",
        title: "Notes",
        url: "http://127.0.0.1:49100/",
        origin: "http://127.0.0.1:49100",
        allowedHosts: ["127.0.0.1"],
        navigation: "same-origin",
        popups: "blocked",
        downloads: "blocked",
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
      },
    },
    host,
    onBlocked(event) {
      blocked.push(event);
    },
  });

  assert.equal(mount.mounted, true);
  assert.deepEqual(host.configs, [
    {
      kind: "app",
      ownerId: "notes",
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
    },
  ]);

  const sameOrigin = host.emit("navigate", { url: "http://127.0.0.1:49100/today" });
  const otherOrigin = host.emit("navigate", { url: "http://127.0.0.1:49101/today" });
  const popup = host.emit("popup", { url: "http://127.0.0.1:49100/help" });
  const download = host.emit("download", { url: "http://127.0.0.1:49100/export.zip" });
  const permission = host.emit("permission", { permission: "clipboard" });

  assert.equal(sameOrigin.prevented, false);
  assert.equal(otherOrigin.prevented, true);
  assert.equal(popup.prevented, true);
  assert.equal(download.prevented, true);
  assert.equal(permission.denied, true);
  assert.deepEqual(blocked.map((event) => [event.type, event.reason]), [
    ["navigate", "origin-mismatch"],
    ["popup", "popups-blocked"],
    ["download", "downloads-blocked"],
    ["permission", "permission-disabled"],
  ]);

  mount.detach();
  assert.equal(host.listenerCount(), 0);
});

test("returns an inert mount when a pane has no web surface", () => {
  const host = createFakeHost();
  const mount = attachWebSurface({ pane: { id: "node_files", kind: "files" }, host });

  assert.equal(mount.mounted, false);
  assert.deepEqual(host.configs, []);
  mount.detach();
});

function createFakeHost() {
  const handlers = new Map();
  return {
    configs: [],
    mount(config) {
      this.configs.push(config);
    },
    onNavigate(handler) {
      return addHandler(handlers, "navigate", handler);
    },
    onPopup(handler) {
      return addHandler(handlers, "popup", handler);
    },
    onDownload(handler) {
      return addHandler(handlers, "download", handler);
    },
    onPermission(handler) {
      return addHandler(handlers, "permission", handler);
    },
    emit(type, payload) {
      const event = {
        ...payload,
        prevented: false,
        denied: false,
        preventDefault() {
          this.prevented = true;
        },
        deny() {
          this.denied = true;
        },
      };
      handlers.get(type)?.forEach((handler) => handler(event));
      return event;
    },
    listenerCount() {
      return [...handlers.values()].reduce((total, items) => total + items.size, 0);
    },
  };
}

function addHandler(handlers, type, handler) {
  const items = handlers.get(type) ?? new Set();
  items.add(handler);
  handlers.set(type, items);
  return () => {
    items.delete(handler);
  };
}
