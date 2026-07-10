package tasks

import (
	"testing"
	"time"
)

func TestCreateTaskStoresWorkspaceScopedTask(t *testing.T) {
	service := NewService(NewMemoryStore())

	task, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Title:       "Wire task API",
		Body:        "Create the first task endpoints.",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	if task.ID == "" {
		t.Fatal("task id is empty")
	}
	if task.WorkspaceID != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", task.WorkspaceID)
	}
	if task.Title != "Wire task API" {
		t.Fatalf("title = %q, want Wire task API", task.Title)
	}
	if task.Status != "todo" {
		t.Fatalf("status = %q, want todo", task.Status)
	}
	if task.CreatedAt.IsZero() || task.UpdatedAt.IsZero() {
		t.Fatalf("timestamps were not set: %#v", task)
	}
}

func TestListTasksReturnsWorkspaceTasksRecentlyUpdatedFirst(t *testing.T) {
	service := NewService(NewMemoryStore())
	_, err := service.Create(CreateInput{WorkspaceID: "workspace_2", Title: "Other", Now: time.Unix(300, 0).UTC()})
	if err != nil {
		t.Fatalf("create other task: %v", err)
	}
	older, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Title: "Older", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create older task: %v", err)
	}
	newer, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Title: "Newer", Now: time.Unix(200, 0).UTC()})
	if err != nil {
		t.Fatalf("create newer task: %v", err)
	}

	listed, err := service.List("workspace_1")
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}

	if len(listed) != 2 {
		t.Fatalf("task count = %d, want 2", len(listed))
	}
	if listed[0].ID != newer.ID || listed[1].ID != older.ID {
		t.Fatalf("task order = %#v, want newer then older", listed)
	}
}

func TestUpdateTaskStatusValidatesStateAndAgentSession(t *testing.T) {
	service := NewService(NewMemoryStore())
	task, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Title: "Run work", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	updated, err := service.UpdateStatus(UpdateStatusInput{
		ID:             task.ID,
		Status:         "in_progress",
		AgentSessionID: "agent_session_1",
		Now:            time.Unix(200, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("update status: %v", err)
	}
	if updated.Status != "in_progress" {
		t.Fatalf("status = %q, want in_progress", updated.Status)
	}
	if updated.AgentSessionID != "agent_session_1" {
		t.Fatalf("agent session id = %q, want agent_session_1", updated.AgentSessionID)
	}
	if !updated.UpdatedAt.After(task.UpdatedAt) {
		t.Fatalf("updated timestamp = %v, want after %v", updated.UpdatedAt, task.UpdatedAt)
	}

	_, err = service.UpdateStatus(UpdateStatusInput{ID: task.ID, Status: "waiting"})
	if err == nil {
		t.Fatal("expected error for unsupported status")
	}
}

func TestTaskRunsTrackAgentWorkAndLogs(t *testing.T) {
	service := NewService(NewMemoryStore())
	task, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Title: "Run work", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	run, err := service.StartRun(StartRunInput{
		TaskID:         task.ID,
		AgentSessionID: "agent_session_1",
		Summary:        "Initial run",
		Now:            time.Unix(200, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("start run: %v", err)
	}
	if run.ID == "" {
		t.Fatal("run id is empty")
	}
	if run.TaskID != task.ID || run.WorkspaceID != "workspace_1" {
		t.Fatalf("run task linkage = %#v", run)
	}
	if run.Status != "running" || run.AgentSessionID != "agent_session_1" {
		t.Fatalf("run state = %#v", run)
	}

	log, err := service.AppendRunLog(AppendRunLogInput{
		RunID:   run.ID,
		Level:   "info",
		Message: "Agent started",
		Now:     time.Unix(201, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("append run log: %v", err)
	}
	if log.Sequence != 1 || log.Message != "Agent started" {
		t.Fatalf("run log = %#v", log)
	}

	finished, err := service.CompleteRun(CompleteRunInput{
		RunID:  run.ID,
		Status: "succeeded",
		Now:    time.Unix(300, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("complete run: %v", err)
	}
	if finished.Status != "succeeded" || finished.FinishedAt == nil {
		t.Fatalf("finished run = %#v", finished)
	}

	listed, err := service.ListRuns(task.ID)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != run.ID || listed[0].Status != "succeeded" {
		t.Fatalf("runs = %#v", listed)
	}

	logs, err := service.ListRunLogs(run.ID)
	if err != nil {
		t.Fatalf("list run logs: %v", err)
	}
	if len(logs) != 1 || logs[0].ID != log.ID {
		t.Fatalf("logs = %#v", logs)
	}
}
