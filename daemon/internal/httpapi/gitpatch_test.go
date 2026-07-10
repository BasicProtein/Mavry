package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mavry/mavry/daemon/internal/gitpatch"
)

func TestGitPatchRoutesApplyAndRevert(t *testing.T) {
	root := initGitPatchRepo(t)
	writeGitPatchFile(t, root, "notes.txt", "hello\n")
	runGitPatchGit(t, root, "add", "notes.txt")
	runGitPatchGit(t, root, "commit", "-m", "seed")
	writeGitPatchFile(t, root, "notes.txt", "hello\nworld\n")
	patch := gitPatchOutput(t, root, "diff", "--", "notes.txt")
	writeGitPatchFile(t, root, "notes.txt", "hello\n")
	server := NewServer(Config{Token: "secret-token", GitPatchService: gitpatch.NewService()})

	applyResponse := authedRequest(t, server, http.MethodPost, "/git-patches/apply", []byte(`{"root":`+mustJSON(root)+`,"patch":`+mustJSON(patch)+`}`))
	if applyResponse.Code != http.StatusOK {
		t.Fatalf("apply status = %d, body = %s", applyResponse.Code, applyResponse.Body.String())
	}
	var applied map[string]any
	if err := json.Unmarshal(applyResponse.Body.Bytes(), &applied); err != nil {
		t.Fatalf("decode apply response: %v", err)
	}
	if applied["status"] != "applied" || applied["filesChanged"].(float64) != 1 {
		t.Fatalf("applied = %#v", applied)
	}

	revertResponse := authedRequest(t, server, http.MethodPost, "/git-patches/revert", []byte(`{"root":`+mustJSON(root)+`,"patch":`+mustJSON(patch)+`}`))
	if revertResponse.Code != http.StatusOK {
		t.Fatalf("revert status = %d, body = %s", revertResponse.Code, revertResponse.Body.String())
	}
	var reverted map[string]any
	if err := json.Unmarshal(revertResponse.Body.Bytes(), &reverted); err != nil {
		t.Fatalf("decode revert response: %v", err)
	}
	if reverted["status"] != "reverted" || reverted["filesChanged"].(float64) != 1 {
		t.Fatalf("reverted = %#v", reverted)
	}
}

func initGitPatchRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runGitPatchGit(t, root, "init")
	runGitPatchGit(t, root, "config", "core.autocrlf", "false")
	runGitPatchGit(t, root, "config", "user.email", "test@example.local")
	runGitPatchGit(t, root, "config", "user.name", "Test User")
	return root
}

func writeGitPatchFile(t *testing.T, root string, path string, content string) {
	t.Helper()
	fullPath := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o700); err != nil {
		t.Fatalf("make dir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

func runGitPatchGit(t *testing.T, root string, args ...string) {
	t.Helper()
	_ = gitPatchOutput(t, root, args...)
}

func gitPatchOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, string(output))
	}
	return string(output)
}
