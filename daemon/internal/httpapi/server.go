package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	slashpath "path"
	"strconv"
	"strings"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	"github.com/mavry/mavry/daemon/internal/appfactory"
	"github.com/mavry/mavry/daemon/internal/apps"
	"github.com/mavry/mavry/daemon/internal/events"
	"github.com/mavry/mavry/daemon/internal/files"
	"github.com/mavry/mavry/daemon/internal/gitpatch"
	"github.com/mavry/mavry/daemon/internal/tasks"
	"github.com/mavry/mavry/daemon/internal/terminal"
	"github.com/mavry/mavry/daemon/internal/workbench"
	"github.com/mavry/mavry/daemon/internal/workspace"
)

type Config struct {
	Addr                  string
	AgentCommandLookup    agent.CommandLookup
	AgentReadinessChecker agent.ReadinessChecker
	Token                 string
	AgentService          *agent.Service
	AppFactoryService     *appfactory.Service
	AppService            *apps.Service
	EventHub              *events.Hub
	GitPatchService       *gitpatch.Service
	TaskService           *tasks.Service
	TerminalService       *terminal.Service
	WorkspaceService      *workspace.Service
	WorkbenchService      *workbench.Service
}

func DefaultConfig() Config {
	return Config{
		Addr: "127.0.0.1:0",
	}
}

func NewServer(config Config) http.Handler {
	workspaceService := config.WorkspaceService
	if workspaceService == nil {
		workspaceService = workspace.NewService(workspace.NewMemoryStore())
	}
	workbenchService := config.WorkbenchService
	if workbenchService == nil {
		workbenchService = workbench.NewService(workbench.NewMemoryStore())
	}
	eventHub := config.EventHub
	if eventHub == nil {
		eventHub = events.NewHub()
	}
	agentService := config.AgentService
	if agentService == nil {
		agentService = agent.NewService(agent.NewMemoryStore(), eventHub)
	}
	if config.AgentCommandLookup != nil {
		agentService.SetCommandLookup(config.AgentCommandLookup)
	}
	if config.AgentReadinessChecker != nil {
		agentService.SetReadinessChecker(config.AgentReadinessChecker)
	}
	agentService.SetWorkspaceRootResolver(func(workspaceID string) (string, bool, error) {
		found, ok, err := workspaceService.Get(workspaceID)
		if err != nil || !ok {
			return "", ok, err
		}
		return found.Root, true, nil
	})
	appService := config.AppService
	if appService == nil {
		appService = apps.NewService(apps.NewMemoryStore())
	}
	appService.SetChangeHandler(func(installation apps.Installation) {
		publishAppEvent(eventHub, installation)
	})
	appFactoryService := config.AppFactoryService
	if appFactoryService == nil {
		appFactoryService = appfactory.NewService(appfactory.Config{AppService: appService})
	}
	gitPatchService := config.GitPatchService
	if gitPatchService == nil {
		gitPatchService = gitpatch.NewService()
	}
	taskService := config.TaskService
	if taskService == nil {
		taskService = tasks.NewService(tasks.NewMemoryStore())
	}
	terminalService := config.TerminalService
	if terminalService == nil {
		terminalService = terminal.NewService(terminal.NewMemoryStore())
	}
	terminalService.SetChangeHandler(func(session terminal.Session) {
		publishTerminalEvent(eventHub, session)
	})

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"service": "mavry-daemon",
			"status":  "ok",
		})
	})

	mux.HandleFunc("GET /events/ws", func(w http.ResponseWriter, r *http.Request) {
		serveEventsWebSocket(eventHub, w, r)
	})

	mux.HandleFunc("GET /workspaces", func(w http.ResponseWriter, r *http.Request) {
		workspaces, err := workspaceService.List()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "workspace_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, workspaces)
	})

	mux.HandleFunc("POST /workspaces", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name string `json:"name"`
			Root string `json:"root"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}

		created, err := workspaceService.Create(workspace.CreateInput{
			Name: input.Name,
			Root: input.Root,
			Now:  time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "workspace_create_failed", err.Error())
			return
		}

		publishDirtyEvent(eventHub, "workspace.changed", created.ID, map[string]any{"workspaceId": created.ID})
		writeJSON(w, http.StatusCreated, created)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/workbench", func(w http.ResponseWriter, r *http.Request) {
		snapshot, err := workbenchService.Load(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "workbench_load_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
	})

	mux.HandleFunc("PUT /workspaces/{workspaceID}/workbench", func(w http.ResponseWriter, r *http.Request) {
		var snapshot workbench.Snapshot
		if err := json.NewDecoder(r.Body).Decode(&snapshot); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		snapshot.WorkspaceID = r.PathValue("workspaceID")
		if err := workbenchService.Save(snapshot); err != nil {
			writeError(w, http.StatusBadRequest, "workbench_save_failed", err.Error())
			return
		}

		loaded, err := workbenchService.Load(snapshot.WorkspaceID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "workbench_load_failed", err.Error())
			return
		}
		publishDirtyEvent(eventHub, "workbench.changed", loaded.WorkspaceID, map[string]any{"workspaceId": loaded.WorkspaceID})
		writeJSON(w, http.StatusOK, loaded)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/tasks", func(w http.ResponseWriter, r *http.Request) {
		tasks, err := taskService.List(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "task_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, tasks)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/tasks", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		task, err := taskService.Create(tasks.CreateInput{
			WorkspaceID: r.PathValue("workspaceID"),
			Title:       input.Title,
			Body:        input.Body,
			Now:         time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "task_create_failed", err.Error())
			return
		}
		publishDirtyEvent(eventHub, "task.changed", task.WorkspaceID, map[string]any{"taskId": task.ID})
		writeJSON(w, http.StatusCreated, task)
	})

	mux.HandleFunc("POST /tasks/{taskID}/status", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Status         string `json:"status"`
			AgentSessionID string `json:"agentSessionId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		task, err := taskService.UpdateStatus(tasks.UpdateStatusInput{
			ID:             r.PathValue("taskID"),
			Status:         input.Status,
			AgentSessionID: input.AgentSessionID,
			Now:            time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "task_status_update_failed", err.Error())
			return
		}
		publishDirtyEvent(eventHub, "task.changed", task.WorkspaceID, map[string]any{"taskId": task.ID})
		writeJSON(w, http.StatusOK, task)
	})

	mux.HandleFunc("GET /tasks/{taskID}/runs", func(w http.ResponseWriter, r *http.Request) {
		runs, err := taskService.ListRuns(r.PathValue("taskID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "task_run_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, runs)
	})

	mux.HandleFunc("POST /tasks/{taskID}/runs", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			AgentSessionID string `json:"agentSessionId"`
			Summary        string `json:"summary"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		run, err := taskService.StartRun(tasks.StartRunInput{
			TaskID:         r.PathValue("taskID"),
			AgentSessionID: input.AgentSessionID,
			Summary:        input.Summary,
			Now:            time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "task_run_create_failed", err.Error())
			return
		}
		linkedRun, sent, err := sendTaskRunInput(taskService, agentService, run, time.Now().UTC())
		if err != nil {
			failedRun, completeErr := taskService.CompleteRun(tasks.CompleteRunInput{
				RunID:  run.ID,
				Status: "failed",
				Now:    time.Now().UTC(),
			})
			if completeErr != nil {
				writeError(w, http.StatusBadRequest, "task_run_agent_input_failed", err.Error())
				return
			}
			run = failedRun
			_, _ = taskService.AppendRunLog(tasks.AppendRunLogInput{
				RunID:   run.ID,
				Level:   "error",
				Message: err.Error(),
				Now:     time.Now().UTC(),
			})
		} else if sent {
			run = linkedRun
		}
		publishDirtyEvent(eventHub, "task.run.changed", run.WorkspaceID, map[string]any{"taskId": run.TaskID, "runId": run.ID})
		writeJSON(w, http.StatusCreated, run)
	})

	mux.HandleFunc("GET /task-runs/{runID}/logs", func(w http.ResponseWriter, r *http.Request) {
		logs, err := taskService.ListRunLogs(r.PathValue("runID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "task_run_log_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, logs)
	})

	mux.HandleFunc("POST /task-runs/{runID}/logs", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Level   string `json:"level"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		log, err := taskService.AppendRunLog(tasks.AppendRunLogInput{
			RunID:   r.PathValue("runID"),
			Level:   input.Level,
			Message: input.Message,
			Now:     time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "task_run_log_create_failed", err.Error())
			return
		}
		if run, ok, err := taskService.GetRun(log.RunID); err == nil && ok {
			publishDirtyEvent(eventHub, "task.run.changed", run.WorkspaceID, map[string]any{"taskId": run.TaskID, "runId": run.ID})
		}
		writeJSON(w, http.StatusCreated, log)
	})

	mux.HandleFunc("POST /task-runs/{runID}/complete", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		run, err := taskService.CompleteRun(tasks.CompleteRunInput{
			RunID:  r.PathValue("runID"),
			Status: input.Status,
			Now:    time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "task_run_complete_failed", err.Error())
			return
		}
		publishDirtyEvent(eventHub, "task.run.changed", run.WorkspaceID, map[string]any{"taskId": run.TaskID, "runId": run.ID})
		writeJSON(w, http.StatusOK, run)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/apps", func(w http.ResponseWriter, r *http.Request) {
		installations, err := appService.List(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "app_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, installations)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/apps", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			PackageDir string `json:"packageDir"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		installation, err := appService.Install(apps.InstallInput{
			WorkspaceID: r.PathValue("workspaceID"),
			PackageDir:  input.PackageDir,
			Now:         time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_install_failed", err.Error())
			return
		}
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusCreated, installation)
	})

	mux.HandleFunc("POST /apps/{appID}/start", func(w http.ResponseWriter, r *http.Request) {
		installation, err := appService.Start(r.PathValue("appID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_start_failed", err.Error())
			return
		}
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, installation)
	})

	mux.HandleFunc("POST /git-patches/apply", func(w http.ResponseWriter, r *http.Request) {
		input, ok := decodeGitPatchInput(w, r)
		if !ok {
			return
		}
		result, err := gitPatchService.Apply(input)
		if err != nil {
			writePatchError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /git-patches/revert", func(w http.ResponseWriter, r *http.Request) {
		input, ok := decodeGitPatchInput(w, r)
		if !ok {
			return
		}
		result, err := gitPatchService.Revert(input)
		if err != nil {
			writePatchError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /apps/{appID}/stop", func(w http.ResponseWriter, r *http.Request) {
		installation, err := appService.Stop(r.PathValue("appID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_stop_failed", err.Error())
			return
		}
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, installation)
	})

	mux.HandleFunc("POST /apps/{appID}/restart", func(w http.ResponseWriter, r *http.Request) {
		installation, err := appService.Restart(r.PathValue("appID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_restart_failed", err.Error())
			return
		}
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, installation)
	})

	mux.HandleFunc("GET /apps/{appID}/logs", func(w http.ResponseWriter, r *http.Request) {
		logs, err := appService.ReadLogs(r.PathValue("appID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_logs_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, logs)
	})

	mux.HandleFunc("DELETE /apps/{appID}", func(w http.ResponseWriter, r *http.Request) {
		installation, err := appService.Uninstall(r.PathValue("appID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_uninstall_failed", err.Error())
			return
		}
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, installation)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/app-factory/jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := appFactoryService.List(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "app_factory_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, jobs)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/app-factory/jobs", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Prompt   string `json:"prompt"`
			Provider string `json:"provider"`
			Target   string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		if strings.TrimSpace(input.Prompt) == "" {
			writeError(w, http.StatusBadRequest, "app_factory_create_failed", "app factory prompt is required")
			return
		}
		now := time.Now().UTC()
		agentSessionID := ""
		var agentSession agent.Session
		if strings.TrimSpace(input.Provider) != "" && strings.TrimSpace(input.Target) != "" {
			session, err := agentService.CreateSession(agent.CreateSessionInput{
				WorkspaceID: r.PathValue("workspaceID"),
				Provider:    input.Provider,
				Target:      input.Target,
				Now:         now,
			})
			if err != nil {
				writeError(w, http.StatusBadRequest, "app_factory_agent_session_failed", err.Error())
				return
			}
			agentSessionID = session.ID
			agentSession = session
		}
		job, err := appFactoryService.Create(appfactory.CreateInput{
			WorkspaceID:    r.PathValue("workspaceID"),
			Prompt:         input.Prompt,
			Provider:       input.Provider,
			Target:         input.Target,
			AgentSessionID: agentSessionID,
			Now:            now,
		})
		if err != nil {
			if agentSessionID != "" {
				_, _ = agentService.Delete(agentSessionID, now)
			}
			writeError(w, http.StatusBadRequest, "app_factory_create_failed", err.Error())
			return
		}
		if agentSessionID != "" {
			if _, err := agentService.SendInputAsync(agent.SendInput{
				SessionID: agentSession.ID,
				Text:      buildAppFactoryInitialAgentInput(job),
				Now:       now,
			}); err != nil {
				_ = appFactoryService.Discard(job.ID)
				_, _ = agentService.Delete(agentSessionID, now)
				writeError(w, http.StatusBadRequest, "app_factory_agent_input_failed", err.Error())
				return
			}
		}
		publishAppFactoryJobEvent(eventHub, job)
		writeJSON(w, http.StatusCreated, job)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/validate", func(w http.ResponseWriter, r *http.Request) {
		job, err := appFactoryService.Validate(r.PathValue("jobID"), time.Now().UTC())
		if err != nil {
			publishAppFactoryJobEvent(eventHub, job)
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"code":    "app_factory_validate_failed",
				"message": err.Error(),
				"job":     job,
			})
			return
		}
		publishAppFactoryJobEvent(eventHub, job)
		writeJSON(w, http.StatusOK, job)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/repair", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC()
		job, prompt, err := appFactoryService.PrepareRepairInput(r.PathValue("jobID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_repair_failed", err.Error())
			return
		}
		if _, err := agentService.SendInputAsync(agent.SendInput{
			SessionID: job.AgentSessionID,
			Text:      prompt,
			Now:       now,
		}); err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_repair_agent_input_failed", err.Error())
			return
		}
		updated, err := appFactoryService.MarkRepairQueued(job.ID, now)
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_repair_failed", err.Error())
			return
		}
		publishAppFactoryJobEvent(eventHub, updated)
		writeJSON(w, http.StatusOK, updated)
	})

	mux.HandleFunc("GET /app-factory/jobs/{jobID}/logs", func(w http.ResponseWriter, r *http.Request) {
		logs, err := appFactoryService.ListLogs(r.PathValue("jobID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "app_factory_logs_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, logs)
	})

	mux.HandleFunc("GET /app-factory/jobs/{jobID}/draft/files", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		entries, err := fileService.List(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, entries)
	})

	mux.HandleFunc("GET /app-factory/jobs/{jobID}/draft/files/preview", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		preview, err := fileService.Preview(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_preview_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, preview)
	})

	mux.HandleFunc("GET /app-factory/jobs/{jobID}/draft/files/search", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		results, err := fileService.Search(r.URL.Query().Get("q"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_search_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, results)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/draft/files/write", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		var input struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Write(input.Path, input.Content)
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_write_failed", err.Error())
			return
		}
		publishAppFactoryDraftFileEvent(eventHub, jobForDraftFileEvent(appFactoryService, r.PathValue("jobID")), entry, true)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/draft/files/directory", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		var input struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.CreateDirectory(input.Path)
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_directory_create_failed", err.Error())
			return
		}
		publishAppFactoryDraftFileEvent(eventHub, jobForDraftFileEvent(appFactoryService, r.PathValue("jobID")), entry, false)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/draft/files/copy", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		var input struct {
			FromPath string `json:"fromPath"`
			ToPath   string `json:"toPath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Copy(input.FromPath, input.ToPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_copy_failed", err.Error())
			return
		}
		publishAppFactoryDraftFileEvent(eventHub, jobForDraftFileEvent(appFactoryService, r.PathValue("jobID")), entry, true)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/draft/files/move", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		var input struct {
			FromPath string `json:"fromPath"`
			ToPath   string `json:"toPath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Move(input.FromPath, input.ToPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_move_failed", err.Error())
			return
		}
		publishAppFactoryDraftFileEvent(eventHub, jobForDraftFileEvent(appFactoryService, r.PathValue("jobID")), entry, true, input.FromPath)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("DELETE /app-factory/jobs/{jobID}/draft/files", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForAppFactoryDraft(w, appFactoryService, r.PathValue("jobID"))
		if !ok {
			return
		}
		entry, err := fileService.Delete(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_draft_file_delete_failed", err.Error())
			return
		}
		publishAppFactoryDraftFileEvent(eventHub, jobForDraftFileEvent(appFactoryService, r.PathValue("jobID")), entry, false)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/publish", func(w http.ResponseWriter, r *http.Request) {
		job, installation, err := appFactoryService.Publish(r.PathValue("jobID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_publish_failed", err.Error())
			return
		}
		publishAppFactoryJobEvent(eventHub, job)
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, map[string]any{
			"job":          job,
			"installation": installation,
		})
	})

	mux.HandleFunc("POST /app-factory/jobs/{jobID}/rollback", func(w http.ResponseWriter, r *http.Request) {
		job, installation, err := appFactoryService.Rollback(r.PathValue("jobID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "app_factory_rollback_failed", err.Error())
			return
		}
		publishAppFactoryJobEvent(eventHub, job)
		publishAppEvent(eventHub, installation)
		writeJSON(w, http.StatusOK, map[string]any{
			"job":          job,
			"installation": installation,
		})
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/agent-sessions", func(w http.ResponseWriter, r *http.Request) {
		sessions, err := agentService.ListSessions(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "agent_session_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, sessions)
	})

	mux.HandleFunc("GET /agent-targets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, agentService.ListProviderTargets())
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/agent-sessions", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Provider string `json:"provider"`
			Target   string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		workspaceID := r.PathValue("workspaceID")
		if _, ok := workspaceForRequest(w, workspaceService, workspaceID); !ok {
			return
		}
		session, err := agentService.CreateSession(agent.CreateSessionInput{
			WorkspaceID: workspaceID,
			Provider:    input.Provider,
			Target:      input.Target,
			Now:         time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_session_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, session)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/input", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		messages, err := agentService.SendInputAsync(agent.SendInput{
			SessionID: r.PathValue("sessionID"),
			Text:      input.Text,
			Now:       time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_input_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, messages)
	})

	mux.HandleFunc("GET /agent-sessions/{sessionID}/messages", func(w http.ResponseWriter, r *http.Request) {
		afterVersion, err := parseInt64Query(r, "afterVersion")
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_after_version", err.Error())
			return
		}
		messages, err := agentService.ListMessages(r.PathValue("sessionID"), afterVersion)
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_message_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, messages)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/tool-calls", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			MessageID  string `json:"messageId"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Summary    string `json:"summary"`
			TerminalID string `json:"terminalId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		call, err := agentService.RecordToolCall(agent.RecordToolCallInput{
			SessionID:  r.PathValue("sessionID"),
			MessageID:  input.MessageID,
			Name:       input.Name,
			Status:     input.Status,
			Summary:    input.Summary,
			TerminalID: input.TerminalID,
			Now:        time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_tool_call_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, call)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/generated-files", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			MessageID string `json:"messageId"`
			Path      string `json:"path"`
			Change    string `json:"change"`
			Summary   string `json:"summary"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		file, err := agentService.RecordGeneratedFile(agent.RecordGeneratedFileInput{
			SessionID: r.PathValue("sessionID"),
			MessageID: input.MessageID,
			Path:      input.Path,
			Change:    input.Change,
			Summary:   input.Summary,
			Now:       time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_generated_file_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, file)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/cancel", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.Cancel(r.PathValue("sessionID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_cancel_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/resume", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.Resume(r.PathValue("sessionID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_resume_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/pin", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.SetPinned(r.PathValue("sessionID"), true, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_pin_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/unpin", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.SetPinned(r.PathValue("sessionID"), false, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_unpin_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/hide", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.Hide(r.PathValue("sessionID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_hide_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("DELETE /agent-sessions/{sessionID}", func(w http.ResponseWriter, r *http.Request) {
		session, err := agentService.Delete(r.PathValue("sessionID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_delete_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("GET /agent-sessions/{sessionID}/requests", func(w http.ResponseWriter, r *http.Request) {
		pending, err := agentService.ListPendingRequests(r.PathValue("sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_request_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, pending)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/approvals", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Kind    string `json:"kind"`
			Summary string `json:"summary"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		approval, err := agentService.CreateApproval(agent.CreateApprovalInput{
			SessionID: r.PathValue("sessionID"),
			Kind:      input.Kind,
			Summary:   input.Summary,
			Now:       time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_approval_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, approval)
	})

	mux.HandleFunc("POST /agent-approvals/{approvalID}/resolve", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		approval, err := agentService.ResolveApproval(r.PathValue("approvalID"), input.Status, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_approval_resolve_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, approval)
	})

	mux.HandleFunc("POST /agent-sessions/{sessionID}/interactive", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Question string   `json:"question"`
			Choices  []string `json:"choices"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		prompt, err := agentService.CreateInteractive(agent.CreateInteractiveInput{
			SessionID: r.PathValue("sessionID"),
			Question:  input.Question,
			Choices:   input.Choices,
			Now:       time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_interactive_create_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, prompt)
	})

	mux.HandleFunc("POST /agent-interactive/{promptID}/answer", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Answer string `json:"answer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		prompt, err := agentService.AnswerInteractive(r.PathValue("promptID"), input.Answer, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "agent_interactive_answer_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, prompt)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/files", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		entries, err := fileService.List(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, entries)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/files/preview", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		preview, err := fileService.Preview(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_preview_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, preview)
	})

	mux.HandleFunc("GET /workspaces/{workspaceID}/files/search", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		results, err := fileService.Search(r.URL.Query().Get("q"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_search_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, results)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/files/write", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		var input struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Write(input.Path, input.Content)
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_write_failed", err.Error())
			return
		}
		publishFileEvent(eventHub, r.PathValue("workspaceID"), entry, true)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/files/directory", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		var input struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.CreateDirectory(input.Path)
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_directory_create_failed", err.Error())
			return
		}
		publishFileEvent(eventHub, r.PathValue("workspaceID"), entry, false)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/files/copy", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		var input struct {
			FromPath string `json:"fromPath"`
			ToPath   string `json:"toPath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Copy(input.FromPath, input.ToPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_copy_failed", err.Error())
			return
		}
		publishFileEvent(eventHub, r.PathValue("workspaceID"), entry, true)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/files/move", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		var input struct {
			FromPath string `json:"fromPath"`
			ToPath   string `json:"toPath"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := fileService.Move(input.FromPath, input.ToPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_move_failed", err.Error())
			return
		}
		publishFileEvent(eventHub, r.PathValue("workspaceID"), entry, true, input.FromPath)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("DELETE /workspaces/{workspaceID}/files", func(w http.ResponseWriter, r *http.Request) {
		fileService, ok := filesForWorkspace(w, workspaceService, r.PathValue("workspaceID"))
		if !ok {
			return
		}

		entry, err := fileService.Delete(r.URL.Query().Get("path"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "file_delete_failed", err.Error())
			return
		}
		publishFileEvent(eventHub, r.PathValue("workspaceID"), entry, false)
		writeJSON(w, http.StatusOK, entry)
	})

	mux.HandleFunc("POST /workspaces/{workspaceID}/terminals", func(w http.ResponseWriter, r *http.Request) {
		found, ok, err := workspaceService.Get(r.PathValue("workspaceID"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "workspace_lookup_failed", err.Error())
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "workspace_not_found", "workspace was not found")
			return
		}

		var input struct {
			CWD     string `json:"cwd"`
			Columns int    `json:"columns"`
			Rows    int    `json:"rows"`
		}
		if r.Body != http.NoBody {
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
				return
			}
		}

		session, err := terminalService.Create(terminal.CreateInput{
			WorkspaceID: found.ID,
			Root:        found.Root,
			CWD:         input.CWD,
			Columns:     input.Columns,
			Rows:        input.Rows,
			Now:         time.Now().UTC(),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "terminal_create_failed", err.Error())
			return
		}
		publishTerminalEvent(eventHub, session)
		writeJSON(w, http.StatusCreated, session)
	})

	mux.HandleFunc("GET /terminals/{sessionID}", func(w http.ResponseWriter, r *http.Request) {
		session, err := terminalService.Snapshot(r.PathValue("sessionID"))
		if err != nil {
			writeError(w, http.StatusNotFound, "terminal_not_found", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("GET /terminals/{sessionID}/stream", func(w http.ResponseWriter, r *http.Request) {
		serveTerminalWebSocket(terminalService, eventHub, r.PathValue("sessionID"), w, r)
	})

	mux.HandleFunc("POST /terminals/{sessionID}/resize", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Columns int `json:"columns"`
			Rows    int `json:"rows"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		session, err := terminalService.Resize(r.PathValue("sessionID"), input.Columns, input.Rows)
		if err != nil {
			writeError(w, http.StatusBadRequest, "terminal_resize_failed", err.Error())
			return
		}
		publishTerminalEvent(eventHub, session)
		writeJSON(w, http.StatusOK, session)
	})

	mux.HandleFunc("POST /terminals/{sessionID}/input", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Data string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := terminalService.WriteInput(r.PathValue("sessionID"), input.Data, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "terminal_input_failed", err.Error())
			return
		}
		publishTerminalEventForEntry(eventHub, terminalService, entry)
		writeJSON(w, http.StatusCreated, entry)
	})

	mux.HandleFunc("POST /terminals/{sessionID}/output", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Data string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
			return
		}
		entry, err := terminalService.AppendOutput(r.PathValue("sessionID"), input.Data, time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "terminal_output_failed", err.Error())
			return
		}
		publishTerminalEventForEntry(eventHub, terminalService, entry)
		writeJSON(w, http.StatusCreated, entry)
	})

	mux.HandleFunc("POST /terminals/{sessionID}/close", func(w http.ResponseWriter, r *http.Request) {
		session, err := terminalService.Close(r.PathValue("sessionID"), time.Now().UTC())
		if err != nil {
			writeError(w, http.StatusBadRequest, "terminal_close_failed", err.Error())
			return
		}
		publishTerminalEvent(eventHub, session)
		writeJSON(w, http.StatusOK, session)
	})

	return authMiddleware(config.Token, mux)
}

func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		if token == "" || requestTokenMatches(r, token) {
			next.ServeHTTP(w, r)
			return
		}

		writeError(w, http.StatusUnauthorized, "unauthorized", "valid bearer token required")
	})
}

func bearerTokenMatches(header string, expected string) bool {
	value, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(value), []byte(expected)) == 1
}

func requestTokenMatches(r *http.Request, expected string) bool {
	if bearerTokenMatches(r.Header.Get("Authorization"), expected) {
		return true
	}
	queryToken := r.URL.Query().Get("token")
	return queryToken != "" && subtle.ConstantTimeCompare([]byte(queryToken), []byte(expected)) == 1
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string, message string) {
	writeJSON(w, status, map[string]string{
		"code":    code,
		"message": message,
	})
}

func publishDirtyEvent(hub *events.Hub, topic string, workspaceID string, payload map[string]any) {
	if hub == nil {
		return
	}
	hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         topic,
		EventID:       "event_" + randomHex(8),
		WorkspaceID:   workspaceID,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	})
}

func publishAppFactoryJobEvent(hub *events.Hub, job appfactory.Job) {
	if job.ID == "" || job.WorkspaceID == "" {
		return
	}
	publishDirtyEvent(hub, "app.factory.job.changed", job.WorkspaceID, map[string]any{"jobId": job.ID})
}

func buildAppFactoryInitialAgentInput(job appfactory.Job) string {
	return strings.Join([]string{
		"Build the requested app package in this draft directory.",
		"Draft directory: " + job.DraftDir,
		"The package must include a mavry.app.json manifest and runtime files so it passes validation.",
		"Original request: " + job.Prompt,
	}, "\n")
}

func sendTaskRunInput(taskService *tasks.Service, agentService *agent.Service, run tasks.Run, now time.Time) (tasks.Run, bool, error) {
	task, ok, err := taskService.Get(run.TaskID)
	if err != nil {
		return run, false, err
	}
	if !ok {
		return run, false, nil
	}
	if _, ok, err := agentService.GetSession(run.AgentSessionID); err != nil {
		return run, false, err
	} else if !ok {
		return run, false, nil
	}
	messages, err := agentService.SendInputAsync(agent.SendInput{
		SessionID: run.AgentSessionID,
		Text:      buildTaskRunAgentInput(task, run),
		Now:       now,
	})
	if err != nil {
		return run, false, err
	}
	if len(messages) == 0 {
		return run, true, nil
	}
	linked, err := taskService.LinkRunAgentMessage(tasks.LinkRunAgentMessageInput{
		RunID:          run.ID,
		AgentMessageID: messages[0].ID,
		Version:        messages[0].Version,
		Now:            now,
	})
	if err != nil {
		return run, false, err
	}
	return linked, true, nil
}

func buildTaskRunAgentInput(task tasks.Task, run tasks.Run) string {
	parts := []string{
		"Work on this task.",
		"Task: " + task.Title,
	}
	if strings.TrimSpace(task.Body) != "" {
		parts = append(parts, "Details: "+task.Body)
	}
	if strings.TrimSpace(run.Summary) != "" {
		parts = append(parts, "Run summary: "+run.Summary)
	}
	return strings.Join(parts, "\n")
}

func publishAppEvent(hub *events.Hub, installation apps.Installation) {
	if installation.ID == "" || installation.WorkspaceID == "" {
		return
	}
	publishDirtyEvent(hub, "app.changed", installation.WorkspaceID, map[string]any{"appId": installation.ID})
}

func publishFileEvent(hub *events.Hub, workspaceID string, entry files.Entry, includePreview bool, relatedPaths ...string) {
	if workspaceID == "" || entry.Path == "" {
		return
	}
	parentPaths := fileParentPaths(append([]string{entry.Path}, relatedPaths...)...)
	payload := map[string]any{
		"path":        entry.Path,
		"parentPath":  firstParentPath(parentPaths),
		"parentPaths": parentPaths,
	}
	if includePreview && entry.Kind == "file" {
		payload["previewPath"] = entry.Path
	}
	publishDirtyEvent(hub, "file.changed", workspaceID, payload)
}

func jobForDraftFileEvent(service *appfactory.Service, jobID string) appfactory.Job {
	job, _, err := service.DraftRoot(jobID)
	if err != nil {
		return appfactory.Job{}
	}
	return job
}

func publishAppFactoryDraftFileEvent(hub *events.Hub, job appfactory.Job, entry files.Entry, includePreview bool, relatedPaths ...string) {
	if job.ID == "" || job.WorkspaceID == "" || entry.Path == "" {
		return
	}
	parentPaths := fileParentPaths(append([]string{entry.Path}, relatedPaths...)...)
	payload := map[string]any{
		"path":        entry.Path,
		"parentPath":  firstParentPath(parentPaths),
		"parentPaths": parentPaths,
		"fileScope":   "app_factory_draft",
		"jobId":       job.ID,
	}
	if includePreview && entry.Kind == "file" {
		payload["previewPath"] = entry.Path
	}
	publishDirtyEvent(hub, "file.changed", job.WorkspaceID, payload)
}

func publishTerminalEvent(hub *events.Hub, session terminal.Session) {
	if session.ID == "" || session.WorkspaceID == "" {
		return
	}
	publishDirtyEvent(hub, "terminal.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
}

func publishTerminalEventForEntry(hub *events.Hub, service *terminal.Service, entry terminal.Entry) {
	if entry.SessionID == "" {
		return
	}
	session, err := service.Snapshot(entry.SessionID)
	if err != nil {
		return
	}
	publishTerminalEvent(hub, session)
}

func fileParentPaths(paths ...string) []string {
	seen := map[string]struct{}{}
	result := []string{}
	for _, candidate := range paths {
		parent := parentLogicalPath(candidate)
		if _, ok := seen[parent]; ok {
			continue
		}
		seen[parent] = struct{}{}
		result = append(result, parent)
	}
	return result
}

func parentLogicalPath(logicalPath string) string {
	normalized := strings.ReplaceAll(logicalPath, "\\", "/")
	cleaned := slashpath.Clean(normalized)
	if cleaned == "." || cleaned == "/" {
		return ""
	}
	parent := slashpath.Dir(cleaned)
	if parent == "." || parent == "/" {
		return ""
	}
	return strings.TrimPrefix(parent, "./")
}

func firstParentPath(parentPaths []string) string {
	if len(parentPaths) == 0 {
		return ""
	}
	return parentPaths[0]
}

func parseInt64Query(r *http.Request, name string) (int64, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return 0, nil
	}
	return strconv.ParseInt(value, 10, 64)
}

func decodeGitPatchInput(w http.ResponseWriter, r *http.Request) (gitpatch.ApplyInput, bool) {
	var input gitpatch.ApplyInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return gitpatch.ApplyInput{}, false
	}
	return input, true
}

func writePatchError(w http.ResponseWriter, err error) {
	var patchErr *gitpatch.PatchError
	if gitpatch.AsPatchError(err, &patchErr) {
		writeError(w, http.StatusBadRequest, patchErr.Code, patchErr.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "git_patch_failed", err.Error())
}

func filesForWorkspace(w http.ResponseWriter, workspaceService *workspace.Service, workspaceID string) (*files.Service, bool) {
	found, ok := workspaceForRequest(w, workspaceService, workspaceID)
	if !ok {
		return nil, false
	}

	return files.NewService(files.Config{Root: found.Root}), true
}

func filesForAppFactoryDraft(w http.ResponseWriter, service *appfactory.Service, jobID string) (*files.Service, bool) {
	_, root, err := service.DraftRoot(jobID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "app_factory_draft_lookup_failed", err.Error())
		return nil, false
	}
	return files.NewService(files.Config{Root: root}), true
}

func workspaceForRequest(w http.ResponseWriter, workspaceService *workspace.Service, workspaceID string) (workspace.Workspace, bool) {
	found, ok, err := workspaceService.Get(workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "workspace_lookup_failed", err.Error())
		return workspace.Workspace{}, false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "workspace_not_found", "workspace was not found")
		return workspace.Workspace{}, false
	}

	return found, true
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
