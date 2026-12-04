package main

import (
	"flag"
	"fmt"
	"os"

	"syngnat.top/deskpeer/internal/uispec"
)

func main() {
	var (
		root      = flag.String("root", ".", "repository root containing ui-spec/")
		targetStr = flag.String("target", "go", "generation target: go, android, ios, or all")
		checkOnly = flag.Bool("check", false, "verify generated files match ui-spec without writing")
	)
	flag.Parse()

	target := uispec.Target(*targetStr)
	paths, err := uispec.WriteOrCheck(*root, target, *checkOnly)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[gen-ui-spec] ERROR: %v\n", err)
		os.Exit(1)
	}
	verb := "generated"
	if *checkOnly {
		verb = "verified"
	}
	for _, p := range paths {
		fmt.Printf("[gen-ui-spec] %s %s\n", verb, p)
	}
}
