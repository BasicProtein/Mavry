package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/tasks"
)

func TestTaskStorePersistsTasksAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(4_000, 0).UTC()
	older := tasks.Task{
		ID:          "task_older",
		WorkspaceID: "workspace_1",
		Title:       "Older",
		Body:        "First task",
		Status:      "todo",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	newer := tasks.Task{
		ID:             "task_newer",
		WorkspaceID:    "workspace_1",
		Title:          "Newer",
		Body:           "Second task",
		Status:         "in_progress",
		AgentSessionID: "agent_session_1",
		CreatedAt:      now.Add(time.Second),
		UpdatedAt:      now.Add(2 * time.Second),
	}
	otherWorkspace := tasks.Task{
		ID:          "task_other",
		WorkspaceID: "workspace_2",
		Title:       "Other",
		Status:      "blocked",
		CreatedAt:   now.Add(3 * time.Second),
		UpdatedAt:   now.Add(3 * time.Second),
	}
	for _, task := range []tasks.Task{older, newer, otherWorkspace} {
		if err := db.Tasks.Save(task); err != nil {
			t.Fatalf("save task %s: %v", task.ID, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	listed, err := reopened.Tasks.List("workspace_1")
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != newer.ID || listed[1].ID != older.ID {
		t.Fatalf("tasks = %#v", listed)
	}
	got, ok, err := reopened.Tasks.Get(newer.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if !ok {
		t.Fatal("saved task was not found")
	}
	if got.Status != "in_progress" || got.AgentSessionID != "agent_session_1" || got.Body != "Second task" {
		t.Fatalf("task = %#v", got)
	}
	missing, ok, err := reopened.Tasks.Get("task_missing")
	if err != nil {
		t.Fatalf("get missing task: %v", err)
	}
	if ok || missing.ID != "" {
		t.Fatalf("missing task = %#v, ok = %v", missing, ok)
	}
}

func TestTaskStorePersistsRunsAndLogsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(5_000, 0).UTC()
	task := tasks.Task{
		ID:          "task_1",
		WorkspaceID: "workspace_1",
		Title:       "Run task",
		Status:      "in_progress",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	run := tasks.Run{
		ID:             "task_run_1",
		TaskID:         task.ID,
		WorkspaceID:    task.WorkspaceID,
		AgentSessionID: "agent_session_1",
		Status:         "running",
		Summary:        "Start work",
		StartedAt:      now.Add(time.Second),
		UpdatedAt:      now.Add(time.Second),
	}
	log := tasks.RunLog{
		ID:        "task_run_log_1",
		RunID:     run.ID,
		Sequence:  1,
		Level:     "info",
		Message:   "Started",
		CreatedAt: now.Add(2 * time.Second),
	}
	if err := db.Tasks.Save(task); err != nil {
		t.Fatalf("save task: %v", err)
	}
	if err := db.Tasks.SaveRun(run); err != nil {
		t.Fatalf("save run: %v", err)
	}
	if err := db.Tasks.AppendRunLog(log); err != nil {
		t.Fatalf("append run log: %v", err)
	}
	if sequence := db.Tasks.NextRunLogSequence(run.ID); sequence != 2 {
		t.Fatalf("next sequence = %d, want 2", sequence)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	listed, err := reopened.Tasks.ListRuns(task.ID)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != run.ID || listed[0].Summary != "Start work" {
		t.Fatalf("runs = %#v", listed)
	}
	got, ok, err := reopened.Tasks.GetRun(run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if !ok || got.AgentSessionID != "agent_session_1" {
		t.Fatalf("run = %#v, ok = %v", got, ok)
	}
	logs, err := reopened.Tasks.ListRunLogs(run.ID)
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(logs) != 1 || logs[0].Message != "Started" || logs[0].Sequence != 1 {
		t.Fatalf("logs = %#v", logs)
	}
}
