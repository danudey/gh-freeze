package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// gitConfigScope limits a git config read/write to a specific file.
// An empty scope lets git apply its normal precedence (local > global > system).
type gitConfigScope string

const (
	scopeAny    gitConfigScope = ""
	scopeLocal  gitConfigScope = "local"
	scopeGlobal gitConfigScope = "global"
)

func scopeFromGlobalFlag(global bool) gitConfigScope {
	if global {
		return scopeGlobal
	}
	return scopeLocal
}

// gitCommand builds a git invocation. Arguments go straight to git's argv,
// never through a shell.
func gitCommand(args ...string) *exec.Cmd {
	return exec.CommandContext(context.Background(), "git", args...) //nolint:gosec // fixed binary, args passed as argv, no shell
}

// gitConfigArgs returns `config [--SCOPE] rest...`.
func gitConfigArgs(scope gitConfigScope, rest ...string) []string {
	args := []string{"config"}
	if scope != scopeAny {
		args = append(args, "--"+string(scope))
	}
	return append(args, rest...)
}

func gitConfigGet(key string, scope gitConfigScope) (string, error) {
	out, err := gitCommand(gitConfigArgs(scope, "--get", key)...).Output()
	if err != nil {
		// exit code 1: the key is not set. Every other failure is real.
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			return "", nil
		}
		return "", fmt.Errorf("git config get %s: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func gitConfigSet(key, value string, scope gitConfigScope) error {
	if out, err := gitCommand(gitConfigArgs(scope, key, value)...).CombinedOutput(); err != nil {
		return fmt.Errorf("git config set %s: %w: %s", key, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func gitConfigUnset(key string, scope gitConfigScope) error {
	if out, err := gitCommand(gitConfigArgs(scope, "--unset", key)...).CombinedOutput(); err != nil {
		// exit code 5: the key is not set. Treat as success.
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 5 {
			return nil
		}
		return fmt.Errorf("git config unset %s: %w: %s", key, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func currentBranch() (string, error) {
	out, err := gitCommand("branch", "--show-current").Output()
	if err != nil {
		return "", fmt.Errorf("determine current branch: %w", err)
	}
	b := strings.TrimSpace(string(out))
	if b == "" {
		return "", errors.New("not on a branch (detached HEAD?)")
	}
	return b, nil
}
