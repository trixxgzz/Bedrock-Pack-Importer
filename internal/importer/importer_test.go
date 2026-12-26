package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/trix-bt287/bedrock-pack-importer/internal/pack"
)

func TestBatchImportOverwriteAndSkip(t *testing.T) {
	root := t.TempDir()
	com := filepath.Join(root, "com.mojang")
	if err := os.MkdirAll(filepath.Join(com, "resource_packs"), 0o755); err != nil {
		t.Fatal(err)
	}

	packA := filepath.Join(root, "alpha.mcpack")
	packB := filepath.Join(root, "beta.mcpack")
	writePack(t, packA, "Alpha Pack", "uuid-alpha", "first")
	writePack(t, packB, "Beta Pack", "uuid-beta", "second")

	infosA, err := pack.InspectArchive(packA)
	if err != nil {
		t.Fatal(err)
	}
	infosB, err := pack.InspectArchive(packB)
	if err != nil {
		t.Fatal(err)
	}
	all := append(infosA, infosB...)

	results := ImportBatch(all, Options{TargetDir: com, OverwriteExisting: false}, nil)
	for _, r := range results {
		if r.Status != "Imported" {
			t.Fatalf("expected imported, got %+v", r)
		}
		if _, err := os.Stat(filepath.Join(r.Path, "manifest.json")); err != nil {
			t.Fatalf("manifest.json missing in %s", r.Path)
		}
	}

	// Reimport with skip.
	infosA2, _ := pack.InspectArchive(packA)
	skip := Import(infosA2[0], Options{TargetDir: com, OverwriteExisting: false})
	if skip.Status != "Skipped" {
		t.Fatalf("expected skip, got %+v", skip)
	}

	// Overwrite with new contents.
	writePack(t, packA, "Alpha Pack", "uuid-alpha", "updated")
	infosA3, _ := pack.InspectArchive(packA)
	over := Import(infosA3[0], Options{TargetDir: com, OverwriteExisting: true})
	if over.Status != "Imported" {
		t.Fatalf("expected overwrite import, got %+v", over)
	}
	body, err := os.ReadFile(filepath.Join(over.Path, "marker.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "updated" {
		t.Fatalf("overwrite did not replace contents: %q", body)
	}
}

func TestImportStripsWrapperFolder(t *testing.T) {
	root := t.TempDir()
	com := filepath.Join(root, "com.mojang")
	archive := filepath.Join(root, "wrapped.mcpack")
	writeZip(t, archive, map[string]string{
		"Wrapper/manifest.json":  `{"header":{"name":"Wrapped","uuid":"uuid-wrap","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		"Wrapper/textures/x.txt": "ok",
	})
	infos, err := pack.InspectArchive(archive)
	if err != nil {
		t.Fatal(err)
	}
	res := Import(infos[0], Options{TargetDir: com})
	if res.Status != "Imported" {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(filepath.Join(res.Path, "manifest.json")); err != nil {
		t.Fatal("manifest.json should land directly in the pack folder")
	}
	if _, err := os.Stat(filepath.Join(res.Path, "Wrapper", "manifest.json")); err == nil {
		t.Fatal("wrapper folder should have been stripped")
	}
}

func TestImportRejectsZipSlip(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "slip.mcpack")
	writeZip(t, archive, map[string]string{
		"manifest.json": `{"header":{"name":"Slip","uuid":"uuid-slip","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		"../evil.txt":   "nope",
	})
	info := pack.Info{
		ID:             "slip",
		PackName:       "Slip",
		FolderName:     "Slip",
		UUID:           "uuid-slip",
		PackTypeFolder: "resource_packs",
		Source:         pack.Source{ArchivePath: archive},
	}
	res := Import(info, Options{TargetDir: filepath.Join(root, "com.mojang")})
	if res.Status != "Failed" {
		t.Fatalf("expected zip slip failure, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); err == nil {
		t.Fatal("zip slip wrote outside destination")
	}
}

func TestDestDirForManualResourcePacks(t *testing.T) {
	got := DestDir(filepath.Join("C:", "mc", "com.mojang", "resource_packs"), "resource_packs")
	if filepath.Base(got) != "resource_packs" {
		t.Fatalf("got %s", got)
	}
}

func writePack(t *testing.T, path, name, uuid, marker string) {
	t.Helper()
	writeZip(t, path, map[string]string{
		"manifest.json": `{"header":{"name":"` + name + `","uuid":"` + uuid + `","version":[1,0,0]},"modules":[{"type":"resources","uuid":"mod-` + uuid + `","version":[1,0,0]}]}`,
		"marker.txt":    marker,
		"pack_icon.png": "icon",
	})
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
