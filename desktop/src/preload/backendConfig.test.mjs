import assert from "node:assert/strict";
import test from "node:test";

import { createBackendConfig } from "./backendConfig.mjs";

test("exposes only endpoint and token to renderer", () => {
  const config = createBackendConfig({
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
    processId: 1234,
  });

  assert.deepEqual(config, {
    endpoint: "http://127.0.0.1:49152",
    token: "token-value",
  });
  assert.equal("processId" in config, false);
});
