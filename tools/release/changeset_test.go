package main

import (
	"strings"
	"testing"
)

func TestParseChangesetValid(t *testing.T) {
	cases := []struct {
		input string
		want  Bump
	}{
		{"bump: patch\n\nFix a bug.\n", BumpPatch},
		{"bump: minor\n\nAdd a feature.\n", BumpMinor},
		{"bump: major\n\nBreak an API.\n", BumpMajor},
		{"bump: minor\r\n\r\nLine one.\r\nLine two.\r\n", BumpMinor},
	}
	for _, c := range cases {
		got, err := ParseChangeset(".changeset/change.md", []byte(c.input))
		if err != nil {
			t.Fatalf("ParseChangeset(%q) error = %v", c.input, err)
		}
		if got.Path != ".changeset/change.md" {
			t.Fatalf("path = %q", got.Path)
		}
		if got.Bump != c.want {
			t.Fatalf("bump = %v, want %v", got.Bump, c.want)
		}
		if got.Body == "" {
			t.Fatalf("body is empty")
		}
	}
}

func TestParseChangesetMultilineBody(t *testing.T) {
	input := "bump: minor\n\nFirst paragraph.\n\nSecond line with `code`.\n  indented line\n"
	got, err := ParseChangeset(".changeset/multiline.md", []byte(input))
	if err != nil {
		t.Fatalf("ParseChangeset error = %v", err)
	}
	want := "First paragraph.\n\nSecond line with `code`.\n  indented line"
	if got.Body != want {
		t.Fatalf("body = %q, want %q", got.Body, want)
	}
}

func TestParseChangesetRejectsMalformed(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		{"empty", "", "expected"},
		{"bad bump", "bump: trivial\n\nBody.\n", "invalid bump"},
		{"missing blank line", "bump: minor\nBody.\n", "second line"},
		{"blank line with spaces", "bump: minor\n \nBody.\n", "second line"},
		{"first line spacing", "bump:minor\n\nBody.\n", "first line"},
		{"leading space", " bump: minor\n\nBody.\n", "first line"},
		{"yaml front matter", "---\nbump: minor\n---\n\nBody.\n", "first line"},
		{"empty body", "bump: patch\n\n", "body is empty"},
		{"whitespace body", "bump: patch\n\n  \n\t\n", "body is empty"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseChangeset(".changeset/bad.md", []byte(c.input))
			if err == nil {
				t.Fatalf("ParseChangeset succeeded, want error")
			}
			if !strings.Contains(err.Error(), ".changeset/bad.md") {
				t.Fatalf("error %q must include path", err)
			}
			if !strings.Contains(err.Error(), c.wantSub) {
				t.Fatalf("error %q must contain %q", err, c.wantSub)
			}
		})
	}
}

func TestValidChangesetFilename(t *testing.T) {
	valid := []string{"a.md", "a-b.md", "0.md", "9-fix-1.md", "a--b.md", "a-.md"}
	for _, name := range valid {
		if !validChangesetFilename(name) {
			t.Fatalf("validChangesetFilename(%q) = false, want true", name)
		}
	}
	invalid := []string{"", ".md", "README.md", "A.md", "-a.md", "_a.md", "a_b.md", "a.b.md", "a", "a b.md", "a/b.md"}
	for _, name := range invalid {
		if validChangesetFilename(name) {
			t.Fatalf("validChangesetFilename(%q) = true, want false", name)
		}
	}
}

func TestLoadChangesetsSortsAndIgnoresNonChangesetFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".changeset/README.md", "docs\n")
	writeFile(t, root, ".changeset/keep.txt", "notes\n")
	writeFile(t, root, ".changeset/zeta.md", "bump: patch\n\nZeta.\n")
	writeFile(t, root, ".changeset/alpha.md", "bump: minor\n\nAlpha.\n")
	changesets, err := LoadChangesets(root)
	if err != nil {
		t.Fatalf("LoadChangesets error = %v", err)
	}
	if len(changesets) != 2 {
		t.Fatalf("loaded %d changesets, want 2", len(changesets))
	}
	if changesets[0].Path != ".changeset/alpha.md" || changesets[1].Path != ".changeset/zeta.md" {
		t.Fatalf("order = %q, %q", changesets[0].Path, changesets[1].Path)
	}
}

func TestLoadChangesetsMissingDirIsEmpty(t *testing.T) {
	changesets, err := LoadChangesets(t.TempDir())
	if err != nil {
		t.Fatalf("LoadChangesets error = %v", err)
	}
	if len(changesets) != 0 {
		t.Fatalf("loaded %d changesets, want 0", len(changesets))
	}
}

func TestLoadChangesetsReportsInvalidFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".changeset/Bad.md", "bump: minor\n\nBody.\n")
	writeFile(t, root, ".changeset/good.md", "bump: minor\n\nBody.\n")
	_, err := LoadChangesets(root)
	if err == nil || !strings.Contains(err.Error(), ".changeset/Bad.md") {
		t.Fatalf("error = %v, want invalid filename path", err)
	}
}
