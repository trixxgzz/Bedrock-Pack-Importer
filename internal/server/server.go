package server

import (
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/trix-bt287/bedrock-pack-importer/internal/session"
	"github.com/trix-bt287/bedrock-pack-importer/internal/winapi"
	"github.com/trix-bt287/bedrock-pack-importer/ui"
)

// Server is the local UI + JSON API host.
type Server struct {
	Session *session.Session
	http    *http.Server
	ln      net.Listener
}

type stateResponse struct {
	session.Snapshot
	Statuses []session.QueueStatus `json:"statuses"`
}

// Start listens on localhost and serves the embedded UI.
func Start(sess *session.Session) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{Session: sess, ln: ln}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(ui.FS))))
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/detect", s.handleDetect)
	mux.HandleFunc("/api/select-install", s.handleSelect)
	mux.HandleFunc("/api/browse-target", s.handleBrowseTarget)
	mux.HandleFunc("/api/open-folder", s.handleOpenFolder)
	mux.HandleFunc("/api/add-packs", s.handleAddPacks)
	mux.HandleFunc("/api/add-folder", s.handleAddFolder)
	mux.HandleFunc("/api/drop", s.handleDrop)
	mux.HandleFunc("/api/remove", s.handleRemove)
	mux.HandleFunc("/api/clear", s.handleClear)
	mux.HandleFunc("/api/overwrite", s.handleOverwrite)
	mux.HandleFunc("/api/import", s.handleImport)
	s.http = &http.Server{Handler: mux}
	go func() { _ = s.http.Serve(ln) }()
	return s, nil
}

// URL is the local UI address.
func (s *Server) URL() string {
	return "http://" + s.ln.Addr().String() + "/"
}

// Close shuts down the HTTP server.
func (s *Server) Close() error {
	return s.http.Close()
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(ui.FS, "index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, stateResponse{Snapshot: s.Session.Snapshot(), Statuses: s.Session.Statuses()})
}

func (s *Server) handleDetect(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, stateResponse{Snapshot: s.Session.RefreshInstalls(), Statuses: s.Session.Statuses()})
}

func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	snap, err := s.Session.SelectInstall(body.ID)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: snap, Statuses: s.Session.Statuses()})
}

func (s *Server) handleBrowseTarget(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Session.BrowseTarget()
	if err != nil {
		writeDialogErr(w, err)
		return
	}
	writeJSON(w, stateResponse{Snapshot: snap, Statuses: s.Session.Statuses()})
}

func (s *Server) handleOpenFolder(w http.ResponseWriter, r *http.Request) {
	if err := s.Session.OpenTarget(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: s.Session.Snapshot(), Statuses: s.Session.Statuses()})
}

func (s *Server) handleAddPacks(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Session.AddPackFiles()
	if err != nil {
		writeDialogErr(w, err)
		return
	}
	writeJSON(w, stateResponse{Snapshot: snap, Statuses: s.Session.Statuses()})
}

func (s *Server) handleAddFolder(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Session.AddPackFolder()
	if err != nil {
		writeDialogErr(w, err)
		return
	}
	writeJSON(w, stateResponse{Snapshot: snap, Statuses: s.Session.Statuses()})
}

func (s *Server) handleDrop(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if r.MultipartForm == nil {
		http.Error(w, "no files uploaded", 400)
		return
	}
	files := r.MultipartForm.File["files"]
	var firstErr error
	added := 0
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		_, err = s.Session.AddDroppedFile(fh.Filename, f)
		_ = f.Close()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		added++
	}
	if added == 0 && firstErr != nil {
		http.Error(w, firstErr.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: s.Session.Snapshot(), Statuses: s.Session.Statuses()})
}

func (s *Server) handleRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: s.Session.Remove(body.ID), Statuses: s.Session.Statuses()})
}

func (s *Server) handleClear(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, stateResponse{Snapshot: s.Session.Clear(), Statuses: s.Session.Statuses()})
}

func (s *Server) handleOverwrite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Overwrite bool `json:"overwrite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: s.Session.SetOverwrite(body.Overwrite), Statuses: s.Session.Statuses()})
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if err := s.Session.StartImport(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, stateResponse{Snapshot: s.Session.Snapshot(), Statuses: s.Session.Statuses()})
}

func writeDialogErr(w http.ResponseWriter, err error) {
	if winapi.IsCancelled(err) || strings.Contains(strings.ToLower(err.Error()), "cancel") {
		writeJSON(w, map[string]any{"cancelled": true})
		return
	}
	http.Error(w, err.Error(), 400)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
