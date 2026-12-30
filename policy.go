package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// pathUnder reports whether path is ancestor or is below it, lexically.
func pathUnder(ancestor, path string) bool {
	if path == ancestor {
		return true
	}
	if ancestor == "/" {
		return strings.HasPrefix(path, "/")
	}
	return strings.HasPrefix(path, ancestor+"/")
}

// sandboxCovers: true if `path` equals or descends from a workspace.
func sandboxCovers(sandbox *Sandbox, path string) bool {
	for _, ws := range sandbox.Workspaces {
		if pathUnder(ws, path) {
			return true
		}
	}
	return false
}

// sandboxDepth: length of the longest covering workspace, or false when uncovered.
func sandboxDepth(sandbox *Sandbox, path string) (int, bool) {
	depth, found := 0, false
	for _, ws := range sandbox.Workspaces {
		if pathUnder(ws, path) {
			n := utf8.RuneCountInString(ws)
			if !found || n > depth {
				depth, found = n, true
			}
		}
	}
	return depth, found
}

// primaryWorkspace: the workspace covering effective_working_dir, else workspaces[0], else nil.
func primaryWorkspace(sandbox *Sandbox) *string {
	if workdir := sandbox.EffectiveWorkingDir; workdir != nil {
		for i := range sandbox.Workspaces {
			if pathUnder(sandbox.Workspaces[i], *workdir) {
				return &sandbox.Workspaces[i]
			}
		}
	}
	if len(sandbox.Workspaces) > 0 {
		return &sandbox.Workspaces[0]
	}
	return nil
}

// mirrors: true if `path` exists at the identical path inside the sandbox.
//
// A mount is 1:1 when its host and target are equal; every path below such a
// mount is then mirrored too.
func mirrors(sandbox *Sandbox, path string) bool {
	for _, mount := range sandbox.Mounts {
		host, rest, ok := strings.Cut(mount, ":")
		if !ok {
			continue
		}
		target, _, _ := strings.Cut(rest, ":")
		if target == "" {
			target = host
		}
		if host != target {
			continue
		}
		if pathUnder(cleanPath(host), path) {
			return true
		}
	}
	return false
}

// rank: covering sandboxes, best first: depth DESC, last_used_at DESC, name ASC.
func rank(checkout *Checkout, sandboxes []*Sandbox) []*Sandbox {
	matching := make([]*Sandbox, 0, len(sandboxes))
	for _, s := range sandboxes {
		if sandboxCovers(s, checkout.Cwd) {
			matching = append(matching, s)
		}
	}
	sort.SliceStable(matching, func(i, j int) bool {
		di, _ := sandboxDepth(matching[i], checkout.Cwd)
		dj, _ := sandboxDepth(matching[j], checkout.Cwd)
		if di != dj {
			return di > dj
		}
		if !matching[i].LastUsedAt.Equal(matching[j].LastUsedAt) {
			return matching[i].LastUsedAt.After(matching[j].LastUsedAt)
		}
		return matching[i].Name < matching[j].Name
	})
	return matching
}

// resolve is the single source of truth for "which sandbox owns this path".
//
// Only the deepest matching group survives; 0 -> Unbound, 1 -> Unique, else
// Ambiguous with candidates already ranked (I4).
func resolve(sandboxes []*Sandbox, checkout *Checkout) Match {
	ranked := rank(checkout, sandboxes)
	if len(ranked) == 0 {
		return &Unbound{}
	}
	top, _ := sandboxDepth(ranked[0], checkout.Cwd)
	deepest := make([]*Sandbox, 0, len(ranked))
	for _, s := range ranked {
		if d, _ := sandboxDepth(s, checkout.Cwd); d == top {
			deepest = append(deepest, s)
		}
	}
	if len(deepest) == 1 {
		return &Unique{Sandbox: deepest[0]}
	}
	return &Ambiguous{Candidates: deepest}
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

// slug: lowercase alnum groups joined by '-', at most NAME_LIMIT chars.
func slug(text string) string {
	s := slugStrip.ReplaceAllString(strings.ToLower(text), "-")
	s = strings.Trim(s, "-")
	if len(s) > NAME_LIMIT {
		s = s[:NAME_LIMIT]
	}
	s = strings.Trim(s, "-")
	if s == "" {
		return "sandbox"
	}
	return s
}

// derivedName: deterministic, collision-safe name for a NEW sandbox on this checkout.
//
// Candidates, in order: prefix+slug(root), prefix+slug(parent)+"-"+slug(root),
// then that name plus "-"+sha1(realpath(root))[:6]. A name held only by a
// sandbox that already covers this root is ours.
func derivedName(checkout *Checkout, sandboxes []*Sandbox, cfg *Config) (string, error) {
	rootSlug := slug(baseName(checkout.Root))
	base := cfg.NamePrefix + rootSlug
	parent := parentPath(checkout.Root)
	parentCandidate := base
	if parent != checkout.Root {
		parentCandidate = cfg.NamePrefix + slug(baseName(parent)) + "-" + rootSlug
	}
	sum := sha1.Sum([]byte(resolvePath(checkout.Root)))
	digest := hex.EncodeToString(sum[:])[:6]
	hashed := parentCandidate + "-" + digest

	candidates := []string{base, parentCandidate, hashed}
	for _, candidate := range candidates {
		held := false
		for _, s := range sandboxes {
			if s.Name == candidate && !sandboxCovers(s, checkout.Root) {
				held = true
				break
			}
		}
		if !held {
			return candidate, nil
		}
	}

	holders := []*Sandbox{}
	names := []string{}
	for _, s := range sandboxes {
		if s.Name == base || s.Name == parentCandidate || s.Name == hashed {
			holders = append(holders, s)
			names = append(names, s.Name)
		}
	}
	sort.Strings(names)
	described := make([]string, len(holders))
	for i, s := range holders {
		described[i] = describeWorkspaces(s)
	}
	return "", &NameCollision{Msg: fmt.Sprintf(
		"no free name for %s; %s belong to other checkouts (%s); "+
			"pass --sandbox to pick one or run `sbx create --name <name> <kit> %s`",
		checkout.Root, strings.Join(names, ", "), strings.Join(described, ", "), checkout.Root)}
}

func describeWorkspaces(sandbox *Sandbox) string {
	if len(sandbox.Workspaces) == 0 {
		return "no workspace"
	}
	return strings.Join(sandbox.Workspaces, ", ")
}

// resolveAttach collapses AUTO/BLOCK into BLOCK or HERE; NONE and HERE pass through.
//
// `auto` attaches in a new block only when a rex executable exists AND the
// process looks like it runs inside Rex; `block` without rex degrades to
// `here` rather than failing.
func resolveAttach(requested Attach, rexBinary bool, rexEnv bool) Attach {
	if requested == AttachNone || requested == AttachHere {
		return requested
	}
	if requested == AttachAuto {
		if rexBinary && rexEnv {
			return AttachBlock
		}
		return AttachHere
	}
	if rexBinary {
		return AttachBlock
	}
	return AttachHere
}

// attachArgv is the `sbx run` line that enters this sandbox at the user's own directory.
//
// `-w` is added only when the checkout is mirrored 1:1, because a host path
// that does not exist inside the sandbox would abort the attach.
func attachArgv(sandbox *Sandbox, checkout *Checkout) []string {
	argv := []string{sbxBin(), "run", "--name", sandbox.Name}
	if mirrors(sandbox, checkout.Cwd) {
		argv = append(argv, "-w", checkout.Cwd)
	}
	return argv
}

// planLaunch: a Rex block, or exec in this pane.
//
// `attach` is BLOCK or HERE (AUTO and NONE are resolved before this call).
// BLOCK degrades to ExecHere when rex is missing, so the user always lands
// somewhere.
func planLaunch(sandbox *Sandbox, checkout *Checkout, attach Attach, rexAvailable bool) Plan {
	argv := attachArgv(sandbox, checkout)
	if attach == AttachBlock && rexAvailable {
		return &RexBlock{Argv: argv, Cwd: checkout.Cwd, Label: sandbox.Name}
	}
	return &ExecHere{Argv: argv}
}

// rexHostEndpoint is the SSH endpoint Rex uses to reach a sandbox's embedded
// Rex server through Docker Sandbox's managed `sbx setup ssh` config.
func rexHostEndpoint(sandbox *Sandbox) string {
	return "ssh://" + sandbox.Name + ".sbx"
}

func rexSessionCwd(sandbox *Sandbox, checkout *Checkout) *string {
	if mirrors(sandbox, checkout.Cwd) {
		cwd := checkout.Cwd
		return &cwd
	}
	if sandbox.EffectiveWorkingDir != nil {
		cwd := *sandbox.EffectiveWorkingDir
		return &cwd
	}
	return nil
}

func rexSessionArgv(sandbox *Sandbox, checkout *Checkout) []string {
	argv := []string{"rex", "-S", sandbox.Name, "new", sandbox.Name}
	if cwd := rexSessionCwd(sandbox, checkout); cwd != nil {
		argv = append(argv, "--cwd", *cwd)
	}
	return argv
}

// ensureRexHost adds the sandbox as a Rex host unless a matching host already
// exists. A same-label host with another endpoint is left alone.
func ensureRexHost(rex Rex, sandbox *Sandbox, err func(string)) error {
	label := sandbox.Name
	endpoint := rexHostEndpoint(sandbox)
	hosts, err2 := rex.Hosts()
	if err2 != nil {
		return err2
	}
	for _, host := range hosts {
		if !strings.EqualFold(host.Label, label) {
			continue
		}
		for _, existing := range host.Endpoints {
			if existing == endpoint {
				return nil
			}
		}
		return &SbxFailed{Msg: fmt.Sprintf(
			"rex host %s already exists with %s, want %s; "+
				"remove or rename that host, then run sbx-rex up again",
			label, strings.Join(host.Endpoints, ", "), endpoint)}
	}
	err(fmt.Sprintf("sbx-rex: adding Rex host %s at %s", label, endpoint))
	return rex.AddHost(label, endpoint)
}

// choose maps a Match to one sandbox, reporting ambiguity in exactly one line.
//
// Unbound yields nil and prints nothing; Ambiguous yields the top of the
// ranking and names the alternates. sbx-rex never blocks on a prompt.
func choose(match Match, checkout *Checkout, err func(string)) *Sandbox {
	switch m := match.(type) {
	case *Unique:
		return m.Sandbox
	case *Ambiguous:
		best := m.Candidates[0]
		others := make([]string, 0, len(m.Candidates)-1)
		for _, s := range m.Candidates[1:] {
			others = append(others, s.Name)
		}
		err(fmt.Sprintf(
			"note: %d sandboxes cover %s; using %s (%s); others: %s; pass --sandbox to choose",
			len(m.Candidates), checkout.Root, best.Name, best.Status, strings.Join(others, ", ")))
		return best
	}
	return nil
}

// ago renders a timestamp the way the USED column expects: now, Nm, Nh, Nd.
func ago(then, now time.Time) string {
	seconds := int(now.Sub(then).Seconds())
	if seconds < 60 {
		return "now"
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm", seconds/60)
	}
	if seconds < 86400 {
		return fmt.Sprintf("%dh", seconds/3600)
	}
	return fmt.Sprintf("%dd", seconds/86400)
}
