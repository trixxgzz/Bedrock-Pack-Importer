package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/trix-bt287/bedrock-pack-importer/internal/detect"
	"github.com/trix-bt287/bedrock-pack-importer/internal/pack"
	"github.com/trix-bt287/bedrock-pack-importer/internal/server"
	"github.com/trix-bt287/bedrock-pack-importer/internal/session"
)

type previewDialogs struct{}

func (previewDialogs) PickPackFiles() ([]string, error) { return nil, fmt.Errorf("cancelled") }
func (previewDialogs) PickFolder(title string) (string, error) {
	return "", fmt.Errorf("cancelled")
}
func (previewDialogs) OpenFolder(path string) error { return nil }

func main() {
	root := filepath.Join(os.TempDir(), "bedrock-pack-importer-preview")
	_ = os.RemoveAll(root)
	com := filepath.Join(root, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	rp := filepath.Join(com, "resource_packs")
	must(os.MkdirAll(filepath.Join(rp, "Vanilla Tweaks"), 0o755))
	must(os.WriteFile(filepath.Join(rp, "Vanilla Tweaks", "manifest.json"), []byte(`{"header":{"name":"Vanilla Tweaks","uuid":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","version":[1,0,0]},"modules":[{"type":"resources","uuid":"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb","version":[1,0,0]}]}`), 0o644))
	must(os.MkdirAll(filepath.Join(rp, "Faithful Lite"), 0o755))
	must(os.WriteFile(filepath.Join(rp, "Faithful Lite", "manifest.json"), []byte(`{"header":{"name":"Faithful Lite","uuid":"cccccccc-cccc-cccc-cccc-cccccccccccc","version":[1,2,0]},"modules":[{"type":"resources","uuid":"dddddddd-dddd-dddd-dddd-dddddddddddd","version":[1,2,0]}]}`), 0o644))

	packsDir := filepath.Join(root, "packs")
	must(os.MkdirAll(packsDir, 0o755))
	samples := []samplePack{
		{"§aEmerald Realism", "Crisp 32x ores, tools, and UI chrome.", "11111111-1111-1111-1111-111111111111", [3]int{2, 4, 1}, color.RGBA{16, 185, 129, 255}, "Emerald-Realism.mcpack"},
		{"§bCrystal Glass", "Clear connected glass with subtle refraction.", "22222222-2222-2222-2222-222222222222", [3]int{1, 8, 0}, color.RGBA{56, 189, 248, 255}, "Crystal-Glass.mcpack"},
		{"Night Vision HUD", "Minimal HUD overlay for cave exploring.", "cccccccc-cccc-cccc-cccc-cccccccccccc", [3]int{1, 2, 0}, color.RGBA{251, 191, 36, 255}, "Night-Vision-HUD.mcpack"},
		{"§dCherry Grove", "Soft pink foliage and petal particles.", "33333333-3333-3333-3333-333333333333", [3]int{3, 0, 2}, color.RGBA{244, 114, 182, 255}, "Cherry-Grove.mcpack"},
	}
	var infos []pack.Info
	for _, s := range samples {
		path := filepath.Join(packsDir, s.file)
		must(writePack(path, s))
		got, err := pack.InspectArchive(path)
		must(err)
		infos = append(infos, got...)
	}

	roots := detect.Roots{AppData: root, LocalAppData: filepath.Join(root, "Local")}
	sess, err := session.New(previewDialogs{}, roots)
	must(err)
	defer sess.Close()

	displayCom := `C:\Users\Alex\AppData\Roaming\Minecraft Bedrock\Users\Shared\games\com.mojang`
	install := detect.Install{
		ID:            "gdk-release|" + com,
		Label:         "Minecraft Bedrock Release · Shared",
		Kind:          detect.KindGDKRelease,
		Edition:       "Release",
		UserFolder:    "Shared",
		ComMojang:     com,
		ResourcePacks: displayCom + `\resource_packs`,
		PackCount:     detect.CountPacks(rp),
		HasPacks:      true,
		Preferred:     true,
		ModTime:       time.Now(),
	}
	sess.SeedPreview(install, infos)

	srv, err := server.Start(sess)
	must(err)
	defer srv.Close()

	addr := srv.URL()
	if out := os.Getenv("PREVIEW_URL_FILE"); out != "" {
		_ = os.WriteFile(out, []byte(addr), 0o644)
	}
	fmt.Println(addr)
	select {}
}

type samplePack struct {
	name, desc, uuid string
	ver              [3]int
	tint             color.RGBA
	file             string
}

func writePack(path string, s samplePack) error {
	icon, err := pngIcon(s.tint)
	if err != nil {
		return err
	}
	manifest := map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":        s.name,
			"description": s.desc,
			"uuid":        s.uuid,
			"version":     []int{s.ver[0], s.ver[1], s.ver[2]},
		},
		"modules": []map[string]any{{
			"type":    "resources",
			"uuid":    "44444444-4444-4444-4444-444444444444",
			"version": []int{s.ver[0], s.ver[1], s.ver[2]},
		}},
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, _ := zw.Create("manifest.json")
	_, _ = w.Write(raw)
	w, _ = zw.Create("pack_icon.png")
	_, _ = w.Write(icon)
	return zw.Close()
}

func pngIcon(tint color.RGBA) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := color.RGBA{18, 28, 42, 255}
			if x > 8 && x < 56 && y > 8 && y < 56 {
				c = tint
			}
			if x > 20 && x < 44 && y > 20 && y < 44 {
				c = color.RGBA{236, 253, 245, 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
