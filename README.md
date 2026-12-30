# sbx-rex

Find the Docker Sandbox (`sbx`) that belongs to this checkout, create it if there is none,
and put you inside it, from any directory, without living in a registry file. The mapping
is read from `sbx ls --format json` (`workspaces[]`) on every invocation, so `sbx rm` and
hand-made sandboxes are always reflected.

One self-contained Go binary, no third-party modules, no runtime. `sbx` must be on PATH;
`rex` is optional.

## Build and install

```zsh
make build          # ./sbx-rex for this machine
make install        # copies to ~/.local/bin/sbx-rex
make test           # unit tests
make release        # dist/ for darwin and linux, arm64 and amd64
```

`make release` cross-compiles with `CGO_ENABLED` off by default, so each target is a
single file you can copy to another machine. Linux builds are statically linked.

## Shipping to someone else

Copy the binary for their platform from `dist/`, put it on their `PATH`, and write
`~/.config/sbx-rex/config.toml` with their kit reference:

```toml
default_kit = "ghcr.io/your-org/your-agent:1.0.0"
```

`sbx` must already be installed and logged in on their machine. Nothing else is required.
The Rex palette is optional and lives in a separate Lua file (see below).

## Commands

```zsh
sbx-rex up    [PATH] [--attach auto|block|here|none] [--sandbox NAME] [--kit REF] [--dry-run]
sbx-rex exec  [PATH] -- CMD...        # alias: sbx-rex x
sbx-rex ls    [PATH] [--json]
sbx-rex which [PATH] [--json] [--sandbox NAME]
```

- `up` reuses or creates this checkout's sandbox and enters it. `--attach auto` (default)
  opens a Rex block only when a `rex` executable exists and `REX_BLOCK`/`REX_SERVER` is
  set, else execs in place; `block`/`here` force one; `none` only ensures the sandbox and
  prints the `sbx run` line. `--dry-run` prints root, cwd, sandbox, kit and attach mode,
  and changes nothing.
- `exec` runs one command in that sandbox and passes its exit status through. It never
  creates: an unbound checkout exits 1 and names the sandbox `up` would create.
- `ls` groups every sandbox under its primary workspace, marks the current checkout with
  `*` and multi-sandbox checkouts with a count, and shows the name `up` would create.
- `which` prints the resolved name only (exit 0 unique, 1 none, 2 ambiguous).

When several sandboxes cover one path, the deepest workspace wins, then `last_used_at`,
then name; sbx-rex uses the winner, prints one `note:` line with the alternates, and never
prompts. `--sandbox NAME` overrides the choice but is validated against `workspaces[]`.

Exit codes: `0` ok, `1` nothing/none, `2` usage or config, `3` sbx/rex failed,
`4` unparseable `sbx ls` output.

## Config

`~/.config/sbx-rex/config.toml`, policy only: no sandbox names, no paths, no ids:

```toml
default_kit = "ghcr.io/your-org/your-agent:1.0.0"
attach      = "auto"     # auto | block | here | none
name_prefix = ""         # no prefix by default
```

A missing file means the defaults; an unknown key or a bad value is an error.

`default_kit` has no built-in value. Attaching to an existing sandbox never needs
it. Creating one does, and `up` refuses with exit 2 until you set it or pass
`--kit REF`.

## Naming rule

All pure functions of the checkout path, never a counter:

1. `slug(basename(root))`: lowercase, non-alnum runs become `-`, trimmed, cut to 40.
   With the default empty prefix, `~/code/new-app` becomes `new-app`.
2. If another checkout already holds that name, try `<slug(parent)>-<slug(root)>`.
3. If that is taken too, append `-<sha1(realpath(root))[:6]>`.
4. If that is taken as well, stop with an error naming both paths.

Existing sandboxes are found by workspace and never renamed, adopted, or removed.

## Rex command palette

`~/.config/rex/sbx.lua` defines four actions under the `Sandbox` category. It
shells out to `sbx-rex`, so the palette and the CLI share one resolver.

| action | palette title | what it does |
| --- | --- | --- |
| `sbx_here` | Sandbox: Open for This Project | Attach to the focused pane's project, creating its sandbox first. |
| `sbx_pick` | Sandbox: Attach to a Sandbox… | List sandboxes with checkout and state, attach to the chosen one. |
| `sbx_sh` | Sandbox: Run a Command… | Ask for a command, run it in the project's sandbox, keep the output. |
| `sbx_manage` | Sandbox: Manage… | List sandboxes running first, then connect, stop, or remove the chosen one. |

Removal asks for a second confirmation and runs `sbx stop` then `sbx rm --force`, so
it also clears a running sandbox. From a script, pass `confirm=true` to skip the
question, and `dry_run=true` to see the exact commands without running them.

`ls --json` and `up --dry-run --json` carry an `sbx` key holding the resolved
`sbx` binary, so scripted callers never guess a path.

Load it from `~/.config/rex/init.lua`:

```lua
dofile(os.getenv("HOME") .. "/.config/rex/sbx.lua")
```

Then `rex config reload`. Each action returns its plan as JSON, so it can be
tried from a shell without touching the running config:

```zsh
rex do ~/.config/rex/sbx.lua --action sbx_here dry_run=true path=~/code/new-app --json
```

`SBX_REX_BIN` overrides the sbx-rex path. All four actions open panes whose command
runs through a login shell, and `sbx-rex` ignores the caller's `PATH` when locating
`sbx` (it checks `SBX_BIN`, then `PATH`, then Homebrew's usual prefixes), so the
actions work from the Rex server's own environment.

## Layout

| file | owns |
| --- | --- |
| `main.go` | exit codes, argument splitting, error reporting |
| `types.go` | `Sandbox`, `Checkout`, `Match`, `Config`, `Plan` |
| `policy.go` | resolve, rank, naming, mirroring, attach planning. Pure functions. |
| `adapters.go` | `sbx ls` parsing, the config reader, `sbx` and `rex` invocation |
| `cli.go` | the four commands |
| `output.go` | the table and a stable JSON encoder |

## Verifying a change

`tools/difftest.sh` runs two binaries over the read-only cases and diffs stdout,
stderr, and exit codes. Point it at a reference build and at one checkout that
already has a sandbox:

```zsh
go build -o /tmp/old .        # at the previous commit
ORACLE_BIN=/tmp/old ENG=~/code/app tools/difftest.sh
```

`ENG` is required; `MONO` and `FOREIGN` add optional cases. Put them in
`tools/difftest.local` (gitignored) to keep your checkout paths out of the repo.
The harness creates its own unbound fixture as a temporary git repository, so no
second checkout is needed.

The `ls` table's `USED` column is masked because two runs a second apart
legitimately differ. Everything else, JSON included, compares byte for byte.

## License

MIT. See `LICENSE`.
