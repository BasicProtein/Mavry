package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	"github.com/mavry/mavry/daemon/internal/appfactory"
	"github.com/mavry/mavry/daemon/internal/apps"
	"github.com/mavry/mavry/daemon/internal/events"
)

func TestAppFactoryRoutesCreateValidateAndPublish(t *testing.T) {
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"codex","target":"local"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	draftDir := created["draftDir"].(string)
	if created["provider"] != "codex" || created["target"] != "local" {
		t.Fatalf("agent target = %#v/%#v, want codex/local", created["provider"], created["target"])
	}
	writeFactoryHTTPManifest(t, filepath.Join(draftDir, "mavry.app.json"))

	validateRequest := httptest.NewRequest(http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	validateRequest.Header.Set("Authorization", "Bearer secret-token")
	validateRecorder := httptest.NewRecorder()
	server.ServeHTTP(validateRecorder, validateRequest)
	if validateRecorder.Code != http.StatusOK {
		t.Fatalf("validate status = %d, body = %s", validateRecorder.Code, validateRecorder.Body.String())
	}

	publishRequest := httptest.NewRequest(http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	publishRequest.Header.Set("Authorization", "Bearer secret-token")
	publishRecorder := httptest.NewRecorder()
	server.ServeHTTP(publishRecorder, publishRequest)
	if publishRecorder.Code != http.StatusOK {
		t.Fatalf("publish status = %d, body = %s", publishRecorder.Code, publishRecorder.Body.String())
	}

	var published map[string]any
	if err := json.Unmarshal(publishRecorder.Body.Bytes(), &published); err != nil {
		t.Fatalf("decode publish response: %v", err)
	}
	job := published["job"].(map[string]any)
	installation := published["installation"].(map[string]any)
	if job["status"] != "published" || installation["id"] == "" {
		t.Fatalf("publish response = %#v", published)
	}
}

func TestAppFactoryValidateRouteReturnsFailedJob(t *testing.T) {
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)

	validateResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	if validateResponse.Code != http.StatusBadRequest {
		t.Fatalf("validate status = %d, body = %s", validateResponse.Code, validateResponse.Body.String())
	}
	var failed map[string]any
	if err := json.Unmarshal(validateResponse.Body.Bytes(), &failed); err != nil {
		t.Fatalf("decode validate response: %v", err)
	}
	job := failed["job"].(map[string]any)
	if failed["code"] != "app_factory_validate_failed" || job["status"] != "validation_failed" || job["validationError"] == "" {
		t.Fatalf("validate response = %#v", failed)
	}
	if job["draftDir"] == "" {
		t.Fatalf("failed job missing draft dir: %#v", job)
	}
}

func TestAppFactoryCreateRouteStartsAgentSession(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID, ok := created["agentSessionId"].(string)
	if !ok || sessionID == "" {
		t.Fatalf("agent session id missing from job: %#v", created)
	}

	sessions, err := agentService.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list agent sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != sessionID || sessions[0].Provider != "generic" || sessions[0].Target != "shell" {
		t.Fatalf("sessions = %#v, job session id = %q", sessions, sessionID)
	}
	messages, err := agentService.ListMessages(sessionID, 0)
	if err != nil {
		t.Fatalf("list agent messages: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("message count = %d, want 2: %#v", len(messages), messages)
	}
	draftDir, ok := created["draftDir"].(string)
	if !ok || draftDir == "" {
		t.Fatalf("draft dir missing from job: %#v", created)
	}
	if messages[0].Role != "user" || !strings.Contains(messages[0].Text, "Build notes") || !strings.Contains(messages[0].Text, draftDir) || !strings.Contains(messages[0].Text, "passes validation") {
		t.Fatalf("user message = %#v", messages[0])
	}
	if messages[1].Role != "assistant" || messages[1].Text == "" {
		t.Fatalf("assistant message = %#v", messages[1])
	}
}

func TestBuildAppFactoryInitialAgentInputIncludesDraftAndRequest(t *testing.T) {
	prompt := buildAppFactoryInitialAgentInput(appfactory.Job{
		Prompt:   "Build notes",
		DraftDir: filepath.Join("E:", "MavryDrafts", "job_1", "draft"),
	})

	if !strings.Contains(prompt, "Build notes") || !strings.Contains(prompt, "MavryDrafts") || !strings.Contains(prompt, "passes validation") {
		t.Fatalf("initial input = %q", prompt)
	}
}

func TestAppFactoryCreateRouteDoesNotLeaveAgentSessionWhenJobCreateFails(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":" ","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusBadRequest {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	sessions, err := agentService.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("sessions after failed create = %#v, want none", sessions)
	}
}

func TestAppFactoryCreateRouteDeletesAgentSessionWhenJobStoreFails(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      failingAppFactorySaveStore{},
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusBadRequest {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	sessions, err := agentService.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("sessions after failed store create = %#v, want none", sessions)
	}
}

func TestAppFactoryCreateRouteDeletesJobAndAgentSessionWhenInitialAgentInputFails(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	agentService.SetRuntime(failingAgentRuntime{})
	store := appfactory.NewMemoryStore()
	draftRoot := t.TempDir()
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusBadRequest {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	sessions, err := agentService.ListSessions("workspace_1")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("sessions after failed agent input = %#v, want none", sessions)
	}
	jobs, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("jobs after failed agent input = %#v, want none", jobs)
	}
	entries, err := os.ReadDir(draftRoot)
	if err != nil {
		t.Fatalf("read draft root: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("draft root entries after failed agent input = %#v, want none", entries)
	}
}

func TestAppFactoryRepairRouteQueuesAgentInput(t *testing.T) {
	agentService := agent.NewService(agent.NewMemoryStore(), events.NewHub())
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	sessionID := created["agentSessionId"].(string)

	validateResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	if validateResponse.Code != http.StatusBadRequest {
		t.Fatalf("validate status = %d, body = %s", validateResponse.Code, validateResponse.Body.String())
	}
	repairResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/repair", nil)
	if repairResponse.Code != http.StatusOK {
		t.Fatalf("repair status = %d, body = %s", repairResponse.Code, repairResponse.Body.String())
	}
	var repaired map[string]any
	if err := json.Unmarshal(repairResponse.Body.Bytes(), &repaired); err != nil {
		t.Fatalf("decode repair response: %v", err)
	}
	if repaired["id"] != jobID || repaired["status"] != "drafting" {
		t.Fatalf("repair response = %#v", repaired)
	}

	messages, err := agentService.ListMessages(sessionID, 0)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("message count = %d, want 4: %#v", len(messages), messages)
	}
	repairPrompt := messages[2].Text
	if messages[2].Role != "user" || !strings.Contains(repairPrompt, "passes validation") || !strings.Contains(repairPrompt, "Validation error:") || !strings.Contains(repairPrompt, "mavry.app.json") {
		t.Fatalf("repair user message = %#v", messages[2])
	}

	logs, err := service.ListLogs(jobID)
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if logs[len(logs)-1].Message != "Repair request queued" {
		t.Fatalf("last log = %#v", logs[len(logs)-1])
	}
}

func TestAppFactoryRollbackRoute(t *testing.T) {
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	draftDir := created["draftDir"].(string)
	writeFactoryHTTPManifestVersion(t, filepath.Join(draftDir, "mavry.app.json"), "0.1.0", "Notes One")
	publishFirst := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	if publishFirst.Code != http.StatusOK {
		t.Fatalf("first publish status = %d, body = %s", publishFirst.Code, publishFirst.Body.String())
	}
	writeFactoryHTTPManifestVersion(t, filepath.Join(draftDir, "mavry.app.json"), "0.2.0", "Notes Two")
	publishSecond := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	if publishSecond.Code != http.StatusOK {
		t.Fatalf("second publish status = %d, body = %s", publishSecond.Code, publishSecond.Body.String())
	}

	rollbackResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/rollback", nil)
	if rollbackResponse.Code != http.StatusOK {
		t.Fatalf("rollback status = %d, body = %s", rollbackResponse.Code, rollbackResponse.Body.String())
	}
	var rolledBack map[string]any
	if err := json.Unmarshal(rollbackResponse.Body.Bytes(), &rolledBack); err != nil {
		t.Fatalf("decode rollback response: %v", err)
	}
	job := rolledBack["job"].(map[string]any)
	installation := rolledBack["installation"].(map[string]any)
	manifest := installation["manifest"].(map[string]any)
	if job["status"] != "rolled_back" || manifest["version"] != "0.1.0" {
		t.Fatalf("rollback response = %#v", rolledBack)
	}
}

func TestAppFactoryListRoute(t *testing.T) {
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AppFactoryService: service})
	_ = authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes"}`))

	response := authedRequest(t, server, http.MethodGet, "/workspaces/workspace_1/app-factory/jobs", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", response.Code, response.Body.String())
	}

	var jobs []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &jobs); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("job count = %d, want 1", len(jobs))
	}
}

func TestAppFactoryJobLogsRoute(t *testing.T) {
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	draftDir := created["draftDir"].(string)
	_ = authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	writeFactoryHTTPManifest(t, filepath.Join(draftDir, "mavry.app.json"))
	publishResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	if publishResponse.Code != http.StatusOK {
		t.Fatalf("publish status = %d, body = %s", publishResponse.Code, publishResponse.Body.String())
	}

	logsResponse := authedRequest(t, server, http.MethodGet, "/app-factory/jobs/"+jobID+"/logs", nil)
	if logsResponse.Code != http.StatusOK {
		t.Fatalf("logs status = %d, body = %s", logsResponse.Code, logsResponse.Body.String())
	}
	var logs []map[string]any
	if err := json.Unmarshal(logsResponse.Body.Bytes(), &logs); err != nil {
		t.Fatalf("decode logs response: %v", err)
	}
	if len(logs) != 3 {
		t.Fatalf("log count = %d, want 3: %#v", len(logs), logs)
	}
	if logs[0]["message"] != "Draft created" || logs[1]["level"] != "error" || logs[2]["message"] != "Published version 0.1.0" {
		t.Fatalf("logs = %#v", logs)
	}
}

func TestAppFactoryCreateRoutePublishesAgentDirtyEvents(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"app.factory.job.changed", "agent.session.changed", "agent.message.changed"})
	defer subscription.Close()
	_ = receiveFactoryFrame(t, subscription)
	agentService := agent.NewService(agent.NewMemoryStore(), hub)
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", EventHub: hub, AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	sessionID := created["agentSessionId"].(string)

	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 1)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 2)
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)
}

func TestAppFactoryRepairRoutePublishesDirtyEvents(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"app.factory.job.changed", "agent.session.changed", "agent.message.changed"})
	defer subscription.Close()
	_ = receiveFactoryFrame(t, subscription)
	agentService := agent.NewService(agent.NewMemoryStore(), hub)
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", EventHub: hub, AgentService: agentService, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes","provider":"generic","target":"shell"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	sessionID := created["agentSessionId"].(string)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 1)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 2)
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)

	validateResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	if validateResponse.Code != http.StatusBadRequest {
		t.Fatalf("validate status = %d, body = %s", validateResponse.Code, validateResponse.Body.String())
	}
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)

	repairResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/repair", nil)
	if repairResponse.Code != http.StatusOK {
		t.Fatalf("repair status = %d, body = %s", repairResponse.Code, repairResponse.Body.String())
	}
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 3)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentSessionEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID)
	assertAgentMessageEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", sessionID, 4)
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)
}

func TestAppFactoryRoutesPublishDirtyEvents(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"app.factory.job.changed", "app.changed"})
	defer subscription.Close()
	_ = receiveFactoryFrame(t, subscription)
	service := appfactory.NewService(appfactory.Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  t.TempDir(),
		Store:      appfactory.NewMemoryStore(),
	})
	server := NewServer(Config{Token: "secret-token", EventHub: hub, AppFactoryService: service})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/app-factory/jobs", []byte(`{"prompt":"Build notes"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	jobID := created["id"].(string)
	draftDir := created["draftDir"].(string)
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)

	validateFailed := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	if validateFailed.Code != http.StatusBadRequest {
		t.Fatalf("failed validate status = %d, body = %s", validateFailed.Code, validateFailed.Body.String())
	}
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)

	writeFactoryHTTPManifestVersion(t, filepath.Join(draftDir, "mavry.app.json"), "0.1.0", "Notes One")
	validateSucceeded := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/validate", nil)
	if validateSucceeded.Code != http.StatusOK {
		t.Fatalf("validate status = %d, body = %s", validateSucceeded.Code, validateSucceeded.Body.String())
	}
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)

	publishFirst := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	if publishFirst.Code != http.StatusOK {
		t.Fatalf("first publish status = %d, body = %s", publishFirst.Code, publishFirst.Body.String())
	}
	firstAppID := decodeInstallationID(t, publishFirst.Body.Bytes())
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)
	assertFactoryAppEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", firstAppID)

	writeFactoryHTTPManifestVersion(t, filepath.Join(draftDir, "mavry.app.json"), "0.2.0", "Notes Two")
	publishSecond := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/publish", nil)
	if publishSecond.Code != http.StatusOK {
		t.Fatalf("second publish status = %d, body = %s", publishSecond.Code, publishSecond.Body.String())
	}
	secondAppID := decodeInstallationID(t, publishSecond.Body.Bytes())
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)
	assertFactoryAppEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", secondAppID)

	rollbackResponse := authedRequest(t, server, http.MethodPost, "/app-factory/jobs/"+jobID+"/rollback", nil)
	if rollbackResponse.Code != http.StatusOK {
		t.Fatalf("rollback status = %d, body = %s", rollbackResponse.Code, rollbackResponse.Body.String())
	}
	rollbackAppID := decodeInstallationID(t, rollbackResponse.Body.Bytes())
	assertFactoryEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", jobID)
	assertFactoryAppEvent(t, receiveFactoryFrame(t, subscription), "workspace_1", rollbackAppID)
}

func receiveFactoryFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for app factory event")
		return events.ServerFrame{}
	}
}

func assertFactoryEvent(t *testing.T, frame events.ServerFrame, workspaceID string, jobID string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "app.factory.job.changed" {
		t.Fatalf("topic = %q, want app.factory.job.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["jobId"]; got != jobID {
		t.Fatalf("job id = %#v, want %q", got, jobID)
	}
}

func assertFactoryAppEvent(t *testing.T, frame events.ServerFrame, workspaceID string, appID string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "app.changed" {
		t.Fatalf("topic = %q, want app.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["appId"]; got != appID {
		t.Fatalf("app id = %#v, want %q", got, appID)
	}
}

func assertAgentSessionEvent(t *testing.T, frame events.ServerFrame, workspaceID string, sessionID string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "agent.session.changed" {
		t.Fatalf("topic = %q, want agent.session.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["sessionId"]; got != sessionID {
		t.Fatalf("session id = %#v, want %q", got, sessionID)
	}
}

func assertAgentMessageEvent(t *testing.T, frame events.ServerFrame, workspaceID string, sessionID string, version int64) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "agent.message.changed" {
		t.Fatalf("topic = %q, want agent.message.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["sessionId"]; got != sessionID {
		t.Fatalf("session id = %#v, want %q", got, sessionID)
	}
	switch got := frame.Event.Payload["version"].(type) {
	case int:
		if int64(got) == version {
			return
		}
	case int64:
		if got == version {
			return
		}
	}
	t.Fatalf("version = %#v, want %d", frame.Event.Payload["version"], version)
}

func decodeInstallationID(t *testing.T, content []byte) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(content, &body); err != nil {
		t.Fatalf("decode app factory response: %v", err)
	}
	installation, ok := body["installation"].(map[string]any)
	if !ok {
		t.Fatalf("installation missing from response: %#v", body)
	}
	id, ok := installation["id"].(string)
	if !ok || id == "" {
		t.Fatalf("installation id invalid: %#v", installation)
	}
	return id
}

type failingAppFactorySaveStore struct{}

func (failingAppFactorySaveStore) Save(job appfactory.Job) error {
	return errors.New("save failed")
}

func (failingAppFactorySaveStore) Delete(id string) error {
	return nil
}

func (failingAppFactorySaveStore) Get(id string) (appfactory.Job, bool, error) {
	return appfactory.Job{}, false, nil
}

func (failingAppFactorySaveStore) List(workspaceID string) ([]appfactory.Job, error) {
	return nil, nil
}

func (failingAppFactorySaveStore) AppendLog(log appfactory.JobLog) error {
	return nil
}

func (failingAppFactorySaveStore) ListLogs(jobID string) ([]appfactory.JobLog, error) {
	return nil, nil
}

type failingAgentRuntime struct{}

func (failingAgentRuntime) Process(agent.RuntimeInput) (agent.RuntimeResult, error) {
	return agent.RuntimeResult{}, errors.New("runtime failed")
}

func writeFactoryHTTPManifest(t *testing.T, path string) {
	t.Helper()
	writeFactoryHTTPManifestVersion(t, path, "0.1.0", "Notes")
}

func writeFactoryHTTPManifestVersion(t *testing.T, path string, version string, name string) {
	t.Helper()
	content := []byte(`{"schemaVersion":"mavry.app.v1","appId":"notes","version":"` + version + `","name":"` + name + `","runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "bootstrap.ps1"), []byte("echo ready"), 0o600); err != nil {
		t.Fatalf("write bootstrap: %v", err)
	}
}
