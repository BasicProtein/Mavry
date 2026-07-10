package gitpatch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyAndRevertPatchAtRepositoryRoot(t *testing.T) {
	repoRoot := initGitRepo(t)
	writeRepoFile(t, repoRoot, "notes.txt", "hello\n")
	runGit(t, repoRoot, "add", "notes.txt")
	runGit(t, repoRoot, "commit", "-m", "seed")
	writeRepoFile(t, repoRoot, "notes.txt", "hello\nworld\n")
	patch := gitOutput(t, repoRoot, "diff", "--", "notes.txt")
	writeRepoFile(t, repoRoot, "notes.txt", "hello\n")

	service := NewService()
	applied, err := service.Apply(ApplyInput{Root: repoRoot, Patch: patch})
	if err != nil {
		t.Fatalf("apply patch: %v", err)
	}
	if applied.Status != "applied" || applied.FilesChanged != 1 {
		t.Fatalf("applied result = %#v", applied)
	}
	if got := readRepoFile(t, repoRoot, "notes.txt"); got != "hello\nworld\n" {
		t.Fatalf("file content = %q", got)
	}

	reverted, err := service.Revert(ApplyInput{Root: repoRoot, Patch: patch})
	if err != nil {
		t.Fatalf("revert patch: %v", err)
	}
	if reverted.Status != "reverted" || reverted.FilesChanged != 1 {
		t.Fatalf("reverted result = %#v", reverted)
	}
	if got := readRepoFile(t, repoRoot, "notes.txt"); got != "hello\n" {
		t.Fatalf("file content = %q", got)
	}
}

func TestApplyPatchRejectsNonRepositoryRoot(t *testing.T) {
	service := NewService()
	_, err := service.Apply(ApplyInput{Root: t.TempDir(), Patch: "diff --git a/a.txt b/a.txt\n"})
	if err == nil {
		t.Fatal("expected non repository error")
	}
	var patchErr *PatchError
	if !AsPatchError(err, &patchErr) {
		t.Fatalf("error type = %T, want PatchError", err)
	}
	if patchErr.Code != "git_repo_required" {
		t.Fatalf("code = %q", patchErr.Code)
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "core.autocrlf", "false")
	runGit(t, root, "config", "user.email", "test@example.local")
	runGit(t, root, "config", "user.name", "Test User")
	return root
}

func writeRepoFile(t *testing.T, root string, path string, content string) {
	t.Helper()
	fullPath := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o700); err != nil {
		t.Fatalf("make dir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

func readRepoFile(t *testing.T, root string, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	return string(content)
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	_ = gitOutput(t, root, args...)
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, string(output))
	}
	return string(output)
}
