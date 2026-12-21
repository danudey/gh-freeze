package main

import (
	"bufio"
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
	stdout io.Writer
	stderr io.Writer
	stdin  io.Reader
	// repo is the -R/--repo value ("OWNER/REPO"); empty means the repository
	// of the current directory.
	repo string
	// json makes commands write a machine-readable JSON object to stdout
	// instead of human-readable text. Prompts still go to stderr.
	json      bool
	gitGet    func(key string, scope gitConfigScope) (string, error)
	gitSet    func(key, value string, scope gitConfigScope) error
	gitUnset  func(key string, scope gitConfigScope) error
	curBranch func() (string, error)
	newClient func(repo string) (*repoClient, error)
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
	// Share one buffered reader across every prompt in this run, so that a
	// second confirm() doesn't lose input the first one already buffered.
	if _, ok := e.stdin.(*bufio.Reader); !ok {
		e.stdin = bufio.NewReader(e.stdin)
	}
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
  gh freeze enable  [-R|--repo OWNER/REPO] [-r|--ruleset NAME] [--json] [BRANCH]
  gh freeze disable [-R|--repo OWNER/REPO] [-r|--ruleset NAME] [--json] [BRANCH]
  gh freeze status  [-R|--repo OWNER/REPO] [-r|--ruleset NAME] [--json]
  gh freeze config  get   [--global] [--json]
  gh freeze config  set   [--global] VALUE
  gh freeze config  unset [--global]

BRANCH defaults to the current checked-out branch (you will be asked to
confirm). --repo selects a GitHub repository other than the one for the
current directory, as OWNER/REPO or HOST/OWNER/REPO. --json prints the
result as a JSON object on stdout.

The ruleset name is resolved in this order:
  1. --ruleset / -r flag
  2. git config freeze.ruleset (local, then global)
  3. built-in default: "`+defaultRulesetName+`"
`)
}
