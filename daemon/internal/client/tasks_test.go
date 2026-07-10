package client

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTaskClientCreateListAndUpdateStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/workspaces/workspace_1/tasks":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"task_1","workspaceId":"workspace_1","title":"Plan","body":"Details","status":"todo"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/workspaces/workspace_1/tasks":
			_, _ = w.Write([]byte(`[{"id":"task_1","workspaceId":"workspace_1","title":"Plan","status":"todo"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/tasks/task_1/status":
			_, _ = w.Write([]byte(`{"id":"task_1","workspaceId":"workspace_1","title":"Plan","status":"done","agentSessionId":"agent_session_1"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	task, err := CreateTask(server.URL, "token-value", "workspace_1", CreateTaskInput{Title: "Plan", Body: "Details"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.ID != "task_1" || task.Status != "todo" {
		t.Fatalf("created task = %#v", task)
	}

	tasks, err := ListTasks(server.URL, "token-value", "workspace_1")
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks) != 1 || tasks[0].Title != "Plan" {
		t.Fatalf("tasks = %#v", tasks)
	}

	updated, err := UpdateTaskStatus(server.URL, "token-value", "task_1", UpdateTaskStatusInput{Status: "done", AgentSessionID: "agent_session_1"})
	if err != nil {
		t.Fatalf("update task status: %v", err)
	}
	if updated.Status != "done" || updated.AgentSessionID != "agent_session_1" {
		t.Fatalf("updated task = %#v", updated)
	}
}

func TestTaskClientRunLifecycle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/tasks/task_1/runs":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","agentSessionId":"agent_session_1","status":"running","summary":"Start work"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/tasks/task_1/runs":
			_, _ = w.Write([]byte(`[{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","agentSessionId":"agent_session_1","status":"succeeded"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/task-runs/task_run_1/logs":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"task_run_log_1","runId":"task_run_1","sequence":1,"level":"info","message":"Started"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/task-runs/task_run_1/logs":
			_, _ = w.Write([]byte(`[{"id":"task_run_log_1","runId":"task_run_1","sequence":1,"level":"info","message":"Started"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/task-runs/task_run_1/complete":
			_, _ = w.Write([]byte(`{"id":"task_run_1","taskId":"task_1","workspaceId":"workspace_1","status":"succeeded"}`))
		default:
			t.Fatalf("unexpected route %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	run, err := StartTaskRun(server.URL, "token-value", "task_1", StartTaskRunInput{AgentSessionID: "agent_session_1", Summary: "Start work"})
	if err != nil {
		t.Fatalf("start task run: %v", err)
	}
	if run.ID != "task_run_1" || run.Status != "running" {
		t.Fatalf("run = %#v", run)
	}

	log, err := AppendTaskRunLog(server.URL, "token-value", "task_run_1", AppendTaskRunLogInput{Level: "info", Message: "Started"})
	if err != nil {
		t.Fatalf("append task run log: %v", err)
	}
	if log.Sequence != 1 || log.Message != "Started" {
		t.Fatalf("log = %#v", log)
	}

	completed, err := CompleteTaskRun(server.URL, "token-value", "task_run_1", CompleteTaskRunInput{Status: "succeeded"})
	if err != nil {
		t.Fatalf("complete task run: %v", err)
	}
	if completed.Status != "succeeded" {
		t.Fatalf("completed = %#v", completed)
	}

	runs, err := ListTaskRuns(server.URL, "token-value", "task_1")
	if err != nil {
		t.Fatalf("list task runs: %v", err)
	}
	if len(runs) != 1 || runs[0].ID != "task_run_1" {
		t.Fatalf("runs = %#v", runs)
	}

	logs, err := ListTaskRunLogs(server.URL, "token-value", "task_run_1")
	if err != nil {
		t.Fatalf("list task run logs: %v", err)
	}
	if len(logs) != 1 || logs[0].ID != "task_run_log_1" {
		t.Fatalf("logs = %#v", logs)
	}
}
