// Package check verifies a list of extracted Markdown links: remote
// http/https URLs are checked concurrently over HTTP, and local links are
// checked for file existence relative to the Markdown file that referenced
// them.
package check

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Async360/linkrot/internal/extract"
)

// Options controls how the checker behaves.
type Options struct {
	// Timeout is the per-request HTTP timeout used for remote link checks.
	Timeout time.Duration
	// Concurrency is the number of worker goroutines used to check remote
	// links in parallel. Values less than 1 are treated as 1.
	Concurrency int
}

// Result is the outcome of checking a single Link.
type Result struct {
	Link   extract.Link
	OK     bool
	Reason string // human-readable failure reason; empty when OK is true
}

// Run checks every link and returns one Result per link, in the same order
// as the input slice. Remote checks are distributed across a bounded pool of
// worker goroutines; local checks run inline since they're cheap.
func Run(links []extract.Link, opts Options) []Result {
	results := make([]Result, len(links))
	if len(links) == 0 {
		return results
	}

	workers := opts.Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > len(links) {
		workers = len(links)
	}

	client := &http.Client{Timeout: opts.Timeout}

	type job struct {
		idx  int
		link extract.Link
	}

	jobs := make(chan job)
	done := make(chan struct{})

	for w := 0; w < workers; w++ {
		go func() {
			for j := range jobs {
				results[j.idx] = checkOne(client, j.link)
			}
			done <- struct{}{}
		}()
	}

	go func() {
		for i, l := range links {
			jobs <- job{idx: i, link: l}
		}
		close(jobs)
	}()

	for w := 0; w < workers; w++ {
		<-done
	}

	return results
}

func checkOne(client *http.Client, link extract.Link) Result {
	if link.Type == extract.Remote {
		ok, reason := checkRemote(client, link.URL)
		return Result{Link: link, OK: ok, Reason: reason}
	}

	target := link.URL
	if idx := strings.Index(target, "#"); idx >= 0 {
		target = target[:idx]
	}
	if target == "" {
		// A same-file fragment (e.g. "other.md#section" with the file part
		// empty) has nothing to check; anchors are out of scope.
		return Result{Link: link, OK: true}
	}

	resolved := filepath.Join(filepath.Dir(link.File), target)
	ok, reason := checkLocal(resolved)
	return Result{Link: link, OK: ok, Reason: reason}
}

// checkLocal verifies that path exists on disk.
func checkLocal(path string) (bool, string) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, "file not found"
		}
		return false, err.Error()
	}
	return true, ""
}

// checkRemote checks a remote URL, trying HEAD first and falling back to GET
// when the server doesn't handle HEAD well (405/501, or any other non-2xx/3xx
// response, since some servers respond to HEAD differently than GET). Each
// request gets one retry on a transient network error.
func checkRemote(client *http.Client, target string) (bool, string) {
	resp, err := requestWithRetry(client, http.MethodHead, target)
	if err != nil {
		return false, cleanErr(err)
	}
	drainAndClose(resp)

	if resp.StatusCode < 400 {
		return true, ""
	}

	// HEAD failed or isn't well supported; confirm with GET before reporting
	// the link as broken.
	resp, err = requestWithRetry(client, http.MethodGet, target)
	if err != nil {
		return false, cleanErr(err)
	}
	defer drainAndClose(resp)

	if resp.StatusCode >= 400 {
		return false, resp.Status
	}
	return true, ""
}

func requestWithRetry(client *http.Client, method, target string) (*http.Response, error) {
	resp, err := doRequest(client, method, target)
	if err != nil {
		// One retry on a transient network error.
		resp, err = doRequest(client, method, target)
	}
	return resp, err
}

func doRequest(client *http.Client, method, target string) (*http.Response, error) {
	req, err := http.NewRequest(method, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "linkrot/1.0 (+https://github.com/Async360/linkrot)")
	return client.Do(req)
}

func drainAndClose(resp *http.Response) {
	if resp == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
}

// cleanErr strips Go's verbose "Head \"url\": " / "Get \"url\": " wrapper off
// network errors so reasons read like "connection refused" rather than a
// full URL error dump.
func cleanErr(err error) string {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err.Error()
	}
	return err.Error()
}
