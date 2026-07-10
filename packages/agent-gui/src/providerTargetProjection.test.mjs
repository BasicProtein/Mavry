import assert from "node:assert/strict";
import test from "node:test";

import { buildProviderTargetProjection, buildCreateSessionPayload } from "./providerTargetProjection.mjs";

test("projects provider targets with available options first", () => {
  const projection = buildProviderTargetProjection({
    targets: [
      { id: "claude.local", provider: "claude", target: "local", label: "Claude CLI", status: "setup_required" },
      { id: "codex.local", provider: "codex", target: "local", label: "Codex CLI", status: "available", commandPath: "C:/Tools/codex.exe" },
    ],
  });

  assert.deepEqual(
    projection.items.map((item) => ({
      id: item.id,
      disabled: item.disabled,
      selected: item.selected,
      status: item.status,
    })),
    [
      { id: "codex.local", disabled: false, selected: true, status: "available" },
      { id: "claude.local", disabled: true, selected: false, status: "setup_required" },
    ],
  );
  assert.equal(projection.selectedTargetId, "codex.local");
  assert.equal(projection.availableCount, 1);
  assert.equal(projection.setupRequiredCount, 1);
});

test("honors selected target when it is available", () => {
  const projection = buildProviderTargetProjection({
    selectedTargetId: "generic.shell",
    targets: [
      { id: "codex.local", provider: "codex", target: "local", label: "Codex CLI", status: "available" },
      { id: "generic.shell", provider: "generic", target: "shell", label: "Shell adapter", status: "available" },
    ],
  });

  assert.equal(projection.selectedTargetId, "generic.shell");
  assert.equal(projection.items.find((item) => item.id === "generic.shell").selected, true);
});

test("returns empty selection when no target is available", () => {
  const projection = buildProviderTargetProjection({
    targets: [
      {
        id: "claude.local",
        provider: "claude",
        target: "local",
        label: "Claude CLI",
        status: "setup_required",
        statusReason: "claude command was not found on PATH",
      },
    ],
  });

  assert.equal(projection.selectedTargetId, "");
  assert.equal(projection.items[0].disabled, true);
  assert.equal(projection.items[0].statusText, "claude command was not found on PATH");
});

test("projects action-required readiness as unavailable", () => {
  const projection = buildProviderTargetProjection({
    targets: [
      {
        id: "codex.local",
        provider: "codex",
        target: "local",
        label: "Codex CLI",
        status: "setup_required",
        authStatus: "action_required",
        statusReason: "Codex CLI needs sign-in before sessions can start",
        checkedBy: "provider",
      },
      {
        id: "generic.shell",
        provider: "generic",
        target: "shell",
        label: "Shell adapter",
        status: "available",
        authStatus: "unknown",
      },
    ],
    selectedTargetId: "codex.local",
  });

  assert.equal(projection.selectedTargetId, "generic.shell");
  const codex = projection.items.find((item) => item.id === "codex.local");
  assert.equal(codex.disabled, true);
  assert.equal(codex.authStatus, "action_required");
  assert.equal(codex.statusText, "Codex CLI needs sign-in before sessions can start");
  assert.equal(codex.checkedBy, "provider");
});

test("builds create session payload from selected target", () => {
  const payload = buildCreateSessionPayload({
    workspaceId: "workspace_1",
    selectedTargetId: "codex.local",
    targets: [{ id: "codex.local", provider: "codex", target: "local", label: "Codex CLI", status: "available" }],
  });

  assert.deepEqual(payload, {
    workspaceId: "workspace_1",
    provider: "codex",
    target: "local",
  });
});

test("blocks create session payload for unavailable target", () => {
  assert.throws(
    () =>
      buildCreateSessionPayload({
        workspaceId: "workspace_1",
        selectedTargetId: "claude.local",
        targets: [{ id: "claude.local", provider: "claude", target: "local", label: "Claude CLI", status: "setup_required" }],
      }),
    /available agent target/,
  );
});
