package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type defaultRuntime struct {
	fallback Runtime
	lookup   CommandLookup
	timeout  time.Duration
}

func newDefaultRuntime() Runtime {
	return newDefaultRuntimeWithLookup(lookPath, 30*time.Second)
}

func isDefaultRuntime(runtime Runtime) bool {
	if _, ok := runtime.(defaultRuntime); ok {
		return true
	}
	if _, ok := runtime.(*defaultRuntime); ok {
		return true
	}
	return false
}

func newDefaultRuntimeWithLookup(lookup CommandLookup, timeout time.Duration) Runtime {
	if lookup == nil {
		lookup = lookPath
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return defaultRuntime{fallback: queuedRuntime{}, lookup: lookup, timeout: timeout}
}

func (r defaultRuntime) Process(input RuntimeInput) (RuntimeResult, error) {
	if input.Session.Provider == "generic" && input.Session.Target == "shell" {
		if command, ok := explicitShellCommand(input.Text); ok {
			return runShellCommand(input.Context, command, input.WorkspaceRoot, r.timeout)
		}
	}
	if command, ok := providerCommandName(input.Session.Provider, input.Session.Target); ok {
		if commandPath, found := r.lookup(command); found {
			return runProviderCommand(input.Context, commandPath, input, r.timeout)
		}
	}
	return r.fallback.Process(input)
}

func providerCommandName(provider string, target string) (string, bool) {
	if target != "local" {
		return "", false
	}
	switch provider {
	case "codex", "claude":
		return provider, true
	default:
		return "", false
	}
}

func runProviderCommand(parent context.Context, commandPath string, input RuntimeInput, timeout time.Duration) (RuntimeResult, error) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	contextPath, cleanup, err := writeProviderContextFile(input)
	if err != nil {
		return RuntimeResult{}, err
	}
	defer cleanup()

	cmd := exec.CommandContext(ctx, commandPath)
	if strings.TrimSpace(input.WorkspaceRoot) != "" {
		cmd.Dir = input.WorkspaceRoot
	}
	cmd.Stdin = strings.NewReader(input.Text)
	cmd.Env = providerCommandEnv(os.Environ(), input, contextPath)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err = cmd.Run()
	text := strings.TrimSpace(output.String())
	toolName := input.Session.Provider + "." + input.Session.Target
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return RuntimeResult{}, context.Canceled
		}
		return RuntimeResult{}, errors.New("provider command timed out")
	}
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return RuntimeResult{
			AssistantText: text,
			ToolCalls: []RuntimeToolCall{
				{Name: toolName, Status: "failed", Summary: "Provider command failed"},
			},
		}, nil
	}
	if text == "" {
		text = "Provider command completed."
	}
	if result, ok := decodeProviderResult(text); ok {
		return result, nil
	}
	return RuntimeResult{
		AssistantText: text,
		ToolCalls: []RuntimeToolCall{
			{Name: toolName, Status: "completed", Summary: "Provider command completed"},
		},
	}, nil
}

func decodeProviderResult(text string) (RuntimeResult, bool) {
	trimmed := strings.TrimSpace(text)
	if result, ok := decodeProviderResultObject(trimmed); ok {
		return result, true
	}
	aggregated := RuntimeResult{}
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if result, ok := decodeProviderResultObject(line); ok {
			return result, true
		}
		if event, ok := decodeProviderEventObject(line); ok {
			aggregated = mergeProviderEvent(aggregated, event)
		}
	}
	if runtimeResultHasContent(aggregated) {
		return aggregated, true
	}
	return RuntimeResult{}, false
}

func decodeProviderResultObject(text string) (RuntimeResult, bool) {
	if !strings.HasPrefix(text, "{") || !strings.HasSuffix(text, "}") {
		return RuntimeResult{}, false
	}
	var result RuntimeResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return RuntimeResult{}, false
	}
	if runtimeResultHasContent(result) {
		return result, true
	}
	var envelope providerResultEnvelope
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		return RuntimeResult{}, false
	}
	if envelope.Type != "mavry.agent.result" || len(envelope.Payload) == 0 {
		return RuntimeResult{}, false
	}
	var payload RuntimeResult
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return RuntimeResult{}, false
	}
	if !runtimeResultHasContent(payload) {
		return RuntimeResult{}, false
	}
	return payload, true
}

type providerResultEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func runtimeResultHasContent(result RuntimeResult) bool {
	return result.AssistantText != "" ||
		len(result.ToolCalls) > 0 ||
		len(result.GeneratedFiles) > 0 ||
		len(result.ApprovalRequests) > 0 ||
		len(result.InteractiveRequests) > 0
}

type providerEventEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func decodeProviderEventObject(text string) (providerEventEnvelope, bool) {
	if !strings.HasPrefix(text, "{") || !strings.HasSuffix(text, "}") {
		return providerEventEnvelope{}, false
	}
	var event providerEventEnvelope
	if err := json.Unmarshal([]byte(text), &event); err != nil {
		return providerEventEnvelope{}, false
	}
	if len(event.Payload) == 0 {
		return providerEventEnvelope{}, false
	}
	switch event.Type {
	case "mavry.agent.message", "mavry.agent.tool", "mavry.agent.file", "mavry.agent.approval", "mavry.agent.interactive":
		return event, true
	default:
		return providerEventEnvelope{}, false
	}
}

func mergeProviderEvent(result RuntimeResult, event providerEventEnvelope) RuntimeResult {
	switch event.Type {
	case "mavry.agent.message":
		var message struct {
			AssistantText string `json:"assistantText"`
		}
		if err := json.Unmarshal(event.Payload, &message); err == nil && strings.TrimSpace(message.AssistantText) != "" {
			if strings.TrimSpace(result.AssistantText) == "" {
				result.AssistantText = strings.TrimSpace(message.AssistantText)
			} else {
				result.AssistantText += "\n" + strings.TrimSpace(message.AssistantText)
			}
		}
	case "mavry.agent.tool":
		var call RuntimeToolCall
		if err := json.Unmarshal(event.Payload, &call); err == nil && call.Name != "" && call.Status != "" {
			result.ToolCalls = append(result.ToolCalls, call)
		}
	case "mavry.agent.file":
		var file RuntimeGeneratedFile
		if err := json.Unmarshal(event.Payload, &file); err == nil && file.Path != "" && file.Change != "" {
			result.GeneratedFiles = append(result.GeneratedFiles, file)
		}
	case "mavry.agent.approval":
		var approval RuntimeApprovalRequest
		if err := json.Unmarshal(event.Payload, &approval); err == nil && approval.Kind != "" && approval.Summary != "" {
			result.ApprovalRequests = append(result.ApprovalRequests, approval)
		}
	case "mavry.agent.interactive":
		var prompt RuntimeInteractiveRequest
		if err := json.Unmarshal(event.Payload, &prompt); err == nil && prompt.Question != "" {
			result.InteractiveRequests = append(result.InteractiveRequests, prompt)
		}
	}
	return result
}

type providerCommandContext struct {
	Session       providerCommandSession     `json:"session"`
	WorkspaceRoot string                     `json:"workspaceRoot,omitempty"`
	Input         providerCommandInput       `json:"input"`
	Messages      []providerCommandMessage   `json:"messages"`
	UserActions   providerCommandUserActions `json:"userActions"`
	Recovery      providerCommandRecovery    `json:"recovery"`
	Now           string                     `json:"now"`
}

type providerCommandSession struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Provider    string `json:"provider"`
	Target      string `json:"target"`
}

type providerCommandInput struct {
	Text string `json:"text"`
}

type providerCommandRecovery struct {
	Kind   string `json:"kind,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type providerCommandMessage struct {
	ID      string `json:"id,omitempty"`
	Version int64  `json:"version,omitempty"`
	Role    string `json:"role"`
	Text    string `json:"text"`
}

type providerCommandUserActions struct {
	Approvals   []providerCommandApprovalAction    `json:"approvals"`
	Interactive []providerCommandInteractiveAction `json:"interactive"`
}

type providerCommandApprovalAction struct {
	ID        string `json:"id"`
	MessageID string `json:"messageId,omitempty"`
	Kind      string `json:"kind"`
	Summary   string `json:"summary"`
	Status    string `json:"status"`
}

type providerCommandInteractiveAction struct {
	ID        string `json:"id"`
	MessageID string `json:"messageId,omitempty"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
}

func writeProviderContextFile(input RuntimeInput) (string, func(), error) {
	file, err := os.CreateTemp("", "mavry-agent-context-*.json")
	if err != nil {
		return "", func() {}, err
	}
	path := file.Name()
	cleanup := func() {
		_ = os.Remove(path)
	}
	payload := providerCommandContext{
		Session: providerCommandSession{
			ID:          input.Session.ID,
			WorkspaceID: input.Session.WorkspaceID,
			Provider:    input.Session.Provider,
			Target:      input.Session.Target,
		},
		WorkspaceRoot: strings.TrimSpace(input.WorkspaceRoot),
		Input:         providerCommandInput{Text: input.Text},
		Messages:      providerMessages(input.Messages),
		UserActions:   providerUserActions(input.UserActions),
		Recovery: providerCommandRecovery{
			Kind:   input.Recovery.Kind,
			Reason: input.Recovery.Reason,
		},
		Now: providerNowValue(input.Now),
	}
	if err := json.NewEncoder(file).Encode(payload); err != nil {
		_ = file.Close()
		cleanup()
		return "", func() {}, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}

func providerMessages(messages []RuntimeMessage) []providerCommandMessage {
	projected := make([]providerCommandMessage, 0, len(messages))
	for _, message := range messages {
		projected = append(projected, providerCommandMessage{
			ID:      message.ID,
			Version: message.Version,
			Role:    message.Role,
			Text:    message.Text,
		})
	}
	return projected
}

func providerUserActions(actions RuntimeUserActions) providerCommandUserActions {
	projected := providerCommandUserActions{
		Approvals:   make([]providerCommandApprovalAction, 0, len(actions.Approvals)),
		Interactive: make([]providerCommandInteractiveAction, 0, len(actions.Interactive)),
	}
	for _, approval := range actions.Approvals {
		projected.Approvals = append(projected.Approvals, providerCommandApprovalAction{
			ID:        approval.ID,
			MessageID: approval.MessageID,
			Kind:      approval.Kind,
			Summary:   approval.Summary,
			Status:    approval.Status,
		})
	}
	for _, prompt := range actions.Interactive {
		projected.Interactive = append(projected.Interactive, providerCommandInteractiveAction{
			ID:        prompt.ID,
			MessageID: prompt.MessageID,
			Question:  prompt.Question,
			Answer:    prompt.Answer,
		})
	}
	return projected
}

func providerCommandEnv(base []string, input RuntimeInput, contextPath string) []string {
	now := input.Now
	env := append([]string{}, base...)
	env = append(env,
		"MAVRY_AGENT_SESSION_ID="+input.Session.ID,
		"MAVRY_WORKSPACE_ID="+input.Session.WorkspaceID,
		"MAVRY_WORKSPACE_ROOT="+strings.TrimSpace(input.WorkspaceRoot),
		"MAVRY_AGENT_PROVIDER="+input.Session.Provider,
		"MAVRY_AGENT_TARGET="+input.Session.Target,
		"MAVRY_AGENT_NOW="+providerNowValue(now),
		"MAVRY_AGENT_CONTEXT_FILE="+contextPath,
	)
	return env
}

func providerNowValue(now time.Time) string {
	if now.IsZero() {
		return ""
	}
	return now.UTC().Format(time.RFC3339)
}

func explicitShellCommand(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if command, ok := strings.CutPrefix(trimmed, "shell:"); ok {
		command = strings.TrimSpace(command)
		return command, command != ""
	}
	if command, ok := strings.CutPrefix(trimmed, "$"); ok {
		command = strings.TrimSpace(command)
		return command, command != ""
	}
	return "", false
}

func runShellCommand(parent context.Context, command string, cwd string, timeout time.Duration) (RuntimeResult, error) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	output, err := shellCommand(ctx, command, cwd).CombinedOutput()
	text := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return RuntimeResult{}, context.Canceled
		}
		return RuntimeResult{}, errors.New("shell command timed out")
	}
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return RuntimeResult{
			AssistantText: text,
			ToolCalls: []RuntimeToolCall{
				{Name: "shell", Status: "failed", Summary: "Shell command failed"},
			},
		}, nil
	}
	if text == "" {
		text = "Shell command completed."
	}
	return RuntimeResult{
		AssistantText: text,
		ToolCalls: []RuntimeToolCall{
			{Name: "shell", Status: "completed", Summary: "Shell command completed"},
		},
	}, nil
}

func shellCommand(ctx context.Context, command string, cwd string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		if path, err := exec.LookPath("pwsh"); err == nil {
			cmd = exec.CommandContext(ctx, path, "-NoProfile", "-Command", command)
		} else {
			cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", command)
		}
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	if strings.TrimSpace(cwd) != "" {
		cmd.Dir = strings.TrimSpace(cwd)
	}
	return cmd
}
