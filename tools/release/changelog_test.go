package main

import (
	"strings"
	"testing"
)

func sampleEntry(tag, date, body string) string {
	return "## " + tag + " - " + date + "\n\n### Minor changes\n\n- " + body + "\n"
}

func TestRenderEntrySectionsSortedAndMultiline(t *testing.T) {
	changesets := []Changeset{
		{Path: ".changeset/z-patch.md", Bump: BumpPatch, Body: "Patch Z."},
		{Path: ".changeset/major.md", Bump: BumpMajor, Body: "Major line one.\nMajor line two."},
		{Path: ".changeset/b-minor.md", Bump: BumpMinor, Body: "Minor B."},
		{Path: ".changeset/a-minor.md", Bump: BumpMinor, Body: "Minor A."},
		{Path: ".changeset/a-patch.md", Bump: BumpPatch, Body: "Patch A."},
	}
	want := "## v0.2.0 - 2026-12-30\n\n" +
		"### Major changes\n\n- Major line one.\n  Major line two.\n\n" +
		"### Minor changes\n\n- Minor A.\n- Minor B.\n\n" +
		"### Patch changes\n\n- Patch A.\n- Patch Z.\n"
	got := RenderEntry(Version{0, 2, 0}, "2026-12-30", changesets)
	if got != want {
		t.Fatalf("RenderEntry =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderEntryOmitsEmptySections(t *testing.T) {
	changesets := []Changeset{{Path: ".changeset/one.md", Bump: BumpMinor, Body: "Only minor."}}
	got := RenderEntry(Version{0, 1, 0}, "2026-12-30", changesets)
	if strings.Contains(got, "Major changes") || strings.Contains(got, "Patch changes") {
		t.Fatalf("entry must omit empty sections:\n%s", got)
	}
	if !strings.Contains(got, "### Minor changes") {
		t.Fatalf("entry is missing minor section:\n%s", got)
	}
}

func TestInsertEntryIntoSeededChangelog(t *testing.T) {
	seed := "# Changelog\n\n<!-- releases:start -->\n<!-- releases:end -->\n"
	entry := sampleEntry("v0.1.0", "2026-12-30", "Add a feature.")
	got, err := InsertEntry(seed, "v0.1.0", entry, "")
	if err != nil {
		t.Fatalf("InsertEntry error = %v", err)
	}
	want := "# Changelog\n\n<!-- releases:start -->\n" + entry + "\n<!-- releases:end -->\n"
	if got != want {
		t.Fatalf("changelog =\n%q\nwant\n%q", got, want)
	}
}

func TestInsertEntryPreservesTextOutsideMarkers(t *testing.T) {
	content := "Intro\n\n<!-- releases:start -->\n<!-- releases:end -->\n\nFooter\n"
	entry := sampleEntry("v0.1.0", "2026-12-30", "Body.")
	got, err := InsertEntry(content, "v0.1.0", entry, "")
	if err != nil {
		t.Fatalf("InsertEntry error = %v", err)
	}
	if !strings.HasPrefix(got, "Intro\n\n<!-- releases:start -->\n") {
		t.Fatalf("text before markers changed:\n%s", got)
	}
	if !strings.HasSuffix(got, "\n\n<!-- releases:end -->\n\nFooter\n") {
		t.Fatalf("text after markers changed:\n%s", got)
	}
}

func TestInsertEntryPrependsBeforeExistingRelease(t *testing.T) {
	oldEntry := sampleEntry("v0.1.0", "2026-01-01", "Old.")
	newEntry := sampleEntry("v0.2.0", "2026-02-01", "New.")
	content := "# Changelog\n\n<!-- releases:start -->\n" + oldEntry + "\n<!-- releases:end -->\n"
	got, err := InsertEntry(content, "v0.2.0", newEntry, "v0.1.0")
	if err != nil {
		t.Fatalf("InsertEntry error = %v", err)
	}
	want := "# Changelog\n\n<!-- releases:start -->\n" + newEntry + "\n" + oldEntry + "\n<!-- releases:end -->\n"
	if got != want {
		t.Fatalf("changelog =\n%q\nwant\n%q", got, want)
	}
}

func TestInsertEntryErrors(t *testing.T) {
	entry := sampleEntry("v0.2.0", "2026-02-01", "Body.")
	cases := []struct {
		name      string
		content   string
		tag       string
		latestTag string
		wantSub   string
	}{
		{"missing start", "# Changelog\n<!-- releases:end -->\n", "v0.2.0", "", "releases:start"},
		{"missing end", "# Changelog\n<!-- releases:start -->\n", "v0.2.0", "", "releases:end"},
		{"end before start", "<!-- releases:end -->\n<!-- releases:start -->\n", "v0.2.0", "", "releases:end"},
		{"duplicate entry", "<!-- releases:start -->\n## v0.2.0 - 2026-02-01\n\n### Patch changes\n\n- Old.\n<!-- releases:end -->\n", "v0.2.0", "v0.2.0", "already has an entry"},
		{"previous version mismatch", "<!-- releases:start -->\n## v0.1.0 - 2026-01-01\n<!-- releases:end -->\n", "v0.2.0", "v0.3.0", "does not match"},
		{"heading without tag", "<!-- releases:start -->\n## v0.1.0 - 2026-01-01\n<!-- releases:end -->\n", "v0.2.0", "", "no version tag"},
		{"tag without heading", "<!-- releases:start -->\n<!-- releases:end -->\n", "v0.2.0", "v0.1.0", "has no entry"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := InsertEntry(c.content, c.tag, entry, c.latestTag)
			if err == nil {
				t.Fatalf("InsertEntry succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantSub) {
				t.Fatalf("error %q must contain %q", err, c.wantSub)
			}
		})
	}
}

func TestExtractEntryBetweenVersionsAndEndMarker(t *testing.T) {
	first := sampleEntry("v0.2.0", "2026-02-01", "New.")
	second := sampleEntry("v0.1.0", "2026-01-01", "Old.")
	content := "# Changelog\n\n<!-- releases:start -->\n" + first + "\n" + second + "\n<!-- releases:end -->\n\nFooter\n"
	gotFirst, err := ExtractEntry(content, "v0.2.0")
	if err != nil {
		t.Fatalf("ExtractEntry(v0.2.0) error = %v", err)
	}
	if gotFirst != first {
		t.Fatalf("v0.2.0 entry = %q, want %q", gotFirst, first)
	}
	gotSecond, err := ExtractEntry(content, "v0.1.0")
	if err != nil {
		t.Fatalf("ExtractEntry(v0.1.0) error = %v", err)
	}
	if gotSecond != second {
		t.Fatalf("v0.1.0 entry = %q, want %q", gotSecond, second)
	}
}

func TestExtractEntryErrors(t *testing.T) {
	content := "<!-- releases:start -->\n" + sampleEntry("v0.1.0", "2026-01-01", "Body.") + "<!-- releases:end -->\n"
	if _, err := ExtractEntry(content, "v0.2.0"); err == nil || !strings.Contains(err.Error(), "no entry") {
		t.Fatalf("missing tag error = %v", err)
	}
	if _, err := ExtractEntry(content, "bad"); err == nil {
		t.Fatalf("invalid tag succeeded, want error")
	}
}
