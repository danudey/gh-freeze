package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// setupGitEnv initializes a fresh repo in a t.TempDir and points git's global
// and system config at throwaway paths, so the test can mutate real git state
// without leaking into the developer's ~/.gitconfig. The process's working
// directory is also moved into the repo so "--local" operations resolve.
func setupGitEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, ".gitconfig"))
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")

	mustRun(t, "git", "init", "-q", repo)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	return repo
}

func mustRun(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}

func TestScopeFromGlobalFlag(t *testing.T) {
	if got := scopeFromGlobalFlag(true); got != scopeGlobal {
		t.Errorf("scopeFromGlobalFlag(true) = %q, want %q", got, scopeGlobal)
	}
	if got := scopeFromGlobalFlag(false); got != scopeLocal {
		t.Errorf("scopeFromGlobalFlag(false) = %q, want %q", got, scopeLocal)
	}
}

func TestGitConfigLocalRoundTrip(t *testing.T) {
	setupGitEnv(t)

	if err := gitConfigSet("freeze.test", "hello", scopeLocal); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeLocal)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "hello" {
		t.Errorf("got %q, want hello", got)
	}

	if err := gitConfigUnset("freeze.test", scopeLocal); err != nil {
		t.Fatalf("unset: %v", err)
	}
	got, err = gitConfigGet("freeze.test", scopeLocal)
	if err != nil {
		t.Fatalf("get after unset: %v", err)
	}
	if got != "" {
		t.Errorf("got %q after unset, want empty", got)
	}
}

func TestGitConfigGlobalRoundTrip(t *testing.T) {
	setupGitEnv(t)

	if err := gitConfigSet("freeze.test", "global", scopeGlobal); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeGlobal)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "global" {
		t.Errorf("got %q, want global", got)
	}

	if err := gitConfigUnset("freeze.test", scopeGlobal); err != nil {
		t.Fatalf("unset: %v", err)
	}
	got, err = gitConfigGet("freeze.test", scopeGlobal)
	if err != nil {
		t.Fatalf("get after unset: %v", err)
	}
	if got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestGitConfigAnyScopePrefersLocal(t *testing.T) {
	setupGitEnv(t)
	if err := gitConfigSet("freeze.test", "global-value", scopeGlobal); err != nil {
		t.Fatalf("set global: %v", err)
	}
	if err := gitConfigSet("freeze.test", "local-value", scopeLocal); err != nil {
		t.Fatalf("set local: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeAny)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "local-value" {
		t.Errorf("got %q, want local-value (local should shadow global)", got)
	}
}

func TestGitConfigAnyScopeFallsBackToGlobal(t *testing.T) {
	setupGitEnv(t)
	if err := gitConfigSet("freeze.test", "global-value", scopeGlobal); err != nil {
		t.Fatalf("set global: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeAny)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "global-value" {
		t.Errorf("got %q, want global-value", got)
	}
}

func TestGitConfigGetMissingReturnsEmpty(t *testing.T) {
	setupGitEnv(t)

	for _, scope := range []gitConfigScope{scopeAny, scopeLocal, scopeGlobal} {
		got, err := gitConfigGet("freeze.missing", scope)
		if err != nil {
			t.Errorf("scope=%q: unexpected err: %v", scope, err)
		}
		if got != "" {
			t.Errorf("scope=%q: got %q, want empty", scope, got)
		}
	}
}

func TestGitConfigUnsetMissingIsNoop(t *testing.T) {
	setupGitEnv(t)
	if err := gitConfigUnset("freeze.never-set", scopeLocal); err != nil {
		t.Errorf("unset local: %v", err)
	}
	if err := gitConfigUnset("freeze.never-set", scopeGlobal); err != nil {
		t.Errorf("unset global: %v", err)
	}
}

func TestGitConfigSetOverwrites(t *testing.T) {
	setupGitEnv(t)
	if err := gitConfigSet("freeze.test", "first", scopeLocal); err != nil {
		t.Fatalf("set 1: %v", err)
	}
	if err := gitConfigSet("freeze.test", "second", scopeLocal); err != nil {
		t.Fatalf("set 2: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeLocal)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "second" {
		t.Errorf("got %q, want second", got)
	}
}

func TestGitConfigGetTrimsWhitespace(t *testing.T) {
	setupGitEnv(t)
	// Git itself normalizes config values, so we just verify our helper
	// strips the trailing newline that comes from `git config --get`.
	if err := gitConfigSet("freeze.test", "padded", scopeLocal); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := gitConfigGet("freeze.test", scopeLocal)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "padded" {
		t.Errorf("got %q, want padded (no surrounding whitespace)", got)
	}
}

func TestCurrentBranchOnBranch(t *testing.T) {
	repo := setupGitEnv(t)
	mustRun(t, "git", "-C", repo, "config", "user.email", "test@example.invalid")
	mustRun(t, "git", "-C", repo, "config", "user.name", "Test")
	mustRun(t, "git", "-C", repo, "commit", "--allow-empty", "-q", "-m", "init")
	mustRun(t, "git", "-C", repo, "checkout", "-q", "-b", "feature/x")

	got, err := currentBranch()
	if err != nil {
		t.Fatalf("currentBranch: %v", err)
	}
	if got != "feature/x" {
		t.Errorf("got %q, want feature/x", got)
	}
}

func TestCurrentBranchDetachedHeadErrors(t *testing.T) {
	repo := setupGitEnv(t)
	mustRun(t, "git", "-C", repo, "config", "user.email", "test@example.invalid")
	mustRun(t, "git", "-C", repo, "config", "user.name", "Test")
	mustRun(t, "git", "-C", repo, "commit", "--allow-empty", "-q", "-m", "init")
	mustRun(t, "git", "-C", repo, "checkout", "-q", "--detach", "HEAD")

	_, err := currentBranch()
	if err == nil {
		t.Error("expected error for detached HEAD")
	}
}
