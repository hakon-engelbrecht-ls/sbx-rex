package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

type options struct {
	command   string
	path      string
	attach    string
	attachSet bool
	sandbox   string
	kit       string
	dryRun    bool
	asJSON    bool
	cmd       []string
}

type optionSpec struct {
	name     string
	hasValue bool
	apply    func(*options, string)
}

func upSpecs() []optionSpec {
	return []optionSpec{
		{"attach", true, func(o *options, v string) { o.attach, o.attachSet = v, true }},
		{"sandbox", true, func(o *options, v string) { o.sandbox = v }},
		{"kit", true, func(o *options, v string) { o.kit = v }},
		{"dry-run", false, func(o *options, v string) { o.dryRun = true }},
		{"json", false, func(o *options, v string) { o.asJSON = true }},
	}
}

func execSpecs() []optionSpec {
	return []optionSpec{
		{"sandbox", true, func(o *options, v string) { o.sandbox = v }},
	}
}

func lsSpecs() []optionSpec {
	return []optionSpec{
		{"json", false, func(o *options, v string) { o.asJSON = true }},
	}
}

func whichSpecs() []optionSpec {
	return []optionSpec{
		{"json", false, func(o *options, v string) { o.asJSON = true }},
		{"sandbox", true, func(o *options, v string) { o.sandbox = v }},
	}
}

const topUsage = "usage: sbx-rex [-h] [--version] {up,exec,x,ls,which,version} ..."

func usageError(message string) {
	fmt.Fprintf(os.Stderr, "%s\nsbx-rex: error: %s\n", topUsage, message)
}

func usageFor(command string) string {
	switch command {
	case "up":
		return "usage: sbx-rex up [-h] [--attach {auto,block,here,none}] [--sandbox NAME]\n" +
			"                  [--kit REF] [--dry-run] [--json]\n" +
			"                  [path]"
	case "exec", "x":
		return "usage: sbx-rex exec [PATH] -- CMD..."
	case "ls":
		return "usage: sbx-rex ls [-h] [--json] [path]"
	}
	return "usage: sbx-rex which [-h] [--json] [--sandbox NAME] [path]"
}

func commandError(command, message string) {
	name := command
	if name == "x" {
		name = "exec"
	}
	fmt.Fprintf(os.Stderr, "%s\nsbx-rex %s: error: %s\n", usageFor(command), name, message)
}

func printHelp(command string) {
	switch command {
	case "up":
		fmt.Fprint(os.Stdout, `usage: sbx-rex up [-h] [--attach {auto,block,here,none}] [--sandbox NAME]
                  [--kit REF] [--dry-run] [--json] [path]

Reuse or create this checkout's sandbox, then enter it.

positional arguments:
  path                  checkout directory (default: the current directory)

options:
  -h, --help            show this help
  --attach MODE         auto, block, here, or none (default: auto)
  --sandbox NAME        use this sandbox, validated against its workspaces
  --kit REF             kit for a created sandbox (default: config default_kit)
  --dry-run             print the plan and exit 0
  --json                print the plan as JSON with --dry-run
`)
	case "exec", "x":
		fmt.Fprint(os.Stdout, `usage: sbx-rex exec [PATH] -- CMD...

Run one command in this checkout's sandbox and pass its exit status through.
It never creates a sandbox.

options:
  -h, --help            show this help
  --sandbox NAME        use this sandbox, validated against its workspaces
  path                  checkout directory (default: the current directory)
`)
	case "ls":
		fmt.Fprint(os.Stdout, `usage: sbx-rex ls [-h] [--json] [path]

Survey sandboxes and the checkouts they belong to.

options:
  -h, --help            show this help
  --json                machine-readable output
  path                  checkout directory (default: the current directory)
`)
	case "which":
		fmt.Fprint(os.Stdout, `usage: sbx-rex which [-h] [--json] [--sandbox NAME] [path]

Print the resolved sandbox name and nothing else.

options:
  -h, --help            show this help
  --json                machine-readable output
  --sandbox NAME        print this sandbox after validating it
  path                  checkout directory (default: the current directory)
`)
	default:
		fmt.Fprint(os.Stdout, `usage: sbx-rex [-h] [--version] {up,exec,x,ls,which,version} ...

Put me in the sandbox that belongs to this checkout.

commands:
  up      reuse-or-create this checkout's sandbox and enter it
  exec    run one command in this checkout's sandbox (alias: x)
  ls      survey sandboxes and their checkouts
  which   print the resolved sandbox name
  version print the version and exit

options:
  -h, --help            show this help
  --version             print the version and exit

Run "sbx-rex COMMAND --help" for the flags of one command.
`)
	}
}

// parseArgs takes the tokens before `--` and returns the same options argparse
// would have produced. The exit code is honoured only when ok is false.
func parseArgs(head []string) (*options, int, bool) {
	o := &options{}
	if cwd, err := os.Getwd(); err == nil {
		o.path = cwd
	} else {
		o.path = "."
	}
	if len(head) == 0 {
		usageError("the following arguments are required: command")
		return nil, EXIT_USAGE, false
	}

	command := head[0]
	if command == "-h" || command == "--help" {
		printHelp("")
		return nil, EXIT_OK, false
	}
	var specs []optionSpec
	switch command {
	case "up":
		specs = upSpecs()
	case "exec", "x":
		specs = execSpecs()
	case "ls":
		specs = lsSpecs()
	case "which":
		specs = whichSpecs()
	default:
		if strings.HasPrefix(command, "-") {
			if len(head) == 1 {
				usageError("the following arguments are required: command")
			} else {
				usageError("unrecognized arguments: " + command)
			}
			return nil, EXIT_USAGE, false
		}
		usageError(fmt.Sprintf(
			"argument command: invalid choice: %s (choose from 'up', 'exec', 'x', 'ls', 'which', 'version', '--version')",
			pyStrRepr(command)))
		return nil, EXIT_USAGE, false
	}
	o.command = command

	positionals := []string{}
	rest := head[1:]
	for i := 0; i < len(rest); i++ {
		token := rest[i]
		switch {
		case token == "--":
			positionals = append(positionals, rest[i+1:]...)
			i = len(rest)
		case strings.HasPrefix(token, "--"):
			name, inline, hasInline := strings.Cut(token[2:], "=")
			if name == "help" {
				printHelp(command)
				return nil, EXIT_OK, false
			}
			index, ambiguous, found := findOption(specs, name)
			if ambiguous {
				commandError(command, fmt.Sprintf("ambiguous option: --%s", name))
				return nil, EXIT_USAGE, false
			}
			if !found {
				usageError("unrecognized arguments: " + token)
				return nil, EXIT_USAGE, false
			}
			spec := specs[index]
			if !spec.hasValue {
				if hasInline {
					commandError(command, fmt.Sprintf("argument --%s: ignored explicit argument %s", spec.name, pyStrRepr(inline)))
					return nil, EXIT_USAGE, false
				}
				spec.apply(o, "")
				continue
			}
			value := inline
			if !hasInline {
				if i+1 >= len(rest) {
					commandError(command, fmt.Sprintf("argument --%s: expected one argument", spec.name))
					return nil, EXIT_USAGE, false
				}
				i++
				value = rest[i]
			}
			spec.apply(o, value)
		case len(token) > 1 && token[0] == '-':
			if token == "-h" {
				printHelp(command)
				return nil, EXIT_OK, false
			}
			usageError("unrecognized arguments: " + token)
			return nil, EXIT_USAGE, false
		default:
			positionals = append(positionals, token)
		}
	}

	if len(positionals) > 1 {
		usageError("unrecognized arguments: " + strings.Join(positionals[1:], " "))
		return nil, EXIT_USAGE, false
	}
	if len(positionals) == 1 {
		o.path = positionals[0]
	}
	if o.attachSet && !isAttach(o.attach) {
		commandError(command, fmt.Sprintf(
			"argument --attach: invalid choice: %s (choose from 'auto', 'block', 'here', 'none')", pyStrRepr(o.attach)))
		return nil, EXIT_USAGE, false
	}
	return o, EXIT_OK, true
}

func findOption(specs []optionSpec, name string) (int, bool, bool) {
	candidates := []int{}
	for i, spec := range specs {
		if spec.name == name {
			return i, false, true
		}
		if strings.HasPrefix(spec.name, name) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 1 {
		return candidates[0], false, true
	}
	if len(candidates) > 1 {
		return 0, true, false
	}
	return 0, false, false
}

// ---------------------------------------------------------------------------
// intents
// ---------------------------------------------------------------------------

// ensureSandbox returns the sandbox that owns this checkout, creating one if Unbound.
//
// The result is the sandbox that covers the checkout, not the name that was
// asked for, so a concurrent creator that won the race is adopted instead of
// duplicated. A create failure is never interpreted; the next resolve decides.
func ensureSandbox(sbx Sbx, checkout *Checkout, cfg *Config, kitOverride string, err func(string)) (*Sandbox, error) {
	kit := cfg.DefaultKit
	if kitOverride != "" {
		kit = kitOverride
	}
	if kit == "" {
		return nil, &ConfigError{Msg: "no kit for a new sandbox; set default_kit in " +
			defaultConfigPath() + " or pass --kit REF"}
	}
	var lastError error
	lastName := ""

	for attempt := 0; attempt < CREATE_ATTEMPTS; attempt++ {
		sandboxes, err2 := sbx.List()
		if err2 != nil {
			return nil, err2
		}
		if picked := choose(resolve(sandboxes, checkout), checkout, err); picked != nil {
			return picked, nil
		}
		name, derr := derivedName(checkout, sandboxes, cfg)
		if derr != nil {
			return nil, derr
		}
		lastName = name
		err(fmt.Sprintf("sbx-rex: creating %s with %s for %s", lastName, kit, checkout.Root))
		if cerr := sbx.Create(lastName, kit, checkout.Root); cerr != nil {
			lastError = cerr
		}
	}

	sandboxes, err2 := sbx.List()
	if err2 != nil {
		return nil, err2
	}
	if picked := choose(resolve(sandboxes, checkout), checkout, err); picked != nil {
		return picked, nil
	}

	detail := "create did not converge"
	if lastError != nil {
		detail = lastError.Error()
	}
	return nil, &SbxFailed{Msg: fmt.Sprintf(
		"%s\nretry: sbx create --name %s %s %s\n"+
			"hint: a new sandbox for a kit that needs credentials can fail on first run; "+
			"check sbx secret ls", detail, lastName, kit, checkout.Root)}
}

// namedSandbox is the `--sandbox NAME` selection, validated so a typo cannot misfire.
//
// NAME must exist AND cover the checkout; otherwise one message listing the
// real workspaces of the existing sandbox, and nil.
func namedSandbox(name string, sandboxes []*Sandbox, checkout *Checkout, err func(string)) *Sandbox {
	var found *Sandbox
	for _, s := range sandboxes {
		if s.Name == name {
			found = s
			break
		}
	}
	if found == nil {
		known := make([]string, 0, len(sandboxes))
		for _, s := range sandboxes {
			known = append(known, s.Name)
		}
		listed := "none"
		if len(known) > 0 {
			listed = strings.Join(known, ", ")
		}
		err(fmt.Sprintf("sbx-rex: no sandbox named %s; sbx ls shows: %s", name, listed))
		return nil
	}
	if !sandboxCovers(found, checkout.Root) {
		err(fmt.Sprintf("sbx-rex: sandbox %s does not cover %s; its workspaces: %s",
			name, checkout.Root, describeWorkspaces(found)))
		return nil
	}
	return found
}

// cmdUp reuses or creates, then enters the session. The only command that creates.
func cmdUp(args *options, sbx Sbx, rex Rex, cfg *Config) (int, error) {
	checkout := loadCheckout(args.path)
	sandboxes, err := sbx.List()
	if err != nil {
		return 0, err
	}
	rexAvailable := rex.Available()
	attach := resolveAttach(requestedAttach(args, cfg), rexAvailable, rexEnvPresent())
	rexHost := cfg.RexHost && attach == AttachBlock
	displayAttach := attach
	if rexHost {
		displayAttach = AttachHost
	}
	kit := cfg.DefaultKit
	if args.kit != "" {
		kit = args.kit
	}

	var sandbox *Sandbox
	if args.sandbox != "" {
		sandbox = namedSandbox(args.sandbox, sandboxes, checkout, errLine)
		if sandbox == nil {
			return EXIT_NONE, nil
		}
	} else {
		sandbox = choose(resolve(sandboxes, checkout), checkout, errLine)
	}

	if sandbox == nil {
		if !isWorktree(checkout.Root) {
			children := childWorktrees(checkout.Root)
			if len(children) > 0 {
				listed := make([]string, 0, 5)
				for _, child := range children {
					if len(listed) == 5 {
						break
					}
					listed = append(listed, baseName(child))
				}
				errf("sbx-rex: this looks like a parent of projects; cd into a checkout")
				errf("sbx-rex: %s contains work trees: %s", checkout.Root, strings.Join(listed, ", "))
				errf("retry: cd %s && sbx-rex up", children[0])
				return EXIT_USAGE, nil
			}
		}
		if args.dryRun {
			name, derr := derivedName(checkout, sandboxes, cfg)
			if derr != nil {
				return 0, derr
			}
			printDryRun(checkout, nil, &name, kit, displayAttach, args.asJSON)
			return EXIT_OK, nil
		}
		sandbox, err = ensureSandbox(sbx, checkout, cfg, args.kit, errLine)
		if err != nil {
			return 0, err
		}
	}

	if args.dryRun {
		printDryRun(checkout, sandbox, nil, kit, displayAttach, args.asJSON)
		return EXIT_OK, nil
	}

	errf("sbx-rex: %s (%s, %s) for %s", sandbox.Name, sandbox.Agent, sandbox.Status, checkout.Root)
	if attach == AttachNone {
		errf("sbx-rex: attach with: %s", shlexJoin(attachArgv(sandbox, checkout)))
		return EXIT_OK, nil
	}

	if rexHost {
		if !mirrors(sandbox, checkout.Cwd) {
			errf("sbx-rex: %s does not mirror %s; starting at the sandbox default", sandbox.Name, checkout.Cwd)
		}
		if herr := ensureRexHost(rex, sandbox, errLine); herr != nil {
			return 0, herr
		}
		argv := rexSessionArgv(sandbox, checkout)
		errf("sbx-rex: opening Rex session %s on host %s", sandbox.Name, sandbox.Name)
		if nerr := rex.NewSession(sandbox.Name, sandbox.Name, rexSessionCwd(sandbox, checkout)); nerr != nil {
			return 0, &SbxFailed{Msg: fmt.Sprintf(
				"%s\nsbx-rex: sandbox is ready; run sbx setup ssh, then retry: %s",
				nerr.Error(), shlexJoin(argv))}
		}
		return EXIT_OK, nil
	}

	plan := planLaunch(sandbox, checkout, attach, rexAvailable)
	if block, ok := plan.(*RexBlock); ok {
		if !mirrors(sandbox, checkout.Cwd) {
			errf("sbx-rex: %s does not mirror %s; starting at the agent default", sandbox.Name, checkout.Cwd)
		}
		errf("sbx-rex: opening Rex block %q", block.Label)
		if berr := rex.Block(block.Argv, block.Cwd, block.Label); berr != nil {
			return 0, &SbxFailed{Msg: fmt.Sprintf(
				"%s\nsbx-rex: sandbox is ready; attach with: %s", berr.Error(), shlexJoin(block.Argv))}
		}
		return EXIT_OK, nil
	}

	here := plan.(*ExecHere)
	if !mirrors(sandbox, checkout.Cwd) {
		errf("sbx-rex: %s does not mirror %s; starting at the agent default", sandbox.Name, checkout.Cwd)
	}
	errf("sbx-rex: attaching in this pane: %s", shlexJoin(here.Argv))
	status, err := runInPane(here.Argv)
	if err != nil {
		return 0, err
	}
	return status, nil
}

// cmdExec runs `sbx-rex exec -- CMD...`: the resolver, one command, its own exit status.
//
// It never creates and never attaches. An unbound checkout exits 1 with the
// name `up` would create, so the user can decide.
func cmdExec(args *options, sbx Sbx, cfg *Config) (int, error) {
	if len(args.cmd) == 0 {
		errf("usage: sbx-rex exec [PATH] -- CMD...")
		return EXIT_USAGE, nil
	}
	checkout := loadCheckout(args.path)
	sandboxes, err := sbx.List()
	if err != nil {
		return 0, err
	}

	var sandbox *Sandbox
	if args.sandbox != "" {
		sandbox = namedSandbox(args.sandbox, sandboxes, checkout, errLine)
		if sandbox == nil {
			return EXIT_NONE, nil
		}
	} else {
		sandbox = choose(resolve(sandboxes, checkout), checkout, errLine)
		if sandbox == nil {
			errf("no sandbox for %s; run sbx-rex up", checkout.Root)
			would, derr := derivedName(checkout, sandboxes, cfg)
			if derr == nil {
				errf("sbx-rex: up would create %s", would)
			}
			return EXIT_NONE, nil
		}
	}

	var workdir *string
	if mirrors(sandbox, checkout.Cwd) {
		cwd := checkout.Cwd
		workdir = &cwd
	} else {
		errf("sbx-rex: %s does not mirror %s; using the sandbox default", sandbox.Name, checkout.Cwd)
	}
	tty := isTTY(os.Stdin) && isTTY(os.Stdout)
	return sbx.Exec(sandbox.Name, workdir, args.cmd, tty)
}

type sandboxGroup struct {
	key     *string
	members []*Sandbox
}

// cmdLs surveys sandboxes grouped by primary workspace. Pure read, one `sbx ls`.
func cmdLs(args *options, sbx Sbx, cfg *Config) (int, error) {
	checkout := loadCheckout(args.path)
	sandboxes, err := sbx.List()
	if err != nil {
		return 0, err
	}

	groups := []*sandboxGroup{}
	index := map[string]int{}
	var unbound *sandboxGroup
	for _, sandbox := range sandboxes {
		primary := primaryWorkspace(sandbox)
		if primary == nil {
			if unbound == nil {
				unbound = &sandboxGroup{}
			}
			unbound.members = append(unbound.members, sandbox)
			continue
		}
		if at, ok := index[*primary]; ok {
			groups[at].members = append(groups[at].members, sandbox)
			continue
		}
		index[*primary] = len(groups)
		groups = append(groups, &sandboxGroup{key: primary, members: []*Sandbox{sandbox}})
	}
	for _, group := range groups {
		members := group.members
		sort.SliceStable(members, func(i, j int) bool {
			if !members[i].LastUsedAt.Equal(members[j].LastUsedAt) {
				return members[i].LastUsedAt.After(members[j].LastUsedAt)
			}
			return members[i].Name < members[j].Name
		})
	}
	sort.SliceStable(groups, func(i, j int) bool { return *groups[i].key < *groups[j].key })
	if unbound != nil {
		sort.SliceStable(unbound.members, func(i, j int) bool {
			if !unbound.members[i].LastUsedAt.Equal(unbound.members[j].LastUsedAt) {
				return unbound.members[i].LastUsedAt.After(unbound.members[j].LastUsedAt)
			}
			return unbound.members[i].Name < unbound.members[j].Name
		})
	}

	currentKey := currentGroupKey(groups, checkout)
	match := resolve(sandboxes, checkout)
	var unique *string
	if found, ok := match.(*Unique); ok {
		name := found.Sandbox.Name
		unique = &name
	}
	var wouldCreate *string
	if currentKey == nil {
		if name, derr := derivedName(checkout, sandboxes, cfg); derr == nil {
			wouldCreate = &name
		}
	}

	ordered := make([]*sandboxGroup, 0, len(groups)+1)
	ordered = append(ordered, groups...)
	if unbound != nil {
		ordered = append(ordered, unbound)
	}

	if args.asJSON {
		list := []any{}
		for _, group := range ordered {
			for _, sandbox := range group.members {
				workspaces := []any{}
				for _, ws := range sandbox.Workspaces {
					workspaces = append(workspaces, ws)
				}
				current := group.key != nil && currentKey != nil && *group.key == *currentKey
				list = append(list, jobj{
					{"name", sandbox.Name},
					{"agent", sandbox.Agent},
					{"status", string(sandbox.Status)},
					{"workspaces", workspaces},
					{"primary_workspace", strOrNil(primaryWorkspace(sandbox))},
					{"last_used_at", formatTimestamp(sandbox.LastUsedAt)},
					{"current", current},
				})
			}
		}
		fmt.Fprintln(os.Stdout, encodeJSON(jobj{
			{"sbx", sbxBin()},
			{"checkout", jobj{
				{"root", checkout.Root},
				{"cwd", checkout.Cwd},
				{"sandbox", strOrNil(unique)},
				{"would_create", strOrNil(wouldCreate)},
				{"ambiguous", isAmbiguous(match)},
			}},
			{"sandboxes", list},
		}, 0))
		return EXIT_OK, nil
	}

	now := time.Now().UTC()
	rows := [][5]string{}
	for _, group := range ordered {
		label := "(no checkout)"
		if group.key != nil {
			label = *group.key
		}
		if len(group.members) > 1 {
			label += fmt.Sprintf(" (%d sandboxes)", len(group.members))
		}
		marker := "  "
		if group.key != nil && currentKey != nil && *group.key == *currentKey {
			marker = "* "
		}
		for offset, sandbox := range group.members {
			checkoutCell := ""
			if offset == 0 {
				checkoutCell = marker + label
			}
			rows = append(rows, [5]string{
				checkoutCell,
				sandbox.Name,
				sandbox.Agent,
				string(sandbox.Status),
				ago(sandbox.LastUsedAt, now),
			})
		}
	}
	if currentKey == nil {
		second := ""
		if wouldCreate != nil {
			second = "-> would create " + *wouldCreate
		} else {
			second = "-> no free name"
		}
		rows = append(rows, [5]string{
			"  " + baseName(checkout.Root) + " - none yet",
			second,
			"",
			"",
			"",
		})
	}

	printTable([5]string{"CHECKOUT", "SANDBOX", "AGENT", "STATE", "USED"}, rows)
	return EXIT_OK, nil
}

// cmdWhich prints just the resolved name. Exit 0 unique, 1 none, 2 ambiguous.
func cmdWhich(args *options, sbx Sbx, cfg *Config) (int, error) {
	checkout := loadCheckout(args.path)
	sandboxes, err := sbx.List()
	if err != nil {
		return 0, err
	}

	if args.sandbox != "" {
		sandbox := namedSandbox(args.sandbox, sandboxes, checkout, errLine)
		if sandbox == nil {
			return EXIT_NONE, nil
		}
		emitName(&sandbox.Name, args.asJSON, false)
		return EXIT_OK, nil
	}

	match := resolve(sandboxes, checkout)
	if found, ok := match.(*Unique); ok {
		emitName(&found.Sandbox.Name, args.asJSON, false)
		return EXIT_OK, nil
	}
	if ambiguous, ok := match.(*Ambiguous); ok {
		best := ambiguous.Candidates[0]
		others := make([]string, 0, len(ambiguous.Candidates)-1)
		for _, s := range ambiguous.Candidates[1:] {
			others = append(others, s.Name)
		}
		errf("note: %d sandboxes cover %s; using %s (%s); others: %s; pass --sandbox to choose",
			len(ambiguous.Candidates), checkout.Root, best.Name, best.Status, strings.Join(others, ", "))
		emitName(&best.Name, args.asJSON, true)
		return EXIT_USAGE, nil
	}
	errf("no sandbox for %s; run sbx-rex up", checkout.Root)
	emitName(nil, args.asJSON, false)
	return EXIT_NONE, nil
}

func emitName(name *string, asJSON bool, ambiguous bool) {
	if asJSON {
		fmt.Fprintln(os.Stdout, encodeJSON(jobj{
			{"name", strOrNil(name)},
			{"ambiguous", ambiguous},
		}, -1))
		return
	}
	if name != nil {
		fmt.Fprintln(os.Stdout, *name)
	}
}

func currentGroupKey(groups []*sandboxGroup, checkout *Checkout) *string {
	var current *string
	for _, group := range groups {
		if !pathUnder(*group.key, checkout.Root) {
			continue
		}
		if current == nil || len(*group.key) > len(*current) {
			key := *group.key
			current = &key
		}
	}
	return current
}

func requestedAttach(args *options, cfg *Config) Attach {
	if args.attachSet && args.attach != "" {
		return Attach(args.attach)
	}
	return cfg.Attach
}

func isAmbiguous(match Match) bool {
	_, ok := match.(*Ambiguous)
	return ok
}

func printDryRun(checkout *Checkout, sandbox *Sandbox, wouldCreate *string, kit string, attach Attach, asJSON bool) {
	var sandboxName, status any
	if sandbox != nil {
		sandboxName = sandbox.Name
		status = string(sandbox.Status)
	}
	plan := jobj{
		{"sbx", sbxBin()},
		{"root", checkout.Root},
		{"cwd", checkout.Cwd},
		{"sandbox", sandboxName},
		{"status", status},
		{"create", strOrNil(wouldCreate)},
		{"kit", kit},
		{"attach", string(attach)},
	}
	if asJSON {
		fmt.Fprintln(os.Stdout, encodeJSON(plan, -1))
		return
	}
	shown := "none"
	if sandbox != nil {
		shown = sandbox.Name
	}
	fmt.Fprintf(os.Stdout, "checkout: %s\n", checkout.Root)
	fmt.Fprintf(os.Stdout, "cwd:      %s\n", checkout.Cwd)
	fmt.Fprintf(os.Stdout, "sandbox:  %s\n", shown)
	if wouldCreate != nil {
		fmt.Fprintf(os.Stdout, "create:   %s\n", *wouldCreate)
	}
	shownKit := kit
	if shownKit == "" {
		shownKit = "(unset)"
	}
	fmt.Fprintf(os.Stdout, "kit:      %s\n", shownKit)
	fmt.Fprintf(os.Stdout, "attach:   %s\n", attach)
}

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func runInPane(argv []string) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return 0, &SbxFailed{Msg: fmt.Sprintf(
			"cannot exec %s: %v\nretry: %s", argv[0], err, shlexJoin(argv))}
	}
	cmd := exec.Command(path, argv[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 0, &SbxFailed{Msg: fmt.Sprintf(
			"cannot exec %s: %v\nretry: %s", argv[0], err, shlexJoin(argv))}
	}
	return 0, nil
}
