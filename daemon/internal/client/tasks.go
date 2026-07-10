package client

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
)

type Task struct {
	ID             string `json:"id"`
	WorkspaceID    string `json:"workspaceId"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	Status         string `json:"status"`
	AgentSessionID string `json:"agentSessionId,omitempty"`
}

type TaskRun struct {
	ID             string `json:"id"`
	TaskID         string `json:"taskId"`
	WorkspaceID    string `json:"workspaceId"`
	AgentSessionID string `json:"agentSessionId,omitempty"`
	Status         string `json:"status"`
	Summary        string `json:"summary,omitempty"`
}

type TaskRunLog struct {
	ID       string `json:"id"`
	RunID    string `json:"runId"`
	Sequence int64  `json:"sequence"`
	Level    string `json:"level"`
	Message  string `json:"message"`
}

type CreateTaskInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type UpdateTaskStatusInput struct {
	Status         string `json:"status"`
	AgentSessionID string `json:"agentSessionId,omitempty"`
}

type StartTaskRunInput struct {
	AgentSessionID string `json:"agentSessionId"`
	Summary        string `json:"summary,omitempty"`
}

type CompleteTaskRunInput struct {
	Status string `json:"status"`
}

type AppendTaskRunLogInput struct {
	Level   string `json:"level,omitempty"`
	Message string `json:"message"`
}

func CreateTask(endpoint string, token string, workspaceID string, input CreateTaskInput) (Task, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return Task{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/tasks", token, bytes.NewReader(body))
	if err != nil {
		return Task{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var task Task
	if err := doJSON(request, http.StatusCreated, &task); err != nil {
		return Task{}, err
	}
	return task, nil
}

func StartTaskRun(endpoint string, token string, taskID string, input StartTaskRunInput) (TaskRun, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return TaskRun{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/tasks/"+url.PathEscape(taskID)+"/runs", token, bytes.NewReader(body))
	if err != nil {
		return TaskRun{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var run TaskRun
	if err := doJSON(request, http.StatusCreated, &run); err != nil {
		return TaskRun{}, err
	}
	return run, nil
}

func ListTaskRuns(endpoint string, token string, taskID string) ([]TaskRun, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/tasks/"+url.PathEscape(taskID)+"/runs", token, nil)
	if err != nil {
		return nil, err
	}

	var runs []TaskRun
	if err := doJSON(request, http.StatusOK, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

func CompleteTaskRun(endpoint string, token string, runID string, input CompleteTaskRunInput) (TaskRun, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return TaskRun{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/task-runs/"+url.PathEscape(runID)+"/complete", token, bytes.NewReader(body))
	if err != nil {
		return TaskRun{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var run TaskRun
	if err := doJSON(request, http.StatusOK, &run); err != nil {
		return TaskRun{}, err
	}
	return run, nil
}

func AppendTaskRunLog(endpoint string, token string, runID string, input AppendTaskRunLogInput) (TaskRunLog, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return TaskRunLog{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/task-runs/"+url.PathEscape(runID)+"/logs", token, bytes.NewReader(body))
	if err != nil {
		return TaskRunLog{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var log TaskRunLog
	if err := doJSON(request, http.StatusCreated, &log); err != nil {
		return TaskRunLog{}, err
	}
	return log, nil
}

func ListTaskRunLogs(endpoint string, token string, runID string) ([]TaskRunLog, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/task-runs/"+url.PathEscape(runID)+"/logs", token, nil)
	if err != nil {
		return nil, err
	}

	var logs []TaskRunLog
	if err := doJSON(request, http.StatusOK, &logs); err != nil {
		return nil, err
	}
	return logs, nil
}

func ListTasks(endpoint string, token string, workspaceID string) ([]Task, error) {
	request, err := newRequest(http.MethodGet, endpoint, "/workspaces/"+url.PathEscape(workspaceID)+"/tasks", token, nil)
	if err != nil {
		return nil, err
	}

	var tasks []Task
	if err := doJSON(request, http.StatusOK, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

func UpdateTaskStatus(endpoint string, token string, taskID string, input UpdateTaskStatusInput) (Task, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return Task{}, err
	}
	request, err := newRequest(http.MethodPost, endpoint, "/tasks/"+url.PathEscape(taskID)+"/status", token, bytes.NewReader(body))
	if err != nil {
		return Task{}, err
	}
	request.Header.Set("Content-Type", "application/json")

	var task Task
	if err := doJSON(request, http.StatusOK, &task); err != nil {
		return Task{}, err
	}
	return task, nil
}
