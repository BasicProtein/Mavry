package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveLogicalPathStaysInsideRoot(t *testing.T) {
	root := t.TempDir()
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})

	resolved, err := service.Resolve("notes/today.md")
	if err != nil {
		t.Fatalf("resolve path: %v", err)
	}

	want := filepath.Join(root, "notes", "today.md")
	if resolved != want {
		t.Fatalf("resolved = %q, want %q", resolved, want)
	}
}

func TestResolveRejectsPathOutsideRoot(t *testing.T) {
	root := t.TempDir()
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})

	if _, err := service.Resolve("../outside.txt"); err == nil {
		t.Fatal("expected outside path to be rejected")
	}
}

func TestListDirectorySkipsHeavyAndHiddenDirectories(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "README.md"), "hello")
	mustMkdir(t, filepath.Join(root, "src"))
	mustMkdir(t, filepath.Join(root, "node_modules"))
	mustMkdir(t, filepath.Join(root, ".git"))

	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})
	entries, err := service.List("")
	if err != nil {
		t.Fatalf("list directory: %v", err)
	}

	names := entryNames(entries)
	if !contains(names, "README.md") || !contains(names, "src") {
		t.Fatalf("expected README.md and src in %v", names)
	}
	if contains(names, "node_modules") || contains(names, ".git") {
		t.Fatalf("expected heavy directories to be skipped, got %v", names)
	}
}

func TestPreviewRespectsSizeLimit(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "small.txt"), "small content")
	mustWrite(t, filepath.Join(root, "large.txt"), "0123456789")
	service := NewService(Config{Root: root, MaxPreviewBytes: 5})

	preview, err := service.Preview("small.txt")
	if err != nil {
		t.Fatalf("preview small file: %v", err)
	}
	if preview.Content != "small" || !preview.Truncated {
		t.Fatalf("preview = %#v, want truncated first five bytes", preview)
	}

	preview, err = service.Preview("large.txt")
	if err != nil {
		t.Fatalf("preview large file: %v", err)
	}
	if preview.Content != "01234" || !preview.Truncated {
		t.Fatalf("preview = %#v, want truncated content", preview)
	}
}

func TestSearchReturnsLimitedScoredResults(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "alpha.txt"), "alpha beta")
	mustWrite(t, filepath.Join(root, "nested", "beta.txt"), "beta beta beta")
	mustWrite(t, filepath.Join(root, "nested", "gamma.txt"), "gamma")
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024, MaxSearchResults: 1})

	results, err := service.Search("beta")
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("result count = %d, want 1", len(results))
	}
	if results[0].Path != "nested/beta.txt" {
		t.Fatalf("top result = %q, want nested/beta.txt", results[0].Path)
	}
	if results[0].Score <= 0 {
		t.Fatalf("score = %d, want positive", results[0].Score)
	}
}

func TestSearchSkipsFilesOverSizeLimit(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "small.txt"), "needle")
	mustWrite(t, filepath.Join(root, "large.txt"), strings.Repeat("needle ", 4))
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024, MaxSearchResults: 10, MaxSearchFileBytes: int64(len("needle"))})

	results, err := service.Search("needle")
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("result count = %d, want 1: %#v", len(results), results)
	}
	if results[0].Path != "small.txt" {
		t.Fatalf("result path = %q, want small.txt", results[0].Path)
	}
}

func TestWriteFileCreatesParentDirectoriesAndPreviewCanReadIt(t *testing.T) {
	root := t.TempDir()
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})

	written, err := service.Write("notes/today.md", "hello notes")
	if err != nil {
		t.Fatalf("write file: %v", err)
	}
	if written.Path != "notes/today.md" || written.Bytes != int64(len("hello notes")) {
		t.Fatalf("written entry = %#v", written)
	}

	preview, err := service.Preview("notes/today.md")
	if err != nil {
		t.Fatalf("preview written file: %v", err)
	}
	if preview.Content != "hello notes" {
		t.Fatalf("content = %q, want hello notes", preview.Content)
	}
}

func TestDeleteAndMoveFilesStayInsideRoot(t *testing.T) {
	root := t.TempDir()
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})
	mustWrite(t, filepath.Join(root, "draft.md"), "draft")

	moved, err := service.Move("draft.md", "archive/draft.md")
	if err != nil {
		t.Fatalf("move file: %v", err)
	}
	if moved.Path != "archive/draft.md" {
		t.Fatalf("moved path = %q, want archive/draft.md", moved.Path)
	}

	if _, err := os.Stat(filepath.Join(root, "draft.md")); !os.IsNotExist(err) {
		t.Fatalf("original file still exists or stat failed differently: %v", err)
	}

	removed, err := service.Delete("archive/draft.md")
	if err != nil {
		t.Fatalf("delete file: %v", err)
	}
	if removed.Path != "archive/draft.md" {
		t.Fatalf("removed path = %q, want archive/draft.md", removed.Path)
	}

	if _, err := service.Write("../outside.txt", "nope"); err == nil {
		t.Fatal("expected write outside root to fail")
	}
	if _, err := service.Move("missing.md", "../outside.md"); err == nil {
		t.Fatal("expected move outside root to fail")
	}
}

func TestCreateDirectoryAndCopyStayInsideRoot(t *testing.T) {
	root := t.TempDir()
	service := NewService(Config{Root: root, MaxPreviewBytes: 1024})
	mustWrite(t, filepath.Join(root, "notes", "today.md"), "hello notes")

	directory, err := service.CreateDirectory("archive")
	if err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if directory.Kind != "directory" || directory.Path != "archive" {
		t.Fatalf("directory = %#v", directory)
	}

	copiedFile, err := service.Copy("notes/today.md", "archive/today-copy.md")
	if err != nil {
		t.Fatalf("copy file: %v", err)
	}
	if copiedFile.Path != "archive/today-copy.md" || copiedFile.Bytes != int64(len("hello notes")) {
		t.Fatalf("copied file = %#v", copiedFile)
	}
	preview, err := service.Preview("archive/today-copy.md")
	if err != nil {
		t.Fatalf("preview copied file: %v", err)
	}
	if preview.Content != "hello notes" {
		t.Fatalf("copied content = %q", preview.Content)
	}

	copiedDirectory, err := service.Copy("notes", "backup/notes")
	if err != nil {
		t.Fatalf("copy directory: %v", err)
	}
	if copiedDirectory.Kind != "directory" || copiedDirectory.Path != "backup/notes" {
		t.Fatalf("copied directory = %#v", copiedDirectory)
	}
	backupPreview, err := service.Preview("backup/notes/today.md")
	if err != nil {
		t.Fatalf("preview copied directory file: %v", err)
	}
	if backupPreview.Content != "hello notes" {
		t.Fatalf("backup content = %q", backupPreview.Content)
	}

	if _, err := service.CreateDirectory("../outside"); err == nil {
		t.Fatal("expected directory outside root to fail")
	}
	if _, err := service.Copy("notes/today.md", "../outside.md"); err == nil {
		t.Fatal("expected copy outside root to fail")
	}
}

func mustWrite(t *testing.T, path string, content string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func entryNames(entries []Entry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
