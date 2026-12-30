package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRealFixtureParsesFiveSandboxes(t *testing.T) {
	boxes := parsed(t)
	names := []string{}
	for _, sandbox := range boxes {
		names = append(names, sandbox.Name)
	}
	want := []string{
		"monorepo-sandbox",
		"api-sandbox",
		"app",
		"kit-sandbox",
		"orphan",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("names = %v, want %v", names, want)
	}
	if got := byName(t, "app").Agent; got != "my-agent" {
		t.Fatalf("agent = %q", got)
	}
	if got := byName(t, "app").Status; got != StatusRunning {
		t.Fatalf("status = %q", got)
	}
}

func TestUnboundSandboxHasNoWorkspaces(t *testing.T) {
	builder := byName(t, "orphan")
	if len(builder.Workspaces) != 0 {
		t.Fatalf("workspaces = %v", builder.Workspaces)
	}
	if primaryWorkspace(builder) != nil {
		t.Fatalf("primary workspace should be nil")
	}
	if len(builder.Mounts) != 0 {
		t.Fatalf("mounts = %v", builder.Mounts)
	}
}

func TestWorkspacesAreAbsolutePaths(t *testing.T) {
	got := byName(t, "monorepo-sandbox").Workspaces
	if len(got) != 1 || got[0] != CODE+"/monorepo" {
		t.Fatalf("workspaces = %v", got)
	}
}

func TestNonListTopLevelIsRejected(t *testing.T) {
	if _, err := parseSandboxes(`{"name": "x"}`); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestMissingRequiredKeyIsRejected(t *testing.T) {
	raw := `[{"name": "x", "id": "i", "agent": "a", "status": "running"}]`
	_, err := parseSandboxes(raw)
	if err == nil || !strings.Contains(err.Error(), "last_used_at") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownStatusIsRejected(t *testing.T) {
	raw := `[{"name": "x", "id": "i", "agent": "a", "status": "paused",
	          "last_used_at": "2026-12-30T08:27:25Z"}]`
	_, err := parseSandboxes(raw)
	if err == nil || !strings.Contains(err.Error(), "paused") {
		t.Fatalf("err = %v", err)
	}
}

func TestRelativeWorkspaceIsRejected(t *testing.T) {
	raw := `[{"name": "x", "id": "i", "agent": "a", "status": "running",
	          "last_used_at": "2026-12-30T08:27:25Z", "workspaces": ["relative/path"]}]`
	if _, err := parseSandboxes(raw); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestUnknownKeysAreIgnored(t *testing.T) {
	raw := `[{"name": "x", "id": "i", "agent": "a", "status": "stopped",
	          "last_used_at": "2026-12-30T08:27:25Z", "cpus": 4, "memory_mib": 8192}]`
	boxes, err := parseSandboxes(raw)
	if err != nil {
		t.Fatalf("parseSandboxes: %v", err)
	}
	if boxes[0].Name != "x" {
		t.Fatalf("name = %q", boxes[0].Name)
	}
}

func TestLastUsedAtLayout(t *testing.T) {
	cases := map[string]string{
		"2026-12-30T08:27:25.898863Z": "2026-12-30T08:27:25.898863+00:00",
		"2026-12-14T10:19:19Z":        "2026-12-14T10:19:19+00:00",
		"2026-12-30T09:35:35.91324Z":  "2026-12-30T09:35:35.913240+00:00",
		"2026-12-30T08:27:25":         "2026-12-30T08:27:25+00:00",
		"2026-12-30T08:27:25+02:00":   "2026-12-30T08:27:25+02:00",
		"2026-12-30T08:27:25-05:30":   "2026-12-30T08:27:25-05:30",
		"2026-12-30T08:27:25.000001Z": "2026-12-30T08:27:25.000001+00:00",
		"2026-12-30T08:27:25.000000Z": "2026-12-30T08:27:25+00:00",
		"2026-12-30 08:27:25.898863Z": "2026-12-30T08:27:25.898863+00:00",
	}
	for raw, want := range cases {
		parsedTime, err := parseTimestamp(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got := formatTimestamp(parsedTime); got != want {
			t.Fatalf("%s: got %q, want %q", raw, got, want)
		}
	}
}

func TestMissingConfigFileYieldsDefaultsWithoutPrefix(t *testing.T) {
	cfg, err := loadConfig(filepath.Join(t.TempDir(), "absent.toml"))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.NamePrefix != "" || cfg.Attach != AttachAuto || cfg.DefaultKit != DEFAULT_KIT || cfg.RexHost {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestConfigValuesAreRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	body := "default_kit = \"kit:1\"\nattach = \"here\"\nname_prefix = \"t-\"\nrex_host = true\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.DefaultKit != "kit:1" || cfg.Attach != AttachHere || cfg.NamePrefix != "t-" || !cfg.RexHost {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestConfigUnknownKeyIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("attacht = \"block\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil || !strings.Contains(err.Error(), "attacht") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigBadAttachEnumIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("attach = \"tmux\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestConfigBadRexHostIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("rex_host = \"yes\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil || !strings.Contains(err.Error(), "rex_host") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigBadPrefixIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("name_prefix = \"Bad_Prefix\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestGitDirectoryDefinesRoot(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "repo")
	nested := filepath.Join(root, "web", "src")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	checkout := loadCheckout(nested)
	if checkout.Root != resolvePath(root) || checkout.Cwd != resolvePath(nested) {
		t.Fatalf("checkout = %+v", checkout)
	}
}

func TestGitFileDefinesRootForWorktrees(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "tree")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !isWorktree(root) {
		t.Fatalf("expected a worktree")
	}
	if got := loadCheckout(root).Root; got != resolvePath(root) {
		t.Fatalf("root = %q", got)
	}
}

func TestNoGitMeansTheDirectoryItself(t *testing.T) {
	tmp := t.TempDir()
	loose := filepath.Join(tmp, "loose")
	if err := os.Mkdir(loose, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := loadCheckout(loose).Root; got != resolvePath(loose) {
		t.Fatalf("root = %q", got)
	}
}

func TestChildWorktreesListsOnlyGitChildren(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "code")
	for _, name := range []string{"one", "two"} {
		if err := os.MkdirAll(filepath.Join(parent, name, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(parent, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, child := range childWorktrees(parent) {
		names = append(names, baseName(child))
	}
	if strings.Join(names, ",") != "one,two" {
		t.Fatalf("children = %v", names)
	}
	if len(childWorktrees(filepath.Join(parent, "plain"))) != 0 {
		t.Fatalf("plain should have no children")
	}
}

func TestParseSandboxesIsStrictAboutMounts(t *testing.T) {
	raw := `[{"name": "x", "id": "i", "agent": "a", "status": "running",
	          "last_used_at": "2026-12-30T08:27:25Z", "mounts": [1]}]`
	if _, err := parseSandboxes(raw); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestParseSandboxesRejectsTrailingGarbage(t *testing.T) {
	if _, err := parseSandboxes("[] []"); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestJSONEncoderIndent(t *testing.T) {
	value := jobj{
		{"a", "x"},
		{"b", []any{"y", nil}},
		{"c", jobj{}},
		{"d", []any{}},
		{"e", true},
	}
	want := "{\n  \"a\": \"x\",\n  \"b\": [\n    \"y\",\n    null\n  ],\n  \"c\": {},\n  \"d\": [],\n  \"e\": true\n}"
	if got := encodeJSON(value, 0); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	compact := encodeJSON(jobj{{"name", nil}, {"ambiguous", false}}, -1)
	if compact != `{"name": null, "ambiguous": false}` {
		t.Fatalf("compact = %q", compact)
	}
	if _, err := json.Marshal(json.RawMessage(compact)); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
}
