package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/portfolio/folder-sync/internal/store"
	syncer "github.com/portfolio/folder-sync/internal/sync"
)

type Server struct {
	DataDir string
	Store   *store.Store
	mux     *http.ServeMux
}

func New(dataDir string, st *store.Store) *Server {
	s := &Server{DataDir: dataDir, Store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("/files/", s.handleFile)
	s.mux.HandleFunc("/meta/", s.handleMeta)
	s.mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func (s *Server) relFromPrefix(r *http.Request, prefix string) (string, error) {
	rel := strings.TrimPrefix(r.URL.Path, prefix)
	rel = strings.ReplaceAll(rel, "%2F", "/")
	if rel == "" || strings.Contains(rel, "..") {
		return "", fmt.Errorf("invalid path")
	}
	return rel, nil
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	rel, err := s.relFromPrefix(r, "/meta/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, err := s.Store.Get(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if m == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m)
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	rel, err := s.relFromPrefix(r, "/files/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.getFile(w, r, rel)
	case http.MethodPut:
		s.putFile(w, r, rel)
	case http.MethodDelete:
		s.deleteFile(w, r, rel)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) absPath(rel string) string {
	return filepath.Join(s.DataDir, filepath.FromSlash(rel))
}

func (s *Server) getFile(w http.ResponseWriter, r *http.Request, rel string) {
	data, err := os.ReadFile(s.absPath(rel))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(data)
}

func (s *Server) putFile(w http.ResponseWriter, r *http.Request, rel string) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	modUnix := time.Now().UTC()
	if v := r.Header.Get("X-Mod-Time"); v != "" {
		var sec int64
		fmt.Sscanf(v, "%d", &sec)
		if sec > 0 {
			modUnix = time.Unix(sec, 0).UTC()
		}
	}
	existing, _ := s.Store.Get(rel)
	incoming := &store.FileMeta{
		RelPath: rel,
		Hash:    syncer.ContentHash(data),
		ModTime: modUnix,
		Size:    int64(len(data)),
	}
	if existing != nil && !store.ShouldAcceptRemote(existing, incoming) {
		http.Error(w, "conflict: local server copy is newer", http.StatusConflict)
		return
	}
	abs := s.absPath(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.WriteFile(abs, data, 0644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	incoming.UpdatedAt = time.Now().UTC()
	if err := s.Store.Upsert(*incoming); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request, rel string) {
	_ = os.Remove(s.absPath(rel))
	_ = s.Store.Delete(rel)
	w.WriteHeader(http.StatusNoContent)
}
