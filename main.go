// sbx-rex - put me in the sandbox that belongs to this checkout.
//
// Invariants. Breaking one of these is a design change, not a bug fix.
//
//	I1. No registry. The only durable association is sbx's own workspaces[]
//	    record, read fresh via "sbx ls --format json" on every invocation.
//	    Nothing is cached and nothing is written.
//	I2. Never rename, adopt, or remove a sandbox. Create at most one, on an
//	    explicit "up", and read everything else. The rest belongs to the user.
//	I3. Association comes from Sandbox.Workspaces only. Mounts answers one
//	    question, whether the path is mirrored 1:1 inside the sandbox, and
//	    never claims a checkout because it also carries agent plumbing.
//	I4. resolve is the single, total answer to "which sandbox owns this path":
//	    Unique, Ambiguous, or Unbound. No caller re-derives it from a list.
//	I5. New names are pure functions of the checkout path, so two concurrent
//	    invocations derive the same name and a losing creator converges on
//	    the winner instead of creating a duplicate.
//	I6. Never silence sbx or rex. Creation runs in the calling pane,
//	    attachment in a keep-open block, and non-zero exits propagate.
//	I7. Exit codes: 0 ok, 1 nothing/none, 2 usage or config, 3 sbx or rex
//	    failed, 4 unparseable sbx output.
package main

import (
	"errors"
	"fmt"
	"os"
)

const (
	EXIT_OK    = 0
	EXIT_NONE  = 1
	EXIT_USAGE = 2
	EXIT_SBX   = 3
	EXIT_PARSE = 4
)

func main() {
	os.Exit(run(os.Args[1:]))
}

// run is parse -> config -> adapters -> intent; map failures to exit codes.
func run(raw []string) int {
	if handled, code := handleVersion(raw); handled {
		return code
	}
	head, command := splitCommand(raw)
	args, code, ok := parseArgs(head)
	if !ok {
		return code
	}
	args.cmd = command

	cfg, err := loadConfig("")
	if err != nil {
		return report(err)
	}

	sbx := Sbx{run: subprocessRunner}
	rex := Rex{run: subprocessRunner}

	var status int
	switch args.command {
	case "up":
		status, err = cmdUp(args, sbx, rex, cfg)
	case "exec", "x":
		status, err = cmdExec(args, sbx, cfg)
	case "ls":
		status, err = cmdLs(args, sbx, cfg)
	case "which":
		status, err = cmdWhich(args, sbx, cfg)
	default:
		errf("sbx-rex: unknown command %s", args.command)
		return EXIT_USAGE
	}
	if err != nil {
		return report(err)
	}
	return status
}

func report(err error) int {
	var parseErr *SbxOutputError
	var configErr *ConfigError
	var collision *NameCollision
	var failed *SbxFailed
	switch {
	case errors.As(err, &parseErr):
		errf("sbx-rex: %s", parseErr.Error())
		return EXIT_PARSE
	case errors.As(err, &configErr), errors.As(err, &collision):
		errf("sbx-rex: %s", err.Error())
		return EXIT_USAGE
	case errors.As(err, &failed):
		errf("sbx-rex: %s", failed.Error())
		return EXIT_SBX
	}
	errf("sbx-rex: %s", err.Error())
	return EXIT_SBX
}

// splitCommand splits argv at the first `--`: flags before, command after.
func splitCommand(argv []string) ([]string, []string) {
	for i, token := range argv {
		if token == "--" {
			return argv[:i], argv[i+1:]
		}
	}
	return argv, nil
}

func errf(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}

func errLine(message string) {
	fmt.Fprintln(os.Stderr, message)
}
