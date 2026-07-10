package workbench

import (
	"errors"
	"net"
	"net/url"
	"sync"
	"time"
)

const maxNodeStateEntries = 16

type Snapshot struct {
	WorkspaceID string    `json:"workspaceId"`
	Version     int       `json:"version"`
	ActiveNode  string    `json:"activeNode"`
	Nodes       []Node    `json:"nodes"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Node struct {
	ID    string            `json:"id"`
	Kind  string            `json:"kind"`
	Title string            `json:"title"`
	State map[string]string `json:"state,omitempty"`
}

type Store interface {
	Save(snapshot Snapshot) error
	Load(workspaceID string) (Snapshot, bool, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Save(snapshot Snapshot) error {
	if err := validateSnapshot(snapshot); err != nil {
		return err
	}
	if snapshot.Version == 0 {
		snapshot.Version = 1
	}
	if snapshot.UpdatedAt.IsZero() {
		snapshot.UpdatedAt = time.Now().UTC()
	}

	return s.store.Save(snapshot)
}

func validateSnapshot(snapshot Snapshot) error {
	if snapshot.WorkspaceID == "" {
		return errors.New("workspace id is required")
	}
	nodeIDs := map[string]bool{}
	for _, node := range snapshot.Nodes {
		if err := validateNode(node); err != nil {
			return err
		}
		nodeIDs[node.ID] = true
	}
	if snapshot.ActiveNode != "" && !nodeIDs[snapshot.ActiveNode] {
		return errors.New("active workbench node was not found")
	}
	return nil
}

func validateNode(node Node) error {
	if node.ID == "" {
		return errors.New("workbench node id is required")
	}
	if node.Kind == "" {
		return errors.New("workbench node kind is required")
	}
	if !isAllowedNodeKind(node.Kind) {
		return errors.New("workbench node kind is not supported")
	}
	if len(node.State) > maxNodeStateEntries {
		return errors.New("workbench node state has too many entries")
	}
	for key := range node.State {
		if key == "" {
			return errors.New("workbench node state key is required")
		}
	}
	if err := validateNodeURLBoundary(node); err != nil {
		return err
	}
	return nil
}

func isAllowedNodeKind(kind string) bool {
	switch kind {
	case "files", "terminal", "agent", "task", "browser", "app":
		return true
	default:
		return false
	}
}

func validateNodeURLBoundary(node Node) error {
	if node.Kind == "browser" {
		return validateLoopbackURL(node.State["url"], "browser node url")
	}
	if node.Kind == "app" {
		return validateLoopbackURL(node.State["runtimeUrl"], "app node runtime url")
	}
	return nil
}

func validateLoopbackURL(raw string, label string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return errors.New(label + " must be a valid loopback URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New(label + " must use http or https")
	}
	host := parsed.Hostname()
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New(label + " must use a loopback host")
	}
	return nil
}

func (s *Service) Load(workspaceID string) (Snapshot, error) {
	snapshot, ok, err := s.store.Load(workspaceID)
	if err != nil {
		return Snapshot{}, err
	}
	if ok {
		return snapshot, nil
	}

	return Snapshot{
		WorkspaceID: workspaceID,
		Version:     1,
		Nodes:       []Node{},
	}, nil
}

type MemoryStore struct {
	mu       sync.Mutex
	snapshot map[string]Snapshot
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{snapshot: map[string]Snapshot{}}
}

func (s *MemoryStore) Save(snapshot Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.snapshot[snapshot.WorkspaceID] = cloneSnapshot(snapshot)
	return nil
}

func (s *MemoryStore) Load(workspaceID string) (Snapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot, ok := s.snapshot[workspaceID]
	if !ok {
		return Snapshot{}, false, nil
	}

	return cloneSnapshot(snapshot), true, nil
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	nodes := snapshot.Nodes
	snapshot.Nodes = make([]Node, 0, len(nodes))
	for _, node := range nodes {
		snapshot.Nodes = append(snapshot.Nodes, cloneNode(node))
	}
	return snapshot
}

func cloneNode(node Node) Node {
	if node.State == nil {
		return node
	}
	state := make(map[string]string, len(node.State))
	for key, value := range node.State {
		state[key] = value
	}
	node.State = state
	return node
}
