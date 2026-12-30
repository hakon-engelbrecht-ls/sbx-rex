package main

import (
	"strings"
	"testing"
)

func TestRunUsageErrorsExitTwo(t *testing.T) {
	cases := [][]string{
		{},
		{"bogus"},
		{"check"},
		{"check", "-bad"},
		{"latest", "extra"},
		{"notes"},
	}
	for _, args := range cases {
		code, stdout, stderr := runRelease(t, args...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("run(%v) = code %d, stdout %q, stderr %q; want usage error exit 2", args, code, stdout, stderr)
		}
	}
}

func TestRunCheckValidationErrorGoesToStderr(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "file.txt", "base\n")
	base := commitAll(t, dir, "base")
	writeFile(t, dir, "file.txt", "changed\n")
	head := commitAll(t, dir, "change")
	code, stdout, stderr := runRelease(t, "check", "-root", dir, "-base", base, "-head", head, "-skip=false")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "missing valid changeset") {
		t.Fatalf("check = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runRelease(t, "check", "-root", dir, "-base", base, "-head", head, "-skip=true")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("check skip = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
