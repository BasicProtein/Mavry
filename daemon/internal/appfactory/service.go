package appfactory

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

	"github.com/mavry/mavry/daemon/internal/apps"
)

type Job struct {
	ID                string             `json:"id"`
	WorkspaceID       string             `json:"workspaceId"`
	Prompt            string             `json:"prompt"`
	Provider          string             `json:"provider"`
	Target            string             `json:"target"`
	AgentSessionID    string             `json:"agentSessionId,omitempty"`
	DraftDir          string             `json:"draftDir"`
	Status            string             `json:"status"`
	ValidationError   string             `json:"validationError,omitempty"`
	Manifest          apps.Manifest      `json:"manifest,omitempty"`
	InstallationID    string             `json:"installationId,omitempty"`
	VersionsDir       string             `json:"versionsDir,omitempty"`
	ActiveVersionID   string             `json:"activeVersionId,omitempty"`
	PublishedVersions []PublishedVersion `json:"publishedVersions,omitempty"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
}

type PublishedVersion struct {
	ID          string        `json:"id"`
	PackageDir  string        `json:"packageDir"`
	Manifest    apps.Manifest `json:"manifest"`
	PublishedAt time.Time     `json:"publishedAt"`
}

type JobLog struct {
	ID        string    `json:"id"`
	JobID     string    `json:"jobId"`
	Sequence  int       `json:"sequence"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	WorkspaceID    string
	Prompt         string
	Provider       string
	Target         string
	AgentSessionID string
	Now            time.Time
}

type Config struct {
	AppService *apps.Service
	DraftRoot  string
	Store      Store
}

type Store interface {
	Save(job Job) error
	Delete(id string) error
	Get(id string) (Job, bool, error)
	List(workspaceID string) ([]Job, error)
	AppendLog(log JobLog) error
	ListLogs(jobID string) ([]JobLog, error)
}

type Service struct {
	apps      *apps.Service
	draftRoot string
	store     Store
}

func NewService(config Config) *Service {
	appService := config.AppService
	if appService == nil {
		appService = apps.NewService(apps.NewMemoryStore())
	}
	store := config.Store
	if store == nil {
		store = NewMemoryStore()
	}
	draftRoot := config.DraftRoot
	if draftRoot == "" {
		draftRoot = filepath.Join(os.TempDir(), "mavry-app-drafts")
	}
	absDraftRoot, err := filepath.Abs(draftRoot)
	if err == nil {
		draftRoot = absDraftRoot
	}
	return &Service{apps: appService, draftRoot: filepath.Clean(draftRoot), store: store}
}

func (s *Service) Create(input CreateInput) (Job, error) {
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	if workspaceID == "" {
		return Job{}, errors.New("workspace id is required")
	}
	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" {
		return Job{}, errors.New("app factory prompt is required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	jobID := "app_factory_job_" + randomHex(8)
	jobRoot := filepath.Join(s.draftRoot, jobID)
	draftDir := filepath.Join(jobRoot, "draft")
	if err := os.MkdirAll(draftDir, 0o700); err != nil {
		return Job{}, err
	}
	if err := seedDraftPackage(draftDir, jobID, prompt); err != nil {
		_ = os.RemoveAll(jobRoot)
		return Job{}, err
	}
	job := Job{
		ID:             jobID,
		WorkspaceID:    workspaceID,
		Prompt:         prompt,
		Provider:       strings.TrimSpace(input.Provider),
		Target:         strings.TrimSpace(input.Target),
		AgentSessionID: strings.TrimSpace(input.AgentSessionID),
		DraftDir:       draftDir,
		VersionsDir:    filepath.Join(jobRoot, "versions"),
		Status:         "drafting",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.Save(job); err != nil {
		_ = os.RemoveAll(jobRoot)
		return Job{}, err
	}
	if err := s.appendLog(job.ID, "info", "Draft created", now); err != nil {
		_ = s.store.Delete(job.ID)
		_ = os.RemoveAll(jobRoot)
		return Job{}, err
	}
	return job, nil
}

func (s *Service) List(workspaceID string) ([]Job, error) {
	jobs, err := s.store.List(workspaceID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		return jobs[i].UpdatedAt.After(jobs[j].UpdatedAt)
	})
	return jobs, nil
}

func (s *Service) ListLogs(jobID string) ([]JobLog, error) {
	logs, err := s.store.ListLogs(strings.TrimSpace(jobID))
	if err != nil {
		return nil, err
	}
	sort.SliceStable(logs, func(i, j int) bool {
		return logs[i].Sequence < logs[j].Sequence
	})
	return logs, nil
}

func (s *Service) DraftRoot(id string) (Job, string, error) {
	job, ok, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return Job{}, "", err
	}
	if !ok {
		return Job{}, "", errors.New("app factory job was not found")
	}
	ownedDraftDir, err := pathWithinRoot(s.draftRoot, job.DraftDir)
	if err != nil {
		return Job{}, "", err
	}
	if !ownedDraftDir {
		return Job{}, "", errors.New("app factory draft directory must stay inside draft storage")
	}
	return job, job.DraftDir, nil
}

func (s *Service) Discard(id string) error {
	job, ok, err := s.store.Get(strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	jobRoot := filepath.Dir(job.DraftDir)
	ownedJobRoot, err := pathWithinRoot(s.draftRoot, jobRoot)
	if err != nil {
		return err
	}
	if !ownedJobRoot {
		return errors.New("app factory job directory must stay inside draft storage")
	}
	if err := s.store.Delete(job.ID); err != nil {
		return err
	}
	return os.RemoveAll(jobRoot)
}

func (s *Service) Validate(id string, now time.Time) (Job, error) {
	job, ok, err := s.store.Get(id)
	if err != nil {
		return Job{}, err
	}
	if !ok {
		return Job{}, errors.New("app factory job was not found")
	}
	ownedDraftDir, err := pathWithinRoot(s.draftRoot, job.DraftDir)
	if err != nil {
		return Job{}, err
	}
	if !ownedDraftDir {
		return Job{}, errors.New("app factory draft directory must stay inside draft storage")
	}
	manifest, err := s.apps.ProbePackage(apps.ProbeInput{
		WorkspaceID: job.WorkspaceID,
		PackageDir:  job.DraftDir,
		Now:         now,
	})
	if err != nil {
		if now.IsZero() {
			now = time.Now().UTC()
		}
		job.Status = "validation_failed"
		job.ValidationError = err.Error()
		job.UpdatedAt = now
		if saveErr := s.store.Save(job); saveErr != nil {
			return Job{}, saveErr
		}
		if logErr := s.appendLog(job.ID, "error", err.Error(), now); logErr != nil {
			return Job{}, logErr
		}
		return job, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	job.Manifest = manifest
	job.ValidationError = ""
	job.Status = "validated"
	job.UpdatedAt = now
	if err := s.store.Save(job); err != nil {
		return Job{}, err
	}
	if err := s.appendLog(job.ID, "info", "Validation passed", now); err != nil {
		return Job{}, err
	}
	return job, nil
}

func (s *Service) PrepareRepairInput(id string) (Job, string, error) {
	job, ok, err := s.store.Get(id)
	if err != nil {
		return Job{}, "", err
	}
	if !ok {
		return Job{}, "", errors.New("app factory job was not found")
	}
	if strings.TrimSpace(job.AgentSessionID) == "" {
		return Job{}, "", errors.New("app factory job has no agent session")
	}
	if job.Status != "validation_failed" {
		return Job{}, "", errors.New("app factory job is not waiting for repair")
	}
	if strings.TrimSpace(job.ValidationError) == "" {
		return Job{}, "", errors.New("app factory job has no validation error")
	}
	ownedDraftDir, err := pathWithinRoot(s.draftRoot, job.DraftDir)
	if err != nil {
		return Job{}, "", err
	}
	if !ownedDraftDir {
		return Job{}, "", errors.New("app factory draft directory must stay inside draft storage")
	}
	prompt := strings.Join([]string{
		"The app draft did not pass validation.",
		"Update the package in this draft directory so it passes validation.",
		"Draft directory: " + job.DraftDir,
		"Validation error: " + job.ValidationError,
		"Original request: " + job.Prompt,
	}, "\n")
	return job, prompt, nil
}

func (s *Service) MarkRepairQueued(id string, now time.Time) (Job, error) {
	job, ok, err := s.store.Get(id)
	if err != nil {
		return Job{}, err
	}
	if !ok {
		return Job{}, errors.New("app factory job was not found")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	job.Status = "drafting"
	job.UpdatedAt = now
	if err := s.store.Save(job); err != nil {
		return Job{}, err
	}
	if err := s.appendLog(job.ID, "info", "Repair request queued", now); err != nil {
		return Job{}, err
	}
	return job, nil
}

func (s *Service) Publish(id string, now time.Time) (Job, apps.Installation, error) {
	job, ok, err := s.store.Get(id)
	if err != nil {
		return Job{}, apps.Installation{}, err
	}
	if !ok {
		return Job{}, apps.Installation{}, errors.New("app factory job was not found")
	}
	if job.Status != "validated" {
		job, err = s.prepareForPublish(job, now)
		if err != nil {
			return Job{}, apps.Installation{}, err
		}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	version, err := s.storePublishedVersion(job, now)
	if err != nil {
		return Job{}, apps.Installation{}, err
	}
	installation, err := s.installOrSwitch(job, version.PackageDir, now)
	if err != nil {
		_ = os.RemoveAll(version.PackageDir)
		return Job{}, apps.Installation{}, err
	}
	job.Status = "published"
	job.InstallationID = installation.ID
	job.ActiveVersionID = version.ID
	job.PublishedVersions = append(job.PublishedVersions, version)
	job.Manifest = version.Manifest
	job.UpdatedAt = now
	if err := s.store.Save(job); err != nil {
		return Job{}, apps.Installation{}, err
	}
	if err := s.appendLog(job.ID, "info", "Published version "+version.Manifest.Version, now); err != nil {
		return Job{}, apps.Installation{}, err
	}
	return job, installation, nil
}

func (s *Service) Rollback(id string, now time.Time) (Job, apps.Installation, error) {
	job, ok, err := s.store.Get(id)
	if err != nil {
		return Job{}, apps.Installation{}, err
	}
	if !ok {
		return Job{}, apps.Installation{}, errors.New("app factory job was not found")
	}
	if job.InstallationID == "" {
		return Job{}, apps.Installation{}, errors.New("app factory job has no published installation")
	}
	previous, ok := previousVersion(job.PublishedVersions, job.ActiveVersionID)
	if !ok {
		return Job{}, apps.Installation{}, errors.New("app factory job has no previous published version")
	}
	versionsDir := strings.TrimSpace(job.VersionsDir)
	if versionsDir == "" {
		versionsDir = filepath.Join(filepath.Dir(job.DraftDir), "versions")
	}
	ownedPackageDir, err := pathWithinRoot(versionsDir, previous.PackageDir)
	if err != nil {
		return Job{}, apps.Installation{}, err
	}
	if !ownedPackageDir {
		return Job{}, apps.Installation{}, errors.New("app factory published package must stay inside versions directory")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	installation, err := s.apps.SwitchPackage(job.InstallationID, previous.PackageDir, now)
	if err != nil {
		return Job{}, apps.Installation{}, err
	}
	job.Status = "rolled_back"
	job.ActiveVersionID = previous.ID
	job.Manifest = previous.Manifest
	job.UpdatedAt = now
	if err := s.store.Save(job); err != nil {
		return Job{}, apps.Installation{}, err
	}
	if err := s.appendLog(job.ID, "info", "Rolled back to version "+previous.Manifest.Version, now); err != nil {
		return Job{}, apps.Installation{}, err
	}
	return job, installation, nil
}

func (s *Service) prepareForPublish(job Job, now time.Time) (Job, error) {
	manifest, err := s.apps.ProbePackage(apps.ProbeInput{
		WorkspaceID: job.WorkspaceID,
		PackageDir:  job.DraftDir,
		Now:         now,
	})
	if err != nil {
		if now.IsZero() {
			now = time.Now().UTC()
		}
		job.Status = "validation_failed"
		job.ValidationError = err.Error()
		job.UpdatedAt = now
		if saveErr := s.store.Save(job); saveErr != nil {
			return Job{}, saveErr
		}
		if logErr := s.appendLog(job.ID, "error", err.Error(), now); logErr != nil {
			return Job{}, logErr
		}
		return job, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	job.Manifest = manifest
	job.ValidationError = ""
	job.Status = "validated"
	job.UpdatedAt = now
	if err := s.store.Save(job); err != nil {
		return Job{}, err
	}
	return job, nil
}

func (s *Service) installOrSwitch(job Job, packageDir string, now time.Time) (apps.Installation, error) {
	if job.InstallationID == "" {
		return s.apps.Install(apps.InstallInput{
			WorkspaceID: job.WorkspaceID,
			PackageDir:  packageDir,
			Now:         now,
		})
	}
	return s.apps.SwitchPackage(job.InstallationID, packageDir, now)
}

func (s *Service) appendLog(jobID string, level string, message string, now time.Time) error {
	if strings.TrimSpace(jobID) == "" || strings.TrimSpace(message) == "" {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	logs, err := s.store.ListLogs(jobID)
	if err != nil {
		return err
	}
	return s.store.AppendLog(JobLog{
		ID:        "app_factory_log_" + randomHex(8),
		JobID:     jobID,
		Sequence:  len(logs) + 1,
		Level:     strings.TrimSpace(level),
		Message:   strings.TrimSpace(message),
		CreatedAt: now,
	})
}

func (s *Service) storePublishedVersion(job Job, now time.Time) (PublishedVersion, error) {
	ownedDraftDir, err := pathWithinRoot(s.draftRoot, job.DraftDir)
	if err != nil {
		return PublishedVersion{}, err
	}
	if !ownedDraftDir {
		return PublishedVersion{}, errors.New("app factory draft directory must stay inside draft storage")
	}
	manifest, err := apps.ValidatePackage(job.DraftDir)
	if err != nil {
		return PublishedVersion{}, err
	}
	versionsDir := strings.TrimSpace(job.VersionsDir)
	if versionsDir == "" {
		versionsDir = filepath.Join(filepath.Dir(job.DraftDir), "versions")
	}
	ownedVersionsDir, err := pathWithinRoot(s.draftRoot, versionsDir)
	if err != nil {
		return PublishedVersion{}, err
	}
	if !ownedVersionsDir {
		return PublishedVersion{}, errors.New("app factory versions directory must stay inside draft storage")
	}
	versionID := "app_package_version_" + randomHex(8)
	packageDir := filepath.Join(versionsDir, versionID)
	if err := copyDir(job.DraftDir, packageDir); err != nil {
		return PublishedVersion{}, err
	}
	return PublishedVersion{
		ID:          versionID,
		PackageDir:  packageDir,
		Manifest:    manifest,
		PublishedAt: now,
	}, nil
}

func seedDraftPackage(draftDir string, _ string, prompt string) error {
	files := map[string]string{
		"README.md":               draftReadme(prompt),
		"mavry.app.json.template": draftManifestTemplate(),
		"bootstrap.ps1.template":  draftBootstrapTemplate(),
	}
	for name, content := range files {
		path := filepath.Join(draftDir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func draftReadme(prompt string) string {
	return strings.Join([]string{
		"# Mavry App Draft",
		"",
		"Create a package in this folder.",
		"",
		"Required files:",
		"- mavry.app.json",
		"- runtime bootstrap file named by the manifest",
		"",
		"Starter templates are included as .template files. Rename and edit them before validation.",
		"",
		"Request:",
		strings.TrimSpace(prompt),
		"",
	}, "\n")
}

func draftManifestTemplate() string {
	return strings.Join([]string{
		"{",
		`  "schemaVersion": "mavry.app.v1",`,
		`  "appId": "workspace-app",`,
		`  "version": "0.1.0",`,
		`  "name": "Workspace App",`,
		`  "description": "A local workspace app.",`,
		`  "permissions": [],`,
		`  "runtime": {`,
		`    "kind": "custom",`,
		`    "bootstrap": "pwsh -NoProfile -File bootstrap.ps1"`,
		`  }`,
		"}",
		"",
	}, "\n")
}

func draftBootstrapTemplate() string {
	return strings.Join([]string{
		`Write-Output "Workspace app starting"`,
		`Write-Output "Use MAVRY_APP_DATA_DIR, MAVRY_APP_LOG_DIR, and MAVRY_APP_RUN_DIR for runtime state."`,
		"",
	}, "\n")
}

func previousVersion(versions []PublishedVersion, activeVersionID string) (PublishedVersion, bool) {
	activeIndex := -1
	for i, version := range versions {
		if version.ID == activeVersionID {
			activeIndex = i
			break
		}
	}
	if activeIndex > 0 {
		return versions[activeIndex-1], true
	}
	return PublishedVersion{}, false
}

func pathWithinRoot(root string, candidate string) (bool, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false, err
	}
	relative, err := filepath.Rel(filepath.Clean(rootAbs), filepath.Clean(candidateAbs))
	if err != nil {
		return false, err
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))), nil
}

func copyDir(source string, destination string) error {
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !sourceInfo.IsDir() {
		return errors.New("source package must be a directory")
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == source {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("app package must not contain symbolic links")
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, info.Mode().Perm())
	})
}

type MemoryStore struct {
	mu   sync.Mutex
	jobs map[string]Job
	logs map[string][]JobLog
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{jobs: map[string]Job{}, logs: map[string][]JobLog{}}
}

func (s *MemoryStore) Save(job Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.jobs[job.ID] = job
	return nil
}

func (s *MemoryStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.jobs, id)
	delete(s.logs, id)
	return nil
}

func (s *MemoryStore) Get(id string) (Job, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, ok := s.jobs[id]
	return job, ok, nil
}

func (s *MemoryStore) List(workspaceID string) ([]Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var jobs []Job
	for _, job := range s.jobs {
		if workspaceID == "" || job.WorkspaceID == workspaceID {
			jobs = append(jobs, job)
		}
	}
	return jobs, nil
}

func (s *MemoryStore) AppendLog(log JobLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logs[log.JobID] = append(s.logs[log.JobID], log)
	return nil
}

func (s *MemoryStore) ListLogs(jobID string) ([]JobLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	logs := s.logs[jobID]
	result := make([]JobLog, 0, len(logs))
	result = append(result, logs...)
	return result, nil
}

func randomHex(size int) string {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return hex.EncodeToString(data)
}
