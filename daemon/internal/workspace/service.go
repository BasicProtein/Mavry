package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Root      string    `json:"root"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type CreateInput struct {
	Name string
	Root string
	Now  time.Time
}

type Store interface {
	Save(workspace Workspace) error
	List() ([]Workspace, error)
	Get(id string) (Workspace, bool, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(input CreateInput) (Workspace, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Workspace{}, errors.New("workspace name is required")
	}

	root, err := filepath.Abs(input.Root)
	if err != nil {
		return Workspace{}, err
	}

	info, err := os.Stat(root)
	if err != nil {
		return Workspace{}, err
	}
	if !info.IsDir() {
		return Workspace{}, errors.New("workspace root must be a directory")
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	workspace := Workspace{
		ID:        "workspace_" + randomHex(8),
		Name:      name,
		Root:      root,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.store.Save(workspace); err != nil {
		return Workspace{}, err
	}

	return workspace, nil
}

func (s *Service) List() ([]Workspace, error) {
	workspaces, err := s.store.List()
	if err != nil {
		return nil, err
	}

	sort.SliceStable(workspaces, func(i, j int) bool {
		return workspaces[i].UpdatedAt.After(workspaces[j].UpdatedAt)
	})

	return workspaces, nil
}

func (s *Service) Get(id string) (Workspace, bool, error) {
	return s.store.Get(id)
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}

type MemoryStore struct {
	mu        sync.Mutex
	workspace map[string]Workspace
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{workspace: map[string]Workspace{}}
}

func (s *MemoryStore) Save(workspace Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.workspace[workspace.ID] = workspace
	return nil
}

func (s *MemoryStore) List() ([]Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	workspaces := make([]Workspace, 0, len(s.workspace))
	for _, workspace := range s.workspace {
		workspaces = append(workspaces, workspace)
	}

	return workspaces, nil
}

func (s *MemoryStore) Get(id string) (Workspace, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	workspace, ok := s.workspace[id]
	return workspace, ok, nil
}
