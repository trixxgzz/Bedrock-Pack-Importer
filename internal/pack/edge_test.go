package pack

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectDirKeepsUnpackedPackAndArchives(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"header":{"name":"Loose Pack","uuid":"loose","version":[1,0,0]},"modules":[{"type":"resources"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	writeZip(t, filepath.Join(dir, "extra.mcpack"), map[string]string{
		"manifest.json": `{"header":{"name":"Archive Pack","uuid":"archive","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
	})
	packs, err := InspectDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 2 {
		t.Fatalf("expected unpacked + archive packs, got %d", len(packs))
	}
}

func TestInspectBackslashEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "win.mcpack")
	writeZip(t, path, map[string]string{
		`CoolPack\manifest.json`: `{"header":{"name":"Win Pack","uuid":"win","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		`CoolPack\pack_icon.png`: "png",
	})
	packs, err := InspectArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 1 || packs[0].PackName != "Win Pack" {
		t.Fatalf("%+v", packs)
	}
	if packs[0].Source.RootPrefix != "CoolPack" {
		t.Fatalf("root = %q", packs[0].Source.RootPrefix)
	}
}
