package pack

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/trix-bt287/bedrock-pack-importer/internal/manifest"
	"github.com/trix-bt287/bedrock-pack-importer/internal/sanitize"
)

const maxIconBytes = 1 << 20
const maxNestedArchive = 256 << 20

// Source describes where a pack's bytes live.
type Source struct {
	ArchivePath  string `json:"archivePath"`
	InnerArchive string `json:"innerArchive,omitempty"`
	RootPrefix   string `json:"rootPrefix,omitempty"`
	UnpackedDir  string `json:"unpackedDir,omitempty"`
}

// Info is the inspected metadata for one importable pack.
type Info struct {
	ID               string `json:"id"`
	SourceName       string `json:"sourceName"`
	PackName         string `json:"packName"`
	Description      string `json:"description"`
	Version          string `json:"version"`
	UUID             string `json:"uuid"`
	ModuleType       string `json:"moduleType"`
	PackTypeFolder   string `json:"packTypeFolder"`
	IconDataURL      string `json:"iconDataUrl"`
	FolderName       string `json:"folderName"`
	AlreadyInstalled bool   `json:"alreadyInstalled"`
	InstalledPath    string `json:"installedPath,omitempty"`
	Error            string `json:"error,omitempty"`
	Source           Source `json:"source"`
}

var archiveExts = map[string]bool{
	".mcpack":  true,
	".mcaddon": true,
	".zip":     true,
}

// IsArchive reports whether path looks like a supported pack archive.
func IsArchive(name string) bool {
	return archiveExts[strings.ToLower(filepath.Ext(name))]
}

// InspectPath inspects a file or directory and returns one or more packs.
func InspectPath(p string) ([]Info, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return InspectDir(p)
	}
	if !IsArchive(p) {
		return nil, fmt.Errorf("unsupported file type: %s", filepath.Base(p))
	}
	return InspectArchive(p)
}

// InspectDir scans a folder for archives, and also treats the folder itself as a
// pack when it contains a manifest.json.
func InspectDir(dir string) ([]Info, error) {
	unpacked, _ := inspectUnpacked(dir)
	archives, err := scanArchives(dir)
	if err != nil {
		return nil, err
	}
	var out []Info
	out = append(out, unpacked...)
	for _, a := range archives {
		packs, err := InspectArchive(a)
		if err != nil {
			out = append(out, Info{
				ID:         newID(),
				SourceName: filepath.Base(a),
				PackName:   filepath.Base(a),
				Error:      err.Error(),
				Source:     Source{ArchivePath: a},
			})
			continue
		}
		out = append(out, packs...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no .mcpack, .mcaddon, or .zip packs found in %s", dir)
	}
	return out, nil
}

func scanArchives(dir string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || strings.EqualFold(name, "__MACOSX") {
				return filepath.SkipDir
			}
			return nil
		}
		if IsArchive(name) {
			found = append(found, p)
		}
		return nil
	})
	return found, err
}

func inspectUnpacked(dir string) ([]Info, error) {
	manifestPath := findFileCI(dir, "manifest.json")
	if manifestPath != "" {
		info, err := infoFromUnpacked(dir, dir)
		if err != nil {
			return nil, err
		}
		return []Info{info}, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var packs []Info
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		if findFileCI(sub, "manifest.json") == "" {
			continue
		}
		info, err := infoFromUnpacked(dir, sub)
		if err != nil {
			continue
		}
		packs = append(packs, info)
	}
	return packs, nil
}

func infoFromUnpacked(sourceRoot, packDir string) (Info, error) {
	raw, err := os.ReadFile(findFileCI(packDir, "manifest.json"))
	if err != nil {
		return Info{}, err
	}
	m, err := manifest.Parse(raw)
	if err != nil {
		return Info{}, err
	}
	icon := ""
	if p := findFileCI(packDir, "pack_icon.png"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			icon = iconDataURL(b)
		}
	}
	return infoFromManifest(m, filepath.Base(sourceRoot), icon, Source{UnpackedDir: packDir, ArchivePath: sourceRoot}), nil
}

// InspectArchive opens a .mcpack/.mcaddon/.zip and returns every pack inside it.
func InspectArchive(archivePath string) ([]Info, error) {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}
	defer r.Close()
	return inspectZip(&r.Reader, archivePath, filepath.Base(archivePath), "")
}

func inspectZip(zr *zip.Reader, archivePath, sourceName, inner string) ([]Info, error) {
	entries := indexZip(zr)
	if err := rejectUnsafe(entries); err != nil {
		return nil, err
	}

	nested := nestedArchives(entries)
	var packs []Info
	consumed := map[string]bool{}
	for _, n := range nested {
		consumed[n] = true
		data, err := readZipFile(zr, n)
		if err != nil {
			packs = append(packs, Info{
				ID:         newID(),
				SourceName: sourceName + " → " + path.Base(n),
				PackName:   path.Base(n),
				Error:      err.Error(),
				Source:     Source{ArchivePath: archivePath, InnerArchive: joinInner(inner, n)},
			})
			continue
		}
		innerReader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			packs = append(packs, Info{
				ID:         newID(),
				SourceName: sourceName + " → " + path.Base(n),
				PackName:   path.Base(n),
				Error:      "nested archive: " + err.Error(),
				Source:     Source{ArchivePath: archivePath, InnerArchive: joinInner(inner, n)},
			})
			continue
		}
		nestedPacks, err := inspectZip(innerReader, archivePath, sourceName+" → "+path.Base(n), joinInner(inner, n))
		if err != nil {
			packs = append(packs, Info{
				ID:         newID(),
				SourceName: sourceName + " → " + path.Base(n),
				PackName:   path.Base(n),
				Error:      err.Error(),
				Source:     Source{ArchivePath: archivePath, InnerArchive: joinInner(inner, n)},
			})
			continue
		}
		packs = append(packs, nestedPacks...)
	}

	roots := manifestRoots(entries, consumed)
	for _, root := range roots {
		info, err := infoFromZipRoot(zr, entries, root, archivePath, sourceName, inner)
		if err != nil {
			packs = append(packs, Info{
				ID:         newID(),
				SourceName: sourceName,
				PackName:   sourceName,
				Error:      err.Error(),
				Source:     Source{ArchivePath: archivePath, InnerArchive: inner, RootPrefix: root},
			})
			continue
		}
		packs = append(packs, info)
	}

	if len(packs) == 0 {
		return nil, fmt.Errorf("no manifest.json found in %s", sourceName)
	}
	return packs, nil
}

func infoFromZipRoot(zr *zip.Reader, entries []zipEntry, root, archivePath, sourceName, inner string) (Info, error) {
	manifestName := joinZip(root, "manifest.json")
	raw, err := readZipFileCI(zr, entries, manifestName)
	if err != nil {
		return Info{}, fmt.Errorf("read manifest.json: %w", err)
	}
	m, err := manifest.Parse(raw)
	if err != nil {
		return Info{}, err
	}
	icon := ""
	if data, err := readZipFileCI(zr, entries, joinZip(root, "pack_icon.png")); err == nil {
		icon = iconDataURL(data)
	}
	src := Source{ArchivePath: archivePath, InnerArchive: inner, RootPrefix: root}
	info := infoFromManifest(m, sourceName, icon, src)
	if info.PackName == "" {
		info.PackName = strings.TrimSuffix(path.Base(sourceName), path.Ext(sourceName))
		info.FolderName = sanitize.FolderName(info.PackName)
	}
	return info, nil
}

func infoFromManifest(m *manifest.Manifest, sourceName, icon string, src Source) Info {
	name := m.Header.Name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(sourceName), filepath.Ext(sourceName))
	}
	return Info{
		ID:             newID(),
		SourceName:     sourceName,
		PackName:       name,
		Description:    m.Header.Description,
		Version:        m.Header.Version.String(),
		UUID:           m.Header.UUID,
		ModuleType:     manifest.PrimaryModuleType(m.Modules),
		PackTypeFolder: manifest.PackTypeFolder(m.Modules),
		IconDataURL:    icon,
		FolderName:     sanitize.FolderName(name),
		Source:         src,
	}
}

type zipEntry struct {
	Name  string
	Norm  string
	File  *zip.File
	IsDir bool
}

func indexZip(zr *zip.Reader) []zipEntry {
	out := make([]zipEntry, 0, len(zr.File))
	for _, f := range zr.File {
		norm := sanitize.NormalizeZipPath(f.Name)
		if norm == "" || strings.HasPrefix(norm, "__MACOSX/") || strings.EqualFold(path.Base(norm), ".DS_Store") {
			continue
		}
		out = append(out, zipEntry{
			Name:  f.Name,
			Norm:  norm,
			File:  f,
			IsDir: f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"),
		})
	}
	return out
}

func rejectUnsafe(entries []zipEntry) error {
	for _, e := range entries {
		if !sanitize.ZipEntrySafe(e.Name) && !sanitize.ZipEntrySafe(e.Norm) {
			return fmt.Errorf("zip slip rejected: unsafe path %q", e.Name)
		}
		if !sanitize.ZipEntrySafe(e.Norm) {
			return fmt.Errorf("zip slip rejected: unsafe path %q", e.Name)
		}
	}
	return nil
}

func nestedArchives(entries []zipEntry) []string {
	var nested []string
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		if IsArchive(e.Norm) {
			nested = append(nested, e.Norm)
		}
	}
	return nested
}

func manifestRoots(entries []zipEntry, consumedNested map[string]bool) []string {
	var roots []string
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		if underNested(e.Norm, consumedNested) {
			continue
		}
		if !strings.EqualFold(path.Base(e.Norm), "manifest.json") {
			continue
		}
		root := path.Dir(e.Norm)
		if root == "." {
			root = ""
		}
		if seen[root] {
			continue
		}
		seen[root] = true
		roots = append(roots, root)
	}
	// If the only root is a single nested top-level folder, keep it; extraction strips it.
	return roots
}

func underNested(name string, nested map[string]bool) bool {
	for n := range nested {
		if name == n {
			return true
		}
	}
	return false
}

func joinZip(root, name string) string {
	if root == "" {
		return name
	}
	return root + "/" + name
}

func joinInner(inner, n string) string {
	if inner == "" {
		return n
	}
	return inner + "/" + n
}

func readZipFile(zr *zip.Reader, norm string) ([]byte, error) {
	for _, f := range zr.File {
		if sanitize.NormalizeZipPath(f.Name) == norm {
			return readLimited(f, maxNestedArchive)
		}
	}
	return nil, fmt.Errorf("%s not found", norm)
}

func readZipFileCI(zr *zip.Reader, entries []zipEntry, want string) ([]byte, error) {
	want = strings.ToLower(want)
	for _, e := range entries {
		if strings.ToLower(e.Norm) == want && !e.IsDir {
			return readLimited(e.File, maxNestedArchive)
		}
	}
	// Also try matching just the basename in the same directory.
	wantBase := path.Base(want)
	wantDir := path.Dir(want)
	if wantDir == "." {
		wantDir = ""
	}
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		dir := path.Dir(e.Norm)
		if dir == "." {
			dir = ""
		}
		if dir == wantDir && strings.EqualFold(path.Base(e.Norm), wantBase) {
			return readLimited(e.File, maxNestedArchive)
		}
	}
	return nil, os.ErrNotExist
}

func readLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds %d byte limit", f.Name, limit)
	}
	return data, nil
}

func iconDataURL(data []byte) string {
	if len(data) == 0 || len(data) > maxIconBytes {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

func findFileCI(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// OpenSourceZip returns a zip reader for a pack source, extracting nested archives
// into memory when needed. The caller must close the returned closer if non-nil.
func OpenSourceZip(src Source) (*zip.Reader, io.Closer, error) {
	if src.UnpackedDir != "" {
		return nil, nil, fmt.Errorf("unpacked pack has no zip reader")
	}
	r, err := zip.OpenReader(src.ArchivePath)
	if err != nil {
		return nil, nil, err
	}
	if src.InnerArchive == "" {
		return &r.Reader, r, nil
	}
	data, err := readNestedBytes(&r.Reader, src.InnerArchive)
	r.Close()
	if err != nil {
		return nil, nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, err
	}
	return zr, io.NopCloser(bytes.NewReader(nil)), nil
}
