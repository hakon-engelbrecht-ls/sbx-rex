package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	startMarker = "<!-- releases:start -->"
	endMarker   = "<!-- releases:end -->"
)

var releaseHeadingPattern = regexp.MustCompile(`^## (v[0-9]+\.[0-9]+\.[0-9]+)(?: - [0-9]{4}-[0-9]{2}-[0-9]{2})?$`)

type releaseHeading struct {
	start   int
	version Version
}

func scanReleaseHeadings(content string) []releaseHeading {
	var headings []releaseHeading
	offset := 0
	for offset < len(content) {
		end := strings.IndexByte(content[offset:], '\n')
		lineEnd := len(content)
		next := len(content)
		if end >= 0 {
			lineEnd = offset + end
			next = lineEnd + 1
		}
		line := strings.TrimSuffix(content[offset:lineEnd], "\r")
		if match := releaseHeadingPattern.FindStringSubmatch(line); match != nil {
			if version, err := ParseVersion(match[1]); err == nil {
				headings = append(headings, releaseHeading{start: offset, version: version})
			}
		}
		offset = next
	}
	return headings
}

func RenderEntry(version Version, date string, changesets []Changeset) string {
	groups := map[Bump][]Changeset{}
	for _, changeset := range changesets {
		groups[changeset.Bump] = append(groups[changeset.Bump], changeset)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## %s - %s", version.Tag(), date)
	for _, bump := range []Bump{BumpMajor, BumpMinor, BumpPatch} {
		group := append([]Changeset(nil), groups[bump]...)
		if len(group) == 0 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			return group[i].Path < group[j].Path
		})
		title := strings.ToUpper(bump.String()[:1]) + bump.String()[1:]
		fmt.Fprintf(&b, "\n\n### %s changes\n\n", title)
		for i, changeset := range group {
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString(renderItem(changeset.Body))
		}
	}
	b.WriteString("\n")
	return b.String()
}

func renderItem(body string) string {
	lines := strings.Split(body, "\n")
	var b strings.Builder
	b.WriteString("- ")
	b.WriteString(lines[0])
	for _, line := range lines[1:] {
		b.WriteString("\n  ")
		b.WriteString(line)
	}
	return b.String()
}

func InsertEntry(content, tag, entry, latestTag string) (string, error) {
	startIdx := strings.Index(content, startMarker)
	if startIdx == -1 {
		return "", fmt.Errorf("CHANGELOG.md is missing %s", startMarker)
	}
	afterStart := startIdx + len(startMarker)
	endRel := strings.Index(content[afterStart:], endMarker)
	if endRel == -1 {
		return "", fmt.Errorf("CHANGELOG.md is missing %s", endMarker)
	}
	endIdx := afterStart + endRel

	for _, heading := range scanReleaseHeadings(content) {
		if heading.version.Tag() == tag {
			return "", fmt.Errorf("CHANGELOG.md already has an entry for %s", tag)
		}
	}

	region := content[afterStart:endIdx]
	newest := ""
	if headings := scanReleaseHeadings(region); len(headings) > 0 {
		newest = headings[0].version.Tag()
	}
	if newest != latestTag {
		switch {
		case latestTag == "":
			return "", fmt.Errorf("CHANGELOG.md has release %s but there is no version tag", newest)
		case newest == "":
			return "", fmt.Errorf("CHANGELOG.md has no entry for latest tag %s", latestTag)
		default:
			return "", fmt.Errorf("newest CHANGELOG.md release %s does not match latest version tag %s", newest, latestTag)
		}
	}

	return content[:afterStart] + "\n" + entry + content[afterStart:], nil
}

func ExtractEntry(content, tag string) (string, error) {
	if _, err := ParseVersion(tag); err != nil {
		return "", err
	}
	headings := scanReleaseHeadings(content)
	index := -1
	for i, heading := range headings {
		if heading.version.Tag() == tag {
			index = i
			break
		}
	}
	if index == -1 {
		return "", fmt.Errorf("CHANGELOG.md has no entry for %s", tag)
	}
	start := headings[index].start
	end := len(content)
	if index+1 < len(headings) {
		end = headings[index+1].start
	}
	if rel := strings.Index(content[start:], endMarker); rel >= 0 {
		markerAt := start + rel
		if markerAt < end {
			end = markerAt
		}
	}
	return strings.TrimRight(content[start:end], "\r\n") + "\n", nil
}
