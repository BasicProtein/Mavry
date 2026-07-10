export function buildProviderTargetProjection(input) {
  const targets = [...(input.targets ?? [])].sort(compareTargets);
  const selectedTargetId = chooseSelectedTargetId(targets, input.selectedTargetId ?? "");
  const items = targets.map((target) => ({
    id: target.id,
    label: target.label,
    provider: target.provider,
    target: target.target,
    status: target.status,
    authStatus: target.authStatus ?? "unknown",
    statusText: targetStatusText(target),
    commandPath: target.commandPath ?? "",
    checkedBy: target.checkedBy ?? "",
    disabled: target.status !== "available",
    selected: target.id === selectedTargetId,
  }));

  return {
    items,
    selectedTargetId,
    availableCount: targets.filter((target) => target.status === "available").length,
    setupRequiredCount: targets.filter((target) => target.status === "setup_required").length,
  };
}

export function buildCreateSessionPayload(input) {
  const target = (input.targets ?? []).find((candidate) => candidate.id === input.selectedTargetId);
  if (!target || target.status !== "available") {
    throw new Error("choose an available agent target");
  }
  return {
    workspaceId: input.workspaceId,
    provider: target.provider,
    target: target.target,
  };
}

function chooseSelectedTargetId(targets, selectedTargetId) {
  const selected = targets.find((target) => target.id === selectedTargetId && target.status === "available");
  if (selected) {
    return selected.id;
  }
  return targets.find((target) => target.status === "available")?.id ?? "";
}

function compareTargets(left, right) {
  return statusRank(left.status) - statusRank(right.status) || left.label.localeCompare(right.label) || left.id.localeCompare(right.id);
}

function statusRank(status) {
  return status === "available" ? 0 : 1;
}

function targetStatusText(target) {
  if (target.statusReason) {
    return target.statusReason;
  }
  if (target.status === "available") {
    return target.commandPath ? `Detected at ${target.commandPath}` : "Available";
  }
  return "Setup required";
}
