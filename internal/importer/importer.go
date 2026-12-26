package importer

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/trix-bt287/bedrock-pack-importer/internal/detect"
	"github.com/trix-bt287/bedrock-pack-importer/internal/pack"
	"github.com/trix-bt287/bedrock-pack-importer/internal/sanitize"
)

// Options control a batch import.
type Options struct {
	TargetDir         string
	OverwriteExisting bool
}

// Result is the outcome of importing one pack.
type Result struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
}

// DestDir resolves the folder that should receive a pack of the given type.
func DestDir(target string, packTypeFolder string) string {
	target = filepath.Clean(target)
	base := strings.ToLower(filepath.Base(target))
	switch base {
	case "resource_packs", "behavior_packs", "skin_packs",
		"development_resource_packs", "development_behavior_packs", "development_skin_packs":
		if strings.EqualFold(base, packTypeFolder) {
			return target
		}
		parent := filepath.Dir(target)
		sibling := filepath.Join(parent, packTypeFolder)
		if st, err := os.Stat(parent); err == nil && st.IsDir() {
			if strings.EqualFold(filepath.Base(parent), "com.mojang") {
				return sibling
			}
			if _, err := os.Stat(sibling); err == nil {
				return sibling
			}
		}
		// User picked a pack-type folder; keep resource packs there, and still
		// honor the spec for a manually chosen resource_packs directory.
		if base == "resource_packs" && packTypeFolder != "resource_packs" {
			return sibling
		}
		return target
	case "com.mojang":
		return filepath.Join(target, packTypeFolder)
	}
	com, _, _ := detect.ResolveSelection(target)
	if strings.EqualFold(filepath.Base(com), "com.mojang") || dirExists(filepath.Join(com, "resource_packs")) {
		return filepath.Join(com, packTypeFolder)
	}
	if dirExists(filepath.Join(target, packTypeFolder)) || dirExists(filepath.Join(target, "resource_packs")) {
		return filepath.Join(target, packTypeFolder)
	}
	return filepath.Join(com, packTypeFolder)
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Import extracts one inspected pack into the destination tree.
func Import(info pack.Info, opt Options) Result {
	if info.Error != "" {
		return Result{ID: info.ID, Status: "Failed", Message: info.Error}
	}
	destRoot := DestDir(opt.TargetDir, info.PackTypeFolder)
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
	}

	folder := info.FolderName
	if folder == "" {
		folder = sanitize.FolderName(info.PackName)
	}
	byUUID, byFolder := pack.ScanInstalled(destRoot)
	existingPath := ""
	if info.UUID != "" {
		if inst, ok := byUUID[strings.ToLower(info.UUID)]; ok {
			existingPath = inst.Path
			folder = inst.Folder
		}
	}
	if existingPath == "" {
		if inst, ok := byFolder[strings.ToLower(folder)]; ok {
			existingPath = inst.Path
		}
	}
	if existingPath != "" && !opt.OverwriteExisting {
		return Result{ID: info.ID, Status: "Skipped", Path: existingPath, Message: "already installed"}
	}

	finalDir := filepath.Join(destRoot, folder)
	if existingPath != "" && opt.OverwriteExisting {
		finalDir = existingPath
	} else if _, err := os.Stat(finalDir); err == nil {
		// Folder name collision with a different pack: uniquify.
		finalDir = uniqueDir(destRoot, folder, info.UUID)
	}

	tmpDir := finalDir + ".importing"
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
	}

	var err error
	if info.Source.UnpackedDir != "" {
		err = copyUnpacked(info.Source.UnpackedDir, tmpDir)
	} else {
		err = extractPack(info.Source, tmpDir)
	}
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
	}
	if findManifest(tmpDir) == "" {
		_ = os.RemoveAll(tmpDir)
		return Result{ID: info.ID, Status: "Failed", Message: "extracted pack is missing manifest.json"}
	}

	if existingPath != "" && opt.OverwriteExisting {
		backup := finalDir + ".bak"
		_ = os.RemoveAll(backup)
		if err := os.Rename(finalDir, backup); err != nil && !os.IsNotExist(err) {
			_ = os.RemoveAll(tmpDir)
			return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
		}
		if err := os.Rename(tmpDir, finalDir); err != nil {
			_ = os.Rename(backup, finalDir)
			_ = os.RemoveAll(tmpDir)
			return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
		}
		_ = os.RemoveAll(backup)
	} else {
		if err := os.Rename(tmpDir, finalDir); err != nil {
			_ = os.RemoveAll(tmpDir)
			return Result{ID: info.ID, Status: "Failed", Message: err.Error()}
		}
	}
	return Result{ID: info.ID, Status: "Imported", Path: finalDir}
}

func uniqueDir(root, folder, uuid string) string {
	candidate := filepath.Join(root, folder)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	suffix := uuid
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	if suffix == "" {
		suffix = "copy"
	}
	candidate = filepath.Join(root, sanitize.FolderName(folder+" "+suffix))
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	for i := 2; i < 1000; i++ {
		candidate = filepath.Join(root, sanitize.FolderName(fmt.Sprintf("%s %d", folder, i)))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return filepath.Join(root, sanitize.FolderName(folder+" extra"))
}

func extractPack(src pack.Source, dest string) error {
	zr, closer, err := pack.OpenSourceZip(src)
	if err != nil {
		return err
	}
	if closer != nil {
		defer closer.Close()
	}
	prefix := strings.Trim(strings.ReplaceAll(src.RootPrefix, "\\", "/"), "/")
	for _, f := range zr.File {
		if !sanitize.ZipEntrySafe(f.Name) {
			return fmt.Errorf("zip slip rejected: unsafe path %q", f.Name)
		}
		norm := sanitize.NormalizeZipPath(f.Name)
		if norm == "" || strings.HasPrefix(norm, "__MACOSX/") || strings.EqualFold(path.Base(norm), ".DS_Store") {
			continue
		}
		rel := norm
		if prefix != "" {
			if strings.EqualFold(norm, prefix) {
				continue
			}
			if !hasPrefixFold(norm, prefix+"/") {
				continue
			}
			rel = norm[len(prefix)+1:]
		}
		if rel == "" {
			continue
		}
		if !sanitize.ZipEntrySafe(rel) {
			return fmt.Errorf("zip slip rejected: unsafe path %q", f.Name)
		}
		if err := extractFile(f, dest, rel); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(f *zip.File, dest, rel string) error {
	target, err := safeJoin(dest, rel)
	if err != nil {
		return err
	}
	if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") || strings.HasSuffix(f.Name, "\\") {
		return os.MkdirAll(target, 0o755)
	}
	if f.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to extract symlink %q", f.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

func copyUnpacked(src, dest string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if !sanitize.ZipEntrySafe(filepath.ToSlash(rel)) {
			return fmt.Errorf("unsafe path %q", rel)
		}
		target, err := safeJoin(dest, filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symlink %q", rel)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeOut := out.Close()
		closeIn := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOut != nil {
			return closeOut
		}
		return closeIn
	})
}

func hasPrefixFold(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	return strings.EqualFold(s[:len(prefix)], prefix)
}

func safeJoin(dest, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	target := filepath.Join(dest, rel)
	cleanDest := filepath.Clean(dest)
	cleanTarget := filepath.Clean(target)
	sep := string(os.PathSeparator)
	if cleanTarget != cleanDest && !strings.HasPrefix(cleanTarget, cleanDest+sep) {
		return "", fmt.Errorf("zip slip rejected: %q escapes destination", rel)
	}
	return cleanTarget, nil
}

func findManifest(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), "manifest.json") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// ImportBatch imports packs sequentially and reports progress through cb.
func ImportBatch(packs []pack.Info, opt Options, cb func(index int, info pack.Info, result Result)) []Result {
	results := make([]Result, 0, len(packs))
	for i, p := range packs {
		if cb != nil {
			cb(i, p, Result{ID: p.ID, Status: "Importing"})
		}
		res := Import(p, opt)
		results = append(results, res)
		if cb != nil {
			cb(i, p, res)
		}
	}
	return results
}
