package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareWritesChangelogNotesAndDeletesConsumedChangesets(t *testing.T) {
	dir := initRepo(t)
	seed := "# Changelog\n\nIntro.\n\n<!-- releases:start -->\n<!-- releases:end -->\n\nFooter.\n"
	writeFile(t, dir, "CHANGELOG.md", seed)
	writeFile(t, dir, ".changeset/README.md", "Changeset docs.\n")
	writeFile(t, dir, ".changeset/keep.txt", "keep me\n")
	writeFile(t, dir, ".changeset/gamma.md", "bump: minor\n\nGamma first line.\nGamma second line.\n")
	writeFile(t, dir, ".changeset/alpha.md", "bump: patch\n\nAlpha patch.\n")
	commitAll(t, dir, "seed changesets")
	notesPath := filepath.Join(t.TempDir(), "release-notes.md")

	code, stdout, stderr := runRelease(t, "next", "-root", dir)
	if code != 0 || stderr != "" || stdout != "v0.1.0\n" {
		t.Fatalf("next = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = runRelease(t, "prepare", "-root", dir, "-date", "2026-12-30", "-notes", notesPath)
	if code != 0 || stderr != "" || stdout != "v0.1.0\n" {
		t.Fatalf("prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	expectedEntry := "## v0.1.0 - 2026-12-30\n\n" +
		"### Minor changes\n\n- Gamma first line.\n  Gamma second line.\n\n" +
		"### Patch changes\n\n- Alpha patch.\n"
	if got := readFile(t, notesPath); got != expectedEntry {
		t.Fatalf("notes file = %q, want %q", got, expectedEntry)
	}
	expectedChangelog := "# Changelog\n\nIntro.\n\n<!-- releases:start -->\n" + expectedEntry + "\n<!-- releases:end -->\n\nFooter.\n"
	if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != expectedChangelog {
		t.Fatalf("CHANGELOG.md = %q, want %q", got, expectedChangelog)
	}
	if fileExists(t, filepath.Join(dir, ".changeset", "alpha.md")) || fileExists(t, filepath.Join(dir, ".changeset", "gamma.md")) {
		t.Fatalf("consumed changesets must be deleted")
	}
	if !fileExists(t, filepath.Join(dir, ".changeset", "README.md")) {
		t.Fatalf("README.md must be preserved")
	}
	if !fileExists(t, filepath.Join(dir, ".changeset", "keep.txt")) {
		t.Fatalf("unrelated file must be preserved")
	}

	if err := os.WriteFile(notesPath, []byte("sentinel"), 0644); err != nil {
		t.Fatalf("write notes sentinel: %v", err)
	}
	code, stdout, stderr = runRelease(t, "prepare", "-root", dir, "-date", "2026-12-31", "-notes", notesPath)
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("second prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != expectedChangelog {
		t.Fatalf("second prepare changed CHANGELOG.md")
	}
	if got := readFile(t, notesPath); got != "sentinel" {
		t.Fatalf("second prepare rewrote notes file: %q", got)
	}

	code, stdout, stderr = runRelease(t, "notes", "-root", dir, "-tag", "v0.1.0")
	if code != 0 || stderr != "" || stdout != expectedEntry {
		t.Fatalf("notes = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runRelease(t, "next", "-root", dir)
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("next after prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestPrepareUsesLatestTagAndPrependsEntry(t *testing.T) {
	dir := initRepo(t)
	oldEntry := "## v0.9.0 - 2026-09-01\n\n### Minor changes\n\n- Old.\n"
	writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n"+oldEntry+"\n<!-- releases:end -->\n")
	writeFile(t, dir, ".changeset/README.md", "Changeset docs.\n")
	writeFile(t, dir, ".changeset/fix.md", "bump: patch\n\nNew fix.\n")
	commitAll(t, dir, "seed")
	runGitTest(t, dir, "tag", "v0.9.0")

	code, stdout, stderr := runRelease(t, "next", "-root", dir)
	if code != 0 || stderr != "" || stdout != "v0.9.1\n" {
		t.Fatalf("next = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runRelease(t, "prepare", "-root", dir, "-date", "2026-12-30")
	if code != 0 || stderr != "" || stdout != "v0.9.1\n" {
		t.Fatalf("prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	newEntry := "## v0.9.1 - 2026-12-30\n\n### Patch changes\n\n- New fix.\n"
	want := "# Changelog\n\n<!-- releases:start -->\n" + newEntry + "\n" + oldEntry + "\n<!-- releases:end -->\n"
	if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != want {
		t.Fatalf("CHANGELOG.md = %q, want %q", got, want)
	}
	code, stdout, stderr = runRelease(t, "notes", "-root", dir, "-tag", "v0.9.0")
	if code != 0 || stderr != "" || stdout != oldEntry {
		t.Fatalf("old notes = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestPrepareNoChangesetsIsNoOpWithoutRepoFiles(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := runRelease(t, "prepare", "-root", dir, "-date", "2026-12-30")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("prepare wrote files: entries=%v err=%v", entries, err)
	}
}

func TestPrepareValidationErrorsTouchNothing(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T) (dir string, notesPath string)
		wantError string
	}{
		{
			name: "missing markers",
			setup: func(t *testing.T) (string, string) {
				dir := initRepo(t)
				writeFile(t, dir, "CHANGELOG.md", "# Changelog\n")
				writeFile(t, dir, ".changeset/change.md", "bump: minor\n\nBody.\n")
				commitAll(t, dir, "seed")
				return dir, filepath.Join(t.TempDir(), "notes.md")
			},
			wantError: "releases:start",
		},
		{
			name: "duplicate entry",
			setup: func(t *testing.T) (string, string) {
				dir := initRepo(t)
				writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n## v0.1.0 - 2026-01-01\n\n### Minor changes\n\n- Old.\n\n<!-- releases:end -->\n")
				writeFile(t, dir, ".changeset/change.md", "bump: minor\n\nBody.\n")
				commitAll(t, dir, "seed")
				return dir, filepath.Join(t.TempDir(), "notes.md")
			},
			wantError: "already has an entry",
		},
		{
			name: "previous version mismatch",
			setup: func(t *testing.T) (string, string) {
				dir := initRepo(t)
				writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n## v0.1.0 - 2026-01-01\n\n### Minor changes\n\n- Old.\n\n<!-- releases:end -->\n")
				writeFile(t, dir, ".changeset/change.md", "bump: patch\n\nBody.\n")
				commitAll(t, dir, "seed")
				runGitTest(t, dir, "tag", "v0.2.0")
				return dir, filepath.Join(t.TempDir(), "notes.md")
			},
			wantError: "does not match",
		},
		{
			name: "invalid date",
			setup: func(t *testing.T) (string, string) {
				dir := initRepo(t)
				writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n<!-- releases:end -->\n")
				writeFile(t, dir, ".changeset/change.md", "bump: minor\n\nBody.\n")
				commitAll(t, dir, "seed")
				return dir, filepath.Join(t.TempDir(), "notes.md")
			},
			wantError: "invalid date",
		},
		{
			name: "invalid changeset",
			setup: func(t *testing.T) (string, string) {
				dir := initRepo(t)
				writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n<!-- releases:end -->\n")
				writeFile(t, dir, ".changeset/change.md", "bump: nope\n\nBody.\n")
				commitAll(t, dir, "seed")
				return dir, filepath.Join(t.TempDir(), "notes.md")
			},
			wantError: "invalid bump",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, notesPath := c.setup(t)
			changelogBefore := readFile(t, filepath.Join(dir, "CHANGELOG.md"))
			changesetBefore := readFile(t, filepath.Join(dir, ".changeset", "change.md"))
			args := []string{"prepare", "-root", dir, "-date", "2026-12-30", "-notes", notesPath}
			if c.name == "invalid date" {
				args = []string{"prepare", "-root", dir, "-date", "2026/12/30", "-notes", notesPath}
			}
			code, stdout, stderr := runRelease(t, args...)
			if code != 1 || stdout != "" {
				t.Fatalf("prepare = code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if !strings.Contains(stderr, c.wantError) {
				t.Fatalf("stderr %q must contain %q", stderr, c.wantError)
			}
			if got := readFile(t, filepath.Join(dir, "CHANGELOG.md")); got != changelogBefore {
				t.Fatalf("CHANGELOG.md changed on validation error")
			}
			if got := readFile(t, filepath.Join(dir, ".changeset", "change.md")); got != changesetBefore {
				t.Fatalf("changeset changed on validation error")
			}
			if fileExists(t, notesPath) {
				t.Fatalf("notes file written on validation error")
			}
		})
	}
}

func TestLatestUsesNumericTagOrdering(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "file.txt", "base\n")
	commitAll(t, dir, "base")
	for _, tag := range []string{"v0.9.0", "v0.10.0", "v1.2", "v1.2.3-rc.1", "v01.2.3", "release-v9.9.9", "v9.9.9+build"} {
		runGitTest(t, dir, "tag", tag)
	}
	code, stdout, stderr := runRelease(t, "latest", "-root", dir)
	if code != 0 || stderr != "" || stdout != "v0.10.0\n" {
		t.Fatalf("latest = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	runGitTest(t, dir, "tag", "v2.0.0")
	code, stdout, stderr = runRelease(t, "latest", "-root", dir)
	if code != 0 || stderr != "" || stdout != "v2.0.0\n" {
		t.Fatalf("latest = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestLatestNoMatchingTagsPrintsNothing(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "file.txt", "base\n")
	commitAll(t, dir, "base")
	for _, tag := range []string{"v1.2", "v1.2.3-rc.1", "v1.2.3+build", "v01.2.3", "release"} {
		runGitTest(t, dir, "tag", tag)
	}
	code, stdout, stderr := runRelease(t, "latest", "-root", dir)
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("latest = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestNotesErrors(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "CHANGELOG.md", "# Changelog\n\n<!-- releases:start -->\n<!-- releases:end -->\n")
	code, stdout, stderr := runRelease(t, "notes", "-root", dir, "-tag", "v0.1.0")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no entry") {
		t.Fatalf("notes missing = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runRelease(t, "notes", "-root", dir, "-tag", "bad")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid version tag") {
		t.Fatalf("notes invalid tag = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestNextReportsInvalidChangeset(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, ".changeset/bad.md", "bump: nope\n\nBody.\n")
	code, stdout, stderr := runRelease(t, "next", "-root", dir)
	if code != 1 || stdout != "" || !strings.Contains(stderr, ".changeset/bad.md") {
		t.Fatalf("next = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestApplyPlanRefusesReadmeBeforeWriting(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "CHANGELOG.md", "sentinel\n")
	writeFile(t, root, ".changeset/README.md", "docs\n")
	notesPath := filepath.Join(t.TempDir(), "notes.md")
	plan := Plan{
		Tag:        "v0.1.0",
		Changesets: []Changeset{{Path: ".changeset/README.md"}},
		Changelog:  "changed\n",
		Notes:      "notes\n",
	}
	if err := ApplyPlan(root, notesPath, plan); err == nil {
		t.Fatalf("ApplyPlan succeeded, want refusal to delete README.md")
	}
	if got := readFile(t, filepath.Join(root, "CHANGELOG.md")); got != "sentinel\n" {
		t.Fatalf("CHANGELOG.md changed on invalid plan")
	}
	if !fileExists(t, filepath.Join(root, ".changeset", "README.md")) {
		t.Fatalf("README.md was deleted")
	}
	if fileExists(t, notesPath) {
		t.Fatalf("notes file written on invalid plan")
	}
}
