package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGitPatchClientApplyAndRevert(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/git-patches/apply":
			_, _ = w.Write([]byte(`{"status":"applied","root":"E:/Repo","filesChanged":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/git-patches/revert":
			_, _ = w.Write([]byte(`{"status":"reverted","root":"E:/Repo","filesChanged":1}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	input := GitPatchInput{Root: "E:/Repo", Patch: "diff --git a/a.txt b/a.txt\n"}
	applied, err := ApplyGitPatch(server.URL, "token-value", input)
	if err != nil {
		t.Fatalf("apply patch: %v", err)
	}
	if applied.Status != "applied" || applied.FilesChanged != 1 {
		t.Fatalf("applied = %#v", applied)
	}

	reverted, err := RevertGitPatch(server.URL, "token-value", input)
	if err != nil {
		t.Fatalf("revert patch: %v", err)
	}
	if reverted.Status != "reverted" || reverted.FilesChanged != 1 {
		t.Fatalf("reverted = %#v", reverted)
	}
}
