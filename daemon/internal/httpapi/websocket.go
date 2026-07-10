package httpapi

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
	"github.com/mavry/mavry/daemon/internal/terminal"
)

func serveEventsWebSocket(hub *events.Hub, w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		writeError(w, http.StatusBadRequest, "websocket_required", "websocket upgrade required")
		return
	}

	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "websocket_key_required", "websocket key required")
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		writeError(w, http.StatusInternalServerError, "websocket_unavailable", "connection hijack unavailable")
		return
	}

	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()

	accept := webSocketAccept(key)
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	_, _ = rw.WriteString("Upgrade: websocket\r\n")
	_, _ = rw.WriteString("Connection: Upgrade\r\n")
	_, _ = rw.WriteString("Sec-WebSocket-Accept: " + accept + "\r\n\r\n")
	if err := rw.Flush(); err != nil {
		return
	}

	subscription := hub.Subscribe(nil)
	defer func() {
		if subscription != nil {
			subscription.Close()
		}
	}()

	done := make(chan struct{})
	sendFrames := make(chan events.ServerFrame, 32)
	go func() {
		defer close(done)
		for frame := range sendFrames {
			if err := writeServerFrame(conn, frame); err != nil {
				return
			}
		}
	}()
	forwardSubscriptionFrames(subscription, sendFrames, false)

	for {
		clientFrame, err := readClientFrame(rw.Reader)
		if err != nil {
			return
		}
		response, err := events.HandleClientFrame(clientFrame)
		if err != nil {
			_ = writeServerFrame(conn, events.ServerFrame{Type: "error", Message: err.Error()})
			return
		}
		if clientFrame.Type == "subscribe" {
			if subscription != nil {
				subscription.Close()
			}
			subscription = hub.SubscribeFrom(clientFrame.Topics, clientFrame.AfterCursor)
			if err := writeServerFrame(conn, response); err != nil {
				return
			}
			forwardSubscriptionFrames(subscription, sendFrames, true)
			continue
		}
		if clientFrame.Type == "unsubscribe" {
			if subscription != nil {
				subscription.Close()
			}
			subscription = nil
			if err := writeServerFrame(conn, response); err != nil {
				return
			}
			continue
		}
		if err := writeServerFrame(conn, response); err != nil {
			return
		}

		select {
		case <-done:
			return
		default:
		}
	}
}

func forwardSubscriptionFrames(subscription *events.Subscription, output chan<- events.ServerFrame, skipReady bool) {
	go func() {
		for frame := range subscription.Frames() {
			if skipReady && frame.Type == "ready" {
				continue
			}
			output <- frame
		}
	}()
}

func webSocketAccept(key string) string {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func readClientFrame(reader *bufio.Reader) (events.ClientFrame, error) {
	var frame events.ClientFrame
	if err := readWebSocketJSON(reader, &frame); err != nil {
		return events.ClientFrame{}, err
	}
	return frame, nil
}

type terminalClientFrame struct {
	Type    string `json:"type"`
	Data    string `json:"data,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

type terminalServerFrame struct {
	Type       string           `json:"type"`
	SessionID  string           `json:"sessionId,omitempty"`
	Status     string           `json:"status,omitempty"`
	Columns    int              `json:"columns,omitempty"`
	Rows       int              `json:"rows,omitempty"`
	Output     string           `json:"output,omitempty"`
	Transcript []terminal.Entry `json:"transcript,omitempty"`
	Direction  string           `json:"direction,omitempty"`
	Data       string           `json:"data,omitempty"`
	Sequence   int64            `json:"sequence,omitempty"`
	Code       string           `json:"code,omitempty"`
	Message    string           `json:"message,omitempty"`
}

func serveTerminalWebSocket(service *terminal.Service, hub *events.Hub, sessionID string, w http.ResponseWriter, r *http.Request) {
	snapshot, err := service.Snapshot(sessionID)
	if err != nil {
		writeError(w, http.StatusNotFound, "terminal_not_found", err.Error())
		return
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		writeError(w, http.StatusBadRequest, "websocket_required", "websocket upgrade required")
		return
	}

	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "websocket_key_required", "websocket key required")
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		writeError(w, http.StatusInternalServerError, "websocket_unavailable", "connection hijack unavailable")
		return
	}

	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()

	accept := webSocketAccept(key)
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	_, _ = rw.WriteString("Upgrade: websocket\r\n")
	_, _ = rw.WriteString("Connection: Upgrade\r\n")
	_, _ = rw.WriteString("Sec-WebSocket-Accept: " + accept + "\r\n\r\n")
	if err := rw.Flush(); err != nil {
		return
	}

	if err := writeServerFrame(conn, terminalSnapshotFrame(snapshot)); err != nil {
		return
	}

	outputs := service.SubscribeOutput(sessionID)
	defer outputs.Close()
	responses := make(chan terminalServerFrame, 32)
	go readTerminalClientFrames(rw.Reader, service, hub, sessionID, responses)

	for {
		select {
		case response, ok := <-responses:
			if !ok {
				return
			}
			if err := writeServerFrame(conn, response); err != nil {
				return
			}
			if response.Type == "exit" || response.Type == "error" {
				return
			}
		case entry, ok := <-outputs.Entries():
			if !ok {
				return
			}
			if err := writeServerFrame(conn, terminalEntryFrame("output", entry)); err != nil {
				return
			}
		}
	}
}

func readTerminalClientFrames(reader *bufio.Reader, service *terminal.Service, hub *events.Hub, sessionID string, responses chan<- terminalServerFrame) {
	defer close(responses)
	for {
		var frame terminalClientFrame
		if err := readWebSocketJSON(reader, &frame); err != nil {
			return
		}
		response := handleTerminalClientFrame(service, hub, sessionID, frame)
		responses <- response
		if response.Type == "exit" || response.Type == "error" {
			return
		}
	}
}

func handleTerminalClientFrame(service *terminal.Service, hub *events.Hub, sessionID string, frame terminalClientFrame) terminalServerFrame {
	switch frame.Type {
	case "input":
		entry, err := service.WriteInput(sessionID, frame.Data, time.Now().UTC())
		if err != nil {
			return terminalErrorFrame("terminal_input_failed", err.Error())
		}
		publishTerminalEventForEntry(hub, service, entry)
		return terminalEntryFrame("input", entry)
	case "resize":
		session, err := service.Resize(sessionID, frame.Columns, frame.Rows)
		if err != nil {
			return terminalErrorFrame("terminal_resize_failed", err.Error())
		}
		publishTerminalEvent(hub, session)
		return terminalServerFrame{
			Type:      "resize",
			SessionID: session.ID,
			Columns:   session.Columns,
			Rows:      session.Rows,
			Status:    session.Status,
		}
	case "snapshot":
		session, err := service.Snapshot(sessionID)
		if err != nil {
			return terminalErrorFrame("terminal_snapshot_failed", err.Error())
		}
		return terminalSnapshotFrame(session)
	case "close":
		session, err := service.Close(sessionID, time.Now().UTC())
		if err != nil {
			return terminalErrorFrame("terminal_close_failed", err.Error())
		}
		publishTerminalEvent(hub, session)
		return terminalServerFrame{
			Type:      "exit",
			SessionID: session.ID,
			Status:    session.Status,
			Columns:   session.Columns,
			Rows:      session.Rows,
		}
	default:
		_, _ = service.Close(sessionID, time.Now().UTC())
		return terminalErrorFrame("terminal_frame_unsupported", "unsupported terminal frame type")
	}
}

func terminalEntryFrame(frameType string, entry terminal.Entry) terminalServerFrame {
	return terminalServerFrame{
		Type:      frameType,
		SessionID: entry.SessionID,
		Direction: entry.Direction,
		Data:      entry.Data,
		Sequence:  entry.Sequence,
	}
}

func terminalSnapshotFrame(session terminal.Session) terminalServerFrame {
	return terminalServerFrame{
		Type:       "snapshot",
		SessionID:  session.ID,
		Status:     session.Status,
		Columns:    session.Columns,
		Rows:       session.Rows,
		Output:     session.Output,
		Transcript: session.Transcript,
	}
}

func terminalErrorFrame(code string, message string) terminalServerFrame {
	return terminalServerFrame{Type: "error", Code: code, Message: message}
}

func readWebSocketJSON(reader *bufio.Reader, target any) error {
	payload, err := readWebSocketPayload(reader)
	if err != nil {
		return err
	}
	return json.Unmarshal(payload, target)
}

func readWebSocketPayload(reader *bufio.Reader) ([]byte, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}

	opcode := header[0] & 0x0f
	if opcode == 0x8 {
		return nil, io.EOF
	}
	if opcode != 0x1 {
		return nil, errors.New("only text frames are supported")
	}

	masked := header[1]&0x80 != 0
	length := int(header[1] & 0x7f)
	if length == 126 {
		extended := make([]byte, 2)
		if _, err := io.ReadFull(reader, extended); err != nil {
			return nil, err
		}
		length = int(binary.BigEndian.Uint16(extended))
	}
	if length > 65535 {
		return nil, errors.New("frame too large")
	}

	var mask []byte
	if masked {
		mask = make([]byte, 4)
		if _, err := io.ReadFull(reader, mask); err != nil {
			return nil, err
		}
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return nil, err
	}

	if masked {
		for i := range payload {
			payload[i] = payload[i] ^ mask[i%4]
		}
	}

	return payload, nil
}

func writeServerFrame(conn net.Conn, frame any) error {
	payload, err := json.Marshal(frame)
	if err != nil {
		return err
	}

	header := []byte{0x81}
	if len(payload) < 126 {
		header = append(header, byte(len(payload)))
	} else {
		header = append(header, 126, byte(len(payload)>>8), byte(len(payload)))
	}
	if _, err := conn.Write(header); err != nil {
		return err
	}
	_, err = conn.Write(payload)
	return err
}
