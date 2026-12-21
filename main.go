package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/taylortyler-1/curb/internal/config"
	"github.com/taylortyler-1/curb/internal/git"
	"github.com/taylortyler-1/curb/internal/rules"
	"github.com/taylortyler-1/curb/internal/scaffold"
)

// Build metadata injected by GoReleaser via -ldflags.
var (
	version = ""
	commit  = ""
	date    = ""
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "init":
			runInit(os.Args[2:])
			return
		case "validate":
			os.Exit(runValidate(os.Args[2:], os.Stdout, os.Stderr))
		case "check":
			os.Exit(runCheck(os.Args[2:], os.Stderr))
		case "version", "--version", "-version":
			os.Exit(runVersion(os.Stdout))
		}
	}

	os.Exit(runCheck(os.Args[1:], os.Stderr))
}

func runVersion(stdout io.Writer) int {
	fmt.Fprintln(stdout, versionString(version, commit, date, debug.ReadBuildInfo))
	return 0
}

func versionString(ver, rev, buildDate string, readBuildInfo func() (*debug.BuildInfo, bool)) string {
	if ver == "" && readBuildInfo != nil {
		if info, ok := readBuildInfo(); ok {
			if info.Main.Version != "" && info.Main.Version != "(devel)" {
				ver = info.Main.Version
			}
			for _, setting := range info.Settings {
				switch setting.Key {
				case "vcs.revision":
					if rev == "" {
						rev = setting.Value
						if len(rev) > 7 {
							rev = rev[:7]
						}
					}
				case "vcs.time":
					if buildDate == "" {
						buildDate = setting.Value
					}
				}
			}
		}
	}

	if ver == "" {
		ver = "dev"
	}

	var details []string
	if rev != "" {
		details = append(details, "commit "+rev)
	}
	if buildDate != "" {
		details = append(details, "built "+buildDate)
	}
	if len(details) > 0 {
		return fmt.Sprintf("curb %s (%s)", ver, strings.Join(details, ", "))
	}
	return fmt.Sprintf("curb %s", ver)
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "curb.yaml", "path to curb configuration file")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "curb validate: %v\n", err)
		return 1
	}

	label := "layers"
	if len(cfg.Layers) == 1 {
		label = "layer"
	}
	fmt.Fprintf(stdout, "curb: %s is valid (%d %s)\n", *configPath, len(cfg.Layers), label)
	return 0
}

func runCheck(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	configPath := fs.String("config", "curb.yaml", "path to curb configuration file")
	exitCode := fs.Int("exit-code", 1, "exit code when violations are found (use 2 for Claude Code hooks)")
	filesFlag := fs.String("files", "", "comma-separated list of file paths to check instead of walking the repo")
	staged := fs.Bool("staged", false, "check only staged files (git diff --cached)")
	changed := fs.Bool("changed", false, "check changed files (staged, unstaged vs HEAD, and untracked)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	hasFilesFlag := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "files" {
			hasFilesFlag = true
		}
	})

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "curb: failed to load config: %v\n", err)
		return 1
	}

	filterActive := hasFilesFlag || *staged || *changed
	var targetFiles []string
	if filterActive {
		if hasFilesFlag {
			targetFiles = append(targetFiles, splitFilesFlag(*filesFlag)...)
		}
		if *staged {
			stagedFiles, err := git.StagedFiles()
			if err != nil {
				fmt.Fprintf(stderr, "curb: failed to list staged files: %v\n", err)
				return 1
			}
			targetFiles = append(targetFiles, stagedFiles...)
		}
		if *changed {
			changedFiles, err := git.ChangedFiles()
			if err != nil {
				fmt.Fprintf(stderr, "curb: failed to list changed files: %v\n", err)
				return 1
			}
			targetFiles = append(targetFiles, changedFiles...)
		}
		if len(targetFiles) == 0 {
			return 0
		}
	}

	var (
		forbidViolations []rules.Violation
		allowViolations  []rules.Violation
		fileViolations   []rules.Violation
	)
	if filterActive {
		forbidViolations, err = rules.CheckForbidImportsForFiles(cfg, targetFiles)
	} else {
		forbidViolations, err = rules.CheckForbidImports(cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "curb: error checking forbidden imports: %v\n", err)
		return 1
	}

	if filterActive {
		allowViolations, err = rules.CheckAllowImportsForFiles(cfg, targetFiles)
	} else {
		allowViolations, err = rules.CheckAllowImports(cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "curb: error checking allowed imports: %v\n", err)
		return 1
	}

	if filterActive {
		fileViolations, err = rules.CheckRequireFilesForFiles(cfg, targetFiles)
	} else {
		fileViolations, err = rules.CheckRequireFiles(cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "curb: error checking required files: %v\n", err)
		return 1
	}

	violations := make([]rules.Violation, 0, len(forbidViolations)+len(allowViolations)+len(fileViolations))
	violations = append(violations, forbidViolations...)
	violations = append(violations, allowViolations...)
	violations = append(violations, fileViolations...)
	if len(violations) == 0 {
		return 0
	}

	for _, v := range violations {
		switch v.Rule {
		case "require_files":
			fmt.Fprintf(stderr, "%s: [%s] missing required file %q\n", v.File, v.Layer, v.MissingFile)
		case "allow_imports":
			fmt.Fprintf(stderr, "%s:%d:%d: [%s] import %q is not in allow_imports\n", v.File, v.Line, v.Col, v.Layer, v.Import)
		default:
			fmt.Fprintf(stderr, "%s:%d:%d: [%s] forbidden import %q\n", v.File, v.Line, v.Col, v.Layer, v.Import)
		}
		if v.FixHint != "" {
			fmt.Fprintf(stderr, "  Fix: %s\n", v.FixHint)
		}
	}

	return *exitCode
}

func splitFilesFlag(raw string) []string {
	var files []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			files = append(files, trimmed)
		}
	}
	return files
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
