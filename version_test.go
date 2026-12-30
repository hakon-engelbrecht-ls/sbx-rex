package main

import "testing"

func TestVersionLineFallsBackWhenVersionIsEmpty(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = ""
	if got := versionLine(); got != "sbx-rex dev" {
		t.Fatalf("versionLine() = %q, want %q", got, "sbx-rex dev")
	}
}

func TestVersionLineUsesInjectedVersion(t *testing.T) {
	old := version
	defer func() { version = old }()
	version = "v1.2.3"
	if got := versionLine(); got != "sbx-rex v1.2.3" {
		t.Fatalf("versionLine() = %q, want %q", got, "sbx-rex v1.2.3")
	}
}
