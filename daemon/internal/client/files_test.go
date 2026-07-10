package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListFilesReadsEntries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workspaces/workspace_1/files" {
			t.Fatalf("path = %s, want files route", r.URL.Path)
		}
		if r.URL.Query().Get("path") != "src" {
			t.Fatalf("path query = %q, want src", r.URL.Query().Get("path"))
		}
		_, _ = w.Write([]byte(`[{"name":"main.go","path":"src/main.go","kind":"file","bytes":12}]`))
	}))
	defer server.Close()

	entries, err := ListFiles(server.URL, "token-value", "workspace_1", "src")
	if err != nil {
		t.Fatalf("list files: %v", err)
	}

	if len(entries) != 1 || entries[0].Path != "src/main.go" {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestPreviewFileReadsContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workspaces/workspace_1/files/preview" {
			t.Fatalf("path = %s, want preview route", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"path":"README.md","content":"hello","bytes":5,"truncated":false}`))
	}))
	defer server.Close()

	preview, err := PreviewFile(server.URL, "token-value", "workspace_1", "README.md")
	if err != nil {
		t.Fatalf("preview file: %v", err)
	}

	if preview.Content != "hello" {
		t.Fatalf("content = %q, want hello", preview.Content)
	}
}

func TestSearchFilesReadsResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workspaces/workspace_1/files/search" {
			t.Fatalf("path = %s, want search route", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"path":"README.md","score":2}]`))
	}))
	defer server.Close()

	results, err := SearchFiles(server.URL, "token-value", "workspace_1", "hello")
	if err != nil {
		t.Fatalf("search files: %v", err)
	}

	if len(results) != 1 || results[0].Score != 2 {
		t.Fatalf("results = %#v", results)
	}
}

func TestFileClientWriteMoveAndDelete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/write":
			_, _ = w.Write([]byte(`{"name":"today.md","path":"notes/today.md","kind":"file","bytes":11}`))
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/directory":
			_, _ = w.Write([]byte(`{"name":"archive","path":"archive","kind":"directory","bytes":0}`))
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/copy":
			_, _ = w.Write([]byte(`{"name":"today-copy.md","path":"archive/today-copy.md","kind":"file","bytes":11}`))
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/files/move":
			_, _ = w.Write([]byte(`{"name":"today.md","path":"archive/today.md","kind":"file","bytes":11}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/workspaces/workspace_1/files":
			_, _ = w.Write([]byte(`{"name":"today.md","path":"archive/today.md","kind":"file","bytes":11}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	written, err := WriteFile(server.URL, "token-value", "workspace_1", "notes/today.md", "hello notes")
	if err != nil {
		t.Fatalf("write file: %v", err)
	}
	if written.Path != "notes/today.md" {
		t.Fatalf("written path = %q, want notes/today.md", written.Path)
	}

	directory, err := CreateDirectory(server.URL, "token-value", "workspace_1", "archive")
	if err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if directory.Kind != "directory" || directory.Path != "archive" {
		t.Fatalf("directory = %#v", directory)
	}

	copied, err := CopyFile(server.URL, "token-value", "workspace_1", "notes/today.md", "archive/today-copy.md")
	if err != nil {
		t.Fatalf("copy file: %v", err)
	}
	if copied.Path != "archive/today-copy.md" {
		t.Fatalf("copied path = %q, want archive/today-copy.md", copied.Path)
	}

	moved, err := MoveFile(server.URL, "token-value", "workspace_1", "notes/today.md", "archive/today.md")
	if err != nil {
		t.Fatalf("move file: %v", err)
	}
	if moved.Path != "archive/today.md" {
		t.Fatalf("moved path = %q, want archive/today.md", moved.Path)
	}

	removed, err := DeleteFile(server.URL, "token-value", "workspace_1", "archive/today.md")
	if err != nil {
		t.Fatalf("delete file: %v", err)
	}
	if removed.Path != "archive/today.md" {
		t.Fatalf("removed path = %q, want archive/today.md", removed.Path)
	}
}
