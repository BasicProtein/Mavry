import crypto from "node:crypto";

export function createRunToken() {
  return crypto.randomBytes(32).toString("base64url");
}

export function buildDaemonLaunchConfig({ daemonPath, listenerInfoPath, token }) {
  return {
    command: daemonPath,
    args: [],
    env: {
      MAVRYD_ADDR: "127.0.0.1:0",
      MAVRYD_LISTENER_INFO: listenerInfoPath,
      MAVRYD_TOKEN: token,
    },
  };
}
