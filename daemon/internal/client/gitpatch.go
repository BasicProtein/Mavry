package client

import (
	"bytes"
	"encoding/json"
	"net/http"
)

type GitPatchInput struct {
	Root  string `json:"root"`
	Patch string `json:"patch"`
}

type GitPatchResult struct {
	Status       string `json:"status"`
	Root         string `json:"root"`
	FilesChanged int    `json:"filesChanged"`
}

func ApplyGitPatch(endpoint string, token string, input GitPatchInput) (GitPatchResult, error) {
	return postGitPatch(endpoint, token, "/git-patches/apply", input)
}

func RevertGitPatch(endpoint string, token string, input GitPatchInput) (GitPatchResult, error) {
	return postGitPatch(endpoint, token, "/git-patches/revert", input)
}

func postGitPatch(endpoint string, token string, path string, input GitPatchInput) (GitPatchResult, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return GitPatchResult{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, path, token, bytes.NewReader(body))
	if err != nil {
		return GitPatchResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var result GitPatchResult
	if err := doJSON(request, http.StatusOK, &result); err != nil {
		return GitPatchResult{}, err
	}
	return result, nil
}
