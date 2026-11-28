package git

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newRepo makes a throwaway repo with an isolated git config.
func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, ".gitconfig-none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")
	repo := filepath.Join(dir, "repo")
	mustGit(t, "", "init", "-q", "-b", "main", repo)
	return repo
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIsInsideWorkTree(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	sub := filepath.Join(repo, "deep", "sub")
	os.MkdirAll(sub, 0o755)
	if !IsInsideWorkTree(ctx, repo) || !IsInsideWorkTree(ctx, sub) {
		t.Error("repo root and subdir should be inside work tree")
	}
	if IsInsideWorkTree(ctx, t.TempDir()) {
		t.Error("plain temp dir is not a repo")
	}
	if IsInsideWorkTree(ctx, filepath.Join(repo, ".git")) {
		t.Error(".git dir is not a work tree")
	}

	// Linked worktree: .git is a file there, which broke the old os.Stat check.
	write(t, filepath.Join(repo, "a.txt"), "a\n")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-qm", "init")
	wt := filepath.Join(filepath.Dir(repo), "wt")
	mustGit(t, repo, "worktree", "add", "-q", wt)
	if !IsInsideWorkTree(ctx, wt) {
		t.Error("linked worktree should count")
	}
}

func TestStagedDetectionAndCommit(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	sub := filepath.Join(repo, "pkg")

	staged, err := HasStagedChanges(ctx, repo)
	if err != nil || staged {
		t.Fatalf("fresh repo: staged=%v err=%v", staged, err)
	}
	write(t, filepath.Join(sub, "x.go"), "package x\n")
	if staged, _ := HasStagedChanges(ctx, repo); staged {
		t.Error("untracked file is not staged")
	}
	mustGit(t, repo, "add", ".")
	staged, err = HasStagedChanges(ctx, sub)
	if err != nil || !staged {
		t.Fatalf("after add (from subdir): staged=%v err=%v", staged, err)
	}

	diff, stat, err := StagedDiff(ctx, sub)
	if err != nil || !strings.Contains(diff, "+package x") || !strings.Contains(stat, "x.go") {
		t.Fatalf("diff=%q stat=%q err=%v", diff, stat, err)
	}

	msg := "-v starts with a dash\n\nand has a body"
	if err := Commit(ctx, sub, msg, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	got := mustGit(t, repo, "log", "-1", "--format=%B")
	if strings.TrimSpace(got) != msg {
		t.Errorf("commit message = %q", got)
	}
	if staged, _ := HasStagedChanges(ctx, repo); staged {
		t.Error("nothing staged after commit")
	}
}

func TestHasStagedOutsideRepoErrors(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	if _, err := HasStagedChanges(context.Background(), t.TempDir()); err == nil {
		t.Error("want error outside a repo")
	}
}

func TestCreateBranch(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "a"), "a")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-qm", "init")
	if err := CreateBranch(ctx, repo, "the-dude-abides"); err != nil {
		t.Fatal(err)
	}
	if cur := strings.TrimSpace(mustGit(t, repo, "branch", "--show-current")); cur != "the-dude-abides" {
		t.Errorf("current = %s", cur)
	}
	if !BranchExists(ctx, repo, "the-dude-abides") || BranchExists(ctx, repo, "nope") {
		t.Error("BranchExists")
	}
	if err := CreateBranch(ctx, repo, "the-dude-abides"); err == nil {
		t.Error("duplicate branch should fail")
	}
}

// commit.cleanup=strip would eat a "#hashtag" subject as a comment line.
func TestCommitKeepsHashLinesWithCleanupStrip(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	mustGit(t, repo, "config", "commit.cleanup", "strip")
	write(t, filepath.Join(repo, "a"), "a")
	mustGit(t, repo, "add", ".")
	msg := "#MAGA tremendous fix, believe me\n\n#winning body line\nmore"
	if err := Commit(ctx, repo, msg, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(mustGit(t, repo, "log", "-1", "--format=%B")); got != msg {
		t.Errorf("commit message = %q, want %q", got, msg)
	}
}

// Hook output must reach the user on success, and on failure too.
func TestCommitStreamsHookOutput(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	write(t, hook, "#!/bin/sh\necho 'WARNING: secret-looking string' >&2\n")
	os.Chmod(hook, 0o755)
	write(t, filepath.Join(repo, "a"), "a")
	mustGit(t, repo, "add", ".")
	var out, errb bytes.Buffer
	if err := Commit(ctx, repo, "hello", &out, &errb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errb.String(), "WARNING: secret-looking string") {
		t.Errorf("hook warning swallowed: stderr=%q", errb.String())
	}
	if !strings.Contains(out.String(), "hello") {
		t.Errorf("git summary missing: stdout=%q", out.String())
	}

	write(t, hook, "#!/bin/sh\necho 'lint: tabs found' >&2\nexit 1\n")
	write(t, filepath.Join(repo, "b"), "b")
	mustGit(t, repo, "add", ".")
	errb.Reset()
	if err := Commit(ctx, repo, "nope", io.Discard, &errb); err == nil {
		t.Fatal("hook rejection should fail")
	}
	if !strings.Contains(errb.String(), "lint: tabs found") {
		t.Errorf("rejecting hook output missing: %q", errb.String())
	}
}

// A merge resolved to "ours" leaves the index equal to HEAD, but plain
// `git commit` still records it, so gitr must too.
func TestHasStagedChangesDuringMerge(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "a"), "a")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-qm", "init")
	mustGit(t, repo, "checkout", "-qb", "side")
	write(t, filepath.Join(repo, "b"), "b")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-qm", "side")
	mustGit(t, repo, "checkout", "-q", "main")
	mustGit(t, repo, "merge", "--no-commit", "--no-ff", "-s", "ours", "side")
	staged, err := HasStagedChanges(ctx, repo)
	if err != nil || !staged {
		t.Fatalf("merge in progress: staged=%v err=%v", staged, err)
	}
	if err := Commit(ctx, repo, "Merge, it is.", io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if parents := strings.Fields(mustGit(t, repo, "log", "-1", "--format=%P")); len(parents) != 2 {
		t.Errorf("want a merge commit, parents = %v", parents)
	}
}

func TestBranchNameTaken(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	write(t, filepath.Join(repo, "a"), "a")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-qm", "init")
	mustGit(t, repo, "branch", "fix/thing")
	mustGit(t, repo, "branch", "plain")
	for name, want := range map[string]bool{"fix": true, "plain": true, "fix-thing": false, "fi": false, "pla": false, "main": true} {
		if got := BranchNameTaken(ctx, repo, name); got != want {
			t.Errorf("BranchNameTaken(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestGitPath(t *testing.T) {
	repo := newRepo(t)
	sub := filepath.Join(repo, "x")
	os.MkdirAll(sub, 0o755)
	p, err := GitPath(context.Background(), sub, "GITR_MSG")
	if err != nil || !filepath.IsAbs(p) || filepath.Base(p) != "GITR_MSG" || !strings.Contains(p, ".git") {
		t.Errorf("GitPath = %q err=%v", p, err)
	}
}
