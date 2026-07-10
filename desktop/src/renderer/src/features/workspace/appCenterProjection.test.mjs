import assert from "node:assert/strict";
import test from "node:test";

import { buildAppCenterProjection } from "./appCenterProjection.mjs";

test("projects app installations with actions and running apps first", () => {
  const projection = buildAppCenterProjection({
    apps: [
      {
        id: "app_2",
        workspaceId: "workspace_1",
        status: "stopped",
        packageDir: "E:/Apps/board",
        manifest: { appId: "board", name: "Board", version: "0.2.0", description: "Team board" },
      },
      {
        id: "app_1",
        workspaceId: "workspace_1",
        status: "running",
        runtimeUrl: "http://127.0.0.1:43111",
        packageDir: "E:/Apps/notes",
        manifest: { appId: "notes", name: "Notes", version: "0.1.0", permissions: ["network.loopback"] },
      },
    ],
    logsByAppId: {
      app_1: {
        appId: "app_1",
        stdout: "ready\nserved request\n",
        stderr: "warning\n",
        stdoutPath: "E:/Apps/logs/stdout.log",
        stderrPath: "E:/Apps/logs/stderr.log",
      },
    },
  });

  assert.deepEqual(
    projection.items.map((item) => ({ id: item.id, name: item.name, action: item.primaryAction, url: item.runtimeUrl, launchIntent: item.launchIntent })),
    [
      {
        id: "app_1",
        name: "Notes",
        action: "open",
        url: "http://127.0.0.1:43111",
        launchIntent: { kind: "app", appId: "app_1", title: "Notes", runtimeUrl: "http://127.0.0.1:43111" },
      },
      { id: "app_2", name: "Board", action: "start", url: "", launchIntent: null },
    ],
  );
  assert.equal(projection.items[1].description, "Team board");
  assert.deepEqual(projection.items[0].logs, {
    stdoutPreview: "ready\nserved request\n",
    stderrPreview: "warning\n",
    stdoutPath: "E:/Apps/logs/stdout.log",
    stderrPath: "E:/Apps/logs/stderr.log",
    hasOutput: true,
    hasErrors: true,
  });
  assert.equal(projection.counts.running, 1);
  assert.equal(projection.counts.stopped, 1);
});

test("handles empty app lists", () => {
  const projection = buildAppCenterProjection([]);

  assert.deepEqual(projection, {
    items: [],
    counts: { running: 0, stopped: 0 },
  });
});

test("does not expose launch intents without loopback permission", () => {
  const projection = buildAppCenterProjection({
    apps: [
      {
        id: "app_1",
        workspaceId: "workspace_1",
        status: "running",
        runtimeUrl: "http://127.0.0.1:43111",
        manifest: { appId: "notes", name: "Notes", version: "0.1.0", permissions: [] },
      },
    ],
  });

  assert.equal(projection.items[0].primaryAction, "stop");
  assert.equal(projection.items[0].runtimeUrl, "");
  assert.equal(projection.items[0].launchIntent, null);
});
