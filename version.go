package main

import (
	"fmt"
	"os"
	"strings"
)

var version = "dev"

func versionLine() string {
	v := version
	if v == "" {
		v = "dev"
	}
	return "sbx-rex " + v
}

func handleVersion(argv []string) (bool, int) {
	if len(argv) == 0 || (argv[0] != "version" && argv[0] != "--version") {
		return false, 0
	}
	if len(argv) > 1 {
		usageError("unrecognized arguments: " + strings.Join(argv[1:], " "))
		return true, EXIT_USAGE
	}
	fmt.Fprintln(os.Stdout, versionLine())
	return true, EXIT_OK
}
