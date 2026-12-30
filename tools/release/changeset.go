package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const changesetDir = ".changeset"

type Changeset struct {
	Path string
	Bump Bump
	Body string
}

func ParseChangeset(path string, data []byte) (Changeset, error) {
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return Changeset{}, fmt.Errorf("%s: expected bump line, blank line, and body", path)
	}
	const prefix = "bump: "
	if !strings.HasPrefix(lines[0], prefix) {
		return Changeset{}, fmt.Errorf("%s: first line must be %q", path, "bump: patch|minor|major")
	}
	bump, err := ParseBump(strings.TrimPrefix(lines[0], prefix))
	if err != nil {
		return Changeset{}, fmt.Errorf("%s: %w", path, err)
	}
	if lines[1] != "" {
		return Changeset{}, fmt.Errorf("%s: second line must be blank", path)
	}
	body := ""
	if len(lines) > 2 {
		body = strings.TrimSpace(strings.Join(lines[2:], "\n"))
	}
	if body == "" {
		return Changeset{}, fmt.Errorf("%s: changeset body is empty", path)
	}
	return Changeset{Path: path, Bump: bump, Body: body}, nil
}

func validChangesetFilename(name string) bool {
	if !strings.HasSuffix(name, ".md") {
		return false
	}
	slug := strings.TrimSuffix(name, ".md")
	if slug == "" {
		return false
	}
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		if i == 0 {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
				return false
			}
			continue
		}
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

func LoadChangesets(root string) ([]Changeset, error) {
	dir := filepath.Join(root, changesetDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", changesetDir, err)
	}
	var problems []string
	var changesets []Changeset
	for _, entry := range entries {
		name := entry.Name()
		if name == "README.md" {
			continue
		}
		if entry.IsDir() {
			problems = append(problems, fmt.Sprintf("%s/%s: nested paths are not allowed", changesetDir, name))
			continue
		}
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		path := changesetDir + "/" + name
		if !validChangesetFilename(name) {
			problems = append(problems, fmt.Sprintf("%s: invalid changeset filename: want <slug>.md with slug matching [a-z0-9][a-z0-9-]*", path))
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		changeset, err := ParseChangeset(path, data)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		changesets = append(changesets, changeset)
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "\n"))
	}
	sort.Slice(changesets, func(i, j int) bool {
		return changesets[i].Path < changesets[j].Path
	})
	return changesets, nil
}

func HighestBump(changesets []Changeset) (Bump, error) {
	highest := Bump(0)
	for _, changeset := range changesets {
		if !changeset.Bump.IsValid() {
			return 0, fmt.Errorf("%s: invalid bump", changeset.Path)
		}
		if changeset.Bump > highest {
			highest = changeset.Bump
		}
	}
	if !highest.IsValid() {
		return 0, fmt.Errorf("no changesets")
	}
	return highest, nil
}
