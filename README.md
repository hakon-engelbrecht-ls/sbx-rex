# sbx-rex

`sbx-rex` connects a git checkout to its Docker Sandbox. Run `sbx-rex up` from anywhere inside a checkout to find the sandbox that covers it, create one if needed, and enter it. If you use Rex, `sbx-rex` can open the sandbox in a Rex block. Without Rex, it attaches in your current terminal.

`sbx-rex` reads Docker Sandbox's own workspace list on every run. There is no separate registry file to keep in sync, so sandboxes you create or remove with `sbx` are reflected immediately. It never renames, takes over, or removes existing sandboxes.

`sbx-rex` is a single Go binary. It needs Docker Sandbox; Rex is optional.

## Requirements

- Docker Sandbox CLI `sbx`, installed and signed in. `sbx` must be on your `PATH`, or you can set `SBX_BIN` to its path.
- A kit reference when you create a new sandbox. Pass `--kit` or set `default_kit` in the config file.
- Rex, if you want Rex blocks or the command palette.

To build from source, you also need Go 1.22 or later and `make`.

## Install

Prebuilt binaries for macOS and Linux on arm64 and amd64 are attached to each [GitHub Release](https://github.com/hakon-engelbrecht-ls/sbx-rex/releases), together with `SHA256SUMS`. Download all four binaries and `SHA256SUMS`, then verify the checksums:

```sh
# Linux
sha256sum -c SHA256SUMS
# macOS
shasum -a 256 -c SHA256SUMS
```

Copy the binary to a directory on your `PATH`, for example `~/.local/bin/sbx-rex`.

You can also build from source:

```sh
git clone https://github.com/hakon-engelbrecht-ls/sbx-rex.git
cd sbx-rex
make build
make install
```

`make build` creates `./sbx-rex` for your machine. `make install` copies it to `~/.local/bin/sbx-rex`. Make sure `~/.local/bin` is on your `PATH`. To install somewhere else, set `PREFIX`:

```sh
PREFIX=/usr/local make install
```

To build the release binaries for macOS and Linux on arm64 and amd64 locally, run:

```sh
make release
```

`make release` creates `dist/` and writes the four binaries there.

## Quick start

1. Choose the kit that new sandboxes use:

   ```sh
   mkdir -p ~/.config/sbx-rex
   printf 'default_kit = "ghcr.io/your-org/your-agent:1.0.0"\n' > ~/.config/sbx-rex/config.toml
   ```

2. Open a git checkout and run:

   ```sh
   cd ~/code/my-app
   sbx-rex up
   ```

The first run creates a sandbox named after the checkout and enters it. Later runs reuse the same sandbox. Inside Rex, `up` opens a Rex block by default. Outside Rex, it attaches in the current pane.

To prepare a sandbox without attaching, run `sbx-rex up --attach none`. To see what `up` would do without changing anything, run `sbx-rex up --dry-run`.

## Commands

```sh
sbx-rex up      [PATH] [--attach auto|block|here|none] [--sandbox NAME] [--kit REF] [--dry-run] [--json]
sbx-rex exec    [PATH] [--sandbox NAME] -- CMD...   # alias: sbx-rex x
sbx-rex ls      [PATH] [--json]
sbx-rex which   [PATH] [--json] [--sandbox NAME]
sbx-rex version
sbx-rex --version
```

`PATH` defaults to the current directory. `sbx-rex` walks up from that directory to find the git checkout root. If there is no git root, it uses that directory itself.

`sbx-rex --version` and `sbx-rex version` print the version and exit without reading the config file.

### `up`

Reuse the sandbox that covers the checkout, create one if there is none, and enter it. `up` is the only command that creates a sandbox.

`--attach` controls how `up` enters the sandbox:

| Mode | Behavior |
| --- | --- |
| `auto` | Default. Open a Rex block when running inside Rex with `rex` available. Otherwise attach in the current pane. |
| `block` | Open a Rex block. Fall back to the current pane when `rex` is not available. |
| `here` | Attach in the current pane. |
| `none` | Ensure the sandbox exists, print the `sbx run` command, and exit without attaching. |

`--sandbox NAME` selects a specific sandbox. The sandbox must exist and cover the checkout.

`--kit REF` sets the kit for a new sandbox. It overrides `default_kit` from the config file.

`--dry-run` prints the checkout root, current directory, sandbox, kit, attach mode, and any sandbox it would create, then exits. With `rex_host = true`, an attach mode that would open a block shows as `host`. Add `--json` to print the same plan as JSON.

### `exec`

Run one command in the checkout's sandbox and pass the exit status through. `exec` never creates or attaches. Use `--sandbox NAME` to select a specific sandbox.

```sh
sbx-rex exec -- go test ./...
sbx-rex x -- git status
```

If the checkout has no sandbox, `exec` exits `1` and names the sandbox that `up` would create.

### `ls`

List every sandbox, grouped by its main workspace. The current checkout is marked with `*`. A checkout with multiple sandboxes shows a count. The table also shows the name `up` would create for a checkout with no sandbox.

```sh
sbx-rex ls
sbx-rex ls --json
```

### `which`

Print the resolved sandbox name. With `--json`, print a JSON object with the name and whether the match was ambiguous. Exit code `0` means a sandbox was found, `1` means none was found, and `2` means multiple sandboxes cover the checkout. With multiple matches, `which` prints a note with the alternates and uses the top-ranked sandbox.

```sh
sbx-rex which
sbx-rex which --json
sbx-rex which --sandbox my-sandbox
```

## Configuration

`sbx-rex` reads `~/.config/sbx-rex/config.toml` if it exists. A missing file uses the defaults. Unknown keys and invalid values are errors.

```toml
default_kit = "ghcr.io/your-org/your-agent:1.0.0"
attach      = "auto"     # auto | block | here | none
name_prefix = ""         # no prefix by default
rex_host    = false      # add sandboxes as Rex SSH hosts
```

`default_kit` has no built-in value. Attaching to an existing sandbox does not need it. Creating a sandbox requires `default_kit` or `--kit`.

`attach` sets the default for `up`. Command-line `--attach` overrides it.

`name_prefix` adds a prefix to names for new sandboxes. Use lowercase letters, digits, and single hyphens. A trailing hyphen is allowed, for example `dev-`.

`rex_host` turns on the Rex host workflow. It is off by default because sandboxes only support it when their kit includes a Rex server. When it is on and `up` would open a Rex block, `up` instead adds the sandbox to Rex hosts as `ssh://<name>.sbx` with label `<name>` and opens a new session on that host. The host is added once and reused on later runs. `--attach here` and `--attach none` keep their usual behavior. Run `sbx setup ssh` once on the machine so OpenSSH can reach `<name>.sbx`.

The config file stores defaults only. It does not store sandbox names, paths, or IDs.

## Choosing a sandbox

`sbx-rex` matches a checkout by the workspace paths that Docker Sandbox records for each sandbox. If several sandboxes cover the same path, the deepest workspace wins. If depth ties, the most recently used sandbox wins, then the name. `sbx-rex` prints one `note:` line with the alternates and never prompts. Pass `--sandbox NAME` to choose a different sandbox.

`--sandbox NAME` must name an existing sandbox that covers the checkout.

Existing sandboxes are never renamed, taken over, or removed. New sandbox names come from the checkout path and `name_prefix`. With the default empty prefix:

1. `~/code/new-app` becomes `new-app`.
2. If another checkout already uses that name, `sbx-rex` tries `code-new-app`.
3. If that name is taken too, `sbx-rex` appends a short hash of the checkout path.

If every candidate name belongs to another checkout, `sbx-rex` stops with an error that names the other checkouts.

## Rex integration

`sbx-rex` integrates with Rex in two ways. `sbx-rex up` can open the sandbox in a Rex block when `rex` is available, or add it as a Rex host and open a session on that host when `rex_host = true`. The optional palette adds four actions to Rex.

### Rex command palette

The palette lives in a separate Lua file at `~/.config/rex/sbx.lua`. It defines four actions under the `Sandbox` category. The actions call `sbx-rex`, so the palette and the CLI use the same sandbox lookup.

| Action | Palette title | What it does |
| --- | --- | --- |
| `sbx_here` | Sandbox: Open for This Project | Attach to the focused pane's project, creating its sandbox first. |
| `sbx_pick` | Sandbox: Attach to a Sandbox… | List sandboxes with their checkout and state, then attach to the chosen one. |
| `sbx_sh` | Sandbox: Run a Command… | Ask for a command, run it in the project's sandbox, and keep the output. |
| `sbx_manage` | Sandbox: Manage… | List sandboxes running first, then connect, stop, or remove the chosen one. |

Removal asks for confirmation, then runs `sbx stop` and `sbx rm --force`. From a script, pass `confirm=true` to skip the question and `dry_run=true` to print the commands without running them.

Load the palette from `~/.config/rex/init.lua`:

```lua
dofile(os.getenv("HOME") .. "/.config/rex/sbx.lua")
```

Then reload the Rex config:

```sh
rex config reload
```

You can try an action from a shell without changing the running config:

```sh
rex do ~/.config/rex/sbx.lua --action sbx_here dry_run=true path=~/code/new-app --json
```

Set `SBX_REX_BIN` to override the `sbx-rex` path used by the palette. `sbx-rex` finds `sbx` through `SBX_BIN`, then `PATH`, then common install paths.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success. |
| `1` | No sandbox found. |
| `2` | Usage error, config error, ambiguous `which` result, or name collision. |
| `3` | `sbx` or `rex` failed before the session started. `exec` and `up --attach here` pass through the command's own exit status. |
| `4` | `sbx ls --format json` output could not be parsed. |

## Troubleshooting

- If `sbx-rex` reports `no kit for a new sandbox`, set `default_kit` in the config file or pass `--kit REF`.
- If `sbx-rex` reports `no sandbox for ...; run sbx-rex up`, the checkout has no sandbox yet. Run `sbx-rex up`, or use `--sandbox NAME` to choose an existing sandbox that covers the checkout.
- If `sbx` is not found, install Docker Sandbox and make sure `sbx` is on your `PATH`, or set `SBX_BIN` to its full path.
- If `sbx-rex` reports that `sbx ls` failed, run `sbx ls` by itself to check that Docker Sandbox is signed in and working.
- If a new sandbox fails on first run, the kit may need credentials. Check `sbx secret ls`, then retry `sbx-rex up`.
- If `sbx-rex` says `this looks like a parent of projects`, run `sbx-rex up` from inside a git checkout, not from a directory that only contains checkouts.

## Contributing

### Releases

Add a changeset for each pull request that changes behavior. The file lives at `.changeset/<slug>.md`. The slug uses lowercase letters, digits, and hyphens and starts with a letter or digit. Start the file with a bump line, then a blank line, then a Markdown summary:

```md
bump: minor

Summary of the change.
```

`bump` is `patch`, `minor`, or `major`. Apply the `skip-changeset` label when a pull request needs no changeset, such as a docs-only edit. Malformed changesets and edits or deletions of pending changesets still fail the check. `.changeset/README.md` is ignored.

Run the changeset checks locally. Use the pull request's base branch for `-base`:

```sh
go run ./tools/release check -root . -base origin/dev -head HEAD
go run ./tools/release next -root .
```

A push to `main` releases pending changesets. It validates and tests the code, updates `CHANGELOG.md`, commits and tags the release, and publishes macOS and Linux binaries plus `SHA256SUMS` to GitHub Releases.

## License

MIT. See `LICENSE`.
