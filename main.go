// Command linkrot finds broken links in a directory of Markdown files: dead
// remote URLs and broken relative file links. It exits non-zero when broken
// links are found, so it can be used as a CI gate against documentation rot.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"time"

	"github.com/Async360/linkrot/internal/check"
	"github.com/Async360/linkrot/internal/extract"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// regexpList implements flag.Value so --skip can be passed multiple times.
type regexpList []*regexp.Regexp

func (r *regexpList) String() string {
	return ""
}

func (r *regexpList) Set(v string) error {
	re, err := regexp.Compile(v)
	if err != nil {
		return fmt.Errorf("invalid --skip pattern %q: %w", v, err)
	}
	*r = append(*r, re)
	return nil
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("linkrot", flag.ContinueOnError)
	fs.SetOutput(stderr)

	timeout := fs.Duration("timeout", 10*time.Second, "HTTP timeout for remote link checks")
	concurrency := fs.Int("concurrency", 10, "number of concurrent remote link checks")
	format := fs.String("format", "text", "output format: text or json")
	var skips regexpList
	fs.Var(&skips, "skip", "regex pattern; URLs matching it are excluded from checks (repeatable)")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "linkrot finds broken links in Markdown files.\n\n")
		fmt.Fprintf(stderr, "usage: linkrot [flags] <file-or-directory>\n\nflags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "error: expected exactly one path argument")
		fs.Usage()
		return 2
	}

	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "error: invalid --format %q (must be \"text\" or \"json\")\n", *format)
		return 2
	}

	if *concurrency < 1 {
		fmt.Fprintln(stderr, "error: --concurrency must be at least 1")
		return 2
	}

	path := fs.Arg(0)
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	links, err := extract.FromPath(path)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	links = filterSkipped(links, skips)

	results := check.Run(links, check.Options{
		Timeout:     *timeout,
		Concurrency: *concurrency,
	})

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Link.File != results[j].Link.File {
			return results[i].Link.File < results[j].Link.File
		}
		return results[i].Link.Line < results[j].Link.Line
	})

	broken := 0
	for _, r := range results {
		if !r.OK {
			broken++
		}
	}

	if *format == "json" {
		writeJSON(stdout, results, broken)
	} else {
		writeText(stdout, results, broken)
	}

	if broken > 0 {
		return 1
	}
	return 0
}

func filterSkipped(links []extract.Link, skips regexpList) []extract.Link {
	if len(skips) == 0 {
		return links
	}
	out := make([]extract.Link, 0, len(links))
	for _, l := range links {
		skip := false
		for _, re := range skips {
			if re.MatchString(l.URL) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, l)
		}
	}
	return out
}

func writeText(w io.Writer, results []check.Result, broken int) {
	for _, r := range results {
		if r.OK {
			continue
		}
		fmt.Fprintf(w, "%s:%d: %s -> %s\n", r.Link.File, r.Link.Line, r.Link.URL, r.Reason)
	}

	if broken == 0 {
		fmt.Fprintf(w, "linkrot: all %d link(s) OK\n", len(results))
		return
	}
	fmt.Fprintf(w, "\nlinkrot: %d of %d link(s) broken\n", broken, len(results))
}

type jsonResult struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	URL    string `json:"url"`
	Type   string `json:"type"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

type jsonReport struct {
	Checked int          `json:"checked"`
	Broken  int          `json:"broken"`
	Results []jsonResult `json:"results"`
}

func writeJSON(w io.Writer, results []check.Result, broken int) {
	report := jsonReport{
		Checked: len(results),
		Broken:  broken,
		Results: make([]jsonResult, 0, len(results)),
	}
	for _, r := range results {
		report.Results = append(report.Results, jsonResult{
			File:   r.Link.File,
			Line:   r.Link.Line,
			URL:    r.Link.URL,
			Type:   r.Link.Type.String(),
			OK:     r.OK,
			Reason: r.Reason,
		})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)
}
