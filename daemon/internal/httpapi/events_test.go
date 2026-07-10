package httpapi

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
)

func TestEventsWebSocketReadyAndPing(t *testing.T) {
	server := httptest.NewServer(NewServer(Config{Token: "secret-token"}))
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/events/ws", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "ready" {
		t.Fatalf("first frame = %#v, want ready", ready)
	}

	writeWSJSON(t, conn, map[string]any{"type": "ping"})
	pong := readWSJSON(t, reader)
	if pong["type"] != "pong" {
		t.Fatalf("response frame = %#v, want pong", pong)
	}
}

func TestEventsWebSocketSubscribeFromStaleCursorEmitsGap(t *testing.T) {
	hub := events.NewHub()
	hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})
	server := httptest.NewServer(NewServer(Config{Token: "secret-token", EventHub: hub}))
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/events/ws", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "ready" {
		t.Fatalf("first frame = %#v, want ready", ready)
	}

	writeWSJSON(t, conn, map[string]any{"type": "subscribe", "afterCursor": 0})
	ack := readWSJSON(t, reader)
	if ack["type"] != "ack" {
		t.Fatalf("response frame = %#v, want ack", ack)
	}
	gap := readWSJSON(t, reader)
	if gap["type"] != "gap" {
		t.Fatalf("gap frame = %#v, want gap", gap)
	}
	if gap["cursor"] != float64(1) {
		t.Fatalf("gap cursor = %#v, want 1", gap["cursor"])
	}
	if gap["afterCursor"] != float64(0) {
		t.Fatalf("gap after cursor = %#v, want 0", gap["afterCursor"])
	}
	if gap["latestCursor"] != float64(1) {
		t.Fatalf("gap latest cursor = %#v, want 1", gap["latestCursor"])
	}
}

func TestEventsWebSocketUnsubscribeStopsEventDelivery(t *testing.T) {
	hub := events.NewHub()
	server := httptest.NewServer(NewServer(Config{Token: "secret-token", EventHub: hub}))
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/events/ws", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "ready" {
		t.Fatalf("first frame = %#v, want ready", ready)
	}

	hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "task.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})
	first := readWSJSON(t, reader)
	if first["type"] != "event" {
		t.Fatalf("event frame = %#v, want event", first)
	}

	writeWSJSON(t, conn, map[string]any{"type": "unsubscribe"})
	ack := readWSJSON(t, reader)
	if ack["type"] != "ack" {
		t.Fatalf("response frame = %#v, want ack", ack)
	}

	hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "task.changed",
		EventID:       "event_2",
		OccurredAt:    time.Unix(101, 0).UTC(),
	})
	assertNoWSFrame(t, conn, reader)
}

func TestEventsWebSocketCanSubscribeAfterUnsubscribe(t *testing.T) {
	hub := events.NewHub()
	server := httptest.NewServer(NewServer(Config{Token: "secret-token", EventHub: hub}))
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/events/ws", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "ready" {
		t.Fatalf("first frame = %#v, want ready", ready)
	}

	writeWSJSON(t, conn, map[string]any{"type": "unsubscribe"})
	if ack := readWSJSON(t, reader); ack["type"] != "ack" {
		t.Fatalf("unsubscribe response = %#v, want ack", ack)
	}

	writeWSJSON(t, conn, map[string]any{"type": "subscribe", "topics": []string{"task.changed"}})
	if ack := readWSJSON(t, reader); ack["type"] != "ack" {
		t.Fatalf("subscribe response = %#v, want ack", ack)
	}

	hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "task.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})
	event := readWSJSON(t, reader)
	if event["type"] != "event" {
		t.Fatalf("event frame = %#v, want event", event)
	}
}

func TestEventsWebSocketErrorFrameIncludesMessage(t *testing.T) {
	server := httptest.NewServer(NewServer(Config{Token: "secret-token"}))
	defer server.Close()

	conn, reader := openWebSocket(t, server.URL, "/events/ws", "secret-token")
	defer conn.Close()

	ready := readWSJSON(t, reader)
	if ready["type"] != "ready" {
		t.Fatalf("first frame = %#v, want ready", ready)
	}

	writeWSJSON(t, conn, map[string]any{"type": "subscribe", "afterCursor": -1})
	response := readWSJSON(t, reader)
	if response["type"] != "error" {
		t.Fatalf("response frame = %#v, want error", response)
	}
	if response["message"] != "event cursor must be non-negative" {
		t.Fatalf("error message = %#v", response["message"])
	}
}

func TestEventsWebSocketRequiresBearerToken(t *testing.T) {
	server := httptest.NewServer(NewServer(Config{Token: "secret-token"}))
	defer server.Close()

	host := strings.TrimPrefix(server.URL, "http://")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatalf("dial server: %v", err)
	}
	defer conn.Close()

	key := makeWebSocketKey(t)
	request := "GET /events/ws HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n\r\n"
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusUnauthorized)
	}
}

func openWebSocket(t *testing.T, serverURL string, path string, token string) (net.Conn, *bufio.Reader) {
	t.Helper()
	host := strings.TrimPrefix(serverURL, "http://")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatalf("dial server: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	key := makeWebSocketKey(t)
	request := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Authorization: Bearer " + token + "\r\n\r\n"
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("read handshake: %v", err)
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status = %d, body = %s", response.StatusCode, string(body))
	}

	wantAccept := expectedWebSocketAccept(key)
	if response.Header.Get("Sec-WebSocket-Accept") != wantAccept {
		t.Fatalf("accept = %q, want %q", response.Header.Get("Sec-WebSocket-Accept"), wantAccept)
	}

	return conn, reader
}

func makeWebSocketKey(t *testing.T) string {
	t.Helper()
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		t.Fatalf("rand: %v", err)
	}
	return base64.StdEncoding.EncodeToString(data)
}

func expectedWebSocketAccept(key string) string {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func readWSJSON(t *testing.T, reader *bufio.Reader) map[string]any {
	t.Helper()
	payload := readWSFrame(t, reader)
	var frame map[string]any
	if err := json.Unmarshal(payload, &frame); err != nil {
		t.Fatalf("decode ws frame %q: %v", string(payload), err)
	}
	return frame
}

func readWSFrame(t *testing.T, reader *bufio.Reader) []byte {
	t.Helper()
	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil {
		t.Fatalf("read frame header: %v", err)
	}
	length := int(header[1] & 0x7f)
	if length == 126 {
		extended := make([]byte, 2)
		if _, err := io.ReadFull(reader, extended); err != nil {
			t.Fatalf("read extended length: %v", err)
		}
		length = int(binary.BigEndian.Uint16(extended))
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	return payload
}

func assertNoWSFrame(t *testing.T, conn net.Conn, reader *bufio.Reader) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	defer func() {
		if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatalf("restore read deadline: %v", err)
		}
	}()

	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err == nil {
		t.Fatalf("unexpected frame header: %#v", header)
	} else if !isTimeout(err) {
		t.Fatalf("read frame header: %v", err)
	}
}

func isTimeout(err error) bool {
	netErr, ok := err.(net.Error)
	return ok && netErr.Timeout()
}

func writeWSJSON(t *testing.T, conn net.Conn, frame map[string]any) {
	t.Helper()
	payload, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("encode frame: %v", err)
	}

	mask := []byte{1, 2, 3, 4}
	header := []byte{0x81, byte(0x80 | len(payload))}
	masked := make([]byte, len(payload))
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}

	packet := append(header, mask...)
	packet = append(packet, masked...)
	if _, err := conn.Write(packet); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}
