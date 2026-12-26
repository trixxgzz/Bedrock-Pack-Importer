package pack

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectNestedRootAndAddon(t *testing.T) {
	dir := t.TempDir()

	nested := filepath.Join(dir, "nested.mcpack")
	writeZip(t, nested, map[string]string{
		"CoolPack/manifest.json": `{
			"header":{"name":"§bNested Pack","description":"hello","uuid":"aaaa1111-1111-1111-1111-111111111111","version":[1,0,0]},
			"modules":[{"type":"resources","uuid":"bbbb1111-1111-1111-1111-111111111111","version":[1,0,0]}]
		}`,
		"CoolPack/pack_icon.png":  "png-bytes",
		"CoolPack/textures/a.txt": "x",
	})
	packs, err := InspectArchive(nested)
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 1 {
		t.Fatalf("expected 1 pack, got %d", len(packs))
	}
	if packs[0].PackName != "Nested Pack" {
		t.Fatalf("name = %q", packs[0].PackName)
	}
	if packs[0].Source.RootPrefix != "CoolPack" {
		t.Fatalf("root prefix = %q", packs[0].Source.RootPrefix)
	}
	if packs[0].IconDataURL == "" {
		t.Fatal("expected icon data url")
	}

	addon := filepath.Join(dir, "bundle.mcaddon")
	innerA := zipBytes(t, map[string]string{
		"manifest.json": `{"header":{"name":"Pack A","uuid":"aaaa2222-2222-2222-2222-222222222222","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
	})
	innerB := zipBytes(t, map[string]string{
		"manifest.json": `{"header":{"name":"Pack B","uuid":"bbbb2222-2222-2222-2222-222222222222","version":[2,0,0]},"modules":[{"type":"data"}]}`,
	})
	writeZipBytes(t, addon, map[string][]byte{
		"PackA.mcpack": innerA,
		"PackB.mcpack": innerB,
	})
	addonPacks, err := InspectArchive(addon)
	if err != nil {
		t.Fatal(err)
	}
	if len(addonPacks) != 2 {
		t.Fatalf("expected 2 addon packs, got %d", len(addonPacks))
	}
	types := map[string]bool{}
	for _, p := range addonPacks {
		types[p.PackTypeFolder] = true
		if p.Source.InnerArchive == "" {
			t.Fatalf("expected inner archive for %s", p.PackName)
		}
	}
	if !types["resource_packs"] || !types["behavior_packs"] {
		t.Fatalf("unexpected pack types: %+v", types)
	}
}

func TestInspectRejectsZipSlip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "slip.mcpack")
	writeZip(t, path, map[string]string{
		"manifest.json": `{"header":{"name":"Slip","uuid":"x","version":[1,0,0]},"modules":[{"type":"resources"}]}`,
		"../evil.txt":   "nope",
	})
	if _, err := InspectArchive(path); err == nil {
		t.Fatal("expected zip slip rejection")
	}
}

func TestMarkDuplicates(t *testing.T) {
	dest := t.TempDir()
	installed := filepath.Join(dest, "Existing")
	if err := os.MkdirAll(installed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installed, "manifest.json"), []byte(`{"header":{"name":"Existing","uuid":"dup-uuid","version":[1,0,0]},"modules":[{"type":"resources"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	packs := []Info{
		{ID: "1", PackName: "Existing", FolderName: "Existing", UUID: "dup-uuid"},
		{ID: "2", PackName: "Fresh", FolderName: "Fresh", UUID: "new-uuid"},
	}
	got := MarkDuplicates(packs, func(Info) string { return dest })
	if !got[0].AlreadyInstalled {
		t.Fatal("expected duplicate UUID to be marked installed")
	}
	if got[1].AlreadyInstalled {
		t.Fatal("fresh pack should be new")
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	converted := map[string][]byte{}
	for k, v := range files {
		converted[k] = []byte(v)
	}
	writeZipBytes(t, path, converted)
}

func writeZipBytes(t *testing.T, path string, files map[string][]byte) {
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
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "inner.mcpack")
	writeZip(t, tmp, files)
	data, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
