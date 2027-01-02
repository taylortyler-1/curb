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

func runGit(args ...string) ([]byte, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

func runNullList(args ...string) ([]string, error) {
	out, err := runGit(args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}

	var files []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

func runNameStatus(args ...string) ([]Change, error) {
	out, err := runGit(args...)
	if err != nil {
		return nil, err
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
		case 'A', 'M', 'T', 'U', 'D':
			status := StatusModified
			switch code[0] {
			case 'A':
				status = StatusAdded
			case 'D':
				status = StatusDeleted
			}
			changes = append(changes, Change{
				Path:   parts[i+1],
				Status: status,
			})
			i += 2
		case 'R', 'C':
			if i+2 >= len(parts) {
				kind := "rename"
				if code[0] == 'C' {
					kind = "copy"
				}
				return nil, fmt.Errorf("unexpected end of git name-status output for %s %q", kind, code)
			}
			status := StatusRenamed
			if code[0] == 'C' {
				status = StatusAdded
			}
			changes = append(changes, Change{
				OldPath: parts[i+1],
				Path:    parts[i+2],
				Status:  status,
			})
			i += 3
		default:
			return nil, fmt.Errorf("unknown git status code %q", code)
		}
	}
	return changes, nil
}
