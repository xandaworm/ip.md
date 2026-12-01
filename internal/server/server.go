package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html/template"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML string

var indexTmpl = template.Must(template.New("index").Parse(indexHTML))

// BuildFunc turns a project folder into SVG.
type BuildFunc func(dir string) ([]byte, error)

// Server rebuilds the diagram when files change and pushes updates to
// open browser tabs over Server-Sent Events.
type Server struct {
	dir   string
	build BuildFunc

	mu      sync.Mutex
	svg     []byte // last good diagram, kept while the files have errors
	err     error  // error from the latest build, nil if it worked
	version int    // bumps on every rebuild
	print   uint64 // fingerprint of the files at the latest build
	subs    map[chan int]struct{}
}

// New makes a server for dir. Call Rebuild once before serving.
func New(dir string, build BuildFunc) *Server {
	return &Server{dir: dir, build: build, subs: map[chan int]struct{}{}}
}

// Rebuild builds the diagram now and tells every open tab.
func (s *Server) Rebuild() {
	print, _ := fingerprint(s.dir)
	svg, err := s.build(s.dir)

	s.mu.Lock()
	s.print = print
	s.err = err
	if err == nil {
		s.svg = svg
	}
	s.version++
	v := s.version
	for ch := range s.subs {
		select {
		case ch <- v:
		default: // tab is behind; it fetches the latest state anyway
		}
	}
	s.mu.Unlock()
}

// Err returns the error from the latest build.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Watch polls the folder and rebuilds when a .md file is added, removed or
// saved. Polling keeps it dependency-free and works the same on every OS.
func (s *Server) Watch(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.checkOnce()
		}
	}
}

// checkOnce rebuilds if the files changed since the last build.
func (s *Server) checkOnce() bool {
	print, err := fingerprint(s.dir)
	if err != nil {
		return false
	}
	s.mu.Lock()
	same := print == s.print
	s.mu.Unlock()
	if same {
		return false
	}
	s.Rebuild()
	return true
}

// fingerprint hashes the path, size and modification time of every .md file.
func fingerprint(dir string) (uint64, error) {
	var lines []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("%s|%d|%d", p, info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		return 0, err
	}
	sort.Strings(lines)
	h := fnv.New64a()
	for _, l := range lines {
		h.Write([]byte(l))
		h.Write([]byte{0})
	}
	return h.Sum64(), nil
}

// Handler serves the preview page, the current diagram and the event stream.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /diagram", s.handleDiagram)
	mux.HandleFunc("GET /diagram.svg", s.handleSVG)
	mux.HandleFunc("GET /events", s.handleEvents)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	indexTmpl.Execute(w, struct{ Dir string }{s.dir})
}

type state struct {
	Version int    `json:"version"`
	SVG     string `json:"svg"`
	Error   string `json:"error,omitempty"`
}

func (s *Server) handleDiagram(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	st := state{Version: s.version, SVG: string(s.svg)}
	if s.err != nil {
		st.Error = s.err.Error()
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(st)
}

// handleSVG serves the last good diagram, for saving or linking directly.
func (s *Server) handleSVG(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	svg := s.svg
	s.mu.Unlock()
	if svg == nil {
		http.Error(w, "no diagram yet: the files have errors", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(svg)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")

	ch := make(chan int, 1)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case v := <-ch:
			fmt.Fprintf(w, "data: %d\n\n", v)
			flusher.Flush()
		case <-keepAlive.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
