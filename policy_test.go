package main

import (
	"crypto/sha1"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNestedCwdResolvesToTheCheckoutSandbox(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-erechnung-eingang/web/src/api")
	match := resolve(parsed(t), checkout)
	unique, ok := match.(*Unique)
	if !ok || unique.Sandbox.Name != "erechnung-eingang" {
		t.Fatalf("match = %#v", match)
	}
}

func TestMonorepoResolvesToAbvSandbox(t *testing.T) {
	match := resolve(parsed(t), checkoutAt(ABV+"/abv-monorepo"))
	unique, ok := match.(*Unique)
	if !ok || unique.Sandbox.Name != "abv-sandbox" {
		t.Fatalf("match = %#v", match)
	}
}

func TestUnknownPathIsUnbound(t *testing.T) {
	if _, ok := resolve(parsed(t), checkoutAt(ABV+"/abv-neu")).(*Unbound); !ok {
		t.Fatalf("expected Unbound")
	}
}

func TestDepthBeatsRecency(t *testing.T) {
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	shallow := fakeAt("shallow", "/repo", time.Now().UTC())
	deep := fakeAt("deep", "/repo/sub", old)
	match := resolve([]*Sandbox{shallow, deep}, checkoutAt("/repo/sub/module"))
	unique, ok := match.(*Unique)
	if !ok || unique.Sandbox.Name != "deep" {
		t.Fatalf("match = %#v", match)
	}
}

func TestTwoSandboxesOnOneWorkspaceAreAmbiguous(t *testing.T) {
	match := resolve([]*Sandbox{fake("a", "/repo"), fake("b", "/repo")}, checkoutAt("/repo/x"))
	ambiguous, ok := match.(*Ambiguous)
	if !ok {
		t.Fatalf("match = %#v", match)
	}
	if len(ambiguous.Candidates) != 2 || ambiguous.Candidates[0].Name != "a" || ambiguous.Candidates[1].Name != "b" {
		t.Fatalf("candidates = %v", ambiguous.Candidates)
	}
}

func TestRankOrdersByRecencyThenName(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	old := fakeAt("zeta", "/repo", now.Add(-24*time.Hour))
	freshB := fakeAt("beta", "/repo", now)
	freshA := fakeAt("alpha", "/repo", now)
	ranked := rank(checkoutAt("/repo"), []*Sandbox{old, freshB, freshA})
	names := []string{}
	for _, sandbox := range ranked {
		names = append(names, sandbox.Name)
	}
	if strings.Join(names, ",") != "alpha,beta,zeta" {
		t.Fatalf("ranked = %v", names)
	}
}

func TestRankExcludesSiblingCheckouts(t *testing.T) {
	ranked := rank(checkoutAt(ABV+"/abv-erechnung-eingang"), parsed(t))
	if len(ranked) != 1 || ranked[0].Name != "erechnung-eingang" {
		t.Fatalf("ranked = %v", ranked)
	}
}

func TestCoversNestedButNotSibling(t *testing.T) {
	sandbox := byName(t, "abv-sandbox")
	if !sandboxCovers(sandbox, ABV+"/abv-monorepo/services") {
		t.Fatalf("expected to cover the nested path")
	}
	if sandboxCovers(sandbox, ABV+"/abv-erechnung-eingang") {
		t.Fatalf("expected not to cover a sibling")
	}
}

func TestMatchDepthIsNoneWhenUncovered(t *testing.T) {
	if _, ok := sandboxDepth(byName(t, "sbx-kit-builder"), ABV+"/abv-monorepo"); ok {
		t.Fatalf("expected no depth")
	}
	got, ok := sandboxDepth(byName(t, "abv-sandbox"), ABV+"/abv-monorepo/x")
	if !ok || got != len(ABV+"/abv-monorepo") {
		t.Fatalf("depth = %d", got)
	}
}

func TestPrimaryWorkspacePrefersEffectiveWorkingDir(t *testing.T) {
	workdir := "/b/c/d"
	sandbox := &Sandbox{
		Name:                "two",
		SandboxID:           "id",
		Agent:               "opencode",
		Status:              StatusRunning,
		Workspaces:          []string{"/a", "/b/c"},
		LastUsedAt:          time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
		EffectiveWorkingDir: &workdir,
	}
	primary := primaryWorkspace(sandbox)
	if primary == nil || *primary != "/b/c" {
		t.Fatalf("primary = %v", primary)
	}
}

func TestPrimaryWorkspaceFallsBackToFirst(t *testing.T) {
	primary := primaryWorkspace(byName(t, "abv-sandbox"))
	if primary == nil || *primary != ABV+"/abv-monorepo" {
		t.Fatalf("primary = %v", primary)
	}
}

func TestMirrorsNestedCwdUnderOneToOneMount(t *testing.T) {
	if !mirrors(byName(t, "abv-sandbox"), ABV+"/abv-monorepo/services/billing") {
		t.Fatalf("expected a mirrored path")
	}
}

func TestMirrorsIsFalseForPlumbingAndForeignPaths(t *testing.T) {
	sandbox := byName(t, "abv-sandbox")
	if mirrors(sandbox, ABV+"/abv-erechnung-eingang") {
		t.Fatalf("foreign path should not mirror")
	}
	if mirrors(byName(t, "sbx-kit-builder"), "/home/agent/workspace") {
		t.Fatalf("plumbing should not mirror")
	}
}

func TestMirrorsIsFalseWhenTargetDiffers(t *testing.T) {
	sandbox := byName(t, "abv-sandbox")
	sandbox.Mounts = []string{"/host/repo:/workspace/repo"}
	if mirrors(sandbox, "/host/repo") {
		t.Fatalf("a differing target is not a mirror")
	}
}

func TestDefaultNameIsTheCheckoutBasename(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-neu")
	name, err := derivedName(checkout, parsed(t), defaultConfig())
	if err != nil || name != "abv-neu" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestPrefixIsHonoured(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-neu")
	cfg := defaultConfig()
	cfg.NamePrefix = "t-"
	name, err := derivedName(checkout, parsed(t), cfg)
	if err != nil || name != "t-abv-neu" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestForeignHolderQualifiesWithParent(t *testing.T) {
	sandboxes := []*Sandbox{fake("z", "/elsewhere/one")}
	name, err := derivedName(checkoutAt("/a/y/z"), sandboxes, defaultConfig())
	if err != nil || name != "y-z" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestBothTakenFallsBackToPathHash(t *testing.T) {
	checkout := checkoutAt("/a/y/z")
	sum := sha1.Sum([]byte(resolvePath(checkout.Root)))
	digest := hex.EncodeToString(sum[:])[:6]
	sandboxes := []*Sandbox{fake("z", "/elsewhere/one"), fake("y-z", "/elsewhere/two")}
	name, err := derivedName(checkout, sandboxes, defaultConfig())
	if err != nil || name != "y-z-"+digest {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestAllThreeTakenRaisesNameCollision(t *testing.T) {
	checkout := checkoutAt("/a/y/z")
	sum := sha1.Sum([]byte(resolvePath(checkout.Root)))
	digest := hex.EncodeToString(sum[:])[:6]
	sandboxes := []*Sandbox{
		fake("z", "/elsewhere/one"),
		fake("y-z", "/elsewhere/two"),
		fake("y-z-"+digest, "/elsewhere/three"),
	}
	_, err := derivedName(checkout, sandboxes, defaultConfig())
	if err == nil {
		t.Fatalf("expected a NameCollision")
	}
	if !strings.Contains(err.Error(), "/a/y/z") || !strings.Contains(err.Error(), "/elsewhere") {
		t.Fatalf("err = %v", err)
	}
}

func TestHolderThatCoversRootKeepsTheBaseName(t *testing.T) {
	checkout := checkoutAt("/a/b")
	name, err := derivedName(checkout, []*Sandbox{fake("b", "/a/b")}, defaultConfig())
	if err != nil || name != "b" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestDegenerateBasenameBecomesSandbox(t *testing.T) {
	checkout := checkoutAt("/a/...")
	name, err := derivedName(checkout, nil, defaultConfig())
	if err != nil || name != "sandbox" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
}

func TestSlugTrimsAndCuts(t *testing.T) {
	if got := slug("  ABV_Repo  "); got != "abv-repo" {
		t.Fatalf("slug = %q", got)
	}
	if got := slug(strings.Repeat("x", 60)); len(got) != NAME_LIMIT {
		t.Fatalf("slug length = %d", len(got))
	}
}

func TestAutoNeedsBothBinaryAndRexEnv(t *testing.T) {
	if got := resolveAttach(AttachAuto, true, true); got != AttachBlock {
		t.Fatalf("got %q", got)
	}
	if got := resolveAttach(AttachAuto, true, false); got != AttachHere {
		t.Fatalf("got %q", got)
	}
	if got := resolveAttach(AttachAuto, false, true); got != AttachHere {
		t.Fatalf("got %q", got)
	}
}

func TestBlockDegradesWithoutRex(t *testing.T) {
	if got := resolveAttach(AttachBlock, true, false); got != AttachBlock {
		t.Fatalf("got %q", got)
	}
	if got := resolveAttach(AttachBlock, false, true); got != AttachHere {
		t.Fatalf("got %q", got)
	}
}

func TestHereAndNonePassThrough(t *testing.T) {
	if got := resolveAttach(AttachHere, true, true); got != AttachHere {
		t.Fatalf("got %q", got)
	}
	if got := resolveAttach(AttachNone, true, true); got != AttachNone {
		t.Fatalf("got %q", got)
	}
}

func TestAttachArgvIncludesWorkdirWhenMirrored(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-monorepo/services")
	got := attachArgv(byName(t, "abv-sandbox"), checkout)
	want := []string{sbxBin(), "run", "--name", "abv-sandbox", "-w", checkout.Cwd}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("argv = %v", got)
	}
}

func TestAttachArgvOmitsWorkdirWhenNotMirrored(t *testing.T) {
	sandbox := byName(t, "abv-sandbox")
	sandbox.Mounts = nil
	got := attachArgv(sandbox, checkoutAt(ABV+"/abv-monorepo"))
	want := []string{sbxBin(), "run", "--name", "abv-sandbox"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("argv = %v", got)
	}
}

func TestPlanLaunchBlockCarriesLabelAndCwd(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-monorepo")
	plan, ok := planLaunch(byName(t, "abv-sandbox"), checkout, AttachBlock, true).(*RexBlock)
	if !ok {
		t.Fatalf("expected a RexBlock")
	}
	if plan.Label != "abv-sandbox" || plan.Cwd != checkout.Cwd {
		t.Fatalf("plan = %+v", plan)
	}
	head := strings.Join(plan.Argv[:4], "\x00")
	if head != strings.Join([]string{sbxBin(), "run", "--name", "abv-sandbox"}, "\x00") {
		t.Fatalf("argv = %v", plan.Argv)
	}
}

func TestPlanLaunchHereAndMissingRex(t *testing.T) {
	checkout := checkoutAt(ABV + "/abv-monorepo")
	here, ok := planLaunch(byName(t, "abv-sandbox"), checkout, AttachHere, true).(*ExecHere)
	if !ok {
		t.Fatalf("expected ExecHere")
	}
	degraded, ok := planLaunch(byName(t, "abv-sandbox"), checkout, AttachBlock, false).(*ExecHere)
	if !ok {
		t.Fatalf("expected ExecHere")
	}
	if strings.Join(here.Argv, "\x00") != strings.Join(degraded.Argv, "\x00") {
		t.Fatalf("argv differ: %v vs %v", here.Argv, degraded.Argv)
	}
}

func TestChooseReportsAmbiguityInOneLine(t *testing.T) {
	checkout := checkoutAt("/repo")
	notes := []string{}
	match := resolve([]*Sandbox{fake("a", "/repo"), fake("b", "/repo")}, checkout)
	picked := choose(match, checkout, func(message string) { notes = append(notes, message) })
	if picked == nil || picked.Name != "a" {
		t.Fatalf("picked = %v", picked)
	}
	want := "note: 2 sandboxes cover /repo; using a (running); others: b; pass --sandbox to choose"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes = %q", notes)
	}
}

func TestChooseUnboundIsSilent(t *testing.T) {
	notes := []string{}
	if picked := choose(&Unbound{}, checkoutAt("/repo"), func(message string) { notes = append(notes, message) }); picked != nil {
		t.Fatalf("picked = %v", picked)
	}
	if len(notes) != 0 {
		t.Fatalf("notes = %q", notes)
	}
}

func TestAgoBuckets(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		then time.Time
		want string
	}{
		{now.Add(-5 * time.Second), "now"},
		{now.Add(-5 * time.Minute), "5m"},
		{now.Add(-3 * time.Hour), "3h"},
		{now.Add(-6 * 24 * time.Hour), "6d"},
	}
	for _, tc := range cases {
		if got := ago(tc.then, now); got != tc.want {
			t.Fatalf("ago(%v) = %q, want %q", tc.then, got, tc.want)
		}
	}
}

func TestSplitCommandSplitsAtTheSeparator(t *testing.T) {
	head, command := splitCommand([]string{"exec", "/tmp", "--", "git", "status"})
	if strings.Join(head, "\x00") != "exec\x00/tmp" || strings.Join(command, "\x00") != "git\x00status" {
		t.Fatalf("head = %v, command = %v", head, command)
	}
	head, command = splitCommand([]string{"ls"})
	if strings.Join(head, "\x00") != "ls" || len(command) != 0 {
		t.Fatalf("head = %v, command = %v", head, command)
	}
}

func TestParentPathOfRootIsItself(t *testing.T) {
	if filepath.Dir("/") != "/" {
		t.Fatalf("unexpected parent of root")
	}
}
