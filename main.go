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
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runCheck(nil, stdout, stderr)
	}

	switch args[0] {
	case "help", "-h", "--help", "-help":
		if args[0] == "help" && len(args) > 1 {
			switch args[1] {
			case "check":
				return runCheck([]string{"--help"}, stdout, stderr)
			case "init":
				return runInit([]string{"--help"}, stdout, stderr)
			case "validate":
				return runValidate([]string{"--help"}, stdout, stderr)
			case "version":
				fmt.Fprintln(stdout, "Usage: curb version\n\nPrint curb version information.")
				return 0
			default:
				fmt.Fprintf(stderr, "curb: unknown command %q\nRun 'curb --help' for usage.\n", args[1])
				return 2
			}
		}
		printUsage(stdout)
		return 0
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "version", "--version", "-version":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "curb version: unexpected arguments: %s\n", strings.Join(args[1:], " "))
			return 2
		}
		return runVersion(stdout)
	default:
		if strings.HasPrefix(args[0], "-") {
			return runCheck(args, stdout, stderr)
		}
		fmt.Fprintf(stderr, "curb: unknown command %q\nRun 'curb --help' for usage.\n", args[0])
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `curb enforces Go architecture boundaries defined in curb.yaml.

Usage:
  curb [command] [flags]

Commands:
  check      Run configured architecture rules (default)
  init       Create starter curb.yaml and Stop hook script
  validate   Validate curb.yaml without running checks
  version    Print version information

Run 'curb <command> --help' for command-specific flags.
`)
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
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "curb validate: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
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

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	validFormats := strings.Join(supportedFormats, ", ")
	configPath := fs.String("config", "curb.yaml", "path to curb configuration file")
	formatFlag := fs.String("format", formatText, fmt.Sprintf("output format (%s)", validFormats))
	exitCode := fs.Int("exit-code", 1, "exit code when violations are found (defaults to 0 for hook JSON formats; use 2 for exit-code-based hooks)")
	filesFlag := fs.String("files", "", "comma-separated list of file paths to check instead of walking the repo")
	staged := fs.Bool("staged", false, "check only staged files (git diff --cached)")
	changed := fs.Bool("changed", false, "check changed files (staged, unstaged vs HEAD, and untracked)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "curb check: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	format, err := parseOutputFormat(*formatFlag)
	if err != nil {
		fmt.Fprintf(stderr, "curb check: %v\n", err)
		return 2
	}

	var hasFilesFlag, hasExitCodeFlag bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "files":
			hasFilesFlag = true
		case "exit-code":
			hasExitCodeFlag = true
		}
	})

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "curb: failed to load config: %v\n", err)
		return 1
	}

	toolVer := resolveToolVersion(version, debug.ReadBuildInfo)

	filterActive := hasFilesFlag || *staged || *changed
	var opts rules.Options
	if filterActive {
		opts.FilterFiles = true
		if hasFilesFlag {
			opts.Files = append(opts.Files, splitFilesFlag(*filesFlag)...)
		}
		if *staged {
			changes, err := git.StagedChanges()
			if err != nil {
				fmt.Fprintf(stderr, "curb: failed to list staged files: %v\n", err)
				return 1
			}
			opts.Changes = append(opts.Changes, toRuleChanges(changes)...)
		}
		if *changed {
			changes, err := git.ChangedChanges()
			if err != nil {
				fmt.Fprintf(stderr, "curb: failed to list changed files: %v\n", err)
				return 1
			}
			opts.Changes = append(opts.Changes, toRuleChanges(changes)...)
		}
	}

	violations, err := rules.Run(cfg, opts)
	if err != nil {
		fmt.Fprintf(stderr, "curb: %v\n", err)
		return 1
	}

	if err := writeFormattedViolations(format, toolVer, violations, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "curb: failed to write output: %v\n", err)
		return 1
	}
	if len(violations) == 0 {
		return 0
	}
	if !hasExitCodeFlag && isHookJSONFormat(format) {
		return 0
	}
	return *exitCode
}

func resolveToolVersion(ver string, readBuildInfo func() (*debug.BuildInfo, bool)) string {
	if ver != "" {
		return ver
	}
	if readBuildInfo != nil {
		if info, ok := readBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
	}
	return "dev"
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

func toRuleChanges(changes []git.Change) []rules.FileChange {
	out := make([]rules.FileChange, 0, len(changes))
	for _, c := range changes {
		var status rules.ChangeStatus
		switch c.Status {
		case git.StatusAdded:
			status = rules.ChangeAdded
		case git.StatusDeleted:
			status = rules.ChangeDeleted
		case git.StatusRenamed:
			status = rules.ChangeRenamed
		default:
			status = rules.ChangeModified
		}
		out = append(out, rules.FileChange{
			Path:    c.Path,
			OldPath: c.OldPath,
			Status:  status,
		})
	}
	return out
}

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	validPlatforms := strings.Join(scaffold.SupportedPlatforms(), ", ")
	configPath := fs.String("config", "curb.yaml", "path to write starter curb config")
	scriptPath := fs.String("script", "", "path to write hook script (defaults based on --platform)")
	platformFlag := fs.String("platform", "", fmt.Sprintf("target platform/agent (%s)", validPlatforms))
	agentFlag := fs.String("agent", "", "alias for --platform")
	force := fs.Bool("force", false, "overwrite existing files")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "curb init: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	var hasPlatform, hasAgent, hasScript bool
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "platform":
			hasPlatform = true
		case "agent":
			hasAgent = true
		case "script":
			hasScript = true
		}
	})

	platform, err := resolveInitPlatform(hasPlatform, *platformFlag, hasAgent, *agentFlag)
	if err != nil {
		fmt.Fprintf(stderr, "curb init: %v\n", err)
		return 2
	}

	targetScript := *scriptPath
	if !hasScript {
		targetScript, err = scaffold.DefaultScriptPath(platform)
		if err != nil {
			fmt.Fprintf(stderr, "curb init: %v\n", err)
			return 2
		}
	}

	created, err := scaffold.WriteConfig(*configPath, *force)
	if err != nil {
		fmt.Fprintf(stderr, "curb init: %v\n", err)
		return 1
	}
	if created {
		fmt.Fprintf(stdout, "curb: created %s\n", *configPath)
	} else {
		fmt.Fprintf(stdout, "curb: %s already exists, skipping\n", *configPath)
	}

	if targetScript != "" && platform != "ci" {
		created, err = scaffold.WriteHookScriptForPlatform(targetScript, platform, *force)
		if err != nil {
			fmt.Fprintf(stderr, "curb init: %v\n", err)
			return 1
		}
		if created {
			fmt.Fprintf(stdout, "curb: created %s\n", targetScript)
		} else {
			fmt.Fprintf(stdout, "curb: %s already exists, skipping\n", targetScript)
		}
	}

	hookConfigPath, err := scaffold.DefaultHookConfigPath(platform)
	if err != nil {
		fmt.Fprintf(stderr, "curb init: %v\n", err)
		return 2
	}
	if hookConfigPath != "" {
		created, err = scaffold.WriteHookConfigForPlatform(hookConfigPath, platform, targetScript, *force)
		if err != nil {
			fmt.Fprintf(stderr, "curb init: %v\n", err)
			return 1
		}
		if created {
			fmt.Fprintf(stdout, "curb: created %s\n", hookConfigPath)
		} else {
			fmt.Fprintf(stdout, "curb: %s already exists, skipping\n", hookConfigPath)
		}
	}

	snippet, err := scaffold.SetupSnippet(platform, targetScript)
	if err != nil {
		fmt.Fprintf(stderr, "curb init: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, snippet)
	return 0
}

func resolveInitPlatform(hasPlatform bool, platformVal string, hasAgent bool, agentVal string) (string, error) {
	if hasPlatform && hasAgent {
		p, err := scaffold.NormalizePlatform(platformVal)
		if err != nil {
			return "", err
		}
		a, err := scaffold.NormalizePlatform(agentVal)
		if err != nil {
			return "", err
		}
		if p != a {
			return "", fmt.Errorf("--platform %q and --agent %q disagree; pass only one", platformVal, agentVal)
		}
		return p, nil
	}
	if hasAgent {
		return scaffold.NormalizePlatform(agentVal)
	}
	return scaffold.NormalizePlatform(platformVal)
}
