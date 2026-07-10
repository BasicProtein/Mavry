package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mavry/mavry/daemon/internal/apps"
)

func TestAppStorePersistsInstallationsAcrossOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	now := time.Unix(6_000, 0).UTC()
	older := appInstallationForTest("app_installation_older", "workspace_1", now)
	newer := appInstallationForTest("app_installation_newer", "workspace_1", now.Add(time.Second))
	newer.Status = "running"
	newer.RuntimeURL = "http://127.0.0.1:43111"
	newer.Manifest.Runtime.URLFile = "app.url"
	otherWorkspace := appInstallationForTest("app_installation_other", "workspace_2", now.Add(2*time.Second))
	for _, installation := range []apps.Installation{older, newer, otherWorkspace} {
		if err := db.Apps.Save(installation); err != nil {
			t.Fatalf("save app installation %s: %v", installation.ID, err)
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

	listed, err := reopened.Apps.List("workspace_1")
	if err != nil {
		t.Fatalf("list app installations: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != newer.ID || listed[1].ID != older.ID {
		t.Fatalf("installations = %#v", listed)
	}
	got, ok, err := reopened.Apps.Get(newer.ID)
	if err != nil {
		t.Fatalf("get app installation: %v", err)
	}
	if !ok {
		t.Fatal("saved app installation was not found")
	}
	if got.Manifest.AppID != "notes" || got.Manifest.Runtime.URLFile != "app.url" {
		t.Fatalf("manifest = %#v", got.Manifest)
	}
	if got.Logs.StdoutPath == "" || got.Logs.StderrPath == "" {
		t.Fatalf("logs = %#v", got.Logs)
	}
	if got.RuntimeURL != "http://127.0.0.1:43111" || got.Status != "running" {
		t.Fatalf("installation = %#v", got)
	}

	if err := reopened.Apps.Delete(newer.ID); err != nil {
		t.Fatalf("delete app installation: %v", err)
	}
	deleted, ok, err := reopened.Apps.Get(newer.ID)
	if err != nil {
		t.Fatalf("get deleted app installation: %v", err)
	}
	if ok || deleted.ID != "" {
		t.Fatalf("deleted installation = %#v, ok = %v", deleted, ok)
	}
}

func appInstallationForTest(id string, workspaceID string, now time.Time) apps.Installation {
	root := filepath.Join("E:", "MavryApps", id)
	return apps.Installation{
		ID:          id,
		WorkspaceID: workspaceID,
		PackageDir:  filepath.Join(root, "package"),
		Manifest: apps.Manifest{
			SchemaVersion: "mavry.app.v1",
			AppID:         "notes",
			Version:       "0.1.0",
			Name:          "Notes",
			Description:   "Local notes",
			Runtime: apps.RuntimeManifest{
				Kind:            "custom",
				Bootstrap:       "start.sh",
				HealthcheckPath: "/healthz",
			},
		},
		DataDir: filepath.Join(root, "data"),
		LogDir:  filepath.Join(root, "logs"),
		RunDir:  filepath.Join(root, "run"),
		Logs: apps.LogPaths{
			StdoutPath: filepath.Join(root, "logs", "stdout.log"),
			StderrPath: filepath.Join(root, "logs", "stderr.log"),
		},
		Status:    "stopped",
		CreatedAt: now,
		UpdatedAt: now,
	}
}
