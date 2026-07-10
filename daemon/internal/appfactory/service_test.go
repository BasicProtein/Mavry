package appfactory

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/apps"
)

func TestCreateJobMakesDraftDirectory(t *testing.T) {
	draftRoot := t.TempDir()
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      NewMemoryStore(),
	})

	job, err := service.Create(CreateInput{
		WorkspaceID:    "workspace_1",
		Prompt:         "Build a notes app",
		Provider:       "codex",
		Target:         "local",
		AgentSessionID: "agent_session_1",
		Now:            time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}

	if job.ID == "" {
		t.Fatal("job id is empty")
	}
	if job.Status != "drafting" {
		t.Fatalf("status = %q, want drafting", job.Status)
	}
	if job.Provider != "codex" || job.Target != "local" {
		t.Fatalf("agent target = %q/%q, want codex/local", job.Provider, job.Target)
	}
	if job.AgentSessionID != "agent_session_1" {
		t.Fatalf("agent session id = %q, want agent_session_1", job.AgentSessionID)
	}
	if job.DraftDir == "" {
		t.Fatal("draft dir is empty")
	}
	if _, err := os.Stat(job.DraftDir); err != nil {
		t.Fatalf("draft dir was not created: %v", err)
	}
	if !filepath.IsAbs(job.DraftDir) {
		t.Fatalf("draft dir = %q, want absolute path", job.DraftDir)
	}
}

func TestCreateCleansDraftDirectoryWhenStoreSaveFails(t *testing.T) {
	draftRoot := t.TempDir()
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      failingSaveStore{},
	})

	job, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Prompt:      "Build notes",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err == nil {
		t.Fatalf("expected save error, got job = %#v", job)
	}
	entries, readErr := os.ReadDir(draftRoot)
	if readErr != nil {
		t.Fatalf("read draft root: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("draft root entries after failed create = %#v, want none", entries)
	}
}

func TestCreateCleansJobAndDraftDirectoryWhenInitialLogFails(t *testing.T) {
	draftRoot := t.TempDir()
	store := &failingAppendLogStore{MemoryStore: NewMemoryStore()}
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      store,
	})

	job, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Prompt:      "Build notes",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err == nil {
		t.Fatalf("expected log error, got job = %#v", job)
	}
	jobs, listErr := store.List("workspace_1")
	if listErr != nil {
		t.Fatalf("list jobs after failed create: %v", listErr)
	}
	if len(jobs) != 0 {
		t.Fatalf("jobs after failed create = %#v, want none", jobs)
	}
	entries, readErr := os.ReadDir(draftRoot)
	if readErr != nil {
		t.Fatalf("read draft root: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("draft root entries after failed create = %#v, want none", entries)
	}
}

func TestDiscardJobRemovesJobLogsAndDraftDirectory(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	job, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Prompt:      "Build notes",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if err := os.WriteFile(filepath.Join(job.DraftDir, "scratch.txt"), []byte("draft"), 0o600); err != nil {
		t.Fatalf("write draft file: %v", err)
	}

	if err := service.Discard(job.ID); err != nil {
		t.Fatalf("discard job: %v", err)
	}

	jobs, listErr := store.List("workspace_1")
	if listErr != nil {
		t.Fatalf("list jobs after discard: %v", listErr)
	}
	if len(jobs) != 0 {
		t.Fatalf("jobs after discard = %#v, want none", jobs)
	}
	logs, logsErr := store.ListLogs(job.ID)
	if logsErr != nil {
		t.Fatalf("list logs after discard: %v", logsErr)
	}
	if len(logs) != 0 {
		t.Fatalf("logs after discard = %#v, want none", logs)
	}
	entries, readErr := os.ReadDir(draftRoot)
	if readErr != nil {
		t.Fatalf("read draft root: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("draft root entries after discard = %#v, want none", entries)
	}
}

func TestJobLogsTrackLifecycleEvents(t *testing.T) {
	draftRoot := t.TempDir()
	appService := apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()})
	service := NewService(Config{
		AppService: appService,
		DraftRoot:  draftRoot,
		Store:      NewMemoryStore(),
	})

	job, err := service.Create(CreateInput{
		WorkspaceID: "workspace_1",
		Prompt:      "Build a notes app",
		Now:         time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if _, err := service.Validate(job.ID, time.Unix(200, 0).UTC()); err == nil {
		t.Fatal("expected validation error for missing manifest")
	}
	writeFactoryManifest(t, filepath.Join(job.DraftDir, "mavry.app.json"))
	if _, err := service.Validate(job.ID, time.Unix(300, 0).UTC()); err != nil {
		t.Fatalf("validate job: %v", err)
	}
	if _, _, err := service.Publish(job.ID, time.Unix(400, 0).UTC()); err != nil {
		t.Fatalf("publish job: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.2.0", "Notes Two")
	if _, _, err := service.Publish(job.ID, time.Unix(500, 0).UTC()); err != nil {
		t.Fatalf("publish second job version: %v", err)
	}
	if _, _, err := service.Rollback(job.ID, time.Unix(600, 0).UTC()); err != nil {
		t.Fatalf("rollback job: %v", err)
	}

	logs, err := service.ListLogs(job.ID)
	if err != nil {
		t.Fatalf("list job logs: %v", err)
	}
	if len(logs) != 6 {
		t.Fatalf("log count = %d, want 6: %#v", len(logs), logs)
	}
	if logs[0].Sequence != 1 || logs[0].Level != "info" || logs[0].Message != "Draft created" {
		t.Fatalf("create log = %#v", logs[0])
	}
	if logs[1].Sequence != 2 || logs[1].Level != "error" || logs[1].Message == "" {
		t.Fatalf("failed validation log = %#v", logs[1])
	}
	if logs[2].Sequence != 3 || logs[2].Level != "info" || logs[2].Message != "Validation passed" {
		t.Fatalf("validation log = %#v", logs[2])
	}
	if logs[3].Sequence != 4 || logs[3].Level != "info" || logs[3].Message != "Published version 0.1.0" {
		t.Fatalf("first publish log = %#v", logs[3])
	}
	if logs[4].Sequence != 5 || logs[4].Level != "info" || logs[4].Message != "Published version 0.2.0" {
		t.Fatalf("second publish log = %#v", logs[4])
	}
	if logs[5].Sequence != 6 || logs[5].Level != "info" || logs[5].Message != "Rolled back to version 0.1.0" {
		t.Fatalf("rollback log = %#v", logs[5])
	}
}

func TestValidateAndPublishJob(t *testing.T) {
	draftRoot := t.TempDir()
	appService := apps.NewService(apps.NewMemoryStore())
	service := NewService(Config{AppService: appService, DraftRoot: draftRoot, Store: NewMemoryStore()})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifest(t, filepath.Join(job.DraftDir, "mavry.app.json"))

	validated, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("validate job: %v", err)
	}
	if validated.Status != "validated" {
		t.Fatalf("status = %q, want validated", validated.Status)
	}
	if validated.Manifest.AppID != "notes" {
		t.Fatalf("manifest = %#v", validated.Manifest)
	}

	published, installation, err := service.Publish(job.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("publish job: %v", err)
	}
	if published.Status != "published" {
		t.Fatalf("status = %q, want published", published.Status)
	}
	if published.InstallationID == "" || published.InstallationID != installation.ID {
		t.Fatalf("installation linkage = %q, installation = %#v", published.InstallationID, installation)
	}
	if installation.WorkspaceID != "workspace_1" {
		t.Fatalf("workspace id = %q, want workspace_1", installation.WorkspaceID)
	}
}

func TestPublishCleansCopiedVersionWhenInstallSwitchFails(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	appService := apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()})
	service := NewService(Config{AppService: appService, DraftRoot: draftRoot, Store: store})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifest(t, filepath.Join(job.DraftDir, "mavry.app.json"))
	validated, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("validate job: %v", err)
	}
	validated.InstallationID = "app_installation_missing"
	if err := store.Save(validated); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	published, installation, err := service.Publish(job.ID, time.Unix(300, 0).UTC())
	if err == nil {
		t.Fatalf("expected install switch error, got job = %#v, installation = %#v", published, installation)
	}
	entries, readErr := os.ReadDir(validated.VersionsDir)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatalf("read versions dir: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("versions dir entries after failed publish = %#v, want none", entries)
	}
}

func TestRollbackJobRestoresPreviousPublishedPackage(t *testing.T) {
	draftRoot := t.TempDir()
	appService := apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()})
	service := NewService(Config{AppService: appService, DraftRoot: draftRoot, Store: NewMemoryStore()})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.1.0", "Notes One")

	firstJob, firstInstallation, err := service.Publish(job.ID, time.Unix(200, 0).UTC())
	if err != nil {
		t.Fatalf("publish first job version: %v", err)
	}
	if firstJob.ActiveVersionID == "" || len(firstJob.PublishedVersions) != 1 {
		t.Fatalf("first published versions = %#v", firstJob.PublishedVersions)
	}
	firstDataDir := firstInstallation.DataDir

	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.2.0", "Notes Two")
	secondJob, secondInstallation, err := service.Publish(job.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("publish second job version: %v", err)
	}
	if secondInstallation.ID != firstInstallation.ID {
		t.Fatalf("installation id = %q, want %q", secondInstallation.ID, firstInstallation.ID)
	}
	if secondInstallation.DataDir != firstDataDir {
		t.Fatalf("data dir = %q, want %q", secondInstallation.DataDir, firstDataDir)
	}
	if secondInstallation.Manifest.Version != "0.2.0" {
		t.Fatalf("installed version = %q, want 0.2.0", secondInstallation.Manifest.Version)
	}
	if secondJob.ActiveVersionID == firstJob.ActiveVersionID || len(secondJob.PublishedVersions) != 2 {
		t.Fatalf("second published versions = %#v", secondJob.PublishedVersions)
	}

	rolledBack, installation, err := service.Rollback(job.ID, time.Unix(400, 0).UTC())
	if err != nil {
		t.Fatalf("rollback job: %v", err)
	}
	if rolledBack.Status != "rolled_back" {
		t.Fatalf("status = %q, want rolled_back", rolledBack.Status)
	}
	if rolledBack.ActiveVersionID != firstJob.ActiveVersionID {
		t.Fatalf("active version = %q, want %q", rolledBack.ActiveVersionID, firstJob.ActiveVersionID)
	}
	if installation.ID != firstInstallation.ID {
		t.Fatalf("installation id = %q, want %q", installation.ID, firstInstallation.ID)
	}
	if installation.DataDir != firstDataDir {
		t.Fatalf("data dir = %q, want %q", installation.DataDir, firstDataDir)
	}
	if installation.Manifest.Version != "0.1.0" || installation.Manifest.Name != "Notes One" {
		t.Fatalf("installation manifest = %#v", installation.Manifest)
	}
}

func TestRollbackRejectsPublishedPackageOutsideDraftRoot(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	appService := apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()})
	service := NewService(Config{AppService: appService, DraftRoot: draftRoot, Store: store})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.1.0", "Notes One")
	if _, _, err := service.Publish(job.ID, time.Unix(200, 0).UTC()); err != nil {
		t.Fatalf("publish first job version: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.2.0", "Notes Two")
	secondJob, _, err := service.Publish(job.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("publish second job version: %v", err)
	}
	outsidePackage := filepath.Join(t.TempDir(), "package")
	if err := os.MkdirAll(outsidePackage, 0o700); err != nil {
		t.Fatalf("make outside package: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(outsidePackage, "mavry.app.json"), "0.1.0", "Notes One")
	secondJob.PublishedVersions[0].PackageDir = outsidePackage
	if err := store.Save(secondJob); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	rolledBack, installation, err := service.Rollback(job.ID, time.Unix(400, 0).UTC())
	if err == nil {
		t.Fatalf("expected published package boundary error, got job = %#v, installation = %#v", rolledBack, installation)
	}
	if !strings.Contains(err.Error(), "published package") {
		t.Fatalf("error = %q, want published package details", err.Error())
	}
}

func TestPublishRejectsDraftSymlinks(t *testing.T) {
	draftRoot := t.TempDir()
	appService := apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()})
	service := NewService(Config{AppService: appService, DraftRoot: draftRoot, Store: NewMemoryStore()})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.1.0", "Notes")
	outsidePath := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outsidePath, []byte("outside content"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	linkPath := filepath.Join(job.DraftDir, "outside-link.txt")
	if err := os.Symlink(outsidePath, linkPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	published, installation, err := service.Publish(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatalf("expected symlink publish error, got job = %#v, installation = %#v", published, installation)
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error = %q, want symbolic link details", err.Error())
	}
	if _, statErr := os.Stat(filepath.Join(job.VersionsDir, "outside-link.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("link target was copied into versions dir: %v", statErr)
	}
}

func TestPublishRejectsVersionDirectoryOutsideDraftRoot(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(job.DraftDir, "mavry.app.json"), "0.1.0", "Notes")
	stored, ok, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("get stored job: %v", err)
	}
	if !ok {
		t.Fatal("stored job was not found")
	}
	outsideDir := filepath.Join(t.TempDir(), "versions")
	stored.VersionsDir = outsideDir
	if err := store.Save(stored); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	published, installation, err := service.Publish(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatalf("expected versions dir boundary error, got job = %#v, installation = %#v", published, installation)
	}
	if !strings.Contains(err.Error(), "versions directory") {
		t.Fatalf("error = %q, want versions directory details", err.Error())
	}
	if _, statErr := os.Stat(outsideDir); !os.IsNotExist(statErr) {
		t.Fatalf("outside versions dir was created: %v", statErr)
	}
}

func TestPublishRejectsDraftDirectoryOutsideDraftRoot(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	outsideDraft := filepath.Join(t.TempDir(), "draft")
	if err := os.MkdirAll(outsideDraft, 0o700); err != nil {
		t.Fatalf("make outside draft: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(outsideDraft, "mavry.app.json"), "0.1.0", "Notes")
	stored, ok, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("get stored job: %v", err)
	}
	if !ok {
		t.Fatal("stored job was not found")
	}
	stored.DraftDir = outsideDraft
	if err := store.Save(stored); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	published, installation, err := service.Publish(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatalf("expected draft dir boundary error, got job = %#v, installation = %#v", published, installation)
	}
	if !strings.Contains(err.Error(), "draft directory") {
		t.Fatalf("error = %q, want draft directory details", err.Error())
	}
}

func TestValidateJobRejectsInvalidDraft(t *testing.T) {
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      NewMemoryStore(),
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes"})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}

	_, err = service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for missing manifest")
	}
}

func TestValidateRejectsDraftDirectoryOutsideDraftRoot(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	outsideDraft := filepath.Join(t.TempDir(), "draft")
	if err := os.MkdirAll(outsideDraft, 0o700); err != nil {
		t.Fatalf("make outside draft: %v", err)
	}
	writeFactoryManifestVersion(t, filepath.Join(outsideDraft, "mavry.app.json"), "0.1.0", "Notes")
	stored, ok, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("get stored job: %v", err)
	}
	if !ok {
		t.Fatal("stored job was not found")
	}
	stored.DraftDir = outsideDraft
	if err := store.Save(stored); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	validated, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatalf("expected draft dir boundary error, got job = %#v", validated)
	}
	if !strings.Contains(err.Error(), "draft directory") {
		t.Fatalf("error = %q, want draft directory details", err.Error())
	}
}

func TestValidateJobPersistsFailureAndAllowsRetry(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      store,
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes", Now: time.Unix(100, 0).UTC()})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}

	failed, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for missing manifest")
	}
	if failed.Status != "validation_failed" {
		t.Fatalf("failed status = %q, want validation_failed", failed.Status)
	}
	if validationError(t, failed) == "" {
		t.Fatalf("failed job missing validation error: %#v", failed)
	}
	stored, ok, err := store.Get(job.ID)
	if err != nil {
		t.Fatalf("get stored job: %v", err)
	}
	if !ok {
		t.Fatal("stored job was not found")
	}
	if stored.Status != "validation_failed" || validationError(t, stored) == "" {
		t.Fatalf("stored job = %#v", stored)
	}
	if _, err := os.Stat(stored.DraftDir); err != nil {
		t.Fatalf("draft dir was not preserved: %v", err)
	}

	writeFactoryManifest(t, filepath.Join(job.DraftDir, "mavry.app.json"))
	validated, err := service.Validate(job.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("retry validation: %v", err)
	}
	if validated.Status != "validated" {
		t.Fatalf("retry status = %q, want validated", validated.Status)
	}
	if validationError(t, validated) != "" {
		t.Fatalf("retry validation error = %q, want empty", validationError(t, validated))
	}
}

func TestPrepareRepairInputAndMarkRepairQueued(t *testing.T) {
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      NewMemoryStore(),
	})
	job, err := service.Create(CreateInput{
		WorkspaceID:    "workspace_1",
		Prompt:         "Build notes",
		AgentSessionID: "agent_session_1",
		Now:            time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	failed, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for missing manifest")
	}

	repairJob, prompt, err := service.PrepareRepairInput(job.ID)
	if err != nil {
		t.Fatalf("prepare repair input: %v", err)
	}
	if repairJob.ID != failed.ID || repairJob.AgentSessionID != "agent_session_1" {
		t.Fatalf("repair job = %#v", repairJob)
	}
	if !strings.Contains(prompt, failed.DraftDir) || !strings.Contains(prompt, failed.ValidationError) || !strings.Contains(prompt, "passes validation") {
		t.Fatalf("repair prompt = %q", prompt)
	}

	queued, err := service.MarkRepairQueued(job.ID, time.Unix(300, 0).UTC())
	if err != nil {
		t.Fatalf("mark repair queued: %v", err)
	}
	if queued.Status != "drafting" || queued.UpdatedAt != time.Unix(300, 0).UTC() {
		t.Fatalf("queued job = %#v", queued)
	}
	logs, err := service.ListLogs(job.ID)
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if logs[len(logs)-1].Level != "info" || logs[len(logs)-1].Message != "Repair request queued" {
		t.Fatalf("last log = %#v", logs[len(logs)-1])
	}
}

func TestPrepareRepairInputRejectsDraftDirectoryOutsideDraftRoot(t *testing.T) {
	draftRoot := t.TempDir()
	store := NewMemoryStore()
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  draftRoot,
		Store:      store,
	})
	job, err := service.Create(CreateInput{
		WorkspaceID:    "workspace_1",
		Prompt:         "Build notes",
		AgentSessionID: "agent_session_1",
		Now:            time.Unix(100, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	failed, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for missing manifest")
	}
	outsideDraft := filepath.Join(t.TempDir(), "draft")
	mutated := failed
	mutated.DraftDir = outsideDraft
	if err := store.Save(mutated); err != nil {
		t.Fatalf("save mutated job: %v", err)
	}

	repairJob, prompt, err := service.PrepareRepairInput(job.ID)
	if err == nil {
		t.Fatalf("expected draft dir boundary error, got job = %#v, prompt = %q", repairJob, prompt)
	}
	if !strings.Contains(err.Error(), "draft directory") {
		t.Fatalf("error = %q, want draft directory details", err.Error())
	}
}

func TestValidateJobRejectsMissingBootstrapFile(t *testing.T) {
	service := NewService(Config{
		AppService: apps.NewService(apps.NewMemoryStore()),
		DraftRoot:  t.TempDir(),
		Store:      NewMemoryStore(),
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes"})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	content := []byte(`{"schemaVersion":"mavry.app.v1","appId":"notes","version":"0.1.0","name":"Notes","runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}}`)
	if err := os.WriteFile(filepath.Join(job.DraftDir, "mavry.app.json"), content, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	_, err = service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for missing bootstrap file")
	}
}

func TestValidateJobRejectsUnhealthyRuntimeProbe(t *testing.T) {
	service := NewService(Config{
		AppService: apps.NewService(apps.Config{Store: apps.NewMemoryStore(), AppRoot: t.TempDir()}),
		DraftRoot:  t.TempDir(),
		Store:      NewMemoryStore(),
	})
	job, err := service.Create(CreateInput{WorkspaceID: "workspace_1", Prompt: "Build notes"})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	content := []byte(`{"schemaVersion":"mavry.app.v1","appId":"notes","version":"0.1.0","name":"Notes","permissions":["network.loopback"],"runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1","urlFile":"app.url","healthcheckPath":"/healthz"}}`)
	if err := os.WriteFile(filepath.Join(job.DraftDir, "mavry.app.json"), content, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	bootstrap := `Set-Content -Path (Join-Path $env:MAVRY_APP_RUN_DIR "app.url") -Value "http://127.0.0.1:43114"; Start-Sleep -Seconds 30`
	if err := os.WriteFile(filepath.Join(job.DraftDir, "bootstrap.ps1"), []byte(bootstrap), 0o600); err != nil {
		t.Fatalf("write bootstrap: %v", err)
	}

	failed, err := service.Validate(job.ID, time.Unix(200, 0).UTC())
	if err == nil {
		t.Fatal("expected validation error for unhealthy runtime probe")
	}
	if failed.Status != "validation_failed" || !strings.Contains(failed.ValidationError, "healthcheck") {
		t.Fatalf("failed job = %#v, err = %v", failed, err)
	}
}

type failingSaveStore struct{}

func (failingSaveStore) Save(job Job) error {
	return errors.New("save failed")
}

func (failingSaveStore) Delete(id string) error {
	return nil
}

func (failingSaveStore) Get(id string) (Job, bool, error) {
	return Job{}, false, nil
}

func (failingSaveStore) List(workspaceID string) ([]Job, error) {
	return nil, nil
}

func (failingSaveStore) AppendLog(log JobLog) error {
	return nil
}

func (failingSaveStore) ListLogs(jobID string) ([]JobLog, error) {
	return nil, nil
}

type failingAppendLogStore struct {
	*MemoryStore
}

func (s *failingAppendLogStore) AppendLog(log JobLog) error {
	return errors.New("append log failed")
}

func validationError(t *testing.T, job Job) string {
	t.Helper()
	content, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal job: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(content, &payload); err != nil {
		t.Fatalf("decode job payload: %v", err)
	}
	value, _ := payload["validationError"].(string)
	return value
}

func writeFactoryManifest(t *testing.T, path string) {
	t.Helper()
	writeFactoryManifestVersion(t, path, "0.1.0", "Notes")
}

func writeFactoryManifestVersion(t *testing.T, path string, version string, name string) {
	t.Helper()
	content := []byte(`{"schemaVersion":"mavry.app.v1","appId":"notes","version":"` + version + `","name":"` + name + `","runtime":{"kind":"custom","bootstrap":"pwsh -NoProfile -File bootstrap.ps1"}}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "bootstrap.ps1"), []byte("echo ready"), 0o600); err != nil {
		t.Fatalf("write bootstrap: %v", err)
	}
}
