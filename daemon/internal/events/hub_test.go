package events

import (
	"testing"
	"time"
)

func TestSubscribeReceivesReadyFrame(t *testing.T) {
	hub := NewHub()
	subscription := hub.Subscribe([]string{"workspace.changed"})
	defer subscription.Close()

	frame := receiveFrame(t, subscription)
	if frame.Type != "ready" {
		t.Fatalf("frame type = %q, want ready", frame.Type)
	}
}

func TestSubscribeStartsFromCurrentCursor(t *testing.T) {
	hub := NewHub()
	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})

	subscription := hub.Subscribe(nil)
	defer subscription.Close()

	frame := receiveFrame(t, subscription)
	if frame.Type != "ready" {
		t.Fatalf("frame type = %q, want ready", frame.Type)
	}
	select {
	case frame := <-subscription.Frames():
		t.Fatalf("unexpected frame: %#v", frame)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestPingReturnsPong(t *testing.T) {
	response, err := HandleClientFrame(ClientFrame{Type: "ping"})
	if err != nil {
		t.Fatalf("handle ping: %v", err)
	}

	if response.Type != "pong" {
		t.Fatalf("response type = %q, want pong", response.Type)
	}
}

func TestSubscribeFrameRequiresNonNegativeCursor(t *testing.T) {
	response, err := HandleClientFrame(ClientFrame{Type: "subscribe", AfterCursor: -1})
	if err == nil {
		t.Fatal("expected negative cursor to fail")
	}
	if response.Type != "" {
		t.Fatalf("response type = %q, want empty", response.Type)
	}
}

func TestPublishDeliversMatchingTopic(t *testing.T) {
	hub := NewHub()
	subscription := hub.Subscribe([]string{"workspace.changed"})
	defer subscription.Close()
	_ = receiveFrame(t, subscription)

	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
		Payload:       map[string]any{"workspaceId": "workspace_1"},
	})

	frame := receiveFrame(t, subscription)
	if frame.Type != "event" {
		t.Fatalf("frame type = %q, want event", frame.Type)
	}
	if frame.Event.Topic != "workspace.changed" {
		t.Fatalf("topic = %q, want workspace.changed", frame.Event.Topic)
	}
	if frame.Event.Cursor != 1 {
		t.Fatalf("cursor = %d, want 1", frame.Event.Cursor)
	}
}

func TestPublishAssignsIncreasingCursor(t *testing.T) {
	hub := NewHub()
	subscription := hub.Subscribe(nil)
	defer subscription.Close()
	_ = receiveFrame(t, subscription)

	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})
	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "task.changed",
		EventID:       "event_2",
		OccurredAt:    time.Unix(101, 0).UTC(),
	})

	first := receiveFrame(t, subscription)
	second := receiveFrame(t, subscription)
	if first.Event.Cursor != 1 || second.Event.Cursor != 2 {
		t.Fatalf("cursors = %d, %d; want 1, 2", first.Event.Cursor, second.Event.Cursor)
	}
}

func TestSubscribeFromStaleCursorReceivesGapFrame(t *testing.T) {
	hub := NewHub()
	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})

	subscription := hub.SubscribeFrom(nil, 0)
	defer subscription.Close()

	ready := receiveFrame(t, subscription)
	if ready.Type != "ready" {
		t.Fatalf("frame type = %q, want ready", ready.Type)
	}
	gap := receiveFrame(t, subscription)
	if gap.Type != "gap" {
		t.Fatalf("frame type = %q, want gap", gap.Type)
	}
	if gap.Cursor != 1 {
		t.Fatalf("gap cursor = %d, want 1", gap.Cursor)
	}
	if gap.AfterCursor == nil || *gap.AfterCursor != 0 {
		t.Fatalf("gap after cursor = %v, want 0", gap.AfterCursor)
	}
	if gap.LatestCursor == nil || *gap.LatestCursor != 1 {
		t.Fatalf("gap latest cursor = %v, want 1", gap.LatestCursor)
	}
}

func TestPublishSkipsUnmatchedTopic(t *testing.T) {
	hub := NewHub()
	subscription := hub.Subscribe([]string{"task.changed"})
	defer subscription.Close()
	_ = receiveFrame(t, subscription)

	hub.Publish(Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         "workspace.changed",
		EventID:       "event_1",
		OccurredAt:    time.Unix(100, 0).UTC(),
	})

	select {
	case frame := <-subscription.Frames():
		t.Fatalf("unexpected frame: %#v", frame)
	case <-time.After(20 * time.Millisecond):
	}
}

func receiveFrame(t *testing.T, subscription *Subscription) ServerFrame {
	t.Helper()
	select {
	case frame := <-subscription.Frames():
		return frame
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for frame")
		return ServerFrame{}
	}
}
