package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "latest":
		return runLatest(args[1:], stdout, stderr)
	case "next":
		return runNext(args[1:], stdout, stderr)
	case "prepare":
		return runPrepare(args[1:], stdout, stderr)
	case "notes":
		return runNotes(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "release: unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: release <check|latest|next|prepare|notes> [flags]")
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("release "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: release %s [flags]\n", name)
		fs.PrintDefaults()
	}
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) int {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "%s: unexpected arguments: %s\n", fs.Name(), strings.Join(fs.Args(), " "))
		return 2
	}
	return -1
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("check", stderr)
	root := fs.String("root", ".", "repository root")
	base := fs.String("base", "", "base revision")
	head := fs.String("head", "", "head revision")
	skip := fs.Bool("skip", false, "waive the missing changeset rule")
	if code := parseFlags(fs, args, stderr); code >= 0 {
		return code
	}
	if *base == "" || *head == "" {
		fmt.Fprintln(stderr, "release check: -base and -head are required")
		return 2
	}
	problems, err := CheckChangesets(*root, *base, *head, *skip)
	if err != nil {
		fmt.Fprintf(stderr, "release check: %v\n", err)
		return 1
	}
	for _, problem := range problems {
		fmt.Fprintln(stderr, problem)
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}

func runLatest(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("latest", stderr)
	root := fs.String("root", ".", "repository root")
	if code := parseFlags(fs, args, stderr); code >= 0 {
		return code
	}
	latest, err := LatestVersion(*root)
	if err != nil {
		fmt.Fprintf(stderr, "release latest: %v\n", err)
		return 1
	}
	if latest != nil {
		fmt.Fprintln(stdout, latest.Tag())
	}
	return 0
}

func runNext(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("next", stderr)
	root := fs.String("root", ".", "repository root")
	if code := parseFlags(fs, args, stderr); code >= 0 {
		return code
	}
	changesets, err := LoadChangesets(*root)
	if err != nil {
		fmt.Fprintf(stderr, "release next: %v\n", err)
		return 1
	}
	if len(changesets) == 0 {
		return 0
	}
	latest, err := LatestVersion(*root)
	if err != nil {
		fmt.Fprintf(stderr, "release next: %v\n", err)
		return 1
	}
	next, _, err := NextVersion(changesets, latest)
	if err != nil {
		fmt.Fprintf(stderr, "release next: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, next.Tag())
	return 0
}

func runPrepare(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("prepare", stderr)
	root := fs.String("root", ".", "repository root")
	date := fs.String("date", "", "release date in YYYY-MM-DD (default: today UTC)")
	notes := fs.String("notes", "", "path to write the release notes")
	if code := parseFlags(fs, args, stderr); code >= 0 {
		return code
	}
	releaseDate := *date
	if releaseDate == "" {
		releaseDate = time.Now().UTC().Format("2006-01-02")
	}
	if err := validateDate(releaseDate); err != nil {
		fmt.Fprintf(stderr, "release prepare: %v\n", err)
		return 1
	}
	changesets, err := LoadChangesets(*root)
	if err != nil {
		fmt.Fprintf(stderr, "release prepare: %v\n", err)
		return 1
	}
	if len(changesets) == 0 {
		return 0
	}
	latest, err := LatestVersion(*root)
	if err != nil {
		fmt.Fprintf(stderr, "release prepare: %v\n", err)
		return 1
	}
	changelogPath := filepath.Join(*root, "CHANGELOG.md")
	data, err := os.ReadFile(changelogPath)
	if err != nil {
		fmt.Fprintf(stderr, "release prepare: read CHANGELOG.md: %v\n", err)
		return 1
	}
	plan, err := BuildPlan(changesets, latest, string(data), releaseDate)
	if err != nil {
		fmt.Fprintf(stderr, "release prepare: %v\n", err)
		return 1
	}
	if err := ApplyPlan(*root, *notes, plan); err != nil {
		fmt.Fprintf(stderr, "release prepare: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, plan.Tag)
	return 0
}

func runNotes(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("notes", stderr)
	root := fs.String("root", ".", "repository root")
	tag := fs.String("tag", "", "release tag vMAJOR.MINOR.PATCH")
	if code := parseFlags(fs, args, stderr); code >= 0 {
		return code
	}
	if *tag == "" {
		fmt.Fprintln(stderr, "release notes: -tag is required")
		return 2
	}
	changelogPath := filepath.Join(*root, "CHANGELOG.md")
	data, err := os.ReadFile(changelogPath)
	if err != nil {
		fmt.Fprintf(stderr, "release notes: read CHANGELOG.md: %v\n", err)
		return 1
	}
	entry, err := ExtractEntry(string(data), *tag)
	if err != nil {
		fmt.Fprintf(stderr, "release notes: %v\n", err)
		return 1
	}
	if _, err := io.WriteString(stdout, entry); err != nil {
		fmt.Fprintf(stderr, "release notes: %v\n", err)
		return 1
	}
	return 0
}
