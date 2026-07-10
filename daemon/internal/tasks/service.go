package tasks

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

type Task struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspaceId"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Status         string    `json:"status"`
	AgentSessionID string    `json:"agentSessionId,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Run struct {
	ID                  string     `json:"id"`
	TaskID              string     `json:"taskId"`
	WorkspaceID         string     `json:"workspaceId"`
	AgentSessionID      string     `json:"agentSessionId,omitempty"`
	AgentMessageID      string     `json:"agentMessageId,omitempty"`
	AgentMessageVersion int64      `json:"agentMessageVersion,omitempty"`
	Status              string     `json:"status"`
	Summary             string     `json:"summary,omitempty"`
	StartedAt           time.Time  `json:"startedAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	FinishedAt          *time.Time `json:"finishedAt,omitempty"`
}

type RunLog struct {
	ID        string    `json:"id"`
	RunID     string    `json:"runId"`
	Sequence  int64     `json:"sequence"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	WorkspaceID string
	Title       string
	Body        string
	Now         time.Time
}

type UpdateStatusInput struct {
	ID             string
	Status         string
	AgentSessionID string
	Now            time.Time
}

type StartRunInput struct {
	TaskID         string
	AgentSessionID string
	Summary        string
	Now            time.Time
}

type CompleteRunInput struct {
	RunID  string
	Status string
	Now    time.Time
}

type AppendRunLogInput struct {
	RunID   string
	Level   string
	Message string
	Now     time.Time
}

type LinkRunAgentMessageInput struct {
	RunID          string
	AgentMessageID string
	Version        int64
	Now            time.Time
}

type Store interface {
	Save(task Task) error
	List(workspaceID string) ([]Task, error)
	Get(id string) (Task, bool, error)
	SaveRun(run Run) error
	GetRun(id string) (Run, bool, error)
	ListRuns(taskID string) ([]Run, error)
	AppendRunLog(log RunLog) error
	ListRunLogs(runID string) ([]RunLog, error)
	NextRunLogSequence(runID string) int64
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(input CreateInput) (Task, error) {
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	if workspaceID == "" {
		return Task{}, errors.New("workspace id is required")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return Task{}, errors.New("task title is required")
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	task := Task{
		ID:          "task_" + randomHex(8),
		WorkspaceID: workspaceID,
		Title:       title,
		Body:        strings.TrimSpace(input.Body),
		Status:      "todo",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.Save(task); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (s *Service) List(workspaceID string) ([]Task, error) {
	tasks, err := s.store.List(workspaceID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		return tasks[i].UpdatedAt.After(tasks[j].UpdatedAt)
	})
	return tasks, nil
}

func (s *Service) Get(id string) (Task, bool, error) {
	return s.store.Get(strings.TrimSpace(id))
}

func (s *Service) UpdateStatus(input UpdateStatusInput) (Task, error) {
	task, ok, err := s.store.Get(input.ID)
	if err != nil {
		return Task{}, err
	}
	if !ok {
		return Task{}, errors.New("task was not found")
	}
	status := strings.TrimSpace(input.Status)
	if !validStatus(status) {
		return Task{}, errors.New("task status must be todo, in_progress, blocked, or done")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	task.Status = status
	task.AgentSessionID = strings.TrimSpace(input.AgentSessionID)
	task.UpdatedAt = now
	if err := s.store.Save(task); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (s *Service) StartRun(input StartRunInput) (Run, error) {
	task, ok, err := s.store.Get(strings.TrimSpace(input.TaskID))
	if err != nil {
		return Run{}, err
	}
	if !ok {
		return Run{}, errors.New("task was not found")
	}
	agentSessionID := strings.TrimSpace(input.AgentSessionID)
	if agentSessionID == "" {
		return Run{}, errors.New("agent session id is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	run := Run{
		ID:             "task_run_" + randomHex(8),
		TaskID:         task.ID,
		WorkspaceID:    task.WorkspaceID,
		AgentSessionID: agentSessionID,
		Status:         "running",
		Summary:        strings.TrimSpace(input.Summary),
		StartedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.SaveRun(run); err != nil {
		return Run{}, err
	}
	task.Status = "in_progress"
	task.AgentSessionID = agentSessionID
	task.UpdatedAt = now
	if err := s.store.Save(task); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (s *Service) CompleteRun(input CompleteRunInput) (Run, error) {
	run, ok, err := s.store.GetRun(strings.TrimSpace(input.RunID))
	if err != nil {
		return Run{}, err
	}
	if !ok {
		return Run{}, errors.New("task run was not found")
	}
	status := strings.TrimSpace(input.Status)
	if !validRunStatus(status) || status == "running" {
		return Run{}, errors.New("task run status must be succeeded, failed, or canceled")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	run.Status = status
	run.UpdatedAt = now
	run.FinishedAt = &now
	if err := s.store.SaveRun(run); err != nil {
		return Run{}, err
	}
	if task, ok, err := s.store.Get(run.TaskID); err != nil {
		return Run{}, err
	} else if ok {
		task.Status = taskStatusForRun(status)
		task.UpdatedAt = now
		if err := s.store.Save(task); err != nil {
			return Run{}, err
		}
	}
	return run, nil
}

func (s *Service) LinkRunAgentMessage(input LinkRunAgentMessageInput) (Run, error) {
	run, ok, err := s.store.GetRun(strings.TrimSpace(input.RunID))
	if err != nil {
		return Run{}, err
	}
	if !ok {
		return Run{}, errors.New("task run was not found")
	}
	messageID := strings.TrimSpace(input.AgentMessageID)
	if messageID == "" {
		return Run{}, errors.New("agent message id is required")
	}
	if input.Version <= 0 {
		return Run{}, errors.New("agent message version is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	run.AgentMessageID = messageID
	run.AgentMessageVersion = input.Version
	run.UpdatedAt = now
	if err := s.store.SaveRun(run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (s *Service) AppendRunLog(input AppendRunLogInput) (RunLog, error) {
	run, ok, err := s.store.GetRun(strings.TrimSpace(input.RunID))
	if err != nil {
		return RunLog{}, err
	}
	if !ok {
		return RunLog{}, errors.New("task run was not found")
	}
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return RunLog{}, errors.New("run log message is required")
	}
	level := strings.TrimSpace(input.Level)
	if level == "" {
		level = "info"
	}
	if !validRunLogLevel(level) {
		return RunLog{}, errors.New("run log level must be info, warning, or error")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	log := RunLog{
		ID:        "task_run_log_" + randomHex(8),
		RunID:     run.ID,
		Sequence:  s.store.NextRunLogSequence(run.ID),
		Level:     level,
		Message:   message,
		CreatedAt: now,
	}
	if err := s.store.AppendRunLog(log); err != nil {
		return RunLog{}, err
	}
	run.UpdatedAt = now
	if err := s.store.SaveRun(run); err != nil {
		return RunLog{}, err
	}
	return log, nil
}

func (s *Service) ListRuns(taskID string) ([]Run, error) {
	runs, err := s.store.ListRuns(strings.TrimSpace(taskID))
	if err != nil {
		return nil, err
	}
	sort.SliceStable(runs, func(i, j int) bool {
		return runs[i].UpdatedAt.After(runs[j].UpdatedAt)
	})
	return runs, nil
}

func (s *Service) GetRun(id string) (Run, bool, error) {
	return s.store.GetRun(strings.TrimSpace(id))
}

func (s *Service) ListRunLogs(runID string) ([]RunLog, error) {
	logs, err := s.store.ListRunLogs(strings.TrimSpace(runID))
	if err != nil {
		return nil, err
	}
	sort.SliceStable(logs, func(i, j int) bool {
		return logs[i].Sequence < logs[j].Sequence
	})
	return logs, nil
}

func validStatus(status string) bool {
	switch status {
	case "todo", "in_progress", "blocked", "done":
		return true
	default:
		return false
	}
}

func validRunStatus(status string) bool {
	switch status {
	case "running", "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

func validRunLogLevel(level string) bool {
	switch level {
	case "info", "warning", "error":
		return true
	default:
		return false
	}
}

func taskStatusForRun(status string) string {
	if status == "succeeded" {
		return "done"
	}
	if status == "failed" {
		return "blocked"
	}
	return "todo"
}

type MemoryStore struct {
	mu    sync.Mutex
	logs  map[string][]RunLog
	runs  map[string]Run
	tasks map[string]Task
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		logs:  map[string][]RunLog{},
		runs:  map[string]Run{},
		tasks: map[string]Task{},
	}
}

func (s *MemoryStore) Save(task Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tasks[task.ID] = task
	return nil
}

func (s *MemoryStore) List(workspaceID string) ([]Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var tasks []Task
	for _, task := range s.tasks {
		if workspaceID == "" || task.WorkspaceID == workspaceID {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}

func (s *MemoryStore) Get(id string) (Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	return task, ok, nil
}

func (s *MemoryStore) SaveRun(run Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.runs[run.ID] = run
	return nil
}

func (s *MemoryStore) GetRun(id string) (Run, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	run, ok := s.runs[id]
	return run, ok, nil
}

func (s *MemoryStore) ListRuns(taskID string) ([]Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var runs []Run
	for _, run := range s.runs {
		if taskID == "" || run.TaskID == taskID {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

func (s *MemoryStore) AppendRunLog(log RunLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logs[log.RunID] = append(s.logs[log.RunID], log)
	return nil
}

func (s *MemoryStore) ListRunLogs(runID string) ([]RunLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]RunLog(nil), s.logs[runID]...), nil
}

func (s *MemoryStore) NextRunLogSequence(runID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return int64(len(s.logs[runID]) + 1)
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
