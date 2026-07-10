package client

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAppFactoryClientCreateListValidatePublishAndRollback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/app-factory/jobs":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("content type = %q, want application/json", r.Header.Get("Content-Type"))
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create body: %v", err)
			}
			if body["provider"] != "codex" || body["target"] != "local" {
				t.Fatalf("create body = %#v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","prompt":"Build notes","provider":"codex","target":"local","agentSessionId":"agent_session_1","draftDir":"E:/Drafts/job_1","status":"drafting"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/workspace_1/app-factory/jobs":
			_, _ = w.Write([]byte(`[{"id":"job_1","workspaceId":"workspace_1","status":"drafting"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/validate":
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","status":"validated","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/publish":
			_, _ = w.Write([]byte(`{"job":{"id":"job_1","workspaceId":"workspace_1","status":"published","installationId":"app_1"},"installation":{"id":"app_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/rollback":
			_, _ = w.Write([]byte(`{"job":{"id":"job_1","workspaceId":"workspace_1","status":"rolled_back","installationId":"app_1"},"installation":{"id":"app_1","workspaceId":"workspace_1","status":"stopped","manifest":{"appId":"notes","name":"Notes","version":"0.1.0"}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/app-factory/jobs/job_1/repair":
			_, _ = w.Write([]byte(`{"id":"job_1","workspaceId":"workspace_1","status":"validation_failed","validationError":"manifest file was not found","agentSessionId":"agent_session_1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/app-factory/jobs/job_1/logs":
			_, _ = w.Write([]byte(`[{"id":"app_factory_log_1","jobId":"job_1","sequence":1,"level":"info","message":"Draft created","createdAt":"2026-07-08T10:00:00Z"}]`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	job, err := CreateAppFactoryJob(server.URL, "token-value", "workspace_1", CreateAppFactoryJobInput{Prompt: "Build notes", Provider: "codex", Target: "local"})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if job.ID != "job_1" || job.Status != "drafting" {
		t.Fatalf("created job = %#v", job)
	}
	if job.Provider != "codex" || job.Target != "local" {
		t.Fatalf("agent target = %q/%q, want codex/local", job.Provider, job.Target)
	}
	if job.AgentSessionID != "agent_session_1" {
		t.Fatalf("agent session id = %q, want agent_session_1", job.AgentSessionID)
	}

	jobs, err := ListAppFactoryJobs(server.URL, "token-value", "workspace_1")
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("job count = %d, want 1", len(jobs))
	}

	validated, err := ValidateAppFactoryJob(server.URL, "token-value", "job_1")
	if err != nil {
		t.Fatalf("validate job: %v", err)
	}
	if validated.Status != "validated" {
		t.Fatalf("status = %q, want validated", validated.Status)
	}

	published, err := PublishAppFactoryJob(server.URL, "token-value", "job_1")
	if err != nil {
		t.Fatalf("publish job: %v", err)
	}
	if published.Job.Status != "published" || published.Installation.ID != "app_1" {
		t.Fatalf("published = %#v", published)
	}

	rolledBack, err := RollbackAppFactoryJob(server.URL, "token-value", "job_1")
	if err != nil {
		t.Fatalf("rollback job: %v", err)
	}
	if rolledBack.Job.Status != "rolled_back" || rolledBack.Installation.ID != "app_1" {
		t.Fatalf("rolled back = %#v", rolledBack)
	}

	repaired, err := RepairAppFactoryJob(server.URL, "token-value", "job_1")
	if err != nil {
		t.Fatalf("repair job: %v", err)
	}
	if repaired.Status != "validation_failed" || repaired.AgentSessionID != "agent_session_1" {
		t.Fatalf("repaired = %#v", repaired)
	}

	logs, err := ListAppFactoryJobLogs(server.URL, "token-value", "job_1")
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(logs) != 1 || logs[0].ID != "app_factory_log_1" || logs[0].Message != "Draft created" {
		t.Fatalf("logs = %#v", logs)
	}
}

func TestAppFactoryClientReturnsFailedJobOnValidationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/app-factory/jobs/job_1/validate" {
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"app_factory_validate_failed","message":"manifest file was not found","job":{"id":"job_1","workspaceId":"workspace_1","status":"validation_failed","draftDir":"E:/Drafts/job_1","validationError":"manifest file was not found"}}`))
	}))
	defer server.Close()

	_, err := ValidateAppFactoryJob(server.URL, "token-value", "job_1")
	if err == nil {
		t.Fatal("expected validation error")
	}
	var validationErr *AppFactoryValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %T %v, want AppFactoryValidationError", err, err)
	}
	if validationErr.Code != "app_factory_validate_failed" || validationErr.Job.Status != "validation_failed" || validationErr.Job.ValidationError == "" {
		t.Fatalf("validation error = %#v", validationErr)
	}
}
