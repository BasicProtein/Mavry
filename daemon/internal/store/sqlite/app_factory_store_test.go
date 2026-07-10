package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/appfactory"
	"github.com/mavry/mavry/daemon/internal/apps"
)

func TestAppFactoryStorePersistsJobsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(7_000, 0).UTC()
	older := appFactoryJobForTest("app_factory_job_older", "workspace_1", now)
	newer := appFactoryJobForTest("app_factory_job_newer", "workspace_1", now.Add(time.Second))
	newer.Status = "published"
	newer.Provider = "codex"
	newer.Target = "local"
	newer.AgentSessionID = "agent_session_1"
	newer.Manifest.Version = "0.2.0"
	newer.InstallationID = "app_installation_1"
	newer.ActiveVersionID = "app_package_version_2"
	newer.PublishedVersions = []appfactory.PublishedVersion{
		{
			ID:          "app_package_version_1",
			PackageDir:  filepath.Join(newer.VersionsDir, "app_package_version_1"),
			Manifest:    appFactoryManifest("0.1.0", "Notes One"),
			PublishedAt: now.Add(2 * time.Second),
		},
		{
			ID:          "app_package_version_2",
			PackageDir:  filepath.Join(newer.VersionsDir, "app_package_version_2"),
			Manifest:    appFactoryManifest("0.2.0", "Notes Two"),
			PublishedAt: now.Add(3 * time.Second),
		},
	}
	otherWorkspace := appFactoryJobForTest("app_factory_job_other", "workspace_2", now.Add(4*time.Second))
	for _, job := range []appfactory.Job{older, newer, otherWorkspace} {
		if err := db.AppFactory.Save(job); err != nil {
			t.Fatalf("save app factory job %s: %v", job.ID, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	listed, err := reopened.AppFactory.List("workspace_1")
	if err != nil {
		t.Fatalf("list app factory jobs: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != newer.ID || listed[1].ID != older.ID {
		t.Fatalf("jobs = %#v", listed)
	}
	got, ok, err := reopened.AppFactory.Get(newer.ID)
	if err != nil {
		t.Fatalf("get app factory job: %v", err)
	}
	if !ok {
		t.Fatal("saved app factory job was not found")
	}
	if got.Status != "published" || got.InstallationID != "app_installation_1" || got.ActiveVersionID != "app_package_version_2" {
		t.Fatalf("job = %#v", got)
	}
	if got.Provider != "codex" || got.Target != "local" {
		t.Fatalf("agent target = %q/%q, want codex/local", got.Provider, got.Target)
	}
	if got.AgentSessionID != "agent_session_1" {
		t.Fatalf("agent session id = %q, want agent_session_1", got.AgentSessionID)
	}
	if got.Manifest.Version != "0.2.0" || len(got.PublishedVersions) != 2 {
		t.Fatalf("job manifest/versions = %#v", got)
	}
	if got.PublishedVersions[0].Manifest.Name != "Notes One" || got.PublishedVersions[1].Manifest.Name != "Notes Two" {
		t.Fatalf("published versions = %#v", got.PublishedVersions)
	}
	missing, ok, err := reopened.AppFactory.Get("app_factory_job_missing")
	if err != nil {
		t.Fatalf("get missing app factory job: %v", err)
	}
	if ok || missing.ID != "" {
		t.Fatalf("missing job = %#v, ok = %v", missing, ok)
	}
}

func TestAppFactoryStorePersistsValidationError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(8_000, 0).UTC()
	job := appFactoryJobForTest("app_factory_job_failed", "workspace_1", now)
	job.Status = "validation_failed"
	job.ValidationError = "manifest file was not found"
	if err := db.AppFactory.Save(job); err != nil {
		t.Fatalf("save app factory job: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	got, ok, err := reopened.AppFactory.Get(job.ID)
	if err != nil {
		t.Fatalf("get app factory job: %v", err)
	}
	if !ok {
		t.Fatal("saved app factory job was not found")
	}
	if got.Status != "validation_failed" || got.ValidationError != "manifest file was not found" {
		t.Fatalf("job = %#v", got)
	}
}

func TestAppFactoryStorePersistsJobLogsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(9_000, 0).UTC()
	job := appFactoryJobForTest("app_factory_job_logs", "workspace_1", now)
	if err := db.AppFactory.Save(job); err != nil {
		t.Fatalf("save app factory job: %v", err)
	}
	for _, log := range []appfactory.JobLog{
		{ID: "app_factory_log_1", JobID: job.ID, Sequence: 1, Level: "info", Message: "Draft created", CreatedAt: now},
		{ID: "app_factory_log_2", JobID: job.ID, Sequence: 2, Level: "error", Message: "manifest file was not found", CreatedAt: now.Add(time.Second)},
	} {
		if err := db.AppFactory.AppendLog(log); err != nil {
			t.Fatalf("append app factory log: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite store: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen sqlite store: %v", err)
	}
	defer reopened.Close()

	logs, err := reopened.AppFactory.ListLogs(job.ID)
	if err != nil {
		t.Fatalf("list app factory job logs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("log count = %d, want 2: %#v", len(logs), logs)
	}
	if logs[0].Sequence != 1 || logs[0].Message != "Draft created" {
		t.Fatalf("first log = %#v", logs[0])
	}
	if logs[1].Sequence != 2 || logs[1].Level != "error" {
		t.Fatalf("second log = %#v", logs[1])
	}
}

func TestAppFactoryStoreDeleteRemovesJobAndLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	defer db.Close()
	now := time.Unix(10_000, 0).UTC()
	job := appFactoryJobForTest("app_factory_job_delete", "workspace_1", now)
	if err := db.AppFactory.Save(job); err != nil {
		t.Fatalf("save app factory job: %v", err)
	}
	if err := db.AppFactory.AppendLog(appfactory.JobLog{
		ID:        "app_factory_log_delete",
		JobID:     job.ID,
		Sequence:  1,
		Level:     "info",
		Message:   "Draft created",
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("append app factory log: %v", err)
	}

	if err := db.AppFactory.Delete(job.ID); err != nil {
		t.Fatalf("delete app factory job: %v", err)
	}

	deleted, ok, err := db.AppFactory.Get(job.ID)
	if err != nil {
		t.Fatalf("get deleted app factory job: %v", err)
	}
	if ok || deleted.ID != "" {
		t.Fatalf("deleted job = %#v, ok = %v", deleted, ok)
	}
	logs, err := db.AppFactory.ListLogs(job.ID)
	if err != nil {
		t.Fatalf("list deleted job logs: %v", err)
	}
	if len(logs) != 0 {
		t.Fatalf("logs after delete = %#v, want none", logs)
	}
}

func appFactoryJobForTest(id string, workspaceID string, now time.Time) appfactory.Job {
	root := filepath.Join("E:", "MavryDrafts", id)
	return appfactory.Job{
		ID:          id,
		WorkspaceID: workspaceID,
		Prompt:      "Build notes",
		DraftDir:    filepath.Join(root, "draft"),
		Status:      "drafting",
		Manifest:    appFactoryManifest("0.1.0", "Notes"),
		VersionsDir: filepath.Join(root, "versions"),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func appFactoryManifest(version string, name string) apps.Manifest {
	return apps.Manifest{
		SchemaVersion: "mavry.app.v1",
		AppID:         "notes",
		Version:       version,
		Name:          name,
		Runtime: apps.RuntimeManifest{
			Kind:      "custom",
			Bootstrap: "start.sh",
		},
	}
}
