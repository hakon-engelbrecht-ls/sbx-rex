package main

import "testing"

func TestParseBump(t *testing.T) {
	cases := []struct {
		input string
		want  Bump
		ok    bool
	}{
		{"patch", BumpPatch, true},
		{"minor", BumpMinor, true},
		{"major", BumpMajor, true},
		{"", 0, false},
		{"Patch", 0, false},
		{"minor ", 0, false},
		{"trivial", 0, false},
	}
	for _, c := range cases {
		got, err := ParseBump(c.input)
		if c.ok && err != nil {
			t.Fatalf("ParseBump(%q) error = %v", c.input, err)
		}
		if !c.ok && err == nil {
			t.Fatalf("ParseBump(%q) succeeded, want error", c.input)
		}
		if got != c.want {
			t.Fatalf("ParseBump(%q) = %v, want %v", c.input, got, c.want)
		}
	}
}

func TestBumpOrderingAndString(t *testing.T) {
	if !(BumpPatch < BumpMinor && BumpMinor < BumpMajor) {
		t.Fatalf("bump order must be patch < minor < major")
	}
	if Bump(0).IsValid() {
		t.Fatalf("zero bump must be invalid")
	}
	for bump, want := range map[Bump]string{
		BumpPatch: "patch",
		BumpMinor: "minor",
		BumpMajor: "major",
	} {
		if got := bump.String(); got != want {
			t.Fatalf("Bump(%d).String() = %q, want %q", bump, got, want)
		}
	}
}

func TestParseVersionStrict(t *testing.T) {
	valid := map[string]Version{
		"v0.0.0":      {0, 0, 0},
		"v0.1.0":      {0, 1, 0},
		"v0.10.0":     {0, 10, 0},
		"v12.345.678": {12, 345, 678},
	}
	for input, want := range valid {
		got, err := ParseVersion(input)
		if err != nil {
			t.Fatalf("ParseVersion(%q) error = %v", input, err)
		}
		if got != want {
			t.Fatalf("ParseVersion(%q) = %+v, want %+v", input, got, want)
		}
		if got.Tag() != input {
			t.Fatalf("Tag() = %q, want %q", got.Tag(), input)
		}
	}
	invalid := []string{
		"", "0.1.0", "v1", "v1.2", "v1.2.3.4", "v01.2.3", "v1.02.3",
		"v1.2.03", "v1.2.3-rc.1", "v1.2.x", "V1.2.3", "v-1.2.3",
		"v999999999999999999999999.0.0",
	}
	for _, input := range invalid {
		if got, err := ParseVersion(input); err == nil {
			t.Fatalf("ParseVersion(%q) = %+v, want error", input, got)
		}
	}
}

func TestVersionNext(t *testing.T) {
	base := Version{1, 2, 3}
	cases := []struct {
		bump Bump
		want Version
	}{
		{BumpPatch, Version{1, 2, 4}},
		{BumpMinor, Version{1, 3, 0}},
		{BumpMajor, Version{2, 0, 0}},
	}
	for _, c := range cases {
		got, err := base.Next(c.bump)
		if err != nil {
			t.Fatalf("Next(%v) error = %v", c.bump, err)
		}
		if got != c.want {
			t.Fatalf("Next(%v) = %+v, want %+v", c.bump, got, c.want)
		}
	}
	if _, err := base.Next(Bump(0)); err == nil {
		t.Fatalf("Next(zero) succeeded, want error")
	}
}

func TestVersionCompareUsesNumericOrder(t *testing.T) {
	ordered := []Version{
		{0, 0, 0}, {0, 0, 2}, {0, 0, 10}, {0, 1, 0}, {0, 9, 0}, {0, 10, 0}, {1, 0, 0},
	}
	for i := 0; i < len(ordered)-1; i++ {
		if ordered[i].Compare(ordered[i+1]) >= 0 {
			t.Fatalf("Compare(%s, %s) must be negative", ordered[i].Tag(), ordered[i+1].Tag())
		}
		if ordered[i+1].Compare(ordered[i]) <= 0 {
			t.Fatalf("Compare(%s, %s) must be positive", ordered[i+1].Tag(), ordered[i].Tag())
		}
	}
	if got := ordered[0].Compare(ordered[0]); got != 0 {
		t.Fatalf("Compare equal = %d, want 0", got)
	}
}
