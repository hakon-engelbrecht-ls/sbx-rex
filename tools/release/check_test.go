package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validPatchChangeset = "bump: patch\n\nFix a bug.\n"

func setupCheckRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := initRepo(t)
	writeFile(t, dir, ".changeset/README.md", "Changeset docs.\n")
	writeFile(t, dir, "file.txt", "base\n")
	base := commitAll(t, dir, "base")
	return dir, base
}

func assertProblems(t *testing.T, problems []string, wantSubs ...string) {
	t.Helper()
	if len(problems) == 0 {
		t.Fatalf("expected problems containing %q, got none", wantSubs)
	}
	joined := strings.Join(problems, "\n")
	for _, want := range wantSubs {
		if !strings.Contains(joined, want) {
			t.Fatalf("problems %q must contain %q", joined, want)
		}
	}
}

func TestCheckValidAddedChangeset(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/add-feature.md", "bump: minor\n\nAdd a feature.\n")
	head := commitAll(t, dir, "add changeset")
	problems, err := CheckChangesets(dir, base, head, false)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

func TestCheckMissingChangeset(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, "file.txt", "changed\n")
	head := commitAll(t, dir, "change without changeset")
	problems, err := CheckChangesets(dir, base, head, false)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	assertProblems(t, problems, "missing valid changeset")
	problems, err = CheckChangesets(dir, base, head, true)
	if err != nil {
		t.Fatalf("CheckChangesets skip error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("skip problems = %v, want none", problems)
	}
}

func TestCheckInvalidChangesetFailsWithSkip(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/bad.md", "bump: nope\n\nBody.\n")
	head := commitAll(t, dir, "bad changeset")
	problems, err := CheckChangesets(dir, base, head, true)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	assertProblems(t, problems, ".changeset/bad.md", "invalid bump")
	if len(problems) != 1 {
		t.Fatalf("skip must only waive missing changeset, got %v", problems)
	}
}

func TestCheckBadSlug(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/Bad_Slug.md", validPatchChangeset)
	head := commitAll(t, dir, "bad slug")
	problems, err := CheckChangesets(dir, base, head, true)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	assertProblems(t, problems, ".changeset/Bad_Slug.md", "invalid changeset filename")
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
}

func TestCheckModifiedPendingChangeset(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, ".changeset/pending.md", "bump: patch\n\nOriginal.\n")
	base := commitAll(t, dir, "base with pending changeset")
	writeFile(t, dir, ".changeset/pending.md", "bump: minor\n\nChanged.\n")
	writeFile(t, dir, ".changeset/new.md", validPatchChangeset)
	head := commitAll(t, dir, "modify pending")
	for _, skip := range []bool{false, true} {
		problems, err := CheckChangesets(dir, base, head, skip)
		if err != nil {
			t.Fatalf("CheckChangesets(skip=%v) error = %v", skip, err)
		}
		assertProblems(t, problems, ".changeset/pending.md", "must not be modified")
	}
}

func TestCheckDeletedPendingChangeset(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, ".changeset/pending.md", "bump: patch\n\nOriginal.\n")
	base := commitAll(t, dir, "base with pending changeset")
	if err := os.Remove(filepath.Join(dir, ".changeset", "pending.md")); err != nil {
		t.Fatalf("remove pending changeset: %v", err)
	}
	writeFile(t, dir, ".changeset/new.md", validPatchChangeset)
	head := commitAll(t, dir, "delete pending")
	for _, skip := range []bool{false, true} {
		problems, err := CheckChangesets(dir, base, head, skip)
		if err != nil {
			t.Fatalf("CheckChangesets(skip=%v) error = %v", skip, err)
		}
		assertProblems(t, problems, ".changeset/pending.md", "must not be deleted")
	}
}

func TestCheckReadmeEditIsIgnored(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/README.md", "Updated docs.\n")
	writeFile(t, dir, ".changeset/new.md", validPatchChangeset)
	head := commitAll(t, dir, "edit readme and add changeset")
	problems, err := CheckChangesets(dir, base, head, false)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}

	dir, base = setupCheckRepo(t)
	writeFile(t, dir, ".changeset/README.md", "Updated docs only.\n")
	head = commitAll(t, dir, "edit readme only")
	problems, err = CheckChangesets(dir, base, head, true)
	if err != nil {
		t.Fatalf("CheckChangesets skip error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("README-only edit problems = %v, want none", problems)
	}
}

func TestCheckIgnoresAddedNonMarkdownFile(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/notes.txt", "ignored\n")
	writeFile(t, dir, ".changeset/new.md", validPatchChangeset)
	head := commitAll(t, dir, "add non-markdown helper and changeset")
	problems, err := CheckChangesets(dir, base, head, false)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

func TestCheckNestedFileIsProblem(t *testing.T) {
	dir, base := setupCheckRepo(t)
	writeFile(t, dir, ".changeset/nested/change.md", validPatchChangeset)
	head := commitAll(t, dir, "add nested file")
	problems, err := CheckChangesets(dir, base, head, true)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	assertProblems(t, problems, ".changeset/nested/change.md", "nested")
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
}

func TestCheckReturnsAllProblems(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, ".changeset/pending.md", "bump: patch\n\nOriginal.\n")
	base := commitAll(t, dir, "base with pending changeset")
	writeFile(t, dir, ".changeset/pending.md", "bump: minor\n\nChanged.\n")
	writeFile(t, dir, ".changeset/Bad.md", validPatchChangeset)
	head := commitAll(t, dir, "multiple problems")
	problems, err := CheckChangesets(dir, base, head, false)
	if err != nil {
		t.Fatalf("CheckChangesets error = %v", err)
	}
	assertProblems(t, problems, "must not be modified", "invalid changeset filename")
	if len(problems) < 2 {
		t.Fatalf("problems = %v, want all problems returned", problems)
	}
}
