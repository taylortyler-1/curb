package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// Status classifies how a file changed in git.
type Status string

const (
	StatusAdded    Status = "added"
	StatusModified Status = "modified"
	StatusDeleted  Status = "deleted"
	StatusRenamed  Status = "renamed"
)

// Change describes a single file change reported by git.
// For renames, Path is the new path and OldPath is the previous path.
type Change struct {
	Path    string
	OldPath string
	Status  Status
}

// StagedFiles returns staged file paths relative to the current directory,
// excluding deletions.
func StagedFiles() ([]string, error) {
	return runNullList("diff", "--cached", "--relative", "--name-only", "--diff-filter=ACMR", "-z")
}

// StagedChanges returns structured change records for staged files relative to
// the current directory, including additions, modifications, deletions, and
// renames.
func StagedChanges() ([]Change, error) {
	return runNameStatus("diff", "--cached", "--relative", "--name-status", "-M", "-z")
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

// ChangedChanges returns structured change records relative to the current
// directory (staged, unstaged against HEAD, and untracked), including
// additions, modifications, deletions, and renames.
func ChangedChanges() ([]Change, error) {
	var tracked []Change
	var err error
	if hasHEAD() {
		tracked, err = runNameStatus("diff", "--relative", "--name-status", "-M", "-z", "HEAD")
	} else {
		tracked, err = StagedChanges()
	}
	if err != nil {
		return nil, err
	}

	untracked, err := runNullList("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}

	changes := make([]Change, 0, len(tracked)+len(untracked))
	changes = append(changes, tracked...)
	for _, p := range untracked {
		changes = append(changes, Change{
			Path:   p,
			Status: StatusAdded,
		})
	}
	return changes, nil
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

func runNameStatus(args ...string) ([]Change, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return parseNameStatus(out)
}

func parseNameStatus(out []byte) ([]Change, error) {
	if len(out) == 0 {
		return nil, nil
	}

	parts := strings.Split(string(out), "\x00")
	var changes []Change
	for i := 0; i < len(parts); {
		code := parts[i]
		if code == "" {
			i++
			continue
		}
		if i+1 >= len(parts) {
			return nil, fmt.Errorf("unexpected end of git name-status output after %q", code)
		}

		switch code[0] {
		case 'A':
			changes = append(changes, Change{
				Path:   parts[i+1],
				Status: StatusAdded,
			})
			i += 2
		case 'M', 'T', 'U':
			changes = append(changes, Change{
				Path:   parts[i+1],
				Status: StatusModified,
			})
			i += 2
		case 'D':
			changes = append(changes, Change{
				Path:   parts[i+1],
				Status: StatusDeleted,
			})
			i += 2
		case 'R':
			if i+2 >= len(parts) {
				return nil, fmt.Errorf("unexpected end of git name-status output for rename %q", code)
			}
			changes = append(changes, Change{
				OldPath: parts[i+1],
				Path:    parts[i+2],
				Status:  StatusRenamed,
			})
			i += 3
		case 'C':
			if i+2 >= len(parts) {
				return nil, fmt.Errorf("unexpected end of git name-status output for copy %q", code)
			}
			changes = append(changes, Change{
				OldPath: parts[i+1],
				Path:    parts[i+2],
				Status:  StatusAdded,
			})
			i += 3
		default:
			return nil, fmt.Errorf("unknown git status code %q", code)
		}
	}
	return changes, nil
}
