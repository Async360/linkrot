package check

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Async360/linkrot/internal/extract"
)

func defaultOpts() Options {
	return Options{Timeout: 5 * time.Second, Concurrency: 4}
}

func TestRun_RemoteOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	links := []extract.Link{{File: "doc.md", Line: 1, URL: srv.URL, Type: extract.Remote}}
	results := Run(links, defaultOpts())

	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if !results[0].OK {
		t.Errorf("expected OK, got failure: %s", results[0].Reason)
	}
}

func TestRun_RemoteNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	links := []extract.Link{{File: "doc.md", Line: 1, URL: srv.URL, Type: extract.Remote}}
	results := Run(links, defaultOpts())

	if results[0].OK {
		t.Fatalf("expected failure for 404 response, got OK")
	}
	if results[0].Reason != "404 Not Found" {
		t.Errorf("Reason = %q, want %q", results[0].Reason, "404 Not Found")
	}
}

func TestRun_RemoteHeadUnsupportedFallsBackToGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	links := []extract.Link{{File: "doc.md", Line: 1, URL: srv.URL, Type: extract.Remote}}
	results := Run(links, defaultOpts())

	if !results[0].OK {
		t.Fatalf("expected GET fallback to succeed, got failure: %s", results[0].Reason)
	}
}

func TestRun_RemoteConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := srv.URL
	srv.Close() // nothing is listening on this address/port anymore

	links := []extract.Link{{File: "doc.md", Line: 1, URL: deadURL, Type: extract.Remote}}
	results := Run(links, defaultOpts())

	if results[0].OK {
		t.Fatalf("expected failure for closed connection, got OK")
	}
	if results[0].Reason == "" {
		t.Errorf("expected a non-empty reason for connection failure")
	}
}

func TestRun_LocalFileExists(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "doc.md")
	targetPath := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(targetPath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	links := []extract.Link{{File: mdPath, Line: 1, URL: "./target.txt", Type: extract.Local}}
	results := Run(links, defaultOpts())

	if !results[0].OK {
		t.Errorf("expected local file to be found, got failure: %s", results[0].Reason)
	}
}

func TestRun_LocalFileMissing(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "doc.md")

	links := []extract.Link{{File: mdPath, Line: 1, URL: "./does-not-exist.txt", Type: extract.Local}}
	results := Run(links, defaultOpts())

	if results[0].OK {
		t.Fatalf("expected missing local file to be reported broken")
	}
	if results[0].Reason != "file not found" {
		t.Errorf("Reason = %q, want %q", results[0].Reason, "file not found")
	}
}

func TestRun_LocalFileWithFragmentExists(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "doc.md")
	targetPath := filepath.Join(dir, "target.md")
	if err := os.WriteFile(targetPath, []byte("# hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	links := []extract.Link{{File: mdPath, Line: 1, URL: "./target.md#section", Type: extract.Local}}
	results := Run(links, defaultOpts())

	if !results[0].OK {
		t.Errorf("expected fragment to be stripped before checking file, got failure: %s", results[0].Reason)
	}
}

func TestRun_PreservesOrderAndHandlesMixedLinks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := t.TempDir()
	mdPath := filepath.Join(dir, "doc.md")

	links := []extract.Link{
		{File: mdPath, Line: 1, URL: "./missing.txt", Type: extract.Local},
		{File: mdPath, Line: 2, URL: srv.URL, Type: extract.Remote},
		{File: mdPath, Line: 3, URL: "./missing2.txt", Type: extract.Local},
	}
	results := Run(links, defaultOpts())

	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	for i, want := range []struct {
		line int
		ok   bool
	}{{1, false}, {2, true}, {3, false}} {
		if results[i].Link.Line != want.line {
			t.Errorf("result %d has Line %d, want %d (order not preserved)", i, results[i].Link.Line, want.line)
		}
		if results[i].OK != want.ok {
			t.Errorf("result %d OK = %v, want %v", i, results[i].OK, want.ok)
		}
	}
}
