package extract

import (
	"os"
	"testing"
)

func TestFromContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []Link
	}{
		{
			name:    "simple local link",
			content: "See the [guide](./guide.md) for details.",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "guide", URL: "./guide.md", Type: Local, IsImage: false},
			},
		},
		{
			name:    "remote link",
			content: "Check [our site](https://example.com/page).",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "our site", URL: "https://example.com/page", Type: Remote, IsImage: false},
			},
		},
		{
			name:    "http (not https) remote link",
			content: "[legacy](http://example.com/old)",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "legacy", URL: "http://example.com/old", Type: Remote, IsImage: false},
			},
		},
		{
			name:    "image reference",
			content: "![a screenshot](./img/shot.png)",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "a screenshot", URL: "./img/shot.png", Type: Local, IsImage: true},
			},
		},
		{
			name:    "mailto link is skipped",
			content: "Email [me](mailto:person@example.com) any time.",
			want:    nil,
		},
		{
			name:    "bare fragment link is skipped",
			content: "Jump to [the section](#installation).",
			want:    nil,
		},
		{
			name:    "other scheme is skipped",
			content: "Call [us](tel:+15555550123).",
			want:    nil,
		},
		{
			name:    "link with a title is stripped to just the url",
			content: `[docs](https://example.com/docs "Project Docs")`,
			want: []Link{
				{File: "doc.md", Line: 1, Text: "docs", URL: "https://example.com/docs", Type: Remote, IsImage: false},
			},
		},
		{
			name:    "angle bracket target",
			content: "[weird](<https://example.com/has space>)",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "weird", URL: "https://example.com/has space", Type: Remote, IsImage: false},
			},
		},
		{
			name:    "multiple links on one line",
			content: "See [one](https://a.example) and [two](./b.md).",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "one", URL: "https://a.example", Type: Remote, IsImage: false},
				{File: "doc.md", Line: 1, Text: "two", URL: "./b.md", Type: Local, IsImage: false},
			},
		},
		{
			name: "links inside a fenced code block are excluded",
			content: "Intro text with a [real link](./real.md).\n" +
				"```\n" +
				"See [fake](./should-not-appear.md) and https://also-ignored.example\n" +
				"```\n" +
				"Outro [another real one](https://example.com/real).\n",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "real link", URL: "./real.md", Type: Local, IsImage: false},
				{File: "doc.md", Line: 5, Text: "another real one", URL: "https://example.com/real", Type: Remote, IsImage: false},
			},
		},
		{
			name: "tilde fences are also respected",
			content: "~~~\n" +
				"[fake](./nope.md)\n" +
				"~~~\n" +
				"[real](./yes.md)\n",
			want: []Link{
				{File: "doc.md", Line: 4, Text: "real", URL: "./yes.md", Type: Local, IsImage: false},
			},
		},
		{
			name: "unclosed fence excludes rest of file",
			content: "[before](./before.md)\n" +
				"```\n" +
				"[inside](./inside.md)\n",
			want: []Link{
				{File: "doc.md", Line: 1, Text: "before", URL: "./before.md", Type: Local, IsImage: false},
			},
		},
		{
			name:    "no links",
			content: "Just some plain prose with no links at all.",
			want:    nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FromContent("doc.md", []byte(tc.content))
			assertLinksEqual(t, tc.want, got)
		})
	}
}

func assertLinksEqual(t *testing.T, want, got []Link) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("got %d links, want %d\ngot:  %+v\nwant: %+v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d mismatch:\n got:  %+v\n want: %+v", i, got[i], want[i])
		}
	}
}

func TestFromFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/doc.md"
	content := "[link](./other.md)\n"
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}

	links, err := FromFile(path)
	if err != nil {
		t.Fatalf("FromFile: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("got %d links, want 1", len(links))
	}
	if links[0].File != path {
		t.Errorf("File = %q, want %q", links[0].File, path)
	}
	if links[0].URL != "./other.md" {
		t.Errorf("URL = %q, want ./other.md", links[0].URL)
	}
}

func TestFromPath_Directory(t *testing.T) {
	dir := t.TempDir()
	if err := writeFile(dir+"/a.md", "[x](https://example.com/a)\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(dir+"/b.markdown", "[y](https://example.com/b)\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(dir+"/ignore.txt", "[z](https://example.com/z)\n"); err != nil {
		t.Fatal(err)
	}

	links, err := FromPath(dir)
	if err != nil {
		t.Fatalf("FromPath: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("got %d links, want 2 (non-markdown file should be ignored): %+v", len(links), links)
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}
