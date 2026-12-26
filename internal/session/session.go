package session

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/trix-bt287/bedrock-pack-importer/internal/detect"
	"github.com/trix-bt287/bedrock-pack-importer/internal/importer"
	"github.com/trix-bt287/bedrock-pack-importer/internal/pack"
)

// Dialogs are the native OS pickers and shell helpers.
type Dialogs interface {
	PickPackFiles() ([]string, error)
	PickFolder(title string) (string, error)
	OpenFolder(path string) error
}

// Snapshot is the full UI state.
type Snapshot struct {
	Installs          []detect.Install `json:"installs"`
	SelectedID        string           `json:"selectedId"`
	TargetDir         string           `json:"targetDir"`
	ResourcePacks     string           `json:"resourcePacks"`
	PackCount         int              `json:"packCount"`
	Queue             []pack.Info      `json:"queue"`
	OverwriteExisting bool             `json:"overwriteExisting"`
	Importing         bool             `json:"importing"`
	Progress          Progress         `json:"progress"`
	Log               []string         `json:"log"`
	RestartHint       bool             `json:"restartHint"`
}

// Progress is live batch-import status.
type Progress struct {
	Current  int    `json:"current"`
	Total    int    `json:"total"`
	Imported int    `json:"imported"`
	Skipped  int    `json:"skipped"`
	Failed   int    `json:"failed"`
	Label    string `json:"label"`
}

// QueueStatus is a per-pack import status overlay.
type QueueStatus struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Path    string `json:"path,omitempty"`
}

// Session holds application state for the desktop UI.
type Session struct {
	mu          sync.Mutex
	dialogs     Dialogs
	roots       detect.Roots
	cacheDir    string
	installs    []detect.Install
	selected    string
	targetDir   string
	rpPath      string
	packCount   int
	queue       []pack.Info
	status      map[string]QueueStatus
	overwrite   bool
	importing   bool
	progress    Progress
	log         []string
	restartHint bool
}

// New creates a session and scans for Bedrock installs.
func New(dialogs Dialogs, roots detect.Roots) (*Session, error) {
	cache, err := os.MkdirTemp("", "bedrock-pack-importer-*")
	if err != nil {
		return nil, err
	}
	s := &Session{
		dialogs:  dialogs,
		roots:    roots,
		cacheDir: cache,
		status:   map[string]QueueStatus{},
		log:      []string{"Ready. Drop .mcpack, .mcaddon, or .zip files to begin."},
	}
	s.RefreshInstalls()
	return s, nil
}

// Close removes temporary drop caches.
func (s *Session) Close() {
	s.mu.Lock()
	dir := s.cacheDir
	s.mu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// Snapshot returns a copy of UI state.
func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Session) snapshotLocked() Snapshot {
	queue := make([]pack.Info, len(s.queue))
	copy(queue, s.queue)
	installs := make([]detect.Install, len(s.installs))
	copy(installs, s.installs)
	log := make([]string, len(s.log))
	copy(log, s.log)
	return Snapshot{
		Installs:          installs,
		SelectedID:        s.selected,
		TargetDir:         s.targetDir,
		ResourcePacks:     s.rpPath,
		PackCount:         s.packCount,
		Queue:             queue,
		OverwriteExisting: s.overwrite,
		Importing:         s.importing,
		Progress:          s.progress,
		Log:               log,
		RestartHint:       s.restartHint,
	}
}

// Statuses returns the current per-pack import statuses.
func (s *Session) Statuses() []QueueStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]QueueStatus, 0, len(s.status))
	for _, st := range s.status {
		out = append(out, st)
	}
	return out
}

// RefreshInstalls rescans Bedrock directories and auto-selects the best Release install.
func (s *Session) RefreshInstalls() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked()
	}
	keepCustom := ""
	if strings.HasPrefix(s.selected, "custom|") {
		keepCustom = strings.TrimPrefix(s.selected, "custom|")
	}
	s.installs = detect.Scan(s.roots)
	if keepCustom != "" {
		custom := detect.CustomInstall(keepCustom)
		s.installs = append([]detect.Install{custom}, s.installs...)
		s.applyInstallLocked(custom)
		s.targetDir = keepCustom
		if custom.ResourcePacks != "" {
			s.rpPath = custom.ResourcePacks
		}
		s.packCount = custom.PackCount
		s.appendLogLocked("Rescanned installs and kept custom folder: " + keepCustom)
		return s.snapshotLocked()
	}
	if best := detect.Best(s.installs); best != nil {
		s.applyInstallLocked(*best)
		s.appendLogLocked("Detected " + best.Label + " at " + best.ResourcePacks)
	} else if s.targetDir == "" {
		s.appendLogLocked("No Minecraft Bedrock install detected. Use Browse to choose a com.mojang folder.")
	}
	return s.snapshotLocked()
}

func (s *Session) applyInstallLocked(in detect.Install) {
	s.selected = in.ID
	s.targetDir = in.ComMojang
	s.rpPath = in.ResourcePacks
	s.packCount = in.PackCount
	s.remarkDuplicatesLocked()
}

// SelectInstall chooses a detected installation by id.
func (s *Session) SelectInstall(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked(), fmt.Errorf("import already running")
	}
	for _, in := range s.installs {
		if in.ID == id {
			s.applyInstallLocked(in)
			s.appendLogLocked("Using " + in.Label)
			return s.snapshotLocked(), nil
		}
	}
	return s.snapshotLocked(), fmt.Errorf("unknown install")
}

// BrowseTarget opens the native folder picker and uses the chosen directory.
func (s *Session) BrowseTarget() (Snapshot, error) {
	if s.Snapshot().Importing {
		return s.Snapshot(), fmt.Errorf("import already running")
	}
	if s.dialogs == nil {
		return s.Snapshot(), fmt.Errorf("folder picker unavailable")
	}
	path, err := s.dialogs.PickFolder("Choose a Minecraft com.mojang or resource_packs folder")
	if err != nil {
		return s.Snapshot(), err
	}
	return s.SetCustomTarget(path), nil
}

// SetCustomTarget points the importer at a user-chosen directory.
func (s *Session) SetCustomTarget(path string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked()
	}
	custom := detect.CustomInstall(path)
	s.installs = append([]detect.Install{custom}, filterCustom(s.installs)...)
	s.applyInstallLocked(custom)
	s.targetDir = path
	if custom.ResourcePacks != "" {
		s.rpPath = custom.ResourcePacks
	}
	s.packCount = custom.PackCount
	s.appendLogLocked("Custom folder: " + path)
	s.remarkDuplicatesLocked()
	return s.snapshotLocked()
}

func filterCustom(in []detect.Install) []detect.Install {
	out := make([]detect.Install, 0, len(in))
	for _, i := range in {
		if i.Kind != detect.KindCustom {
			out = append(out, i)
		}
	}
	return out
}

// OpenTarget opens the resolved resource_packs folder, creating it if needed.
func (s *Session) OpenTarget() error {
	s.mu.Lock()
	path := s.rpPath
	if path == "" {
		path = s.targetDir
	}
	s.mu.Unlock()
	if path == "" {
		return fmt.Errorf("no folder selected")
	}
	_ = os.MkdirAll(path, 0o755)
	if s.dialogs == nil {
		return fmt.Errorf("open folder unavailable")
	}
	return s.dialogs.OpenFolder(path)
}

// AddPackFiles opens the native multi-file picker and queues the chosen archives.
func (s *Session) AddPackFiles() (Snapshot, error) {
	if s.dialogs == nil {
		return s.Snapshot(), fmt.Errorf("file picker unavailable")
	}
	paths, err := s.dialogs.PickPackFiles()
	if err != nil {
		return s.Snapshot(), err
	}
	return s.AddPaths(paths)
}

// AddPackFolder opens a folder picker and scans it for pack archives.
func (s *Session) AddPackFolder() (Snapshot, error) {
	if s.dialogs == nil {
		return s.Snapshot(), fmt.Errorf("folder picker unavailable")
	}
	path, err := s.dialogs.PickFolder("Choose a folder of .mcpack, .mcaddon, or .zip files")
	if err != nil {
		return s.Snapshot(), err
	}
	return s.AddPaths([]string{path})
}

// AddPaths inspects files or folders and appends packs to the queue.
func (s *Session) AddPaths(paths []string) (Snapshot, error) {
	s.mu.Lock()
	busy := s.importing
	s.mu.Unlock()
	if busy {
		return s.Snapshot(), fmt.Errorf("import already running")
	}
	var added []pack.Info
	var firstErr error
	for _, p := range paths {
		infos, err := pack.InspectPath(p)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			s.logLine("Could not inspect " + filepath.Base(p) + ": " + err.Error())
			continue
		}
		added = append(added, infos...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked(), fmt.Errorf("import already running")
	}
	s.queue = append(s.queue, added...)
	s.remarkDuplicatesLocked()
	if len(added) > 0 {
		s.appendLogLocked(fmt.Sprintf("Queued %d pack(s).", len(added)))
	}
	if len(added) == 0 && firstErr != nil {
		return s.snapshotLocked(), firstErr
	}
	return s.snapshotLocked(), nil
}

// AddDroppedFile stores uploaded bytes and inspects the resulting archive.
func (s *Session) AddDroppedFile(name string, r io.Reader) (Snapshot, error) {
	s.mu.Lock()
	if s.importing {
		s.mu.Unlock()
		return s.snapshotLocked(), fmt.Errorf("import already running")
	}
	cache := s.cacheDir
	s.mu.Unlock()
	safe := droppedBaseName(name)
	if safe == "" || safe == "." || safe == ".." {
		safe = "dropped.mcpack"
	}
	dir, err := os.MkdirTemp(cache, "drop-*")
	if err != nil {
		return s.Snapshot(), err
	}
	dst := filepath.Join(dir, uniqueName(safe))
	f, err := os.Create(dst)
	if err != nil {
		return s.Snapshot(), err
	}
	_, copyErr := io.Copy(f, r)
	closeErr := f.Close()
	if copyErr != nil {
		return s.Snapshot(), copyErr
	}
	if closeErr != nil {
		return s.Snapshot(), closeErr
	}
	if pack.IsArchive(safe) {
		return s.AddPaths([]string{dst})
	}
	return s.Snapshot(), fmt.Errorf("unsupported dropped file: %s", safe)
}

func uniqueName(name string) string {
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, ":", "_")
	if name == "" {
		return "dropped.mcpack"
	}
	return name
}

func droppedBaseName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	return filepath.Base(name)
}

// Remove deletes one queued pack.
func (s *Session) Remove(id string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked()
	}
	out := make([]pack.Info, 0, len(s.queue))
	for _, p := range s.queue {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.queue = out
	delete(s.status, id)
	return s.snapshotLocked()
}

// Clear empties the queue.
func (s *Session) Clear() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked()
	}
	s.queue = nil
	s.status = map[string]QueueStatus{}
	s.progress = Progress{}
	s.appendLogLocked("Queue cleared.")
	return s.snapshotLocked()
}

// SetOverwrite toggles overwrite vs skip for duplicates.
func (s *Session) SetOverwrite(v bool) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.importing {
		return s.snapshotLocked()
	}
	s.overwrite = v
	return s.snapshotLocked()
}

// StartImport begins a batch import on a background goroutine.
func (s *Session) StartImport() error {
	s.mu.Lock()
	if s.importing {
		s.mu.Unlock()
		return fmt.Errorf("import already running")
	}
	if s.targetDir == "" {
		s.mu.Unlock()
		return fmt.Errorf("choose a Minecraft packs folder first")
	}
	if len(s.queue) == 0 {
		s.mu.Unlock()
		return fmt.Errorf("queue is empty")
	}
	s.importing = true
	s.restartHint = false
	s.progress = Progress{Total: len(s.queue), Label: "Starting import…"}
	packs := make([]pack.Info, len(s.queue))
	copy(packs, s.queue)
	opt := importer.Options{TargetDir: s.targetDir, OverwriteExisting: s.overwrite}
	for _, p := range packs {
		s.status[p.ID] = QueueStatus{ID: p.ID, Status: "Queued"}
	}
	s.appendLogLocked(fmt.Sprintf("Importing %d pack(s) into %s", len(packs), s.targetDir))
	s.mu.Unlock()

	go s.runImport(packs, opt)
	return nil
}

func (s *Session) runImport(packs []pack.Info, opt importer.Options) {
	imported, skipped, failed := 0, 0, 0
	for i, p := range packs {
		s.mu.Lock()
		s.status[p.ID] = QueueStatus{ID: p.ID, Status: "Importing"}
		s.progress = Progress{
			Current: i, Total: len(packs), Imported: imported, Skipped: skipped, Failed: failed,
			Label: "Importing " + p.PackName,
		}
		s.mu.Unlock()

		res := importer.Import(p, opt)
		switch res.Status {
		case "Imported":
			imported++
		case "Skipped":
			skipped++
		default:
			failed++
		}

		s.mu.Lock()
		s.status[p.ID] = QueueStatus{ID: p.ID, Status: res.Status, Message: res.Message, Path: res.Path}
		s.progress = Progress{
			Current: i + 1, Total: len(packs), Imported: imported, Skipped: skipped, Failed: failed,
			Label: res.Status + ": " + p.PackName,
		}
		msg := res.Status + " " + p.PackName
		if res.Path != "" {
			msg += " → " + res.Path
		}
		if res.Message != "" {
			msg += " (" + res.Message + ")"
		}
		s.appendLogLocked(msg)
		s.mu.Unlock()
	}

	s.mu.Lock()
	s.importing = false
	s.progress.Label = fmt.Sprintf("Done. %d imported, %d skipped, %d failed.", imported, skipped, failed)
	s.appendLogLocked(s.progress.Label)
	if imported > 0 {
		s.restartHint = true
		s.appendLogLocked("Restart Minecraft if it's currently open so newly imported packs show up in Settings → Global Resources.")
	}
	if s.rpPath != "" {
		s.packCount = detect.CountPacks(s.rpPath)
	}
	s.remarkDuplicatesLocked()
	s.mu.Unlock()
}

func (s *Session) remarkDuplicatesLocked() {
	if s.targetDir == "" {
		return
	}
	target := s.targetDir
	s.queue = pack.MarkDuplicates(s.queue, func(info pack.Info) string {
		return importer.DestDir(target, info.PackTypeFolder)
	})
}

func (s *Session) logLine(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLogLocked(line)
}

func (s *Session) appendLogLocked(line string) {
	s.log = append(s.log, line)
	if len(s.log) > 400 {
		s.log = s.log[len(s.log)-400:]
	}
}

// SeedPreview fills the session with demo installs and queued packs for screenshots.
func (s *Session) SeedPreview(install detect.Install, packs []pack.Info) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.installs = []detect.Install{install}
	s.applyInstallLocked(install)
	s.queue = packs
	s.remarkDuplicatesLocked()
	s.appendLogLocked("Preview session loaded.")
}
