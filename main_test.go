package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_UsageErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"one", "two"},
		{"--format=xml", "."},
		{"--concurrency=0", "."},
		{"/path/does/not/exist"},
	}
	for _, args := range cases {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		if code != 2 {
			t.Errorf("run(%v) = %d, want 2 (usage error)", args, code)
		}
	}
}

func TestRun_NoBrokenLinksExitsZero(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "target.md"), []byte("# target"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := "[good](./target.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := run([]string{dir}, &out, &errOut)
	if code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "all 1 link(s) OK") {
		t.Errorf("output = %q, want it to mention all links OK", out.String())
	}
}

func TestRun_BrokenLinkExitsOne(t *testing.T) {
	dir := t.TempDir()
	doc := "[bad](./missing.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := run([]string{dir}, &out, &errOut)
	if code != 1 {
		t.Fatalf("run() = %d, want 1; stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "file not found") {
		t.Errorf("output = %q, want it to mention file not found", out.String())
	}
}

func TestRun_SkipFlagExcludesMatchingLinks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc := "[flaky](" + srv.URL + "/x)\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := run([]string{"--skip", "127.0.0.1", dir}, &out, &errOut)
	if code != 0 {
		t.Fatalf("run() with --skip = %d, want 0; stdout: %s stderr: %s", code, out.String(), errOut.String())
	}
}

func TestRun_JSONFormat(t *testing.T) {
	dir := t.TempDir()
	doc := "[bad](./missing.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code := run([]string{"--format=json", dir}, &out, &errOut)
	if code != 1 {
		t.Fatalf("run() = %d, want 1; stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"broken": 1`) {
		t.Errorf("json output = %s, want broken count of 1", out.String())
	}
	if !strings.HasPrefix(strings.TrimSpace(out.String()), "{") {
		t.Errorf("json output does not look like a JSON object: %s", out.String())
	}
}
