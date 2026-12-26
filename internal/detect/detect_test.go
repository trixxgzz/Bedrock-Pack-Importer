package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanGDKAndUWPLayouts(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "Roaming")
	local := filepath.Join(root, "Local")

	gdkUser := filepath.Join(appData, "Minecraft Bedrock", "Users", "2533274811111111", "games", "com.mojang")
	gdkShared := filepath.Join(appData, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	gdkPreview := filepath.Join(appData, "Minecraft Bedrock Preview", "Users", "2533274822222222", "games", "com.mojang")
	uwp := filepath.Join(local, "Packages", "Microsoft.MinecraftUWP_8wekyb3d8bbwe", "LocalState", "games", "com.mojang")
	uwpPreview := filepath.Join(local, "Packages", "Microsoft.MinecraftWindowsBeta_8wekyb3d8bbwe", "LocalState", "games", "com.mojang")

	mustMk(t, filepath.Join(gdkUser, "minecraftWorlds"))
	mustMk(t, filepath.Join(gdkShared, "resource_packs", "CoolPack"))
	mustMk(t, filepath.Join(gdkPreview, "minecraftWorlds"))
	mustMk(t, filepath.Join(appData, "Minecraft Bedrock Preview", "Users", "Shared", "games", "com.mojang", "resource_packs"))
	mustMk(t, filepath.Join(uwp, "resource_packs", "LegacyPack"))
	mustMk(t, filepath.Join(uwpPreview, "resource_packs"))

	// Make the GDK user folder the most recently touched Release install.
	now := time.Now()
	_ = os.Chtimes(gdkUser, now, now)

	installs := Scan(Roots{AppData: appData, LocalAppData: local})
	if len(installs) != 4 {
		t.Fatalf("expected 4 installs, got %d: %+v", len(installs), labels(installs))
	}

	best := Best(installs)
	if best == nil {
		t.Fatal("expected a preferred install")
	}
	if best.Kind != KindGDKRelease {
		t.Fatalf("best kind = %s", best.Kind)
	}
	if best.UserFolder != "Shared" {
		t.Fatalf("expected Shared pack folder, got %s", best.UserFolder)
	}
	if best.ComMojang != gdkShared {
		t.Fatalf("expected Shared com.mojang, got %s", best.ComMojang)
	}
	if best.PackCount != 1 {
		t.Fatalf("pack count = %d", best.PackCount)
	}
	if filepath.Base(best.ResourcePacks) != "resource_packs" {
		t.Fatalf("resource packs path = %s", best.ResourcePacks)
	}
	for _, in := range installs {
		if in.Kind == KindGDKRelease || in.Kind == KindGDKPreview {
			if in.UserFolder != "Shared" {
				t.Fatalf("GDK install listed non-Shared folder %s", in.UserFolder)
			}
			if strings.Contains(in.ComMojang, "25332748") {
				t.Fatalf("GDK install targeted XUID folder: %s", in.ComMojang)
			}
		}
	}

	found := map[Kind]bool{}
	for _, in := range installs {
		found[in.Kind] = true
	}
	for _, k := range []Kind{KindGDKRelease, KindGDKPreview, KindUWPRelease, KindUWPPreview} {
		if !found[k] {
			t.Fatalf("missing kind %s", k)
		}
	}
}

func TestGDKPrefersSharedOverXUID(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "Roaming")
	xuid := filepath.Join(appData, "Minecraft Bedrock", "Users", "2533274899999999", "games", "com.mojang")
	shared := filepath.Join(appData, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	previewXUID := filepath.Join(appData, "Minecraft Bedrock Preview", "Users", "2533274888888888", "games", "com.mojang")
	previewShared := filepath.Join(appData, "Minecraft Bedrock Preview", "Users", "Shared", "games", "com.mojang")

	mustMk(t, filepath.Join(xuid, "minecraftWorlds"))
	mustMk(t, filepath.Join(xuid, "resource_packs", "WrongPlace"))
	mustMk(t, filepath.Join(shared, "resource_packs", "RightPlace"))
	mustMk(t, filepath.Join(previewXUID, "Screenshots"))
	mustMk(t, previewShared)

	installs := Scan(Roots{AppData: appData})
	if len(installs) != 2 {
		t.Fatalf("expected GDK release + preview Shared installs, got %d: %+v", len(installs), labels(installs))
	}
	best := Best(installs)
	if best == nil {
		t.Fatal("expected a preferred install")
	}
	if best.ComMojang != shared {
		t.Fatalf("best com.mojang = %s, want %s", best.ComMojang, shared)
	}
	if best.UserFolder != "Shared" {
		t.Fatalf("best user folder = %s", best.UserFolder)
	}
	if best.PackCount != 1 {
		t.Fatalf("shared pack count = %d", best.PackCount)
	}
	for _, in := range installs {
		if in.ComMojang == xuid || in.ComMojang == previewXUID {
			t.Fatalf("XUID folder was selected as a pack target: %s", in.ComMojang)
		}
		if in.UserFolder != "Shared" {
			t.Fatalf("expected Shared, got %+v", in)
		}
	}
}

func TestGDKTargetsSharedWhenOnlyXUIDExists(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "Roaming")
	xuid := filepath.Join(appData, "Minecraft Bedrock", "Users", "2533274812345678", "games", "com.mojang")
	shared := filepath.Join(appData, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	mustMk(t, filepath.Join(xuid, "minecraftWorlds"))

	installs := Scan(Roots{AppData: appData})
	if len(installs) != 1 {
		t.Fatalf("expected 1 GDK install, got %d: %+v", len(installs), labels(installs))
	}
	if installs[0].ComMojang != shared {
		t.Fatalf("got %s, want Shared path %s", installs[0].ComMojang, shared)
	}
}

func TestDetectsInstallsBeforePackFoldersExist(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "Roaming")
	local := filepath.Join(root, "Local")
	mustMk(t, filepath.Join(appData, "Minecraft Bedrock"))
	mustMk(t, filepath.Join(local, "Packages", "Microsoft.MinecraftUWP_8wekyb3d8bbwe"))

	installs := Scan(Roots{AppData: appData, LocalAppData: local})
	if len(installs) != 2 {
		t.Fatalf("expected GDK + UWP placeholders, got %d: %+v", len(installs), labels(installs))
	}
	best := Best(installs)
	if best == nil || best.Kind != KindGDKRelease {
		t.Fatalf("best = %+v", best)
	}
	wantGDK := filepath.Join(appData, "Minecraft Bedrock", "Users", "Shared", "games", "com.mojang")
	if best.ComMojang != wantGDK {
		t.Fatalf("GDK path = %s", best.ComMojang)
	}
	wantUWP := filepath.Join(local, "Packages", "Microsoft.MinecraftUWP_8wekyb3d8bbwe", "LocalState", "games", "com.mojang")
	foundUWP := false
	for _, in := range installs {
		if in.Kind == KindUWPRelease && in.ComMojang == wantUWP {
			foundUWP = true
		}
	}
	if !foundUWP {
		t.Fatalf("UWP path missing: %+v", installs)
	}
}

func TestResolveSelection(t *testing.T) {
	com, rp, packType := ResolveSelection(filepath.Join("foo", "com.mojang"))
	if packType || filepath.Base(com) != "com.mojang" || filepath.Base(rp) != "resource_packs" {
		t.Fatalf("com.mojang resolve failed: %s %s %v", com, rp, packType)
	}
	com, rp, packType = ResolveSelection(filepath.Join("foo", "com.mojang", "resource_packs"))
	if !packType || filepath.Base(rp) != "resource_packs" {
		t.Fatalf("resource_packs resolve failed: %s %s %v", com, rp, packType)
	}
}

func mustMk(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func labels(in []Install) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = v.Label
	}
	return out
}
