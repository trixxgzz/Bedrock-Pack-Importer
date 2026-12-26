package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/trix-bt287/bedrock-pack-importer/internal/pack"
)

func TestOverwriteUUIDInDifferentFolderDoesNotLeaveDuplicate(t *testing.T) {
	root := t.TempDir()
	com := filepath.Join(root, "com.mojang")
	dest := filepath.Join(com, "resource_packs")
	old := filepath.Join(dest, "Old Folder Name")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "manifest.json"), []byte(`{"header":{"name":"Old","uuid":"same-uuid","version":[1,0,0]},"modules":[{"type":"resources"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "marker.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(root, "new-name.mcpack")
	writePack(t, archive, "Brand New Name", "same-uuid", "fresh")
	infos, err := pack.InspectArchive(archive)
	if err != nil {
		t.Fatal(err)
	}
	res := Import(infos[0], Options{TargetDir: com, OverwriteExisting: true})
	if res.Status != "Imported" {
		t.Fatalf("%+v", res)
	}
	if res.Path != old {
		t.Fatalf("overwrite should reuse existing UUID folder, got %s", res.Path)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if e.IsDir() {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one pack folder after overwrite, got %d", count)
	}
	body, err := os.ReadFile(filepath.Join(old, "marker.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fresh" {
		t.Fatalf("marker = %q", body)
	}
}

func TestImportBackslashZipEntriesAndMissingFolders(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "Users", "Shared", "games", "com.mojang")
	archive := filepath.Join(root, "slash.mcpack")
	writeZip(t, archive, map[string]string{
		`Wrapper\manifest.json`:  `{"header":{"name":"Slash Pack","uuid":"slash-uuid","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		`Wrapper\textures\a.txt`: "ok",
	})
	infos, err := pack.InspectArchive(archive)
	if err != nil {
		t.Fatal(err)
	}
	res := Import(infos[0], Options{TargetDir: shared})
	if res.Status != "Imported" {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(filepath.Join(res.Path, "manifest.json")); err != nil {
		t.Fatal("manifest.json missing after backslash extract")
	}
	if _, err := os.Stat(filepath.Join(res.Path, "textures", "a.txt")); err != nil {
		t.Fatal("nested file missing after backslash extract")
	}
}

func TestDestDirComMojangAndResourcePacks(t *testing.T) {
	com := filepath.Join("tmp", "com.mojang")
	if got := DestDir(com, "behavior_packs"); filepath.Base(got) != "behavior_packs" {
		t.Fatalf("com.mojang dest = %s", got)
	}
	rp := filepath.Join(com, "resource_packs")
	if got := DestDir(rp, "resource_packs"); got != rp {
		t.Fatalf("resource_packs dest = %s", got)
	}
	if got := DestDir(rp, "behavior_packs"); filepath.Base(got) != "behavior_packs" {
		t.Fatalf("sibling dest = %s", got)
	}
}

func TestImportAddonNestedMcpack(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "inner.mcpack")
	writePack(t, inner, "Inner Pack", "inner-uuid", "nested")
	data, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	addon := filepath.Join(root, "bundle.mcaddon")
	f, err := os.Create(addon)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("Inner Pack.mcpack")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	infos, err := pack.InspectArchive(addon)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("expected 1 pack, got %d", len(infos))
	}
	res := Import(infos[0], Options{TargetDir: filepath.Join(root, "com.mojang")})
	if res.Status != "Imported" {
		t.Fatalf("%+v", res)
	}
	body, err := os.ReadFile(filepath.Join(res.Path, "marker.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "nested" {
		t.Fatalf("marker = %q", body)
	}
}
