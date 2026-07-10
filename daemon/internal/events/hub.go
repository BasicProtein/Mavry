package events

import (
	"errors"
	"sync"
	"time"
)

type Envelope struct {
	SchemaVersion string         `json:"schemaVersion"`
	Topic         string         `json:"topic"`
	EventID       string         `json:"eventId"`
	Cursor        int64          `json:"cursor"`
	WorkspaceID   string         `json:"workspaceId,omitempty"`
	OccurredAt    time.Time      `json:"occurredAt"`
	Payload       map[string]any `json:"payload,omitempty"`
}

type ClientFrame struct {
	Type        string   `json:"type"`
	Topics      []string `json:"topics,omitempty"`
	AfterCursor int64    `json:"afterCursor,omitempty"`
}

type ServerFrame struct {
	Type         string   `json:"type"`
	Event        Envelope `json:"event,omitempty"`
	Message      string   `json:"message,omitempty"`
	Cursor       int64    `json:"cursor,omitempty"`
	AfterCursor  *int64   `json:"afterCursor,omitempty"`
	LatestCursor *int64   `json:"latestCursor,omitempty"`
}

type Hub struct {
	mu            sync.Mutex
	nextID        int
	cursor        int64
	subscriptions map[int]*Subscription
}

type Subscription struct {
	hub    *Hub
	id     int
	topics map[string]struct{}
	frames chan ServerFrame
	once   sync.Once
}

func NewHub() *Hub {
	return &Hub{subscriptions: map[int]*Subscription{}}
}

func (h *Hub) Subscribe(topics []string) *Subscription {
	h.mu.Lock()
	afterCursor := h.cursor
	h.mu.Unlock()
	return h.SubscribeFrom(topics, afterCursor)
}

func (h *Hub) SubscribeFrom(topics []string, afterCursor int64) *Subscription {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.nextID++
	subscription := &Subscription{
		hub:    h,
		id:     h.nextID,
		topics: topicSet(topics),
		frames: make(chan ServerFrame, 16),
	}
	h.subscriptions[subscription.id] = subscription
	subscription.frames <- ServerFrame{Type: "ready"}
	if afterCursor < h.cursor {
		latestCursor := h.cursor
		subscription.frames <- ServerFrame{Type: "gap", Cursor: h.cursor, AfterCursor: &afterCursor, LatestCursor: &latestCursor}
	}
	return subscription
}

func (h *Hub) Publish(event Envelope) {
	h.mu.Lock()
	h.cursor++
	event.Cursor = h.cursor
	subscriptions := make([]*Subscription, 0, len(h.subscriptions))
	for _, subscription := range h.subscriptions {
		subscriptions = append(subscriptions, subscription)
	}
	h.mu.Unlock()

	for _, subscription := range subscriptions {
		if !subscription.matches(event.Topic) {
			continue
		}
		select {
		case subscription.frames <- ServerFrame{Type: "event", Event: event}:
		default:
		}
	}
}

func (s *Subscription) Frames() <-chan ServerFrame {
	return s.frames
}

func (s *Subscription) Close() {
	s.once.Do(func() {
		s.hub.mu.Lock()
		delete(s.hub.subscriptions, s.id)
		s.hub.mu.Unlock()
		close(s.frames)
	})
}

func (s *Subscription) matches(topic string) bool {
	if len(s.topics) == 0 {
		return true
	}
	_, ok := s.topics[topic]
	return ok
}

func HandleClientFrame(frame ClientFrame) (ServerFrame, error) {
	switch frame.Type {
	case "ping":
		return ServerFrame{Type: "pong"}, nil
	case "subscribe", "unsubscribe":
		if frame.AfterCursor < 0 {
			return ServerFrame{}, errors.New("event cursor must be non-negative")
		}
		return ServerFrame{Type: "ack"}, nil
	default:
		return ServerFrame{}, errors.New("unsupported event frame type")
	}
}

func topicSet(topics []string) map[string]struct{} {
	result := map[string]struct{}{}
	for _, topic := range topics {
		if topic == "" {
			continue
		}
		result[topic] = struct{}{}
	}
	return result
}
