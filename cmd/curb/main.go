package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/taylortyler-1/curb/internal/config"
	"github.com/taylortyler-1/curb/internal/rules"
)

func main() {
	configPath := flag.String("config", "curb.yaml", "path to curb configuration file")
	exitCode := flag.Int("exit-code", 1, "exit code when violations are found (use 2 for Claude Code hooks)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: failed to load config: %v\n", err)
		os.Exit(1)
	}

	violations, err := rules.CheckForbidImports(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: error checking imports: %v\n", err)
		os.Exit(1)
	}

	if len(violations) == 0 {
		os.Exit(0)
	}

	for _, v := range violations {
		fmt.Fprintf(os.Stderr, "%s:%d:%d: [%s] forbidden import %q\n", v.File, v.Line, v.Col, v.Layer, v.Import)
		if v.FixHint != "" {
			fmt.Fprintf(os.Stderr, "  Fix: %s\n", v.FixHint)
		}
	}

	os.Exit(*exitCode)
}
