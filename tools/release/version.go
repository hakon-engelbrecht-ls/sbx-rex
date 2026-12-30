package main

import (
	"fmt"
	"strconv"
	"strings"
)

type Bump int

const (
	BumpPatch Bump = iota + 1
	BumpMinor
	BumpMajor
)

func ParseBump(s string) (Bump, error) {
	switch s {
	case "patch":
		return BumpPatch, nil
	case "minor":
		return BumpMinor, nil
	case "major":
		return BumpMajor, nil
	}
	return 0, fmt.Errorf("invalid bump %q: want patch, minor, or major", s)
}

func (b Bump) String() string {
	switch b {
	case BumpPatch:
		return "patch"
	case BumpMinor:
		return "minor"
	case BumpMajor:
		return "major"
	}
	return ""
}

func (b Bump) IsValid() bool {
	return b >= BumpPatch && b <= BumpMajor
}

type Version struct {
	Major int
	Minor int
	Patch int
}

func ParseVersion(tag string) (Version, error) {
	if !strings.HasPrefix(tag, "v") {
		return Version{}, fmt.Errorf("invalid version tag %q: want vMAJOR.MINOR.PATCH", tag)
	}
	parts := strings.Split(tag[1:], ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("invalid version tag %q: want vMAJOR.MINOR.PATCH", tag)
	}
	nums := make([]int, 3)
	for i, part := range parts {
		if !strictNumber(part) {
			return Version{}, fmt.Errorf("invalid version tag %q: want vMAJOR.MINOR.PATCH", tag)
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, fmt.Errorf("invalid version tag %q: %w", tag, err)
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

func strictNumber(s string) bool {
	if s == "" {
		return false
	}
	if len(s) > 1 && s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (v Version) Tag() string {
	return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
}

func (v Version) Next(b Bump) (Version, error) {
	switch b {
	case BumpPatch:
		return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1}, nil
	case BumpMinor:
		return Version{Major: v.Major, Minor: v.Minor + 1, Patch: 0}, nil
	case BumpMajor:
		return Version{Major: v.Major + 1, Minor: 0, Patch: 0}, nil
	}
	return Version{}, fmt.Errorf("invalid bump %d", b)
}

func (v Version) Compare(other Version) int {
	switch {
	case v.Major != other.Major:
		return compareInt(v.Major, other.Major)
	case v.Minor != other.Minor:
		return compareInt(v.Minor, other.Minor)
	default:
		return compareInt(v.Patch, other.Patch)
	}
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
