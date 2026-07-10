package agent

import "testing"

func TestListProviderTargetsIncludesBuiltInOptions(t *testing.T) {
	targets := ListProviderTargets(nil)

	ids := map[string]bool{}
	for _, target := range targets {
		ids[target.ID] = true
		if target.Provider == "" {
			t.Fatalf("target provider is empty: %#v", target)
		}
		if target.Label == "" {
			t.Fatalf("target label is empty: %#v", target)
		}
	}

	for _, id := range []string{"codex.local", "claude.local", "generic.shell"} {
		if !ids[id] {
			t.Fatalf("missing provider target %s in %#v", id, targets)
		}
	}
}

func TestListProviderTargetsDetectsAvailableCommands(t *testing.T) {
	targets := ListProviderTargets(func(command string) (string, bool) {
		if command == "codex" {
			return "C:/Tools/codex.exe", true
		}
		return "", false
	})

	codex := findTarget(t, targets, "codex.local")
	if codex.Status != "available" {
		t.Fatalf("status = %q, want available", codex.Status)
	}
	if codex.CommandPath != "C:/Tools/codex.exe" {
		t.Fatalf("commandPath = %q", codex.CommandPath)
	}
	if codex.DetectedBy != "path" {
		t.Fatalf("detectedBy = %q, want path", codex.DetectedBy)
	}
	if codex.AuthStatus != "unknown" {
		t.Fatalf("authStatus = %q, want unknown", codex.AuthStatus)
	}

	claude := findTarget(t, targets, "claude.local")
	if claude.Status != "setup_required" {
		t.Fatalf("status = %q, want setup_required", claude.Status)
	}
	if claude.StatusReason != "claude command was not found on PATH" {
		t.Fatalf("statusReason = %q", claude.StatusReason)
	}
	if claude.AuthStatus != "unknown" {
		t.Fatalf("authStatus = %q, want unknown", claude.AuthStatus)
	}
}

func findTarget(t *testing.T, targets []ProviderTarget, id string) ProviderTarget {
	t.Helper()
	for _, target := range targets {
		if target.ID == id {
			return target
		}
	}
	t.Fatalf("target %s was not found", id)
	return ProviderTarget{}
}
