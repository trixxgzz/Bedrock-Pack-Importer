package detect

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Kind identifies a Minecraft Bedrock installation family.
type Kind string

const (
	KindGDKRelease Kind = "gdk-release"
	KindGDKPreview Kind = "gdk-preview"
	KindUWPRelease Kind = "uwp-release"
	KindUWPPreview Kind = "uwp-preview"
	KindCustom     Kind = "custom"
)

// Install is a detected (or user-chosen) com.mojang location.
type Install struct {
	ID            string    `json:"id"`
	Label         string    `json:"label"`
	Kind          Kind      `json:"kind"`
	Edition       string    `json:"edition"`
	UserFolder    string    `json:"userFolder"`
	ComMojang     string    `json:"comMojang"`
	ResourcePacks string    `json:"resourcePacks"`
	PackCount     int       `json:"packCount"`
	ModTime       time.Time `json:"modTime"`
	HasPacks      bool      `json:"hasPacks"`
	Preferred     bool      `json:"preferred"`
}

// Roots are the Windows environment roots used for scanning. Tests inject fakes.
type Roots struct {
	AppData      string
	LocalAppData string
}

// DefaultRoots reads APPDATA and LOCALAPPDATA.
func DefaultRoots() Roots {
	return Roots{
		AppData:      os.Getenv("APPDATA"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
	}
}

// Scan finds GDK and legacy UWP Minecraft Bedrock com.mojang directories.
func Scan(roots Roots) []Install {
	var found []Install
	found = append(found, scanGDK(roots.AppData, "Minecraft Bedrock", KindGDKRelease, "Release")...)
	found = append(found, scanGDK(roots.AppData, "Minecraft Bedrock Preview", KindGDKPreview, "Preview")...)
	found = append(found, scanUWP(roots.LocalAppData, "Microsoft.MinecraftUWP_8wekyb3d8bbwe", KindUWPRelease, "Release (UWP)")...)
	found = append(found, scanUWP(roots.LocalAppData, "Microsoft.MinecraftWindowsBeta_8wekyb3d8bbwe", KindUWPPreview, "Preview (UWP)")...)

	sort.SliceStable(found, func(i, j int) bool {
		return rank(found[i]) > rank(found[j])
	})
	if best := Best(found); best != nil {
		for i := range found {
			found[i].Preferred = found[i].ID == best.ID
		}
	}
	return found
}

// Best returns the preferred Release install, or the first install if none.
func Best(installs []Install) *Install {
	if len(installs) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(installs); i++ {
		if betterInstall(installs[i], installs[best]) {
			best = i
		}
	}
	cp := installs[best]
	return &cp
}

func rank(in Install) int {
	score := 0
	switch in.Kind {
	case KindGDKRelease:
		score += 400
	case KindUWPRelease:
		score += 300
	case KindGDKPreview:
		score += 200
	case KindUWPPreview:
		score += 100
	}
	if strings.EqualFold(in.UserFolder, "Shared") {
		score += 40
	}
	if in.HasPacks {
		score += 20
	}
	return score
}

func betterInstall(a, b Install) bool {
	ra, rb := rank(a), rank(b)
	if ra != rb {
		return ra > rb
	}
	if a.HasPacks != b.HasPacks {
		return a.HasPacks
	}
	if !a.ModTime.Equal(b.ModTime) {
		return a.ModTime.After(b.ModTime)
	}
	return a.ComMojang < b.ComMojang
}

func scanGDK(appData, product string, kind Kind, edition string) []Install {
	if appData == "" {
		return nil
	}
	productDir := filepath.Join(appData, product)
	usersDir := filepath.Join(productDir, "Users")
	if st, err := os.Stat(usersDir); err == nil && st.IsDir() {
		// detected below
	} else if st, err := os.Stat(productDir); err != nil || !st.IsDir() {
		return nil
	}
	// GDK Minecraft reads resource_packs, behavior_packs, and skin_packs from
	// Users\Shared\games\com.mojang. Numeric XUID folders only hold per-user
	// data such as worlds and screenshots, so they are never pack targets.
	shared := filepath.Join(usersDir, "Shared", "games", "com.mojang")
	return []Install{makeInstall(kind, edition, "Shared", shared, product)}
}

func scanUWP(localAppData, packageName string, kind Kind, edition string) []Install {
	if localAppData == "" {
		return nil
	}
	pkg := filepath.Join(localAppData, "Packages", packageName)
	st, err := os.Stat(pkg)
	if err != nil || !st.IsDir() {
		return nil
	}
	com := filepath.Join(pkg, "LocalState", "games", "com.mojang")
	return []Install{makeInstall(kind, edition, "", com, packageName)}
}

func makeInstall(kind Kind, edition, user, com, product string) Install {
	rp := filepath.Join(com, "resource_packs")
	count := CountPacks(rp)
	mod := newestModTime(com, rp)
	label := "Minecraft Bedrock " + edition
	if user != "" {
		if strings.EqualFold(user, "Shared") {
			label += " · Shared"
		} else {
			label += " · User " + user
		}
	}
	id := string(kind) + "|" + com
	return Install{
		ID:            id,
		Label:         label,
		Kind:          kind,
		Edition:       edition,
		UserFolder:    user,
		ComMojang:     com,
		ResourcePacks: rp,
		PackCount:     count,
		ModTime:       mod,
		HasPacks:      count > 0 || hasAnyPacks(com),
	}
}

func hasAnyPacks(com string) bool {
	for _, sub := range []string{"resource_packs", "behavior_packs", "skin_packs"} {
		if CountPacks(filepath.Join(com, sub)) > 0 {
			return true
		}
	}
	return false
}

func newestModTime(paths ...string) time.Time {
	var newest time.Time
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.ModTime().After(newest) {
			newest = st.ModTime()
		}
	}
	return newest
}

// CountPacks counts immediate child folders that look like installed packs.
func CountPacks(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() == "" || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		n++
	}
	return n
}

// ResolveSelection inspects a user-picked folder and returns the com.mojang path,
// the resource_packs path to display, and whether the folder is a pack-type dir.
func ResolveSelection(picked string) (comMojang, resourcePacks string, packTypeDir bool) {
	picked = filepath.Clean(picked)
	base := strings.ToLower(filepath.Base(picked))
	switch base {
	case "resource_packs", "behavior_packs", "skin_packs",
		"development_resource_packs", "development_behavior_packs", "development_skin_packs":
		parent := filepath.Dir(picked)
		rp := filepath.Join(parent, "resource_packs")
		if base == "resource_packs" {
			rp = picked
		}
		return parent, rp, true
	case "com.mojang":
		return picked, filepath.Join(picked, "resource_packs"), false
	case "games":
		com := filepath.Join(picked, "com.mojang")
		return com, filepath.Join(com, "resource_packs"), false
	}
	if st, err := os.Stat(filepath.Join(picked, "com.mojang")); err == nil && st.IsDir() {
		com := filepath.Join(picked, "com.mojang")
		return com, filepath.Join(com, "resource_packs"), false
	}
	if st, err := os.Stat(filepath.Join(picked, "resource_packs")); err == nil && st.IsDir() {
		return picked, filepath.Join(picked, "resource_packs"), false
	}
	if st, err := os.Stat(filepath.Join(picked, "games", "com.mojang")); err == nil && st.IsDir() {
		com := filepath.Join(picked, "games", "com.mojang")
		return com, filepath.Join(com, "resource_packs"), false
	}
	return picked, filepath.Join(picked, "resource_packs"), false
}

// CustomInstall builds an Install record for a user-browsed directory.
func CustomInstall(picked string) Install {
	com, rp, packType := ResolveSelection(picked)
	countDir := rp
	if packType && strings.EqualFold(filepath.Base(picked), "resource_packs") {
		countDir = picked
		rp = picked
	} else if packType {
		countDir = picked
	}
	return Install{
		ID:            "custom|" + picked,
		Label:         "Custom folder",
		Kind:          KindCustom,
		Edition:       "Custom",
		ComMojang:     com,
		ResourcePacks: rp,
		PackCount:     CountPacks(countDir),
		HasPacks:      CountPacks(countDir) > 0,
		Preferred:     true,
	}
}
