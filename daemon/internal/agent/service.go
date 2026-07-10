package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/mavry/mavry/daemon/internal/events"
)

var errAgentRuntimeAlreadyRunning = errors.New("agent session runtime is already running")

type Session struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	Provider     string    `json:"provider"`
	Target       string    `json:"target"`
	Status       string    `json:"status"`
	StatusReason string    `json:"statusReason,omitempty"`
	Pinned       bool      `json:"pinned"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Message struct {
	ID             string          `json:"id"`
	SessionID      string          `json:"sessionId"`
	Version        int64           `json:"version"`
	Role           string          `json:"role"`
	Text           string          `json:"text"`
	ToolCalls      []ToolCall      `json:"toolCalls,omitempty"`
	GeneratedFiles []GeneratedFile `json:"generatedFiles,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
}

type ToolCall struct {
	ID         string    `json:"id"`
	SessionID  string    `json:"sessionId"`
	MessageID  string    `json:"messageId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Summary    string    `json:"summary"`
	TerminalID string    `json:"terminalId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type GeneratedFile struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	MessageID string    `json:"messageId"`
	Path      string    `json:"path"`
	Change    string    `json:"change"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Approval struct {
	ID         string     `json:"id"`
	SessionID  string     `json:"sessionId"`
	MessageID  string     `json:"messageId,omitempty"`
	Kind       string     `json:"kind"`
	Summary    string     `json:"summary"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
}

type InteractivePrompt struct {
	ID         string     `json:"id"`
	SessionID  string     `json:"sessionId"`
	MessageID  string     `json:"messageId,omitempty"`
	Question   string     `json:"question"`
	Choices    []string   `json:"choices"`
	Status     string     `json:"status"`
	Answer     string     `json:"answer,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	AnsweredAt *time.Time `json:"answeredAt,omitempty"`
}

type PendingRequests struct {
	Approvals   []Approval          `json:"approvals"`
	Interactive []InteractivePrompt `json:"interactive"`
}

type Runtime interface {
	Process(input RuntimeInput) (RuntimeResult, error)
}

type WorkspaceRootResolver func(workspaceID string) (string, bool, error)

type RuntimeInput struct {
	Session       Session
	Text          string
	WorkspaceRoot string
	Messages      []RuntimeMessage
	UserActions   RuntimeUserActions
	Recovery      RuntimeRecovery
	Now           time.Time
	Context       context.Context
}

type RuntimeRecovery struct {
	Kind   string
	Reason string
}

type RuntimeMessage struct {
	ID      string
	Version int64
	Role    string
	Text    string
}

type RuntimeUserActions struct {
	Approvals   []RuntimeApprovalAction
	Interactive []RuntimeInteractiveAction
}

type RuntimeApprovalAction struct {
	ID        string
	MessageID string
	Kind      string
	Summary   string
	Status    string
}

type RuntimeInteractiveAction struct {
	ID        string
	MessageID string
	Question  string
	Answer    string
}

type RuntimeResult struct {
	AssistantText       string
	ToolCalls           []RuntimeToolCall
	GeneratedFiles      []RuntimeGeneratedFile
	ApprovalRequests    []RuntimeApprovalRequest
	InteractiveRequests []RuntimeInteractiveRequest
}

type RuntimeToolCall struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Summary    string `json:"summary"`
	TerminalID string `json:"terminalId"`
}

type RuntimeApprovalRequest struct {
	Kind    string
	Summary string
}

type RuntimeInteractiveRequest struct {
	Question string
	Choices  []string
}

type RuntimeGeneratedFile struct {
	Path    string
	Change  string
	Summary string
}

type CreateSessionInput struct {
	WorkspaceID string
	Provider    string
	Target      string
	Now         time.Time
}

type SendInput struct {
	SessionID string
	Text      string
	Now       time.Time
}

type CreateApprovalInput struct {
	SessionID string
	MessageID string
	Kind      string
	Summary   string
	Now       time.Time
}

type CreateInteractiveInput struct {
	SessionID string
	MessageID string
	Question  string
	Choices   []string
	Now       time.Time
}

type RecordToolCallInput struct {
	SessionID  string
	MessageID  string
	Name       string
	Status     string
	Summary    string
	TerminalID string
	Now        time.Time
}

type RecordGeneratedFileInput struct {
	SessionID string
	MessageID string
	Path      string
	Change    string
	Summary   string
	Now       time.Time
}

type Store interface {
	SaveSession(session Session) error
	GetSession(id string) (Session, bool, error)
	ListSessions(workspaceID string) ([]Session, error)
	AppendMessages(sessionID string, messages []Message) error
	ListMessages(sessionID string, afterVersion int64) ([]Message, error)
	NextVersion(sessionID string) int64
	TouchMessage(sessionID string, messageID string, now time.Time) (Message, error)
	SaveToolCall(call ToolCall) error
	ListToolCalls(sessionID string) ([]ToolCall, error)
	SaveGeneratedFile(file GeneratedFile) error
	ListGeneratedFiles(sessionID string) ([]GeneratedFile, error)
	SaveApproval(approval Approval) error
	GetApproval(id string) (Approval, bool, error)
	ListApprovals(sessionID string, status string) ([]Approval, error)
	SaveInteractive(prompt InteractivePrompt) error
	GetInteractive(id string) (InteractivePrompt, bool, error)
	ListInteractive(sessionID string, status string) ([]InteractivePrompt, error)
}

type Service struct {
	store                 Store
	hub                   *events.Hub
	commandLookup         CommandLookup
	readinessChecker      ReadinessChecker
	workspaceRootResolver WorkspaceRootResolver
	runtime               Runtime
	runsMu                sync.Mutex
	running               map[string]activeRun
}

func NewService(store Store, hub *events.Hub) *Service {
	if hub == nil {
		hub = events.NewHub()
	}
	lookup := CommandLookup(lookPath)
	return &Service{
		store:         store,
		hub:           hub,
		commandLookup: lookup,
		runtime:       newDefaultRuntimeWithLookup(lookup, 30*time.Second),
		running:       map[string]activeRun{},
	}
}

func (s *Service) SetCommandLookup(lookup CommandLookup) {
	if lookup == nil {
		lookup = lookPath
	}
	wasDefaultRuntime := isDefaultRuntime(s.runtime)
	s.commandLookup = lookup
	if wasDefaultRuntime {
		s.runtime = newDefaultRuntimeWithLookup(lookup, 30*time.Second)
	}
}

func (s *Service) SetReadinessChecker(checker ReadinessChecker) {
	s.readinessChecker = checker
}

func (s *Service) SetWorkspaceRootResolver(resolver WorkspaceRootResolver) {
	s.workspaceRootResolver = resolver
}

func (s *Service) SetRuntime(runtime Runtime) {
	if runtime == nil {
		runtime = newDefaultRuntimeWithLookup(s.commandLookup, 30*time.Second)
	}
	s.runtime = runtime
}

func (s *Service) ListProviderTargets() []ProviderTarget {
	return listProviderTargets(s.commandLookup, s.readinessChecker)
}

func (s *Service) GetSession(id string) (Session, bool, error) {
	return s.store.GetSession(id)
}

func (s *Service) CreateSession(input CreateSessionInput) (Session, error) {
	if strings.TrimSpace(input.WorkspaceID) == "" {
		return Session{}, errors.New("workspace id is required")
	}
	if strings.TrimSpace(input.Provider) == "" {
		return Session{}, errors.New("provider is required")
	}
	if strings.TrimSpace(input.Target) == "" {
		return Session{}, errors.New("target is required")
	}
	provider := strings.TrimSpace(input.Provider)
	targetName := strings.TrimSpace(input.Target)
	if !s.providerTargetAvailable(provider, targetName) {
		return Session{}, errors.New("agent provider target is not available")
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	session := Session{
		ID:          "agent_session_" + randomHex(8),
		WorkspaceID: strings.TrimSpace(input.WorkspaceID),
		Provider:    provider,
		Target:      targetName,
		Status:      "active",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.SaveSession(session); err != nil {
		return Session{}, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return session, nil
}

func (s *Service) providerTargetAvailable(provider string, targetName string) bool {
	for _, target := range s.ListProviderTargets() {
		if target.Provider == provider && target.Target == targetName {
			return target.Status == "available"
		}
	}
	return false
}

func (s *Service) SendInput(input SendInput) ([]Message, error) {
	session, messages, now, err := s.prepareInput(input)
	if err != nil {
		return nil, err
	}

	runContext, finishRun, ok := s.beginRuntime(session.ID)
	if !ok {
		return nil, errAgentRuntimeAlreadyRunning
	}
	defer finishRun()

	result, err := s.processRuntimeWithPreparedRun(session, strings.TrimSpace(input.Text), now, RuntimeRecovery{}, false, runContext)
	if err != nil {
		return nil, s.handleRuntimeError(session, messages[0].Version, now, err)
	}
	assistant, err := s.appendAssistantRuntimeResult(session, result, messages[0].Version+1, now)
	if err != nil {
		return nil, err
	}
	messages = append(messages, assistant)
	if runtimeHasPendingRequests(result) {
		session.Status = "waiting"
	} else {
		session.Status = "active"
	}
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return nil, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": messages[1].Version})
	return messages, nil
}

func (s *Service) SendInputAsync(input SendInput) ([]Message, error) {
	session, messages, now, err := s.prepareInput(input)
	if err != nil {
		return nil, err
	}
	if err := s.queueRuntime(session, strings.TrimSpace(input.Text), now, RuntimeRecovery{}, false, messages[0].Version); err != nil {
		return nil, err
	}
	return messages, nil
}

func (s *Service) prepareInput(input SendInput) (Session, []Message, time.Time, error) {
	session, ok, err := s.store.GetSession(input.SessionID)
	if err != nil {
		return Session{}, nil, time.Time{}, err
	}
	if !ok {
		return Session{}, nil, time.Time{}, errors.New("agent session was not found")
	}
	if session.Status == "running" || s.isRunning(session.ID) {
		return Session{}, nil, time.Time{}, errAgentRuntimeAlreadyRunning
	}
	if session.Status != "active" {
		return Session{}, nil, time.Time{}, errors.New("agent session is not active")
	}
	if strings.TrimSpace(input.Text) == "" {
		return Session{}, nil, time.Time{}, errors.New("input text is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	version := s.store.NextVersion(session.ID)
	messages := []Message{
		{
			ID:        "agent_message_" + randomHex(8),
			SessionID: session.ID,
			Version:   version,
			Role:      "user",
			Text:      input.Text,
			CreatedAt: now,
		},
	}
	if err := s.store.AppendMessages(session.ID, messages); err != nil {
		return Session{}, nil, time.Time{}, err
	}
	s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": messages[0].Version})
	return session, messages, now, nil
}

func (s *Service) queueRuntime(session Session, text string, now time.Time, recovery RuntimeRecovery, appendCurrentText bool, sourceVersion int64) error {
	runContext, finishRun, ok := s.beginRuntime(session.ID)
	if !ok {
		return errAgentRuntimeAlreadyRunning
	}
	go s.finishQueuedRuntime(session, text, now, recovery, appendCurrentText, sourceVersion, runContext, finishRun)
	return nil
}

func (s *Service) finishQueuedRuntime(session Session, text string, now time.Time, recovery RuntimeRecovery, appendCurrentText bool, sourceVersion int64, runContext context.Context, finishRun func()) {
	defer finishRun()
	result, err := s.processRuntimeWithPreparedRun(session, text, now, recovery, appendCurrentText, runContext)
	if err != nil {
		_ = s.handleRuntimeError(session, sourceVersion, now, err)
		return
	}
	version := s.store.NextVersion(session.ID)
	message, err := s.appendAssistantRuntimeResult(session, result, version, now)
	if err != nil {
		_ = s.handleRuntimeError(session, sourceVersion, now, err)
		return
	}
	current, ok, err := s.store.GetSession(session.ID)
	if err != nil || !ok {
		return
	}
	if runtimeHasPendingRequests(result) {
		current.Status = "waiting"
	} else {
		current.Status = "active"
	}
	current.StatusReason = ""
	current.UpdatedAt = now
	if err := s.store.SaveSession(current); err != nil {
		return
	}
	s.publish("agent.session.changed", current.WorkspaceID, map[string]any{"sessionId": current.ID})
	s.publish("agent.message.changed", current.WorkspaceID, map[string]any{"sessionId": current.ID, "version": message.Version})
}

func (s *Service) processRuntime(session Session, text string, now time.Time, recovery RuntimeRecovery) (RuntimeResult, error) {
	return s.processRuntimeWithHistory(session, text, now, recovery, true)
}

func (s *Service) processRuntimeWithHistory(session Session, text string, now time.Time, recovery RuntimeRecovery, appendCurrentText bool) (RuntimeResult, error) {
	runContext, finishRun, ok := s.beginRuntime(session.ID)
	if !ok {
		return RuntimeResult{}, errAgentRuntimeAlreadyRunning
	}
	defer finishRun()
	return s.processRuntimeWithPreparedRun(session, text, now, recovery, appendCurrentText, runContext)
}

func (s *Service) processRuntimeWithPreparedRun(session Session, text string, now time.Time, recovery RuntimeRecovery, appendCurrentText bool, ctx context.Context) (RuntimeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	runtimeMessages, err := s.runtimeMessages(session.ID, "")
	if err != nil {
		return RuntimeResult{}, err
	}
	if appendCurrentText && strings.TrimSpace(text) != "" {
		runtimeMessages = append(runtimeMessages, RuntimeMessage{
			Role: "user",
			Text: text,
		})
	}
	userActions, err := s.runtimeUserActions(session.ID)
	if err != nil {
		return RuntimeResult{}, err
	}
	workspaceRoot, err := s.workspaceRoot(session.WorkspaceID)
	if err != nil {
		return RuntimeResult{}, err
	}
	runningSession, err := s.markRuntimeRunning(session, now)
	if err != nil {
		return RuntimeResult{}, err
	}

	result, err := s.runtime.Process(RuntimeInput{
		Session:       runningSession,
		Text:          text,
		WorkspaceRoot: workspaceRoot,
		Messages:      runtimeMessages,
		UserActions:   userActions,
		Recovery:      recovery,
		Now:           now,
		Context:       ctx,
	})
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return result, err
}

func (s *Service) markRuntimeRunning(session Session, now time.Time) (Session, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	session.Status = "running"
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return Session{}, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return session, nil
}

func (s *Service) beginRuntime(sessionID string) (context.Context, func(), bool) {
	ctx, cancel := context.WithCancel(context.Background())
	runToken, ok := s.registerRun(sessionID, cancel)
	if !ok {
		cancel()
		return nil, func() {}, false
	}
	return ctx, func() {
		s.unregisterRun(sessionID, runToken)
		cancel()
	}, true
}

func (s *Service) workspaceRoot(workspaceID string) (string, error) {
	if s.workspaceRootResolver == nil {
		return "", nil
	}
	root, ok, err := s.workspaceRootResolver(workspaceID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return strings.TrimSpace(root), nil
}

func (s *Service) runtimeMessages(sessionID string, currentText string) ([]RuntimeMessage, error) {
	messages, err := s.store.ListMessages(sessionID, 0)
	if err != nil {
		return nil, err
	}
	runtimeMessages := make([]RuntimeMessage, 0, len(messages)+1)
	for _, message := range messages {
		runtimeMessages = append(runtimeMessages, RuntimeMessage{
			ID:      message.ID,
			Version: message.Version,
			Role:    message.Role,
			Text:    message.Text,
		})
	}
	if strings.TrimSpace(currentText) != "" {
		runtimeMessages = append(runtimeMessages, RuntimeMessage{
			Role: "user",
			Text: currentText,
		})
	}
	return runtimeMessages, nil
}

func (s *Service) runtimeUserActions(sessionID string) (RuntimeUserActions, error) {
	messageID, err := s.latestAssistantMessageID(sessionID)
	if err != nil {
		return RuntimeUserActions{}, err
	}
	approvals, err := s.store.ListApprovals(sessionID, "")
	if err != nil {
		return RuntimeUserActions{}, err
	}
	interactive, err := s.store.ListInteractive(sessionID, "")
	if err != nil {
		return RuntimeUserActions{}, err
	}
	actions := RuntimeUserActions{}
	for _, approval := range approvals {
		if messageID != "" && approval.MessageID != messageID {
			continue
		}
		if approval.Status == "pending" {
			continue
		}
		actions.Approvals = append(actions.Approvals, RuntimeApprovalAction{
			ID:        approval.ID,
			MessageID: approval.MessageID,
			Kind:      approval.Kind,
			Summary:   approval.Summary,
			Status:    approval.Status,
		})
	}
	for _, prompt := range interactive {
		if messageID != "" && prompt.MessageID != messageID {
			continue
		}
		if prompt.Status == "pending" {
			continue
		}
		actions.Interactive = append(actions.Interactive, RuntimeInteractiveAction{
			ID:        prompt.ID,
			MessageID: prompt.MessageID,
			Question:  prompt.Question,
			Answer:    prompt.Answer,
		})
	}
	return actions, nil
}

func (s *Service) handleRuntimeError(session Session, version int64, now time.Time, err error) error {
	if errors.Is(err, context.Canceled) {
		current, currentOK, getErr := s.store.GetSession(session.ID)
		if getErr != nil {
			return getErr
		}
		if currentOK {
			session = current
		}
		if session.Status != "canceled" {
			session.Status = "canceled"
			session.StatusReason = ""
			session.UpdatedAt = now
			if saveErr := s.store.SaveSession(session); saveErr != nil {
				return saveErr
			}
			s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
		}
		s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": version})
		return err
	}
	session.Status = "failed"
	session.StatusReason = err.Error()
	session.UpdatedAt = now
	if saveErr := s.store.SaveSession(session); saveErr != nil {
		return saveErr
	}
	s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": version})
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return err
}

func (s *Service) appendAssistantRuntimeResult(session Session, result RuntimeResult, version int64, now time.Time) (Message, error) {
	assistantText := strings.TrimSpace(result.AssistantText)
	if assistantText == "" {
		if runtimeHasPendingRequests(result) {
			assistantText = "Waiting for user action."
		} else {
			assistantText = "Request queued for provider processing."
		}
	}
	message := Message{
		ID:        "agent_message_" + randomHex(8),
		SessionID: session.ID,
		Version:   version,
		Role:      "assistant",
		Text:      assistantText,
		CreatedAt: now,
	}
	if err := s.store.AppendMessages(session.ID, []Message{message}); err != nil {
		return Message{}, err
	}
	toolCalls, err := s.saveRuntimeToolCalls(session.ID, message.ID, result.ToolCalls, now)
	if err != nil {
		return Message{}, err
	}
	generatedFiles, err := s.saveRuntimeGeneratedFiles(session.ID, message.ID, result.GeneratedFiles, now)
	if err != nil {
		return Message{}, err
	}
	message.ToolCalls = toolCalls
	message.GeneratedFiles = generatedFiles
	if err := s.saveRuntimeRequests(session.ID, message.ID, result, now); err != nil {
		return Message{}, err
	}
	return message, nil
}

func (s *Service) continueAfterRequestsResolved(session Session, now time.Time) error {
	text, err := s.buildContinuationInput(session.ID)
	if err != nil {
		return err
	}
	result, err := s.processRuntime(session, text, now, RuntimeRecovery{})
	if errors.Is(err, errAgentRuntimeAlreadyRunning) {
		return nil
	}
	if err != nil {
		return s.handleRuntimeError(session, s.store.NextVersion(session.ID)-1, now, err)
	}
	version := s.store.NextVersion(session.ID)
	message, err := s.appendAssistantRuntimeResult(session, result, version, now)
	if err != nil {
		return err
	}
	if runtimeHasPendingRequests(result) {
		session.Status = "waiting"
	} else {
		session.Status = "active"
	}
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return err
	}
	s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": message.Version})
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return nil
}

func (s *Service) buildContinuationInput(sessionID string) (string, error) {
	messageID, err := s.latestAssistantMessageID(sessionID)
	if err != nil {
		return "", err
	}
	approvals, err := s.store.ListApprovals(sessionID, "")
	if err != nil {
		return "", err
	}
	interactive, err := s.store.ListInteractive(sessionID, "")
	if err != nil {
		return "", err
	}
	parts := []string{"Continue after user actions."}
	for _, approval := range approvals {
		if messageID != "" && approval.MessageID != messageID {
			continue
		}
		if approval.Status == "pending" {
			continue
		}
		parts = append(parts, approval.Summary+": "+approval.Status)
	}
	for _, prompt := range interactive {
		if messageID != "" && prompt.MessageID != messageID {
			continue
		}
		if prompt.Status == "pending" {
			continue
		}
		parts = append(parts, prompt.Question+": "+prompt.Answer)
	}
	return strings.Join(parts, "\n"), nil
}

func (s *Service) latestAssistantMessageID(sessionID string) (string, error) {
	messages, err := s.store.ListMessages(sessionID, 0)
	if err != nil {
		return "", err
	}
	var latest Message
	for _, message := range messages {
		if message.Role == "assistant" && message.Version >= latest.Version {
			latest = message
		}
	}
	return latest.ID, nil
}

func (s *Service) ListSessions(workspaceID string) ([]Session, error) {
	return s.store.ListSessions(workspaceID)
}

func (s *Service) SetPinned(sessionID string, pinned bool, now time.Time) (Session, error) {
	session, ok, err := s.store.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("agent session was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	session.Pinned = pinned
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return Session{}, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return session, nil
}

func (s *Service) Hide(sessionID string, now time.Time) (Session, error) {
	return s.setSessionStatus(sessionID, "hidden", now)
}

func (s *Service) Delete(sessionID string, now time.Time) (Session, error) {
	return s.setSessionStatus(sessionID, "deleted", now)
}

func (s *Service) ListMessages(sessionID string, afterVersion int64) ([]Message, error) {
	messages, err := s.store.ListMessages(sessionID, afterVersion)
	if err != nil {
		return nil, err
	}
	toolCalls, err := s.store.ListToolCalls(sessionID)
	if err != nil {
		return nil, err
	}
	generatedFiles, err := s.store.ListGeneratedFiles(sessionID)
	if err != nil {
		return nil, err
	}
	return attachActivities(messages, toolCalls, generatedFiles), nil
}

func (s *Service) saveRuntimeToolCalls(sessionID string, messageID string, calls []RuntimeToolCall, now time.Time) ([]ToolCall, error) {
	saved := make([]ToolCall, 0, len(calls))
	for _, runtimeCall := range calls {
		if strings.TrimSpace(runtimeCall.Name) == "" || strings.TrimSpace(runtimeCall.Status) == "" {
			continue
		}
		call := ToolCall{
			ID:         "tool_call_" + randomHex(8),
			SessionID:  sessionID,
			MessageID:  messageID,
			Name:       strings.TrimSpace(runtimeCall.Name),
			Status:     strings.TrimSpace(runtimeCall.Status),
			Summary:    strings.TrimSpace(runtimeCall.Summary),
			TerminalID: strings.TrimSpace(runtimeCall.TerminalID),
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.store.SaveToolCall(call); err != nil {
			return nil, err
		}
		saved = append(saved, call)
	}
	return saved, nil
}

func (s *Service) saveRuntimeGeneratedFiles(sessionID string, messageID string, files []RuntimeGeneratedFile, now time.Time) ([]GeneratedFile, error) {
	saved := make([]GeneratedFile, 0, len(files))
	for _, runtimeFile := range files {
		if strings.TrimSpace(runtimeFile.Path) == "" || strings.TrimSpace(runtimeFile.Change) == "" {
			continue
		}
		file := GeneratedFile{
			ID:        "generated_file_" + randomHex(8),
			SessionID: sessionID,
			MessageID: messageID,
			Path:      strings.TrimSpace(runtimeFile.Path),
			Change:    strings.TrimSpace(runtimeFile.Change),
			Summary:   strings.TrimSpace(runtimeFile.Summary),
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.store.SaveGeneratedFile(file); err != nil {
			return nil, err
		}
		saved = append(saved, file)
	}
	return saved, nil
}

func (s *Service) saveRuntimeRequests(sessionID string, messageID string, result RuntimeResult, now time.Time) error {
	for _, runtimeApproval := range result.ApprovalRequests {
		if strings.TrimSpace(runtimeApproval.Kind) == "" || strings.TrimSpace(runtimeApproval.Summary) == "" {
			continue
		}
		if _, err := s.CreateApproval(CreateApprovalInput{
			SessionID: sessionID,
			MessageID: messageID,
			Kind:      runtimeApproval.Kind,
			Summary:   runtimeApproval.Summary,
			Now:       now,
		}); err != nil {
			return err
		}
	}
	for _, runtimePrompt := range result.InteractiveRequests {
		if strings.TrimSpace(runtimePrompt.Question) == "" {
			continue
		}
		if _, err := s.CreateInteractive(CreateInteractiveInput{
			SessionID: sessionID,
			MessageID: messageID,
			Question:  runtimePrompt.Question,
			Choices:   runtimePrompt.Choices,
			Now:       now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func runtimeHasPendingRequests(result RuntimeResult) bool {
	for _, approval := range result.ApprovalRequests {
		if strings.TrimSpace(approval.Kind) != "" && strings.TrimSpace(approval.Summary) != "" {
			return true
		}
	}
	for _, prompt := range result.InteractiveRequests {
		if strings.TrimSpace(prompt.Question) != "" {
			return true
		}
	}
	return false
}

func (s *Service) RecordToolCall(input RecordToolCallInput) (ToolCall, error) {
	if strings.TrimSpace(input.SessionID) == "" {
		return ToolCall{}, errors.New("session id is required")
	}
	if strings.TrimSpace(input.MessageID) == "" {
		return ToolCall{}, errors.New("message id is required")
	}
	if strings.TrimSpace(input.Name) == "" {
		return ToolCall{}, errors.New("tool call name is required")
	}
	if strings.TrimSpace(input.Status) == "" {
		return ToolCall{}, errors.New("tool call status is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	call := ToolCall{
		ID:         "tool_call_" + randomHex(8),
		SessionID:  strings.TrimSpace(input.SessionID),
		MessageID:  strings.TrimSpace(input.MessageID),
		Name:       strings.TrimSpace(input.Name),
		Status:     strings.TrimSpace(input.Status),
		Summary:    strings.TrimSpace(input.Summary),
		TerminalID: strings.TrimSpace(input.TerminalID),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.store.SaveToolCall(call); err != nil {
		return ToolCall{}, err
	}
	if session, ok, _ := s.store.GetSession(call.SessionID); ok {
		touched, err := s.store.TouchMessage(call.SessionID, call.MessageID, now)
		if err != nil {
			return ToolCall{}, err
		}
		s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "messageId": call.MessageID, "version": touched.Version})
	}
	return call, nil
}

func (s *Service) RecordGeneratedFile(input RecordGeneratedFileInput) (GeneratedFile, error) {
	if strings.TrimSpace(input.SessionID) == "" {
		return GeneratedFile{}, errors.New("session id is required")
	}
	if strings.TrimSpace(input.MessageID) == "" {
		return GeneratedFile{}, errors.New("message id is required")
	}
	if strings.TrimSpace(input.Path) == "" {
		return GeneratedFile{}, errors.New("generated file path is required")
	}
	if strings.TrimSpace(input.Change) == "" {
		return GeneratedFile{}, errors.New("generated file change is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	file := GeneratedFile{
		ID:        "generated_file_" + randomHex(8),
		SessionID: strings.TrimSpace(input.SessionID),
		MessageID: strings.TrimSpace(input.MessageID),
		Path:      strings.TrimSpace(input.Path),
		Change:    strings.TrimSpace(input.Change),
		Summary:   strings.TrimSpace(input.Summary),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.SaveGeneratedFile(file); err != nil {
		return GeneratedFile{}, err
	}
	if session, ok, _ := s.store.GetSession(file.SessionID); ok {
		touched, err := s.store.TouchMessage(file.SessionID, file.MessageID, now)
		if err != nil {
			return GeneratedFile{}, err
		}
		s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "messageId": file.MessageID, "version": touched.Version})
	}
	return file, nil
}

func (s *Service) Cancel(sessionID string, now time.Time) (Session, error) {
	session, ok, err := s.store.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("agent session was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := s.cancelPendingRequests(session.ID, session.WorkspaceID, now); err != nil {
		return Session{}, err
	}
	session.Status = "canceled"
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return Session{}, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	s.cancelRunning(session.ID)
	return session, nil
}

func (s *Service) Resume(sessionID string, now time.Time) (Session, error) {
	session, ok, err := s.store.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("agent session was not found")
	}
	if session.Status == "active" {
		return session, nil
	}
	if session.Status == "running" {
		return session, nil
	}
	if session.Status != "canceled" && session.Status != "failed" && session.Status != "waiting" {
		return Session{}, errors.New("agent session cannot be resumed")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if session.Status == "waiting" {
		pending, err := s.ListPendingRequests(session.ID)
		if err != nil {
			return Session{}, err
		}
		if len(pending.Approvals) > 0 || len(pending.Interactive) > 0 {
			return session, nil
		}
		if err := s.continueAfterRequestsResolved(session, now); err != nil {
			return Session{}, err
		}
		resumed, ok, err := s.store.GetSession(session.ID)
		if err != nil {
			return Session{}, err
		}
		if !ok {
			return Session{}, errors.New("agent session was not found")
		}
		return resumed, nil
	}
	if err := s.recoverSession(session, now); err != nil {
		return Session{}, err
	}
	resumed, ok, err := s.store.GetSession(session.ID)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("agent session was not found")
	}
	return resumed, nil
}

func (s *Service) recoverSession(session Session, now time.Time) error {
	recovery := RuntimeRecovery{Kind: session.Status, Reason: session.StatusReason}
	text := "Resume after " + session.Status + " session"
	if strings.TrimSpace(session.StatusReason) != "" {
		text += ": " + strings.TrimSpace(session.StatusReason)
	}
	result, err := s.processRuntime(session, text, now, recovery)
	if errors.Is(err, errAgentRuntimeAlreadyRunning) {
		return nil
	}
	if err != nil {
		return s.handleRuntimeError(session, s.store.NextVersion(session.ID)-1, now, err)
	}
	version := s.store.NextVersion(session.ID)
	message, err := s.appendAssistantRuntimeResult(session, result, version, now)
	if err != nil {
		return err
	}
	if runtimeHasPendingRequests(result) {
		session.Status = "waiting"
	} else {
		session.Status = "active"
	}
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return err
	}
	s.publish("agent.message.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "version": message.Version})
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return nil
}

func (s *Service) setSessionStatus(sessionID string, status string, now time.Time) (Session, error) {
	session, ok, err := s.store.GetSession(sessionID)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, errors.New("agent session was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	session.Status = status
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return Session{}, err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return session, nil
}

func (s *Service) CreateApproval(input CreateApprovalInput) (Approval, error) {
	session, ok, err := s.store.GetSession(input.SessionID)
	if err != nil {
		return Approval{}, err
	}
	if !ok {
		return Approval{}, errors.New("agent session was not found")
	}
	if !sessionAcceptsRequests(session) {
		return Approval{}, errors.New("agent session cannot accept requests")
	}
	if strings.TrimSpace(input.Kind) == "" {
		return Approval{}, errors.New("approval kind is required")
	}
	if strings.TrimSpace(input.Summary) == "" {
		return Approval{}, errors.New("approval summary is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	approval := Approval{
		ID:        "approval_" + randomHex(8),
		SessionID: session.ID,
		MessageID: strings.TrimSpace(input.MessageID),
		Kind:      strings.TrimSpace(input.Kind),
		Summary:   strings.TrimSpace(input.Summary),
		Status:    "pending",
		CreatedAt: now,
	}
	if err := s.store.SaveApproval(approval); err != nil {
		return Approval{}, err
	}
	if err := s.markSessionWaitingForRequest(session, now); err != nil {
		return Approval{}, err
	}
	s.publish("agent.request.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "requestId": approval.ID})
	return approval, nil
}

func (s *Service) ResolveApproval(id string, status string, now time.Time) (Approval, error) {
	approval, ok, err := s.store.GetApproval(id)
	if err != nil {
		return Approval{}, err
	}
	if !ok {
		return Approval{}, errors.New("approval was not found")
	}
	if approval.Status != "pending" {
		return Approval{}, errors.New("approval has already been resolved")
	}
	if status != "approved" && status != "denied" {
		return Approval{}, errors.New("approval status must be approved or denied")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	approval.Status = status
	approval.ResolvedAt = &now
	if err := s.store.SaveApproval(approval); err != nil {
		return Approval{}, err
	}
	if session, ok, _ := s.store.GetSession(approval.SessionID); ok {
		s.publish("agent.request.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "requestId": approval.ID})
		if approval.Status == "denied" {
			if err := s.cancelSessionAfterDeniedApproval(session, now); err != nil {
				return Approval{}, err
			}
			return approval, nil
		}
		if err := s.activateSessionWhenRequestsResolved(session, now); err != nil {
			return Approval{}, err
		}
	}
	return approval, nil
}

func (s *Service) CreateInteractive(input CreateInteractiveInput) (InteractivePrompt, error) {
	session, ok, err := s.store.GetSession(input.SessionID)
	if err != nil {
		return InteractivePrompt{}, err
	}
	if !ok {
		return InteractivePrompt{}, errors.New("agent session was not found")
	}
	if !sessionAcceptsRequests(session) {
		return InteractivePrompt{}, errors.New("agent session cannot accept requests")
	}
	if strings.TrimSpace(input.Question) == "" {
		return InteractivePrompt{}, errors.New("interactive question is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	prompt := InteractivePrompt{
		ID:        "interactive_" + randomHex(8),
		SessionID: session.ID,
		MessageID: strings.TrimSpace(input.MessageID),
		Question:  strings.TrimSpace(input.Question),
		Choices:   append([]string(nil), input.Choices...),
		Status:    "pending",
		CreatedAt: now,
	}
	if err := s.store.SaveInteractive(prompt); err != nil {
		return InteractivePrompt{}, err
	}
	if err := s.markSessionWaitingForRequest(session, now); err != nil {
		return InteractivePrompt{}, err
	}
	s.publish("agent.request.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "requestId": prompt.ID})
	return prompt, nil
}

func (s *Service) AnswerInteractive(id string, answer string, now time.Time) (InteractivePrompt, error) {
	prompt, ok, err := s.store.GetInteractive(id)
	if err != nil {
		return InteractivePrompt{}, err
	}
	if !ok {
		return InteractivePrompt{}, errors.New("interactive prompt was not found")
	}
	if prompt.Status != "pending" {
		return InteractivePrompt{}, errors.New("interactive prompt has already been answered")
	}
	if strings.TrimSpace(answer) == "" {
		return InteractivePrompt{}, errors.New("interactive answer is required")
	}
	normalizedAnswer := strings.TrimSpace(answer)
	if len(prompt.Choices) > 0 {
		matchedAnswer := ""
		for _, choice := range prompt.Choices {
			if strings.TrimSpace(choice) == normalizedAnswer {
				matchedAnswer = strings.TrimSpace(choice)
				break
			}
		}
		if matchedAnswer == "" {
			return InteractivePrompt{}, errors.New("interactive answer must match one of the choices")
		}
		normalizedAnswer = matchedAnswer
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	prompt.Status = "answered"
	prompt.Answer = normalizedAnswer
	prompt.AnsweredAt = &now
	if err := s.store.SaveInteractive(prompt); err != nil {
		return InteractivePrompt{}, err
	}
	if session, ok, _ := s.store.GetSession(prompt.SessionID); ok {
		s.publish("agent.request.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID, "requestId": prompt.ID})
		if err := s.activateSessionWhenRequestsResolved(session, now); err != nil {
			return InteractivePrompt{}, err
		}
	}
	return prompt, nil
}

func (s *Service) ListPendingRequests(sessionID string) (PendingRequests, error) {
	approvals, err := s.store.ListApprovals(sessionID, "pending")
	if err != nil {
		return PendingRequests{}, err
	}
	interactive, err := s.store.ListInteractive(sessionID, "pending")
	if err != nil {
		return PendingRequests{}, err
	}
	return PendingRequests{Approvals: approvals, Interactive: interactive}, nil
}

func (s *Service) cancelPendingRequests(sessionID string, workspaceID string, now time.Time) error {
	approvals, err := s.store.ListApprovals(sessionID, "pending")
	if err != nil {
		return err
	}
	for _, approval := range approvals {
		approval.Status = "canceled"
		approval.ResolvedAt = &now
		if err := s.store.SaveApproval(approval); err != nil {
			return err
		}
		s.publish("agent.request.changed", workspaceID, map[string]any{"sessionId": sessionID, "requestId": approval.ID})
	}
	prompts, err := s.store.ListInteractive(sessionID, "pending")
	if err != nil {
		return err
	}
	for _, prompt := range prompts {
		prompt.Status = "canceled"
		prompt.AnsweredAt = &now
		if err := s.store.SaveInteractive(prompt); err != nil {
			return err
		}
		s.publish("agent.request.changed", workspaceID, map[string]any{"sessionId": sessionID, "requestId": prompt.ID})
	}
	return nil
}

func sessionAcceptsRequests(session Session) bool {
	return session.Status == "active" || session.Status == "running" || session.Status == "waiting"
}

func (s *Service) markSessionWaitingForRequest(session Session, now time.Time) error {
	if session.Status == "waiting" {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	session.Status = "waiting"
	session.StatusReason = ""
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return nil
}

func (s *Service) cancelSessionAfterDeniedApproval(session Session, now time.Time) error {
	if err := s.cancelPendingRequests(session.ID, session.WorkspaceID, now); err != nil {
		return err
	}
	session.Status = "canceled"
	session.StatusReason = "approval denied"
	session.UpdatedAt = now
	if err := s.store.SaveSession(session); err != nil {
		return err
	}
	s.publish("agent.session.changed", session.WorkspaceID, map[string]any{"sessionId": session.ID})
	return nil
}

func (s *Service) activateSessionWhenRequestsResolved(session Session, now time.Time) error {
	if session.Status != "waiting" {
		return nil
	}
	pending, err := s.ListPendingRequests(session.ID)
	if err != nil {
		return err
	}
	if len(pending.Approvals) > 0 || len(pending.Interactive) > 0 {
		return nil
	}
	return s.continueAfterRequestsResolved(session, now)
}

func attachActivities(messages []Message, toolCalls []ToolCall, generatedFiles []GeneratedFile) []Message {
	attached := make([]Message, len(messages))
	copy(attached, messages)
	byMessage := map[string]int{}
	for index, message := range attached {
		byMessage[message.ID] = index
	}
	for _, call := range toolCalls {
		if index, ok := byMessage[call.MessageID]; ok {
			attached[index].ToolCalls = append(attached[index].ToolCalls, call)
		}
	}
	for _, file := range generatedFiles {
		if index, ok := byMessage[file.MessageID]; ok {
			attached[index].GeneratedFiles = append(attached[index].GeneratedFiles, file)
		}
	}
	return attached
}

func (s *Service) publish(topic string, workspaceID string, payload map[string]any) {
	s.hub.Publish(events.Envelope{
		SchemaVersion: "mavry.event.v1",
		Topic:         topic,
		EventID:       "event_" + randomHex(8),
		WorkspaceID:   workspaceID,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	})
}

type MemoryStore struct {
	mu             sync.Mutex
	approvals      map[string]Approval
	generatedFiles map[string]GeneratedFile
	interactive    map[string]InteractivePrompt
	sessions       map[string]Session
	messages       map[string][]Message
	toolCalls      map[string]ToolCall
}

type activeRun struct {
	token  string
	cancel context.CancelFunc
}

func (s *Service) registerRun(sessionID string, cancel context.CancelFunc) (string, bool) {
	token := "agent_run_" + randomHex(8)
	s.runsMu.Lock()
	defer s.runsMu.Unlock()

	if _, ok := s.running[sessionID]; ok {
		return "", false
	}
	s.running[sessionID] = activeRun{token: token, cancel: cancel}
	return token, true
}

func (s *Service) unregisterRun(sessionID string, token string) {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()

	run, ok := s.running[sessionID]
	if ok && run.token == token {
		delete(s.running, sessionID)
	}
}

func (s *Service) cancelRunning(sessionID string) {
	s.runsMu.Lock()
	run, ok := s.running[sessionID]
	s.runsMu.Unlock()
	if ok {
		run.cancel()
	}
}

func (s *Service) isRunning(sessionID string) bool {
	s.runsMu.Lock()
	defer s.runsMu.Unlock()
	_, ok := s.running[sessionID]
	return ok
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		approvals:      map[string]Approval{},
		generatedFiles: map[string]GeneratedFile{},
		interactive:    map[string]InteractivePrompt{},
		sessions:       map[string]Session{},
		messages:       map[string][]Message{},
		toolCalls:      map[string]ToolCall{},
	}
}

func (s *MemoryStore) SaveSession(session Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sessions[session.ID] = session
	return nil
}

func (s *MemoryStore) GetSession(id string) (Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[id]
	return session, ok, nil
}

func (s *MemoryStore) ListSessions(workspaceID string) ([]Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var sessions []Session
	for _, session := range s.sessions {
		if session.Status == "deleted" {
			continue
		}
		if workspaceID == "" || session.WorkspaceID == workspaceID {
			sessions = append(sessions, session)
		}
	}
	return sessions, nil
}

func (s *MemoryStore) AppendMessages(sessionID string, messages []Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.messages[sessionID] = append(s.messages[sessionID], messages...)
	return nil
}

func (s *MemoryStore) ListMessages(sessionID string, afterVersion int64) ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var messages []Message
	for _, message := range s.messages[sessionID] {
		if message.Version > afterVersion {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

func (s *MemoryStore) NextVersion(sessionID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.nextVersionLocked(sessionID)
}

func (s *MemoryStore) nextVersionLocked(sessionID string) int64 {
	var maxVersion int64
	for _, message := range s.messages[sessionID] {
		if message.Version > maxVersion {
			maxVersion = message.Version
		}
	}
	return maxVersion + 1
}

func (s *MemoryStore) TouchMessage(sessionID string, messageID string, now time.Time) (Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	nextVersion := s.nextVersionLocked(sessionID)
	for index, message := range s.messages[sessionID] {
		if message.ID != messageID {
			continue
		}
		message.Version = nextVersion
		s.messages[sessionID][index] = message
		return message, nil
	}
	return Message{}, errors.New("agent message was not found")
}

func (s *MemoryStore) SaveToolCall(call ToolCall) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.toolCalls[call.ID] = call
	return nil
}

func (s *MemoryStore) ListToolCalls(sessionID string) ([]ToolCall, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var calls []ToolCall
	for _, call := range s.toolCalls {
		if call.SessionID == sessionID {
			calls = append(calls, call)
		}
	}
	return calls, nil
}

func (s *MemoryStore) SaveGeneratedFile(file GeneratedFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.generatedFiles[file.ID] = file
	return nil
}

func (s *MemoryStore) ListGeneratedFiles(sessionID string) ([]GeneratedFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var files []GeneratedFile
	for _, file := range s.generatedFiles {
		if file.SessionID == sessionID {
			files = append(files, file)
		}
	}
	return files, nil
}

func (s *MemoryStore) SaveApproval(approval Approval) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.approvals[approval.ID] = approval
	return nil
}

func (s *MemoryStore) GetApproval(id string) (Approval, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	approval, ok := s.approvals[id]
	return approval, ok, nil
}

func (s *MemoryStore) ListApprovals(sessionID string, status string) ([]Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var approvals []Approval
	for _, approval := range s.approvals {
		if approval.SessionID != sessionID {
			continue
		}
		if status != "" && approval.Status != status {
			continue
		}
		approvals = append(approvals, approval)
	}
	return approvals, nil
}

func (s *MemoryStore) SaveInteractive(prompt InteractivePrompt) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.interactive[prompt.ID] = cloneInteractive(prompt)
	return nil
}

func (s *MemoryStore) GetInteractive(id string) (InteractivePrompt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prompt, ok := s.interactive[id]
	if !ok {
		return InteractivePrompt{}, false, nil
	}
	return cloneInteractive(prompt), true, nil
}

func (s *MemoryStore) ListInteractive(sessionID string, status string) ([]InteractivePrompt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var prompts []InteractivePrompt
	for _, prompt := range s.interactive {
		if prompt.SessionID != sessionID {
			continue
		}
		if status != "" && prompt.Status != status {
			continue
		}
		prompts = append(prompts, cloneInteractive(prompt))
	}
	return prompts, nil
}

func cloneInteractive(prompt InteractivePrompt) InteractivePrompt {
	prompt.Choices = append([]string(nil), prompt.Choices...)
	return prompt
}

type queuedRuntime struct{}

func (queuedRuntime) Process(RuntimeInput) (RuntimeResult, error) {
	return RuntimeResult{AssistantText: "Request queued for provider processing."}, nil
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
