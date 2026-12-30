package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Plan struct {
	Tag        string
	Bump       Bump
	Changesets []Changeset
	Changelog  string
	Notes      string
}

func validateDate(date string) error {
	if len(date) != 10 {
		return fmt.Errorf("invalid date %q: want YYYY-MM-DD", date)
	}
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil || parsed.Format("2006-01-02") != date {
		return fmt.Errorf("invalid date %q: want YYYY-MM-DD", date)
	}
	return nil
}

func NextVersion(changesets []Changeset, latest *Version) (Version, Bump, error) {
	bump, err := HighestBump(changesets)
	if err != nil {
		return Version{}, 0, err
	}
	base := Version{}
	if latest != nil {
		base = *latest
	}
	next, err := base.Next(bump)
	if err != nil {
		return Version{}, 0, err
	}
	return next, bump, nil
}

func BuildPlan(changesets []Changeset, latest *Version, changelog, date string) (Plan, error) {
	if len(changesets) == 0 {
		return Plan{}, fmt.Errorf("no changesets")
	}
	if err := validateDate(date); err != nil {
		return Plan{}, err
	}
	next, bump, err := NextVersion(changesets, latest)
	if err != nil {
		return Plan{}, err
	}
	sorted := append([]Changeset(nil), changesets...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Path < sorted[j].Path
	})
	notes := RenderEntry(next, date, sorted)
	latestTag := ""
	if latest != nil {
		latestTag = latest.Tag()
	}
	updated, err := InsertEntry(changelog, next.Tag(), notes, latestTag)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Tag:        next.Tag(),
		Bump:       bump,
		Changesets: sorted,
		Changelog:  updated,
		Notes:      notes,
	}, nil
}

func ApplyPlan(root, notesFile string, plan Plan) error {
	removePaths := make([]string, 0, len(plan.Changesets))
	for _, changeset := range plan.Changesets {
		slashPath := filepath.ToSlash(changeset.Path)
		name := strings.TrimPrefix(slashPath, changesetDir+"/")
		if !strings.HasPrefix(slashPath, changesetDir+"/") || name == slashPath {
			return fmt.Errorf("changeset path %s is outside %s", changeset.Path, changesetDir)
		}
		if name == "README.md" || strings.Contains(name, "/") || !validChangesetFilename(name) {
			return fmt.Errorf("refusing to delete %s", slashPath)
		}
		removePaths = append(removePaths, filepath.Join(root, filepath.FromSlash(slashPath)))
	}
	if notesFile != "" {
		if err := os.WriteFile(notesFile, []byte(plan.Notes), 0644); err != nil {
			return fmt.Errorf("write release notes %s: %w", notesFile, err)
		}
	}
	changelogPath := filepath.Join(root, "CHANGELOG.md")
	if err := os.WriteFile(changelogPath, []byte(plan.Changelog), 0644); err != nil {
		return fmt.Errorf("write CHANGELOG.md: %w", err)
	}
	for i, path := range removePaths {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove %s: %w", plan.Changesets[i].Path, err)
		}
	}
	return nil
}
