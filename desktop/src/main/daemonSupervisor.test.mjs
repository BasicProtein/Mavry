import assert from "node:assert/strict";
import test from "node:test";

import { buildDaemonLaunchConfig, createRunToken } from "./daemonSupervisor.mjs";

test("creates a high entropy run token", () => {
  const token = createRunToken();

  assert.equal(typeof token, "string");
  assert.ok(token.length >= 43);
});

test("builds daemon launch config with listener info path", () => {
  const config = buildDaemonLaunchConfig({
    daemonPath: "bin/mavryd.exe",
    listenerInfoPath: "run/listener.json",
    token: "token-value",
  });

  assert.equal(config.command, "bin/mavryd.exe");
  assert.deepEqual(config.args, []);
  assert.equal(config.env.MAVRYD_LISTENER_INFO, "run/listener.json");
  assert.equal(config.env.MAVRYD_TOKEN, "token-value");
  assert.equal(config.env.MAVRYD_ADDR, "127.0.0.1:0");
});
