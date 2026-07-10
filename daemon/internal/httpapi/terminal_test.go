package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestTerminalRoutesCreateResizeSnapshotAndClose(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{"columns":100,"rows":30}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID, ok := created["id"].(string)
	if !ok || sessionID == "" {
		t.Fatalf("session id invalid: %#v", created)
	}

	resizeResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/resize", []byte(`{"columns":120,"rows":40}`))
	if resizeResponse.Code != http.StatusOK {
		t.Fatalf("resize status = %d, body = %s", resizeResponse.Code, resizeResponse.Body.String())
	}

	snapshotResponse := authedRequest(t, server, http.MethodGet, "/terminals/"+sessionID, nil)
	if snapshotResponse.Code != http.StatusOK {
		t.Fatalf("snapshot status = %d, body = %s", snapshotResponse.Code, snapshotResponse.Body.String())
	}

	var snapshot map[string]any
	if err := json.Unmarshal(snapshotResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	if snapshot["columns"] != float64(120) || snapshot["rows"] != float64(40) {
		t.Fatalf("snapshot size = %#v", snapshot)
	}

	inputResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/input", []byte(`{"data":"go test ./..."}`))
	if inputResponse.Code != http.StatusCreated {
		t.Fatalf("input status = %d, body = %s", inputResponse.Code, inputResponse.Body.String())
	}
	outputResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/output", []byte(`{"data":"ok\n"}`))
	if outputResponse.Code != http.StatusCreated {
		t.Fatalf("output status = %d, body = %s", outputResponse.Code, outputResponse.Body.String())
	}

	transcriptResponse := authedRequest(t, server, http.MethodGet, "/terminals/"+sessionID, nil)
	if transcriptResponse.Code != http.StatusOK {
		t.Fatalf("transcript status = %d, body = %s", transcriptResponse.Code, transcriptResponse.Body.String())
	}
	var transcriptSnapshot map[string]any
	if err := json.Unmarshal(transcriptResponse.Body.Bytes(), &transcriptSnapshot); err != nil {
		t.Fatalf("decode transcript response: %v", err)
	}
	if transcriptSnapshot["output"] != "ok\n" {
		t.Fatalf("snapshot output = %#v", transcriptSnapshot["output"])
	}
	if len(transcriptSnapshot["transcript"].([]any)) != 2 {
		t.Fatalf("snapshot transcript = %#v", transcriptSnapshot["transcript"])
	}

	closeResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/close", nil)
	if closeResponse.Code != http.StatusOK {
		t.Fatalf("close status = %d, body = %s", closeResponse.Code, closeResponse.Body.String())
	}
}

func TestTerminalRoutesPublishDirtyEvents(t *testing.T) {
	root := t.TempDir()
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"terminal.changed"})
	defer subscription.Close()
	_ = receiveTerminalFrame(t, subscription)
	server := NewServer(Config{Token: "secret-token", EventHub: hub})
	workspaceID := createWorkspaceForTest(t, server, root)

	createResponse := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{"columns":100,"rows":30}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	resizeResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/resize", []byte(`{"columns":120,"rows":40}`))
	if resizeResponse.Code != http.StatusOK {
		t.Fatalf("resize status = %d, body = %s", resizeResponse.Code, resizeResponse.Body.String())
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	inputResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/input", []byte(`{"data":"go test ./..."}`))
	if inputResponse.Code != http.StatusCreated {
		t.Fatalf("input status = %d, body = %s", inputResponse.Code, inputResponse.Body.String())
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	outputResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/output", []byte(`{"data":"ok\n"}`))
	if outputResponse.Code != http.StatusCreated {
		t.Fatalf("output status = %d, body = %s", outputResponse.Code, outputResponse.Body.String())
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	closeResponse := authedRequest(t, server, http.MethodPost, "/terminals/"+sessionID+"/close", nil)
	if closeResponse.Code != http.StatusOK {
		t.Fatalf("close status = %d, body = %s", closeResponse.Code, closeResponse.Body.String())
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)
}

func assertTerminalEvent(t *testing.T, frame events.ServerFrame, workspaceID string, sessionID string) {
	t.Helper()
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "terminal.changed" {
		t.Fatalf("topic = %q, want terminal.changed", frame.Event.Topic)
	}
	if frame.Event.WorkspaceID != workspaceID {
		t.Fatalf("workspace id = %q, want %q", frame.Event.WorkspaceID, workspaceID)
	}
	if got := frame.Event.Payload["sessionId"]; got != sessionID {
		t.Fatalf("payload session id = %#v, want %q", got, sessionID)
	}
}

func receiveTerminalFrame(t *testing.T, subscription *events.Subscription) events.ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	default:
		t.Fatal("missing terminal frame")
		return events.ServerFrame{}
	}
}

func TestTerminalCreateRejectsOutsideCWD(t *testing.T) {
	root := t.TempDir()
	server := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, server, root)

	response := authedRequest(t, server, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{"cwd":".."}`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestTerminalStreamRecordsInputResizeSnapshotAndClose(t *testing.T) {
	root := t.TempDir()
	handler := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, handler, root)
	createResponse := authedRequest(t, handler, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{"columns":80,"rows":24}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)

	server := httptest.NewServer(handler)
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/terminals/"+sessionID+"/stream", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "snapshot" || ready["sessionId"] != sessionID {
		t.Fatalf("first frame = %#v, want terminal snapshot", ready)
	}

	writeWSJSON(t, conn, map[string]any{"type": "input", "data": "pwd\n"})
	inputAck := readWSJSON(t, reader)
	if inputAck["type"] != "input" || inputAck["data"] != "pwd\n" {
		t.Fatalf("input ack = %#v", inputAck)
	}

	writeWSJSON(t, conn, map[string]any{"type": "resize", "columns": 120, "rows": 40})
	resizeAck := readWSJSON(t, reader)
	if resizeAck["type"] != "resize" || resizeAck["columns"] != float64(120) || resizeAck["rows"] != float64(40) {
		t.Fatalf("resize ack = %#v", resizeAck)
	}

	writeWSJSON(t, conn, map[string]any{"type": "snapshot"})
	snapshot := readWSJSON(t, reader)
	if snapshot["type"] != "snapshot" || snapshot["columns"] != float64(120) || snapshot["rows"] != float64(40) {
		t.Fatalf("snapshot frame = %#v", snapshot)
	}
	transcript := snapshot["transcript"].([]any)
	if len(transcript) != 1 {
		t.Fatalf("snapshot transcript = %#v", transcript)
	}

	writeWSJSON(t, conn, map[string]any{"type": "close"})
	closed := readWSJSON(t, reader)
	if closed["type"] != "exit" || closed["status"] != "closed" {
		t.Fatalf("close frame = %#v", closed)
	}
}

func TestTerminalStreamPublishesDirtyEvents(t *testing.T) {
	root := t.TempDir()
	hub := events.NewHub()
	subscription := hub.Subscribe([]string{"terminal.changed"})
	defer subscription.Close()
	_ = receiveTerminalFrame(t, subscription)

	handler := NewServer(Config{Token: "secret-token", EventHub: hub})
	workspaceID := createWorkspaceForTest(t, handler, root)
	createResponse := authedRequest(t, handler, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{"columns":80,"rows":24}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	server := httptest.NewServer(handler)
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/terminals/"+sessionID+"/stream", "secret-token")
	defer conn.Close()
	_ = readWSJSON(t, reader)

	writeWSJSON(t, conn, map[string]any{"type": "input", "data": "pwd\n"})
	inputAck := readWSJSON(t, reader)
	if inputAck["type"] != "input" {
		t.Fatalf("input ack = %#v", inputAck)
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	writeWSJSON(t, conn, map[string]any{"type": "resize", "columns": 100, "rows": 32})
	resizeAck := readWSJSON(t, reader)
	if resizeAck["type"] != "resize" {
		t.Fatalf("resize ack = %#v", resizeAck)
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)

	writeWSJSON(t, conn, map[string]any{"type": "snapshot"})
	snapshot := readWSJSON(t, reader)
	if snapshot["type"] != "snapshot" {
		t.Fatalf("snapshot frame = %#v", snapshot)
	}
	select {
	case frame := <-subscription.Frames():
		t.Fatalf("snapshot emitted event frame: %#v", frame)
	default:
	}

	writeWSJSON(t, conn, map[string]any{"type": "close"})
	closed := readWSJSON(t, reader)
	if closed["type"] != "exit" {
		t.Fatalf("close frame = %#v", closed)
	}
	assertTerminalEvent(t, receiveTerminalFrame(t, subscription), workspaceID, sessionID)
}

func TestTerminalStreamRejectsUnsupportedFrame(t *testing.T) {
	root := t.TempDir()
	handler := NewServer(Config{Token: "secret-token"})
	workspaceID := createWorkspaceForTest(t, handler, root)
	createResponse := authedRequest(t, handler, http.MethodPost, "/workspaces/"+workspaceID+"/terminals", []byte(`{}`))
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResponse.Code, createResponse.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	sessionID := created["id"].(string)

	server := httptest.NewServer(handler)
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/terminals/"+sessionID+"/stream", "secret-token")
	defer conn.Close()
	_ = readWSJSON(t, reader)

	writeWSJSON(t, conn, map[string]any{"type": "unknown"})
	response := readWSJSON(t, reader)
	if response["type"] != "error" || response["code"] != "terminal_frame_unsupported" {
		t.Fatalf("unsupported response = %#v", response)
	}
}
