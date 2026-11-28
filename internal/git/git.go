// Package git wraps the handful of git commands gitr needs. Every function
// runs git in dir ("" = current directory).
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

func run(ctx context.Context, dir string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), &Error{Args: args, Msg: msg, Err: err}
	}
	return out.String(), nil
}

// Error is a failed git invocation.
type Error struct {
	Args []string
	Msg  string
	Err  error
}

func (e *Error) Error() string { return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), e.Msg) }
func (e *Error) Unwrap() error { return e.Err }

// IsInsideWorkTree reports whether dir is inside a git work tree. Works
// from subdirectories and linked worktrees, unlike checking for ./.git.
func IsInsideWorkTree(ctx context.Context, dir string) bool {
	out, err := run(ctx, dir, "", "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// HasStagedChanges reports whether there is something to commit: the index
// differs from HEAD (or, in a fresh repo, anything is staged at all), or a
// merge is in progress. A merge resolved entirely to "ours" has an index
// identical to HEAD, yet plain `git commit` still records the merge.
func HasStagedChanges(ctx context.Context, dir string) (bool, error) {
	_, err := run(ctx, dir, "", "diff", "--cached", "--quiet", "--exit-code")
	if err == nil {
		_, mergeErr := run(ctx, dir, "", "rev-parse", "-q", "--verify", "MERGE_HEAD")
		return mergeErr == nil, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return true, nil
	}
	return false, err
}

// StagedDiff returns the staged patch and its --stat summary.
func StagedDiff(ctx context.Context, dir string) (diff, stat string, err error) {
	diff, err = run(ctx, dir, "", "diff", "--cached", "--no-color", "--no-ext-diff")
	if err != nil {
		return "", "", err
	}
	stat, err = run(ctx, dir, "", "diff", "--cached", "--no-color", "--stat")
	return diff, stat, err
}

// Commit commits the index with msg (fed on stdin, so messages starting
// with "-" or spanning lines are safe). git's and the hooks' output is
// streamed to stdout/stderr as it happens, so a pre-commit hook's warnings
// reach the user even when the commit succeeds.
//
// --cleanup=whitespace makes git commit exactly the text the user approved:
// with commit.cleanup=strip in their config, a "#MAGA tremendous fix"
// subject would otherwise be dropped as a comment.
func Commit(ctx context.Context, dir, msg string, stdout, stderr io.Writer) error {
	args := []string{"commit", "--cleanup=whitespace", "--file=-"}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(msg)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		return &Error{Args: args, Msg: fmt.Sprintf("%v (git's output is above)", err), Err: err}
	}
	return nil
}

// GitPath resolves a path inside the repository's git dir, like
// `git rev-parse --git-path name`, as an absolute path.
func GitPath(ctx context.Context, dir, name string) (string, error) {
	out, err := run(ctx, dir, "", "rev-parse", "--path-format=absolute", "--git-path", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// CreateBranch creates and checks out a new branch.
func CreateBranch(ctx context.Context, dir, name string) error {
	_, err := run(ctx, dir, "", "checkout", "-b", name)
	return err
}

// BranchNameTaken reports whether `git checkout -b name` would collide with
// an existing ref: refs/heads/name itself, or a branch below it such as
// refs/heads/name/thing (git cannot have both "fix" and "fix/thing").
func BranchNameTaken(ctx context.Context, dir, name string) bool {
	out, err := run(ctx, dir, "", "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads/"+name)
	return err != nil || strings.TrimSpace(out) != ""
}

// BranchExists reports whether refs/heads/name exists.
func BranchExists(ctx context.Context, dir, name string) bool {
	_, err := run(ctx, dir, "", "show-ref", "--verify", "--quiet", "refs/heads/"+name)
	return err == nil
}
