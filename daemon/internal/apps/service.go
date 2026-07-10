package apps

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const manifestFile = "mavry.app.json"

type Manifest struct {
	SchemaVersion string          `json:"schemaVersion"`
	AppID         string          `json:"appId"`
	Version       string          `json:"version"`
	Name          string          `json:"name"`
	Description   string          `json:"description,omitempty"`
	Permissions   []string        `json:"permissions,omitempty"`
	Runtime       RuntimeManifest `json:"runtime"`
}

type RuntimeManifest struct {
	Kind            string `json:"kind"`
	Bootstrap       string `json:"bootstrap"`
	HealthcheckPath string `json:"healthcheckPath,omitempty"`
	URLFile         string `json:"urlFile,omitempty"`
}

type LogPaths struct {
	StdoutPath string `json:"stdoutPath"`
	StderrPath string `json:"stderrPath"`
}

type AppLogs struct {
	AppID      string `json:"appId"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	StdoutPath string `json:"stdoutPath"`
	StderrPath string `json:"stderrPath"`
}

type Installation struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	PackageDir  string    `json:"packageDir"`
	Manifest    Manifest  `json:"manifest"`
	DataDir     string    `json:"dataDir"`
	LogDir      string    `json:"logDir"`
	RunDir      string    `json:"runDir"`
	Logs        LogPaths  `json:"logs"`
	RuntimeURL  string    `json:"runtimeUrl,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type InstallInput struct {
	WorkspaceID string
	PackageDir  string
	Now         time.Time
}

type ProbeInput struct {
	WorkspaceID string
	PackageDir  string
	Now         time.Time
}

type Store interface {
	Save(installation Installation) error
	Get(id string) (Installation, bool, error)
	List(workspaceID string) ([]Installation, error)
	Delete(id string) error
}

type Config struct {
	Store    Store
	AppRoot  string
	OnChange ChangeHandler
}

type ChangeHandler func(Installation)

type Service struct {
	store     Store
	appRoot   string
	processMu sync.Mutex
	processes map[string]*exec.Cmd
	changeMu  sync.RWMutex
	onChange  ChangeHandler
}

func NewService(input any) *Service {
	config := Config{}
	switch value := input.(type) {
	case Config:
		config = value
	case Store:
		config.Store = value
	case nil:
	default:
		panic("unsupported apps service config")
	}
	store := config.Store
	if store == nil {
		store = NewMemoryStore()
	}
	appRoot := strings.TrimSpace(config.AppRoot)
	if appRoot == "" {
		appRoot = filepath.Join(os.TempDir(), "mavry-apps")
	}
	absRoot, err := filepath.Abs(appRoot)
	if err == nil {
		appRoot = absRoot
	}
	return &Service{store: store, appRoot: filepath.Clean(appRoot), processes: map[string]*exec.Cmd{}, onChange: config.OnChange}
}

func (s *Service) SetChangeHandler(handler ChangeHandler) {
	s.changeMu.Lock()
	defer s.changeMu.Unlock()
	s.onChange = handler
}

func (s *Service) Install(input InstallInput) (Installation, error) {
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	if workspaceID == "" {
		return Installation{}, errors.New("workspace id is required")
	}
	packageDir, err := filepath.Abs(input.PackageDir)
	if err != nil {
		return Installation{}, err
	}
	info, err := os.Stat(packageDir)
	if err != nil {
		return Installation{}, err
	}
	if !info.IsDir() {
		return Installation{}, errors.New("app package must be a directory")
	}
	manifest, err := ValidatePackage(packageDir)
	if err != nil {
		return Installation{}, err
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	installationID := "app_installation_" + randomHex(8)
	dataDir := filepath.Join(s.appRoot, installationID, "data")
	logDir := filepath.Join(s.appRoot, installationID, "logs")
	runDir := filepath.Join(s.appRoot, installationID, "run")
	for _, dir := range []string{dataDir, logDir, runDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return Installation{}, err
		}
	}
	logs := LogPaths{
		StdoutPath: filepath.Join(logDir, "stdout.log"),
		StderrPath: filepath.Join(logDir, "stderr.log"),
	}
	for _, path := range []string{logs.StdoutPath, logs.StderrPath} {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return Installation{}, err
		}
		if err := file.Close(); err != nil {
			return Installation{}, err
		}
	}
	installation := Installation{
		ID:          installationID,
		WorkspaceID: workspaceID,
		PackageDir:  packageDir,
		Manifest:    manifest,
		DataDir:     dataDir,
		LogDir:      logDir,
		RunDir:      runDir,
		Logs:        logs,
		Status:      "stopped",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.Save(installation); err != nil {
		return Installation{}, err
	}
	return installation, nil
}

func ValidatePackage(packageDir string) (Manifest, error) {
	return loadManifest(filepath.Join(packageDir, manifestFile))
}

func (s *Service) ProbePackage(input ProbeInput) (Manifest, error) {
	installation, err := s.Install(InstallInput{
		WorkspaceID: input.WorkspaceID,
		PackageDir:  input.PackageDir,
		Now:         input.Now,
	})
	if err != nil {
		return Manifest{}, err
	}
	_, startErr := s.Start(installation.ID, input.Now)
	_, stopErr := s.Uninstall(installation.ID, input.Now)
	if startErr != nil {
		return Manifest{}, startErr
	}
	if stopErr != nil {
		return Manifest{}, stopErr
	}
	return installation.Manifest, nil
}

func (s *Service) List(workspaceID string) ([]Installation, error) {
	installations, err := s.store.List(workspaceID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(installations, func(i, j int) bool {
		return installations[i].UpdatedAt.After(installations[j].UpdatedAt)
	})
	return installations, nil
}

func (s *Service) Start(id string, now time.Time) (Installation, error) {
	_, ok, err := s.store.Get(id)
	if err != nil {
		return Installation{}, err
	}
	if !ok {
		return Installation{}, errors.New("app installation was not found")
	}
	running, err := s.setStatus(id, "running", now)
	if err != nil {
		return Installation{}, err
	}
	if err := s.startProcess(running); err != nil {
		_, _ = s.setStatus(id, "stopped", now)
		return Installation{}, err
	}
	runtimeURL, err := s.readRuntimeURL(running)
	if err != nil {
		_ = s.stopProcess(id)
		_, _ = s.setStatus(id, "stopped", now)
		return Installation{}, err
	}
	if runtimeURL == "" {
		return running, nil
	}
	if err := waitForHealthcheck(runtimeURL, running.Manifest.Runtime.HealthcheckPath); err != nil {
		_ = s.stopProcess(id)
		_, _ = s.setStatus(id, "stopped", now)
		return Installation{}, err
	}
	running.RuntimeURL = runtimeURL
	if err := s.store.Save(running); err != nil {
		_ = s.stopProcess(id)
		return Installation{}, err
	}
	return running, nil
}

func (s *Service) Stop(id string, now time.Time) (Installation, error) {
	if err := s.stopProcess(id); err != nil {
		return Installation{}, err
	}
	return s.setStatus(id, "stopped", now)
}

func (s *Service) Shutdown(now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, id := range s.runningProcessIDs() {
		installation, err := s.Stop(id, now)
		if err == nil {
			s.notifyChange(installation)
		}
	}
}

func (s *Service) Restart(id string, now time.Time) (Installation, error) {
	if err := s.stopProcess(id); err != nil {
		return Installation{}, err
	}
	return s.Start(id, now)
}

func (s *Service) SwitchPackage(id string, packageDir string, now time.Time) (Installation, error) {
	installation, ok, err := s.store.Get(id)
	if err != nil {
		return Installation{}, err
	}
	if !ok {
		return Installation{}, errors.New("app installation was not found")
	}
	nextPackageDir, err := filepath.Abs(packageDir)
	if err != nil {
		return Installation{}, err
	}
	info, err := os.Stat(nextPackageDir)
	if err != nil {
		return Installation{}, err
	}
	if !info.IsDir() {
		return Installation{}, errors.New("app package must be a directory")
	}
	manifest, err := ValidatePackage(nextPackageDir)
	if err != nil {
		return Installation{}, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := s.stopProcess(id); err != nil {
		return Installation{}, err
	}
	installation.PackageDir = nextPackageDir
	installation.Manifest = manifest
	installation.RuntimeURL = ""
	installation.Status = "stopped"
	installation.UpdatedAt = now
	if err := s.store.Save(installation); err != nil {
		return Installation{}, err
	}
	return installation, nil
}

func (s *Service) ReadLogs(id string) (AppLogs, error) {
	installation, ok, err := s.store.Get(id)
	if err != nil {
		return AppLogs{}, err
	}
	if !ok {
		return AppLogs{}, errors.New("app installation was not found")
	}
	stdout, err := os.ReadFile(installation.Logs.StdoutPath)
	if err != nil {
		return AppLogs{}, err
	}
	stderr, err := os.ReadFile(installation.Logs.StderrPath)
	if err != nil {
		return AppLogs{}, err
	}
	return AppLogs{
		AppID:      installation.ID,
		Stdout:     string(stdout),
		Stderr:     string(stderr),
		StdoutPath: installation.Logs.StdoutPath,
		StderrPath: installation.Logs.StderrPath,
	}, nil
}

func (s *Service) Uninstall(id string, now time.Time) (Installation, error) {
	installation, ok, err := s.store.Get(id)
	if err != nil {
		return Installation{}, err
	}
	if !ok {
		return Installation{}, errors.New("app installation was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if err := s.stopProcess(id); err != nil {
		return Installation{}, err
	}
	installation.Status = "uninstalled"
	installation.RuntimeURL = ""
	installation.UpdatedAt = now
	if err := s.store.Delete(id); err != nil {
		return Installation{}, err
	}
	return installation, nil
}

func (s *Service) startProcess(installation Installation) error {
	s.processMu.Lock()
	if _, ok := s.processes[installation.ID]; ok {
		s.processMu.Unlock()
		return nil
	}
	s.processMu.Unlock()

	parts, err := splitCommandLine(installation.Manifest.Runtime.Bootstrap)
	if err != nil {
		return err
	}
	commandPath := parts[0]
	if !filepath.IsAbs(commandPath) {
		candidate := filepath.Join(installation.PackageDir, commandPath)
		if _, err := os.Stat(candidate); err == nil {
			commandPath = candidate
		}
	}
	cmd := exec.Command(commandPath, parts[1:]...)
	cmd.Dir = installation.PackageDir
	cmd.Env = appRuntimeEnv(os.Environ(), installation)

	stdout, err := os.OpenFile(installation.Logs.StdoutPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	stderr, err := os.OpenFile(installation.Logs.StderrPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		_ = stdout.Close()
		return err
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		_ = stderr.Close()
		return err
	}

	s.processMu.Lock()
	s.processes[installation.ID] = cmd
	s.processMu.Unlock()

	go func() {
		_ = cmd.Wait()
		_ = stdout.Close()
		_ = stderr.Close()
		s.processMu.Lock()
		delete(s.processes, installation.ID)
		s.processMu.Unlock()
		_ = s.markExited(installation.ID)
	}()
	return nil
}

func appRuntimeEnv(parent []string, installation Installation) []string {
	env := make([]string, 0, len(parent)+3)
	for _, entry := range parent {
		key, _, ok := strings.Cut(entry, "=")
		if !ok || isHostOnlyAppRuntimeEnv(key) {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"MAVRY_APP_DATA_DIR="+installation.DataDir,
		"MAVRY_APP_LOG_DIR="+installation.LogDir,
		"MAVRY_APP_RUN_DIR="+installation.RunDir,
	)
}

func isHostOnlyAppRuntimeEnv(key string) bool {
	return strings.HasPrefix(key, "MAVRYD_") || key == "MAVRY_LISTENER_INFO" || strings.HasPrefix(key, "MAVRY_APP_")
}

func (s *Service) stopProcess(id string) error {
	s.processMu.Lock()
	cmd := s.processes[id]
	s.processMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	s.processMu.Lock()
	delete(s.processes, id)
	s.processMu.Unlock()
	return nil
}

func (s *Service) runningProcessIDs() []string {
	s.processMu.Lock()
	defer s.processMu.Unlock()

	ids := make([]string, 0, len(s.processes))
	for id := range s.processes {
		ids = append(ids, id)
	}
	return ids
}

func (s *Service) markExited(id string) error {
	installation, ok, err := s.store.Get(id)
	if err != nil || !ok {
		return err
	}
	if installation.Status != "running" {
		return nil
	}
	installation.Status = "stopped"
	installation.RuntimeURL = ""
	installation.UpdatedAt = time.Now().UTC()
	if err := s.store.Save(installation); err != nil {
		return err
	}
	s.notifyChange(installation)
	return nil
}

func (s *Service) notifyChange(installation Installation) {
	s.changeMu.RLock()
	handler := s.onChange
	s.changeMu.RUnlock()
	if handler != nil {
		handler(installation)
	}
}

func (s *Service) setStatus(id string, status string, now time.Time) (Installation, error) {
	installation, ok, err := s.store.Get(id)
	if err != nil {
		return Installation{}, err
	}
	if !ok {
		return Installation{}, errors.New("app installation was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	installation.Status = status
	if status != "running" {
		installation.RuntimeURL = ""
	}
	installation.UpdatedAt = now
	if err := s.store.Save(installation); err != nil {
		return Installation{}, err
	}
	return installation, nil
}

func (s *Service) readRuntimeURL(installation Installation) (string, error) {
	urlFile := strings.TrimSpace(installation.Manifest.Runtime.URLFile)
	if urlFile == "" {
		return "", nil
	}
	if !hasPermission(installation.Manifest.Permissions, "network.loopback") {
		return "", errors.New("app runtime url requires network.loopback permission")
	}
	if filepath.IsAbs(urlFile) {
		return "", errors.New("app runtime url file must be relative")
	}
	path, err := resolveContainedPath(installation.RunDir, urlFile, errors.New("app runtime url file must stay inside run directory"))
	if err != nil {
		return "", err
	}
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for {
		content, err := os.ReadFile(path)
		if err == nil {
			runtimeURL := strings.TrimSpace(string(content))
			if runtimeURL != "" {
				if err := validateRuntimeURL(runtimeURL); err != nil {
					return "", err
				}
				return runtimeURL, nil
			}
			lastErr = errors.New("app runtime url file is empty")
		} else {
			if !os.IsNotExist(err) {
				return "", err
			}
			lastErr = errors.New("app runtime url file was not written")
		}
		if time.Now().After(deadline) {
			return "", lastErr
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func hasPermission(permissions []string, permission string) bool {
	for _, candidate := range permissions {
		if candidate == permission {
			return true
		}
	}
	return false
}

func validateRuntimeURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" {
		return errors.New("app runtime url must use http")
	}
	host := parsed.Hostname()
	if !isLoopbackHost(host) {
		return fmt.Errorf("app runtime url must use loopback host")
	}
	if parsed.Port() == "" {
		return errors.New("app runtime url must include a port")
	}
	return nil
}

func waitForHealthcheck(runtimeURL string, healthcheckPath string) error {
	path := strings.TrimSpace(healthcheckPath)
	if path == "" {
		return nil
	}
	healthURL, err := joinRuntimePath(runtimeURL, path)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for {
		response, err := client.Get(healthURL)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 400 {
				return nil
			}
			lastErr = fmt.Errorf("app runtime healthcheck returned status %d", response.StatusCode)
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("app runtime healthcheck failed: %w", lastErr)
			}
			return errors.New("app runtime healthcheck failed")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func joinRuntimePath(runtimeURL string, healthcheckPath string) (string, error) {
	parsed, err := url.Parse(runtimeURL)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(healthcheckPath, "/") {
		healthcheckPath = "/" + healthcheckPath
	}
	parsed.Path = healthcheckPath
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func loadManifest(path string) (Manifest, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, err
	}
	var trailing struct{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Manifest{}, errors.New("app manifest must contain a single JSON object")
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	if err := validateBootstrapFile(filepath.Dir(path), manifest.Runtime.Bootstrap); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func validateManifest(manifest Manifest) error {
	if manifest.SchemaVersion != "mavry.app.v1" {
		return errors.New("app manifest schema version is invalid")
	}
	if strings.TrimSpace(manifest.AppID) == "" {
		return errors.New("app id is required")
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return errors.New("app version is required")
	}
	if strings.TrimSpace(manifest.Name) == "" {
		return errors.New("app name is required")
	}
	if strings.TrimSpace(manifest.Runtime.Kind) == "" {
		return errors.New("app runtime kind is required")
	}
	if strings.TrimSpace(manifest.Runtime.Bootstrap) == "" {
		return errors.New("app runtime bootstrap is required")
	}
	if err := validatePermissions(manifest.Permissions); err != nil {
		return err
	}
	if err := validateRuntimeURLFile(manifest.Runtime.URLFile); err != nil {
		return err
	}
	return nil
}

func validatePermissions(permissions []string) error {
	seen := map[string]bool{}
	for _, permission := range permissions {
		value := strings.TrimSpace(permission)
		if value == "" {
			return errors.New("app permission is required")
		}
		if seen[value] {
			return errors.New("app permission must be unique")
		}
		seen[value] = true
		switch value {
		case "storage.appData", "network.loopback":
		default:
			return fmt.Errorf("app permission is not supported: %s", value)
		}
	}
	return nil
}

func validateRuntimeURLFile(urlFile string) error {
	value := strings.TrimSpace(urlFile)
	if value == "" {
		return nil
	}
	if filepath.IsAbs(value) {
		return errors.New("app runtime url file must be relative")
	}
	cleaned := filepath.Clean(value)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return errors.New("app runtime url file must stay inside run directory")
	}
	return nil
}

func validateBootstrapFile(packageDir string, bootstrap string) error {
	parts, err := splitCommandLine(bootstrap)
	if err != nil {
		return err
	}
	for _, candidate := range bootstrapFileCandidates(parts) {
		if filepath.IsAbs(candidate) {
			continue
		}
		path, err := resolveContainedPath(packageDir, candidate, errors.New("app runtime bootstrap file must stay inside app package"))
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return errors.New("app runtime bootstrap file was not found")
			}
			return err
		}
		if info.IsDir() {
			return errors.New("app runtime bootstrap file must not be a directory")
		}
	}
	return nil
}

func resolveContainedPath(rootDir string, relativePath string, boundaryErr error) (string, error) {
	root, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	path, err := filepath.Abs(filepath.Join(root, relativePath))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", boundaryErr
	}
	return path, nil
}

func splitCommandLine(command string) ([]string, error) {
	var parts []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, value := range strings.TrimSpace(command) {
		switch {
		case escaped:
			current.WriteRune(value)
			escaped = false
		case value == '\\':
			escaped = true
		case quote != 0:
			if value == quote {
				quote = 0
			} else {
				current.WriteRune(value)
			}
		case value == '\'' || value == '"':
			quote = value
		case unicode.IsSpace(value):
			if current.Len() > 0 {
				parts = append(parts, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(value)
		}
	}
	if escaped {
		current.WriteRune('\\')
	}
	if quote != 0 {
		return nil, errors.New("app runtime bootstrap has an unterminated quote")
	}
	if current.Len() > 0 {
		parts = append(parts, current.String())
	}
	if len(parts) == 0 {
		return nil, errors.New("app runtime bootstrap is required")
	}
	return parts, nil
}

func bootstrapFileCandidates(parts []string) []string {
	if len(parts) == 0 {
		return nil
	}
	var candidates []string
	if looksLikePackageFile(parts[0]) {
		candidates = append(candidates, parts[0])
	}
	for index, part := range parts[:len(parts)-1] {
		if strings.EqualFold(part, "-file") || strings.EqualFold(part, "--file") {
			candidate := parts[index+1]
			if looksLikePackageFile(candidate) {
				candidates = append(candidates, candidate)
			}
		}
	}
	return candidates
}

func looksLikePackageFile(value string) bool {
	cleaned := strings.Trim(value, `"'`)
	if cleaned == "" {
		return false
	}
	if filepath.IsAbs(cleaned) {
		return false
	}
	if strings.ContainsAny(cleaned, `/\`) {
		return true
	}
	return filepath.Ext(cleaned) != ""
}

type MemoryStore struct {
	mu            sync.Mutex
	installations map[string]Installation
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{installations: map[string]Installation{}}
}

func (s *MemoryStore) Save(installation Installation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.installations[installation.ID] = installation
	return nil
}

func (s *MemoryStore) Get(id string) (Installation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	installation, ok := s.installations[id]
	return installation, ok, nil
}

func (s *MemoryStore) List(workspaceID string) ([]Installation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var installations []Installation
	for _, installation := range s.installations {
		if workspaceID == "" || installation.WorkspaceID == workspaceID {
			installations = append(installations, installation)
		}
	}
	return installations, nil
}

func (s *MemoryStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.installations, id)
	return nil
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
