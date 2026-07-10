package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestTaskRoutesCreateListAndUpdateStatus(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	createRequest := httptest.NewRequest(http.MethodPost, "/workspaces/workspace_1/tasks", bytes.NewReader([]byte(`{"title":"Plan the run","body":"Break down the work"}`)))
	createRequest.Header.Set("Authorization", "Bearer secret-token")
	createRecorder := httptest.NewRecorder()
	server.ServeHTTP(createRecorder, createRequest)

	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRecorder.Code, createRecorder.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createRecorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created["id"] == "" {
		t.Fatalf("created task id is empty: %#v", created)
	}
	if created["status"] != "todo" {
		t.Fatalf("created status = %q, want todo", created["status"])
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/workspaces/workspace_1/tasks", nil)
	listRequest.Header.Set("Authorization", "Bearer secret-token")
	listRecorder := httptest.NewRecorder()
	server.ServeHTTP(listRecorder, listRequest)

	if listRecorder.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listRecorder.Code, listRecorder.Body.String())
	}

	var listed []map[string]any
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listed) != 1 || listed[0]["title"] != "Plan the run" {
		t.Fatalf("listed tasks = %#v", listed)
	}

	taskID := created["id"].(string)
	updateRequest := httptest.NewRequest(http.MethodPost, "/tasks/"+taskID+"/status", bytes.NewReader([]byte(`{"status":"in_progress","agentSessionId":"agent_session_1"}`)))
	updateRequest.Header.Set("Authorization", "Bearer secret-token")
	updateRecorder := httptest.NewRecorder()
	server.ServeHTTP(updateRecorder, updateRequest)

	if updateRecorder.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", updateRecorder.Code, updateRecorder.Body.String())
	}

	var updated map[string]any
	if err := json.Unmarshal(updateRecorder.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update response: %v", err)
	}
	if updated["status"] != "in_progress" {
		t.Fatalf("updated status = %q, want in_progress", updated["status"])
	}
	if updated["agentSessionId"] != "agent_session_1" {
		t.Fatalf("agent session id = %q, want agent_session_1", updated["agentSessionId"])
	}
}

func TestTaskRunRoutesCreateLogCompleteAndList(t *testing.T) {
	server := NewServer(Config{Token: "secret-token"})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/tasks", []byte(`{"title":"Run it"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	taskID := created["id"].(string)

	startResponse := authedRequest(t, server, http.MethodPost, "/tasks/"+taskID+"/runs", []byte(`{"agentSessionId":"agent_session_1","summary":"Start work"}`))
	if startResponse.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", startResponse.Code, startResponse.Body.String())
	}
	var started map[string]any
	if err := json.Unmarshal(startResponse.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if started["status"] != "running" || started["taskId"] != taskID {
		t.Fatalf("started run = %#v", started)
	}
	runID := started["id"].(string)

	logResponse := authedRequest(t, server, http.MethodPost, "/task-runs/"+runID+"/logs", []byte(`{"level":"info","message":"Agent started"}`))
	if logResponse.Code != http.StatusCreated {
		t.Fatalf("log status = %d, body = %s", logResponse.Code, logResponse.Body.String())
	}
	var log map[string]any
	if err := json.Unmarshal(logResponse.Body.Bytes(), &log); err != nil {
		t.Fatalf("decode log response: %v", err)
	}
	if log["sequence"] != float64(1) || log["message"] != "Agent started" {
		t.Fatalf("run log = %#v", log)
	}

	completeResponse := authedRequest(t, server, http.MethodPost, "/task-runs/"+runID+"/complete", []byte(`{"status":"succeeded"}`))
	if completeResponse.Code != http.StatusOK {
		t.Fatalf("complete status = %d, body = %s", completeResponse.Code, completeResponse.Body.String())
	}
	var completed map[string]any
	if err := json.Unmarshal(completeResponse.Body.Bytes(), &completed); err != nil {
		t.Fatalf("decode complete response: %v", err)
	}
	if completed["status"] != "succeeded" {
		t.Fatalf("completed run = %#v", completed)
	}

	runsResponse := authedRequest(t, server, http.MethodGet, "/tasks/"+taskID+"/runs", nil)
	if runsResponse.Code != http.StatusOK {
		t.Fatalf("runs status = %d, body = %s", runsResponse.Code, runsResponse.Body.String())
	}
	var runs []map[string]any
	if err := json.Unmarshal(runsResponse.Body.Bytes(), &runs); err != nil {
		t.Fatalf("decode runs response: %v", err)
	}
	if len(runs) != 1 || runs[0]["id"] != runID {
		t.Fatalf("runs = %#v", runs)
	}

	logsResponse := authedRequest(t, server, http.MethodGet, "/task-runs/"+runID+"/logs", nil)
	if logsResponse.Code != http.StatusOK {
		t.Fatalf("logs status = %d, body = %s", logsResponse.Code, logsResponse.Body.String())
	}
	var logs []map[string]any
	if err := json.Unmarshal(logsResponse.Body.Bytes(), &logs); err != nil {
		t.Fatalf("decode logs response: %v", err)
	}
	if len(logs) != 1 || logs[0]["id"] != log["id"] {
		t.Fatalf("logs = %#v", logs)
	}
}

func TestTaskRoutesPublishDirtyEvents(t *testing.T) {
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"task.changed", "task.run.changed"})
	defer subscription.Close()
	_ = receiveTaskFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/workspace_1/tasks", []byte(`{"title":"Run it"}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	taskID := created["id"].(string)
	assertTaskEvent(t, receiveTaskFrame(t, subscription), "task.changed", "workspace_1", map[string]string{"taskId": taskID})

	statusResponse := authedRequest(t, server, http.MethodPost, "/tasks/"+taskID+"/status", []byte(`{"status":"in_progress","agentSessionId":"agent_session_1"}`))
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("status update = %d, body = %s", statusResponse.Code, statusResponse.Body.String())
	}
	assertTaskEvent(t, receiveTaskFrame(t, subscription), "task.changed", "workspace_1", map[string]string{"taskId": taskID})

	startResponse := authedRequest(t, server, http.MethodPost, "/tasks/"+taskID+"/runs", []byte(`{"agentSessionId":"agent_session_1","summary":"Start work"}`))
	if startResponse.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", startResponse.Code, startResponse.Body.String())
	}
	var started map[string]any
	if err := json.Unmarshal(startResponse.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	runID := started["id"].(string)
	assertTaskEvent(t, receiveTaskFrame(t, subscription), "task.run.changed", "workspace_1", map[string]string{"taskId": taskID, "runId": runID})

	logResponse := authedRequest(t, server, http.MethodPost, "/task-runs/"+runID+"/logs", []byte(`{"level":"info","message":"Agent started"}`))
	if logResponse.Code != http.StatusCreated {
		t.Fatalf("log status = %d, body = %s", logResponse.Code, logResponse.Body.String())
	}
	assertTaskEvent(t, receiveTaskFrame(t, subscription), "task.run.changed", "workspace_1", map[string]string{"taskId": taskID, "runId": runID})

	completeResponse := authedRequest(t, server, http.MethodPost, "/task-runs/"+runID+"/complete", []byte(`{"status":"succeeded"}`))
	if completeResponse.Code != http.StatusOK {
		t.Fatalf("complete status = %d, body = %s", completeResponse.Code, completeResponse.Body.String())
	}
	assertTaskEvent(t, receiveTaskFrame(t, subscription), "task.run.changed", "workspace_1", map[string]string{"taskId": taskID, "runId": runID})
}

func receiveTaskFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task event")
		return events.ServerFrame{}
	}
}

func assertTaskEvent(t *testing.T, frame events.ServerFrame, topic string, workspaceID string, payload map[string]string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != topic {
		t.Fatalf("topic = %q, want %q", frame.Event.Topic, topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	for key, want := range payload {
		if got := frame.Event.Payload[key]; got != want {
			t.Fatalf("payload[%s] = %#v, want %q", key, got, want)
		}
	}
}
