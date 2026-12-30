package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func runGit(root string, args ...string) ([]byte, error) {
	argv := append([]string{"-C", root}, args...)
	cmd := exec.Command("git", argv...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), message)
	}
	return out, nil
}

func gitShow(root, rev, path string) ([]byte, error) {
	return runGit(root, "show", rev+":"+path)
}

func ListVersions(root string) ([]Version, error) {
	out, err := runGit(root, "tag", "--list", "v*")
	if err != nil {
		return nil, err
	}
	var versions []Version
	for _, line := range strings.Split(string(out), "\n") {
		tag := strings.TrimSpace(line)
		if tag == "" {
			continue
		}
		version, err := ParseVersion(tag)
		if err != nil {
			continue
		}
		versions = append(versions, version)
	}
	return versions, nil
}

func LatestVersion(root string) (*Version, error) {
	versions, err := ListVersions(root)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, nil
	}
	latest := versions[0]
	for _, version := range versions[1:] {
		if version.Compare(latest) > 0 {
			latest = version
		}
	}
	return &latest, nil
}
