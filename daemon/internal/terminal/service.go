package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Session struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	CWD         string     `json:"cwd"`
	Columns     int        `json:"columns"`
	Rows        int        `json:"rows"`
	Status      string     `json:"status"`
	Output      string     `json:"output,omitempty"`
	Transcript  []Entry    `json:"transcript,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ClosedAt    *time.Time `json:"closedAt,omitempty"`
}

type Entry struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	Sequence  int64     `json:"sequence"`
	Direction string    `json:"direction"`
	Data      string    `json:"data"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	WorkspaceID string
	Root        string
	CWD         string
	Columns     int
	Rows        int
	Now         time.Time
}

type Store interface {
	Save(session Session) error
	Get(id string) (Session, bool, error)
	AppendEntry(entry Entry) error
	ListEntries(sessionID string) ([]Entry, error)
	NextSequence(sessionID string) int64
}

type ChangeHandler func(Session)

type Service struct {
	store       Store
	mu          sync.Mutex
	changeMu    sync.RWMutex
	onChange    ChangeHandler
	appendMu    sync.Mutex
	processes   map[string]*managedProcess
	subscribers map[string]map[string]chan Entry
}

func NewService(store Store) *Service {
	return &Service{
		store:       store,
		processes:   map[string]*managedProcess{},
		subscribers: map[string]map[string]chan Entry{},
	}
}

func (s *Service) SetChangeHandler(handler ChangeHandler) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	s.onChange = handler
}

func (s *Service) Create(input CreateInput) (Session, error) {
	if input.WorkspaceID == "" {
		return Session{}, errors.New("workspace id is required")
	}

	root, err := filepath.Abs(input.Root)
	if err != nil {
		return Session{}, err
	}
	cwd := input.CWD
	if cwd == "" {
		cwd = root
	}
	cwd, err = filepath.Abs(cwd)
	if err != nil {
		return Session{}, err
	}
	if !isInsideRoot(root, cwd) {
		return Session{}, errors.New("terminal cwd is outside workspace root")
	}

	columns := input.Columns
	if columns <= 0 {
		columns = 80
	}
	rows := input.Rows
	if rows <= 0 {
		rows = 24
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	session := Session{
		ID:          "terminal_" + randomHex(8),
		WorkspaceID: input.WorkspaceID,
		CWD:         cwd,
		Columns:     columns,
		Rows:        rows,
		Status:      "running",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.store.Save(session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) Resize(id string, columns int, rows int) (Session, error) {
	session, ok, err := s.store.Get(id)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("terminal session was not found")
	}
	if columns <= 0 || rows <= 0 {
		return Session{}, errors.New("terminal size must be positive")
	}

	session.Columns = columns
	session.Rows = rows
	session.UpdatedAt = time.Now().UTC()
	if err := s.store.Save(session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) Snapshot(id string) (Session, error) {
	session, ok, err := s.store.Get(id)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("terminal session was not found")
	}
	entries, err := s.store.ListEntries(id)
	if err != nil {
		return Session{}, err
	}
	session.Transcript = entries
	session.Output = outputFrom(entries)
	return session, nil
}

func (s *Service) WriteInput(id string, data string, now time.Time) (Entry, error) {
	proc, err := s.ensureProcess(id)
	if err != nil {
		return Entry{}, err
	}
	entry, err := s.appendEntry(id, "input", data, now)
	if err != nil {
		return Entry{}, err
	}
	if _, err := io.WriteString(proc.stdin, data); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func (s *Service) AppendOutput(id string, data string, now time.Time) (Entry, error) {
	return s.appendEntry(id, "output", data, now)
}

func (s *Service) appendEntry(id string, direction string, data string, now time.Time) (Entry, error) {
	s.appendMu.Lock()
	defer s.appendMu.Unlock()

	session, ok, err := s.store.Get(id)
	if err != nil {
		return Entry{}, err
	}
	if !ok {
		return Entry{}, errors.New("terminal session was not found")
	}
	if session.Status != "running" {
		return Entry{}, errors.New("terminal session is not running")
	}
	if data == "" {
		return Entry{}, errors.New("terminal data is required")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	entry := Entry{
		ID:        "terminal_entry_" + randomHex(8),
		SessionID: session.ID,
		Sequence:  s.store.NextSequence(session.ID),
		Direction: direction,
		Data:      data,
		CreatedAt: now,
	}
	if err := s.store.AppendEntry(entry); err != nil {
		return Entry{}, err
	}
	session.UpdatedAt = now
	if err := s.store.Save(session); err != nil {
		return Entry{}, err
	}
	if direction == "output" {
		s.broadcastEntry(entry)
	}
	return entry, nil
}

func (s *Service) Close(id string, now time.Time) (Session, error) {
	session, err := s.closeStoredSession(id, now)
	if err != nil {
		return Session{}, err
	}
	s.stopProcess(id)
	return session, nil
}

func (s *Service) Shutdown(now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	s.mu.Lock()
	sessionIDs := make([]string, 0, len(s.processes))
	for sessionID := range s.processes {
		sessionIDs = append(sessionIDs, sessionID)
	}
	s.mu.Unlock()

	for _, sessionID := range sessionIDs {
		session, err := s.Close(sessionID, now)
		if err == nil {
			s.notifyChange(session)
		}
	}
}

func (s *Service) SubscribeOutput(sessionID string) *EntrySubscription {
	subscriptionID := "terminal_subscription_" + randomHex(8)
	ch := make(chan Entry, 256)

	s.mu.Lock()
	if s.subscribers[sessionID] == nil {
		s.subscribers[sessionID] = map[string]chan Entry{}
	}
	s.subscribers[sessionID][subscriptionID] = ch
	s.mu.Unlock()

	return &EntrySubscription{
		service:        s,
		sessionID:      sessionID,
		subscriptionID: subscriptionID,
		entries:        ch,
	}
}

func (s *Service) closeStoredSession(id string, now time.Time) (Session, error) {
	session, ok, err := s.store.Get(id)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("terminal session was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if session.Status == "closed" {
		return session, nil
	}

	session.Status = "closed"
	session.UpdatedAt = now
	session.ClosedAt = &now
	if err := s.store.Save(session); err != nil {
		return Session{}, err
	}
	return session, nil
}

type EntrySubscription struct {
	service        *Service
	sessionID      string
	subscriptionID string
	entries        chan Entry
	once           sync.Once
}

func (s *EntrySubscription) Entries() <-chan Entry {
	return s.entries
}

func (s *EntrySubscription) Close() {
	s.once.Do(func() {
		s.service.mu.Lock()
		if subscribers := s.service.subscribers[s.sessionID]; subscribers != nil {
			if ch, ok := subscribers[s.subscriptionID]; ok {
				delete(subscribers, s.subscriptionID)
				close(ch)
			}
			if len(subscribers) == 0 {
				delete(s.service.subscribers, s.sessionID)
			}
		}
		s.service.mu.Unlock()
	})
}

type managedProcess struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	done     chan error
	stopOnce sync.Once
}

func (s *Service) startProcess(session Session) error {
	cmd := shellCommand(session.CWD)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}

	proc := &managedProcess{
		cmd:   cmd,
		stdin: stdin,
		done:  make(chan error, 1),
	}

	s.mu.Lock()
	s.processes[session.ID] = proc
	s.mu.Unlock()

	go s.collectOutput(session.ID, stdout)
	go s.collectOutput(session.ID, stderr)
	go s.waitForProcess(session.ID, proc)
	return nil
}

func (s *Service) collectOutput(sessionID string, reader io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			_, _ = s.appendEntry(sessionID, "output", string(buf[:n]), time.Now().UTC())
		}
		if err != nil {
			return
		}
	}
}

func (s *Service) waitForProcess(sessionID string, proc *managedProcess) {
	proc.done <- proc.cmd.Wait()
	close(proc.done)
	s.removeProcess(sessionID, proc)
	session, err := s.closeStoredSession(sessionID, time.Now().UTC())
	if err == nil {
		s.notifyChange(session)
	}
}

func (s *Service) processFor(id string) *managedProcess {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.processes[id]
}

func (s *Service) ensureProcess(id string) (*managedProcess, error) {
	if proc := s.processFor(id); proc != nil {
		return proc, nil
	}
	session, ok, err := s.store.Get(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("terminal session was not found")
	}
	if session.Status != "running" {
		return nil, errors.New("terminal session is not running")
	}
	if err := s.startProcess(session); err != nil {
		return nil, err
	}
	proc := s.processFor(id)
	if proc == nil {
		return nil, errors.New("terminal process is not attached")
	}
	return proc, nil
}

func (s *Service) removeProcess(id string, proc *managedProcess) {
	s.mu.Lock()
	if s.processes[id] == proc {
		delete(s.processes, id)
	}
	s.mu.Unlock()
}

func (s *Service) stopProcess(id string) {
	proc := s.processFor(id)
	if proc == nil {
		return
	}
	proc.stopOnce.Do(func() {
		_ = proc.stdin.Close()
		if proc.cmd.Process != nil {
			_ = proc.cmd.Process.Kill()
		}
	})
	select {
	case <-proc.done:
	case <-time.After(2 * time.Second):
	}
}

func (s *Service) broadcastEntry(entry Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.subscribers[entry.SessionID] {
		select {
		case ch <- entry:
		default:
		}
	}
}

func (s *Service) notifyChange(session Session) {
	s.changeMu.RLock()
	handler := s.onChange
	s.changeMu.RUnlock()
	if handler != nil {
		handler(session)
	}
}

func shellCommand(cwd string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		if path, err := exec.LookPath("pwsh"); err == nil {
			cmd = exec.Command(path, "-NoLogo", "-NoProfile")
		} else {
			cmd = exec.Command("powershell", "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass")
		}
	} else {
		cmd = exec.Command("sh")
	}
	cmd.Dir = cwd
	return cmd
}

type MemoryStore struct {
	mu       sync.Mutex
	entries  map[string][]Entry
	sessions map[string]Session
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: map[string][]Entry{}, sessions: map[string]Session{}}
}

func (s *MemoryStore) Save(session Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sessions[session.ID] = session
	return nil
}

func (s *MemoryStore) Get(id string) (Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	return session, ok, nil
}

func (s *MemoryStore) AppendEntry(entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries[entry.SessionID] = append(s.entries[entry.SessionID], entry)
	return nil
}

func (s *MemoryStore) ListEntries(sessionID string) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Entry(nil), s.entries[sessionID]...), nil
}

func (s *MemoryStore) NextSequence(sessionID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return int64(len(s.entries[sessionID]) + 1)
}

func outputFrom(entries []Entry) string {
	var builder strings.Builder
	for _, entry := range entries {
		if entry.Direction == "output" {
			builder.WriteString(entry.Data)
		}
	}
	return builder.String()
}

func isInsideRoot(root string, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative == "." || (!strings.HasPrefix(relative, "..") && !filepath.IsAbs(relative))
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
