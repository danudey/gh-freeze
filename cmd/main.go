package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const (
	defaultRulesetName = "code-freeze"
	gitConfigKey       = "freeze.ruleset"
)

// env bundles the side-effectful dependencies that the command layer needs.
// The defaults in defaultEnv() wire up real OS streams, git, and the GitHub
// REST client; tests construct an env with fakes instead.
type env struct {
	stdout    io.Writer
	stderr    io.Writer
	stdin     io.Reader
	gitGet    func(key string, scope gitConfigScope) (string, error)
	gitSet    func(key, value string, scope gitConfigScope) error
	gitUnset  func(key string, scope gitConfigScope) error
	curBranch func() (string, error)
	newClient func() (*repoClient, error)
}

func defaultEnv() env {
	return env{
		stdout:    os.Stdout,
		stderr:    os.Stderr,
		stdin:     os.Stdin,
		gitGet:    gitConfigGet,
		gitSet:    gitConfigSet,
		gitUnset:  gitConfigUnset,
		curBranch: currentBranch,
		newClient: newRepoClient,
	}
}

func main() {
	e := defaultEnv()
	if err := run(e, os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(e.stderr, "error:", err)
		os.Exit(1)
	}
}

func run(e env, args []string) error {
	if len(args) == 0 {
		printUsage(e.stdout)
		return nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage(e.stdout)
		return nil
	case "enable", "on":
		return cmdEnable(e, args[1:])
	case "disable", "off":
		return cmdDisable(e, args[1:])
	case "status":
		return cmdStatus(e, args[1:])
	case "config":
		return cmdConfig(e, args[1:])
	default:
		printUsage(e.stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `gh-freeze — enable or disable code freeze on a branch via a GitHub ruleset

Usage:
  gh freeze enable  [-r|--ruleset NAME] [BRANCH]
  gh freeze disable [-r|--ruleset NAME] [BRANCH]
  gh freeze status  [-r|--ruleset NAME]
  gh freeze config  get   [--global]
  gh freeze config  set   [--global] VALUE
  gh freeze config  unset [--global]

BRANCH defaults to the current checked-out branch.

The ruleset name is resolved in this order:
  1. --ruleset / -r flag
  2. git config freeze.ruleset (local, then global)
  3. built-in default: "`+defaultRulesetName+`"
`)
}
