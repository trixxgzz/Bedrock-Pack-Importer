package session

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trix-bt287/bedrock-pack-importer/internal/detect"
)

type stubDialogs struct{}

func (stubDialogs) PickPackFiles() ([]string, error)  { return nil, nil }
func (stubDialogs) PickFolder(string) (string, error) { return "", nil }
func (stubDialogs) OpenFolder(string) error           { return nil }

func TestImportTwiceAndQueueLockedDuringImport(t *testing.T) {
	root := t.TempDir()
	com := filepath.Join(root, "com.mojang")
	if err := os.MkdirAll(filepath.Join(com, "resource_packs"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "pack.mcpack")
	writeTestPack(t, archive)

	sess, err := New(stubDialogs{}, detect.Roots{})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	sess.SetCustomTarget(com)
	if _, err := sess.AddPaths([]string{archive}); err != nil {
		t.Fatal(err)
	}
	if err := sess.StartImport(); err != nil {
		t.Fatal(err)
	}
	if err := sess.StartImport(); err == nil {
		t.Fatal("second import should be rejected")
	}
	if _, err := sess.AddPaths([]string{archive}); err == nil {
		t.Fatal("adding packs during import should fail")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !sess.Snapshot().Importing {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	snap := sess.Snapshot()
	if snap.Importing {
		t.Fatal("import did not finish")
	}
	if snap.Progress.Imported != 1 {
		t.Fatalf("progress = %+v", snap.Progress)
	}
	if !snap.RestartHint {
		t.Fatal("expected restart hint after import")
	}
}

func TestDroppedWindowsFilename(t *testing.T) {
	if got := droppedBaseName(`C:\Users\Alex\Cool Pack.mcpack`); got != "Cool Pack.mcpack" {
		t.Fatalf("got %q", got)
	}
}

func writeTestPack(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"header":{"name":"Session Pack","uuid":"sess","version":[1,0,0]},"modules":[{"type":"resources"}]}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
