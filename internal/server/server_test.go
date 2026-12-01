package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBuild returns the file's contents as the "SVG", or an error if it says "bad".
func fakeBuild(dir string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(dir, "a.md"))
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(b), "bad") {
		return nil, errors.New("broken file")
	}
	return []byte("<svg>" + string(b) + "</svg>"), nil
}

func setup(t *testing.T, content string) (*Server, string, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, content)
	s := New(dir, fakeBuild)
	s.Rebuild()
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, dir, ts
}

func write(t *testing.T, dir, content string) {
	t.Helper()
	p := filepath.Join(dir, "a.md")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// Bump mtime so the change shows even on coarse filesystem clocks.
	future := time.Now().Add(time.Duration(len(content)) * time.Second)
	os.Chtimes(p, future, future)
}

func getState(t *testing.T, ts *httptest.Server) state {
	t.Helper()
	res, err := http.Get(ts.URL + "/diagram")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var st state
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestDiagramAndIndex(t *testing.T) {
	_, _, ts := setup(t, "one")
	if st := getState(t, ts); st.SVG != "<svg>one</svg>" || st.Error != "" {
		t.Errorf("state = %+v", st)
	}
	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Errorf("index: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestErrorKeepsLastGoodDiagram(t *testing.T) {
	s, dir, ts := setup(t, "one")
	write(t, dir, "bad!")
	if !s.checkOnce() {
		t.Fatal("change was not detected")
	}
	st := getState(t, ts)
	if st.SVG != "<svg>one</svg>" || st.Error != "broken file" {
		t.Errorf("state = %+v", st)
	}
	if s.checkOnce() {
		t.Error("rebuilt with no change")
	}
}

func TestEventsOnChange(t *testing.T) {
	s, dir, ts := setup(t, "one")
	res, err := http.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	r := bufio.NewReader(res.Body)
	if line, _ := r.ReadString('\n'); !strings.HasPrefix(line, ": connected") {
		t.Fatalf("first line = %q", line)
	}

	write(t, dir, "two!")
	s.checkOnce()

	got := make(chan string, 1)
	go func() {
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				got <- "error: " + err.Error()
				return
			}
			if strings.HasPrefix(line, "data: ") {
				got <- strings.TrimSpace(line)
				return
			}
		}
	}()
	select {
	case line := <-got:
		if line != "data: 2" {
			t.Errorf("event = %q, want data: 2", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
	}
	if st := getState(t, ts); st.SVG != "<svg>two!</svg>" {
		t.Errorf("svg = %q", st.SVG)
	}
}
