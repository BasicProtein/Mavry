package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type AppFactoryJob struct {
	ID                string                       `json:"id"`
	WorkspaceID       string                       `json:"workspaceId"`
	Prompt            string                       `json:"prompt"`
	Provider          string                       `json:"provider"`
	Target            string                       `json:"target"`
	AgentSessionID    string                       `json:"agentSessionId,omitempty"`
	DraftDir          string                       `json:"draftDir"`
	Status            string                       `json:"status"`
	ValidationError   string                       `json:"validationError,omitempty"`
	Manifest          AppManifest                  `json:"manifest,omitempty"`
	InstallationID    string                       `json:"installationId,omitempty"`
	VersionsDir       string                       `json:"versionsDir,omitempty"`
	ActiveVersionID   string                       `json:"activeVersionId,omitempty"`
	PublishedVersions []AppFactoryPublishedVersion `json:"publishedVersions,omitempty"`
}

type AppFactoryPublishedVersion struct {
	ID          string      `json:"id"`
	PackageDir  string      `json:"packageDir"`
	Manifest    AppManifest `json:"manifest"`
	PublishedAt string      `json:"publishedAt"`
}

type AppFactoryJobLog struct {
	ID        string `json:"id"`
	JobID     string `json:"jobId"`
	Sequence  int    `json:"sequence"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}

type CreateAppFactoryJobInput struct {
	Prompt   string `json:"prompt"`
	Provider string `json:"provider,omitempty"`
	Target   string `json:"target,omitempty"`
}

type AppFactoryValidationError struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Job     AppFactoryJob `json:"job"`
}

func (e *AppFactoryValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "app factory validation failed"
}

type PublishAppFactoryResult struct {
	Job          AppFactoryJob   `json:"job"`
	Installation AppInstallation `json:"installation"`
}

func CreateAppFactoryJob(endpoint string, token string, workspaceID string, input CreateAppFactoryJobInput) (AppFactoryJob, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return AppFactoryJob{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/app-factory/jobs", token, bytes.NewReader(body))
	if err != nil {
		return AppFactoryJob{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var job AppFactoryJob
	if err := doJSON(request, http.StatusCreated, &job); err != nil {
		return AppFactoryJob{}, err
	}
	return job, nil
}

func ListAppFactoryJobs(endpoint string, token string, workspaceID string) ([]AppFactoryJob, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/app-factory/jobs", token, nil)
	if err != nil {
		return nil, err
	}

	var jobs []AppFactoryJob
	if err := doJSON(request, http.StatusOK, &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

func ValidateAppFactoryJob(endpoint string, token string, jobID string) (AppFactoryJob, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/app-factory/jobs/"+url.PathEscape(jobID)+"/validate", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return AppFactoryJob{}, err
	}

	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return AppFactoryJob{}, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusBadRequest {
		var validationErr AppFactoryValidationError
		if err := json.NewDecoder(response.Body).Decode(&validationErr); err != nil {
			return AppFactoryJob{}, err
		}
		return validationErr.Job, &validationErr
	}
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		return AppFactoryJob{}, fmt.Errorf("request failed with status %d: %s", response.StatusCode, string(body))
	}

	var job AppFactoryJob
	if err := json.NewDecoder(response.Body).Decode(&job); err != nil {
		return AppFactoryJob{}, err
	}
	return job, nil
}

func PublishAppFactoryJob(endpoint string, token string, jobID string) (PublishAppFactoryResult, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/app-factory/jobs/"+url.PathEscape(jobID)+"/publish", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return PublishAppFactoryResult{}, err
	}

	var result PublishAppFactoryResult
	if err := doJSON(request, http.StatusOK, &result); err != nil {
		return PublishAppFactoryResult{}, err
	}
	return result, nil
}

func RollbackAppFactoryJob(endpoint string, token string, jobID string) (PublishAppFactoryResult, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/app-factory/jobs/"+url.PathEscape(jobID)+"/rollback", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return PublishAppFactoryResult{}, err
	}

	var result PublishAppFactoryResult
	if err := doJSON(request, http.StatusOK, &result); err != nil {
		return PublishAppFactoryResult{}, err
	}
	return result, nil
}

func RepairAppFactoryJob(endpoint string, token string, jobID string) (AppFactoryJob, error) {
	request, err := newRequest(http.MethodPost, endpoint, "/app-factory/jobs/"+url.PathEscape(jobID)+"/repair", token, bytes.NewReader([]byte("{}")))
	if err != nil {
		return AppFactoryJob{}, err
	}

	var job AppFactoryJob
	if err := doJSON(request, http.StatusOK, &job); err != nil {
		return AppFactoryJob{}, err
	}
	return job, nil
}

func ListAppFactoryJobLogs(endpoint string, token string, jobID string) ([]AppFactoryJobLog, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/app-factory/jobs/"+url.PathEscape(jobID)+"/logs", token, nil)
	if err != nil {
		return nil, err
	}

	var logs []AppFactoryJobLog
	if err := doJSON(request, http.StatusOK, &logs); err != nil {
		return nil, err
	}
	return logs, nil
}
