# Changesets

Add a file at `.changeset/<slug>.md` for each pull request that changes behavior. The slug uses lowercase letters, digits, and hyphens and starts with a letter or digit.

Start the file with a bump line, then a blank line, then a Markdown summary:

```md
bump: minor

Summary of the change.
```

`bump` is `patch`, `minor`, or `major`.

Apply the `skip-changeset` label to a pull request when it needs no changeset, such as a docs-only edit. Malformed changesets and edits or deletions of pending changesets still fail the check. `README.md` is documentation and is ignored.

Run the local checks from the repository root. Use the pull request's base branch for `-base`:

```sh
go run ./tools/release check -root . -base origin/dev -head HEAD
go run ./tools/release next -root .
```
