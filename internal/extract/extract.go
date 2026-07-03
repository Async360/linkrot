// Package extract finds Markdown links (and image references) in files or
// directory trees, classifying each one as a remote (http/https) link or a
// local relative file link. Links inside fenced code blocks are ignored so
// that example URLs in code samples don't get reported as broken.
package extract

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Type identifies whether a Link points at a remote resource or a local file.
type Type int

const (
	Remote Type = iota
	Local
)

func (t Type) String() string {
	if t == Remote {
		return "remote"
	}
	return "local"
}

// Link is a single Markdown link or image reference found in a file.
type Link struct {
	File    string // path to the Markdown file the link was found in
	Line    int    // 1-indexed line number within File
	Text    string // link/alt text
	URL     string // the raw link target, title text stripped
	Type    Type
	IsImage bool
}

var (
	// Matches a fenced code block delimiter: three or more backticks or
	// tildes, optionally indented. CommonMark also requires the closing
	// fence to use the same character, but tracking that distinction isn't
	// necessary for our purposes -- any fence line toggles the state.
	fenceRe = regexp.MustCompile("^\\s*(`{3,}|~{3,})")

	// Matches [text](target) and ![alt](target). The target is captured
	// raw (it may still contain a title and/or angle brackets) and is
	// cleaned up by parseLinkTarget.
	linkRe = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)]+)\)`)

	// Matches a URI scheme prefix (e.g. "ftp:", "tel:", "data:") of at
	// least two characters, so a single-letter Windows drive path like
	// "C:\Users" isn't mistaken for a scheme.
	schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]+:`)
)

// FromContent scans Markdown source and returns every link/image reference
// found outside of fenced code blocks. file is recorded on each Link and is
// also used later to resolve local links relative to its directory; it isn't
// read here.
func FromContent(file string, content []byte) []Link {
	var links []Link

	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	inFence := false
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()

		if fenceRe.MatchString(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		for _, m := range linkRe.FindAllStringSubmatch(line, -1) {
			isImage := m[1] == "!"
			text := m[2]
			target := parseLinkTarget(m[3])
			if target == "" {
				continue
			}

			typ, skip := classify(target)
			if skip {
				continue
			}

			links = append(links, Link{
				File:    file,
				Line:    lineNo,
				Text:    text,
				URL:     target,
				Type:    typ,
				IsImage: isImage,
			})
		}
	}

	return links
}

// parseLinkTarget cleans up the raw text captured between the parentheses of
// a Markdown link, stripping an optional "title" suffix and unwrapping
// <angle-bracket> targets.
func parseLinkTarget(raw string) string {
	raw = strings.TrimSpace(raw)

	if strings.HasPrefix(raw, "<") {
		if idx := strings.Index(raw, ">"); idx >= 0 {
			return raw[1:idx]
		}
	}

	if idx := strings.IndexAny(raw, " \t"); idx >= 0 {
		return raw[:idx]
	}

	return raw
}

// classify determines whether a link target is a remote URL or a local file
// path, and reports whether it should be skipped entirely (mailto: links and
// bare same-page fragments, which we can't meaningfully check).
func classify(target string) (typ Type, skip bool) {
	lower := strings.ToLower(target)

	switch {
	case strings.HasPrefix(lower, "mailto:"):
		return Local, true
	case strings.HasPrefix(target, "#"):
		return Local, true
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return Remote, false
	case schemeRe.MatchString(target):
		// Some other URL scheme (ftp:, tel:, data:, ...) -- out of scope.
		return Local, true
	default:
		return Local, false
	}
}

// FromFile reads a single Markdown file and extracts its links.
func FromFile(path string) ([]Link, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return FromContent(path, content), nil
}

// FromPath extracts links from a single Markdown file, or recursively from
// every .md/.markdown file under a directory.
func FromPath(root string) ([]Link, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		return FromFile(root)
	}

	var all []Link
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".md", ".markdown":
		default:
			return nil
		}

		links, ferr := FromFile(p)
		if ferr != nil {
			return ferr
		}
		all = append(all, links...)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return all, nil
}
