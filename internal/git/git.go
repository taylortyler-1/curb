package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// StagedFiles returns staged file paths relative to the current directory,
// excluding deletions.
func StagedFiles() ([]string, error) {
	return runNullList("diff", "--cached", "--relative", "--name-only", "--diff-filter=ACMR", "-z")
}

// ChangedFiles returns changed file paths relative to the current directory
// (staged, unstaged against HEAD, and untracked), excluding deletions.
func ChangedFiles() ([]string, error) {
	var tracked []string
	var err error
	if hasHEAD() {
		tracked, err = runNullList("diff", "--relative", "--name-only", "--diff-filter=ACMR", "-z", "HEAD")
	} else {
		tracked, err = StagedFiles()
	}
	if err != nil {
		return nil, err
	}

	untracked, err := runNullList("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}

	return append(tracked, untracked...), nil
}

func hasHEAD() bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "HEAD")
	return cmd.Run() == nil
}

func runNullList(args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if len(out) == 0 {
		return nil, nil
	}

	parts := strings.Split(string(out), "\x00")
	files := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}
