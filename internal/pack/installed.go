package pack

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/trix-bt287/bedrock-pack-importer/internal/manifest"
)

// InstalledPack is a pack already present in a destination folder.
type InstalledPack struct {
	Folder string
	Path   string
	UUID   string
	Name   string
}

// ScanInstalled reads pack folders under destDir and indexes them by UUID and folder name.
func ScanInstalled(destDir string) (byUUID map[string]InstalledPack, byFolder map[string]InstalledPack) {
	byUUID = map[string]InstalledPack{}
	byFolder = map[string]InstalledPack{}
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return byUUID, byFolder
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasSuffix(lower, ".importing") || strings.HasSuffix(lower, ".bak") {
			continue
		}
		p := filepath.Join(destDir, e.Name())
		inst := InstalledPack{Folder: e.Name(), Path: p}
		if mp := findFileCI(p, "manifest.json"); mp != "" {
			if raw, err := os.ReadFile(mp); err == nil {
				if m, err := manifest.Parse(raw); err == nil {
					inst.UUID = m.Header.UUID
					inst.Name = m.Header.Name
				}
			}
		}
		byFolder[strings.ToLower(e.Name())] = inst
		if inst.UUID != "" {
			byUUID[strings.ToLower(inst.UUID)] = inst
		}
	}
	return byUUID, byFolder
}

// MarkDuplicates sets AlreadyInstalled on packs that match UUID or folder name.
func MarkDuplicates(packs []Info, destFor func(Info) string) []Info {
	cache := map[string]struct {
		byUUID   map[string]InstalledPack
		byFolder map[string]InstalledPack
	}{}
	for i := range packs {
		if packs[i].Error != "" {
			continue
		}
		dest := destFor(packs[i])
		entry, ok := cache[dest]
		if !ok {
			u, f := ScanInstalled(dest)
			entry.byUUID, entry.byFolder = u, f
			cache[dest] = entry
		}
		if packs[i].UUID != "" {
			if inst, ok := entry.byUUID[strings.ToLower(packs[i].UUID)]; ok {
				packs[i].AlreadyInstalled = true
				packs[i].InstalledPath = inst.Path
				continue
			}
		}
		if inst, ok := entry.byFolder[strings.ToLower(packs[i].FolderName)]; ok {
			packs[i].AlreadyInstalled = true
			packs[i].InstalledPath = inst.Path
		}
	}
	return packs
}
