package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/taylortyler-1/curb/internal/config"
	"github.com/taylortyler-1/curb/internal/rules"
	"github.com/taylortyler-1/curb/internal/scaffold"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "init" {
		runInit(os.Args[2:])
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "check" {
		runCheck(os.Args[2:])
		return
	}

	runCheck(os.Args[1:])
}

func runCheck(args []string) {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	configPath := fs.String("config", "curb.yaml", "path to curb configuration file")
	exitCode := fs.Int("exit-code", 1, "exit code when violations are found (use 2 for Claude Code hooks)")
	_ = fs.Parse(args)

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: failed to load config: %v\n", err)
		os.Exit(1)
	}

	forbidViolations, err := rules.CheckForbidImports(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: error checking forbidden imports: %v\n", err)
		os.Exit(1)
	}

	allowViolations, err := rules.CheckAllowImports(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: error checking allowed imports: %v\n", err)
		os.Exit(1)
	}

	fileViolations, err := rules.CheckRequireFiles(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb: error checking required files: %v\n", err)
		os.Exit(1)
	}

	violations := append(forbidViolations, allowViolations...)
	violations = append(violations, fileViolations...)
	if len(violations) == 0 {
		os.Exit(0)
	}

	for _, v := range violations {
		switch v.Rule {
		case "require_files":
			fmt.Fprintf(os.Stderr, "%s: [%s] missing required file %q\n", v.File, v.Layer, v.MissingFile)
		case "allow_imports":
			fmt.Fprintf(os.Stderr, "%s:%d:%d: [%s] import %q is not in allow_imports\n", v.File, v.Line, v.Col, v.Layer, v.Import)
		default:
			fmt.Fprintf(os.Stderr, "%s:%d:%d: [%s] forbidden import %q\n", v.File, v.Line, v.Col, v.Layer, v.Import)
		}
		if v.FixHint != "" {
			fmt.Fprintf(os.Stderr, "  Fix: %s\n", v.FixHint)
		}
	}

	os.Exit(*exitCode)
}

func runInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	configPath := fs.String("config", "curb.yaml", "path to write starter curb config")
	scriptPath := fs.String("script", "scripts/curb-stop-hook.sh", "path to write Stop hook script")
	force := fs.Bool("force", false, "overwrite existing files")
	_ = fs.Parse(args)

	created, err := scaffold.WriteConfig(*configPath, *force)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb init: %v\n", err)
		os.Exit(1)
	}
	if created {
		fmt.Printf("curb: created %s\n", *configPath)
	} else {
		fmt.Printf("curb: %s already exists, skipping\n", *configPath)
	}

	created, err = scaffold.WriteHookScript(*scriptPath, *force)
	if err != nil {
		fmt.Fprintf(os.Stderr, "curb init: %v\n", err)
		os.Exit(1)
	}
	if created {
		fmt.Printf("curb: created %s\n", *scriptPath)
	} else {
		fmt.Printf("curb: %s already exists, skipping\n", *scriptPath)
	}

	fmt.Printf(`
Next step: wire the Stop hook into your agent config.

Claude Code (.claude/settings.json):
{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "./%s"
          }
        ]
      }
    ]
  }
}
`, *scriptPath)
}
