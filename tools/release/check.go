package main

import (
	"bytes"
	"fmt"
	"strings"
)

type diffEntry struct {
	status string
	path   string
}

func parseNameStatusZ(out []byte) ([]diffEntry, error) {
	fields := bytes.Split(out, []byte{0})
	if len(fields) > 0 && len(fields[len(fields)-1]) == 0 {
		fields = fields[:len(fields)-1]
	}
	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("unexpected git diff --name-status -z output")
	}
	entries := make([]diffEntry, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		entries = append(entries, diffEntry{
			status: string(fields[i]),
			path:   string(fields[i+1]),
		})
	}
	return entries, nil
}

func CheckChangesets(root, base, head string, skip bool) ([]string, error) {
	out, err := runGit(root, "diff", "--name-status", "--no-renames", "-z", base+"..."+head, "--", changesetDir)
	if err != nil {
		return nil, err
	}
	entries, err := parseNameStatusZ(out)
	if err != nil {
		return nil, err
	}

	var problems []string
	var valid []Changeset
	for _, entry := range entries {
		if !strings.HasPrefix(entry.path, changesetDir+"/") {
			continue
		}
		name := strings.TrimPrefix(entry.path, changesetDir+"/")
		nested := strings.Contains(name, "/")

		if entry.status == "A" {
			if nested {
				problems = append(problems, fmt.Sprintf("%s: nested files under %s are not allowed", entry.path, changesetDir))
				continue
			}
			if name == "README.md" || !strings.HasSuffix(name, ".md") {
				continue
			}
			if !validChangesetFilename(name) {
				problems = append(problems, fmt.Sprintf("%s: invalid changeset filename: want <slug>.md with slug matching [a-z0-9][a-z0-9-]*", entry.path))
				continue
			}
			data, err := gitShow(root, head, entry.path)
			if err != nil {
				return nil, err
			}
			changeset, err := ParseChangeset(entry.path, data)
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			valid = append(valid, changeset)
			continue
		}

		if !nested && name == "README.md" {
			continue
		}
		if nested {
			problems = append(problems, fmt.Sprintf("%s: nested paths under %s are not allowed", entry.path, changesetDir))
			continue
		}
		if strings.HasSuffix(name, ".md") {
			switch entry.status {
			case "M":
				problems = append(problems, fmt.Sprintf("%s: pending changeset must not be modified", entry.path))
			case "D":
				problems = append(problems, fmt.Sprintf("%s: pending changeset must not be deleted", entry.path))
			default:
				problems = append(problems, fmt.Sprintf("%s: pending changeset must not be changed (status %s)", entry.path, entry.status))
			}
		}
	}

	if len(valid) == 0 && !skip {
		problems = append(problems, fmt.Sprintf("missing valid changeset: add %s/<slug>.md with bump: patch|minor|major or use the skip-changeset label", changesetDir))
	}
	return problems, nil
}
