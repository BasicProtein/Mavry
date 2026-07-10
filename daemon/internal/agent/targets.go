package agent

import "os/exec"

type ProviderTarget struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Target       string `json:"target"`
	Label        string `json:"label"`
	Status       string `json:"status"`
	AuthStatus   string `json:"authStatus"`
	StatusReason string `json:"statusReason,omitempty"`
	Command      string `json:"command"`
	CommandPath  string `json:"commandPath,omitempty"`
	DetectedBy   string `json:"detectedBy,omitempty"`
	CheckedBy    string `json:"checkedBy,omitempty"`
}

type CommandLookup func(command string) (string, bool)

type ReadinessChecker func(target ProviderTarget) TargetReadiness

type TargetReadiness struct {
	AuthStatus string
	Reason     string
	CheckedBy  string
}

func ListProviderTargets(lookup CommandLookup) []ProviderTarget {
	return listProviderTargets(lookup, nil)
}

func listProviderTargets(lookup CommandLookup, readinessChecker ReadinessChecker) []ProviderTarget {
	if lookup == nil {
		lookup = lookPath
	}

	targets := []ProviderTarget{
		{ID: "codex.local", Provider: "codex", Target: "local", Label: "Codex CLI", Command: "codex"},
		{ID: "claude.local", Provider: "claude", Target: "local", Label: "Claude CLI", Command: "claude"},
		{ID: "generic.shell", Provider: "generic", Target: "shell", Label: "Shell adapter", Command: ""},
	}
	for i := range targets {
		targets[i] = detectTarget(targets[i], lookup)
		targets[i] = applyReadiness(targets[i], readinessChecker)
	}
	return targets
}

func detectTarget(target ProviderTarget, lookup CommandLookup) ProviderTarget {
	target.AuthStatus = "unknown"
	if target.Command == "" {
		target.Status = "available"
		target.DetectedBy = "builtin"
		return target
	}
	path, ok := lookup(target.Command)
	if !ok {
		target.Status = "setup_required"
		target.StatusReason = target.Command + " command was not found on PATH"
		return target
	}
	target.Status = "available"
	target.CommandPath = path
	target.DetectedBy = "path"
	return target
}

func applyReadiness(target ProviderTarget, readinessChecker ReadinessChecker) ProviderTarget {
	if target.Status != "available" || readinessChecker == nil {
		if target.AuthStatus == "" {
			target.AuthStatus = "unknown"
		}
		return target
	}

	readiness := readinessChecker(target)
	authStatus := normalizeAuthStatus(readiness.AuthStatus)
	target.AuthStatus = authStatus
	target.CheckedBy = readiness.CheckedBy
	if authStatus == "action_required" {
		target.Status = "setup_required"
		if readiness.Reason != "" {
			target.StatusReason = readiness.Reason
		}
	}
	return target
}

func normalizeAuthStatus(status string) string {
	switch status {
	case "signed_in", "action_required":
		return status
	default:
		return "unknown"
	}
}

func lookPath(command string) (string, bool) {
	path, err := exec.LookPath(command)
	return path, err == nil
}
