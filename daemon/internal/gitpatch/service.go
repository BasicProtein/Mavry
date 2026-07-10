package gitpatch

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Service struct{}

type ApplyInput struct {
	Root  string
	Patch string
}

type Result struct {
	Status       string `json:"status"`
	Root         string `json:"root"`
	FilesChanged int    `json:"filesChanged"`
}

type PatchError struct {
	Code    string
	Message string
}

func (e *PatchError) Error() string {
	return e.Message
}

func AsPatchError(err error, target **PatchError) bool {
	return errors.As(err, target)
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Apply(input ApplyInput) (Result, error) {
	return s.run(input, "applied")
}

func (s *Service) Revert(input ApplyInput) (Result, error) {
	return s.run(input, "reverted", "--reverse")
}

func (s *Service) run(input ApplyInput, status string, args ...string) (Result, error) {
	root, err := cleanRoot(input.Root)
	if err != nil {
		return Result{}, err
	}
	patch := strings.TrimSpace(input.Patch)
	if patch == "" {
		return Result{}, &PatchError{Code: "patch_required", Message: "patch content is required"}
	}
	if err := ensureGitRepository(root); err != nil {
		return Result{}, err
	}
	gitArgs := append([]string{"apply"}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(input.Patch)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(output.String())
		if message == "" {
			message = err.Error()
		}
		return Result{}, &PatchError{Code: "patch_apply_failed", Message: message}
	}
	return Result{Status: status, Root: root, FilesChanged: countPatchedFiles(input.Patch)}, nil
}

func cleanRoot(root string) (string, error) {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		return "", &PatchError{Code: "root_required", Message: "repository root is required"}
	}
	absolute, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", &PatchError{Code: "root_must_be_directory", Message: "repository root must be a directory"}
	}
	return filepath.Clean(absolute), nil
}

func ensureGitRepository(root string) error {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return &PatchError{Code: "git_repo_required", Message: "repository root must be inside a git repository"}
	}
	topLevel := filepath.Clean(strings.TrimSpace(string(output)))
	if !samePath(root, topLevel) {
		return &PatchError{Code: "git_repo_root_required", Message: "patch must be applied at the git repository root"}
	}
	return nil
}

func samePath(left string, right string) bool {
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}

func countPatchedFiles(patch string) int {
	seen := map[string]bool{}
	for _, line := range strings.Split(patch, "\n") {
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 4 {
			seen[parts[3]] = true
		}
	}
	return len(seen)
}
