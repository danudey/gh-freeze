package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// gitGetFn is the injectable function signature used by resolveRulesetName
// so it can be unit-tested without actually shelling out to git.
type gitGetFn func(key string, scope gitConfigScope) (string, error)

func addRulesetFlag(fs *flag.FlagSet, dest *string) {
	fs.StringVar(dest, "ruleset", "", "ruleset name (overrides git config)")
	fs.StringVar(dest, "r", "", "ruleset name (shorthand)")
}

func addRepoFlag(fs *flag.FlagSet, dest *string) {
	fs.StringVar(dest, "repo", "", "GitHub repository as OWNER/REPO (default: current directory's repository)")
	fs.StringVar(dest, "R", "", "GitHub repository (shorthand)")
}

func addJSONFlag(fs *flag.FlagSet, dest *bool) {
	fs.BoolVar(dest, "json", false, "print output as JSON")
}

// writeJSON prints v to w as indented JSON followed by a newline.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// branchResult is the --json output of enable and disable.
type branchResult struct {
	Repository     string `json:"repository"`
	Ruleset        string `json:"ruleset"`
	RulesetExists  bool   `json:"ruleset_exists"`
	RulesetCreated bool   `json:"ruleset_created"`
	Branch         string `json:"branch"`
	Frozen         bool   `json:"frozen"`
	Changed        bool   `json:"changed"`
}

// statusResult is the --json output of status.
type statusResult struct {
	Repository     string   `json:"repository"`
	Ruleset        string   `json:"ruleset"`
	RulesetExists  bool     `json:"ruleset_exists"`
	ID             int64    `json:"id,omitempty"`
	Enforcement    string   `json:"enforcement,omitempty"`
	FrozenBranches []string `json:"frozen_branches"`
}

// configResult is the --json output of config get. Value is null when unset.
type configResult struct {
	Key   string  `json:"key"`
	Scope string  `json:"scope"`
	Value *string `json:"value"`
}

// resolveBranchConfirmed returns the BRANCH argument if given. Otherwise it
// falls back to the current checked-out branch and asks the user to confirm.
// ok is false when the user declines.
func resolveBranchConfirmed(e env, arg, verb string) (branch string, ok bool, err error) {
	if arg != "" {
		return arg, true, nil
	}
	branch, err = e.curBranch()
	if err != nil {
		return "", false, err
	}
	target := ""
	if e.repo != "" {
		target = " in " + e.repo
	}
	ok, err = confirm(e.stdin, e.stderr, fmt.Sprintf("No branch specified. %s current branch %q%s?", verb, branch, target))
	if err != nil {
		return "", false, err
	}
	if !ok {
		fmt.Fprintln(e.stderr, "aborted")
	}
	return branch, ok, nil
}

func resolveRulesetName(flagVal string, gitGet gitGetFn) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	name, err := gitGet(gitConfigKey, scopeAny)
	if err != nil {
		return "", err
	}
	if name != "" {
		return name, nil
	}
	return defaultRulesetName, nil
}

func branchRef(branch string) string {
	return "refs/heads/" + branch
}

func cmdEnable(e env, args []string) error {
	fs := flag.NewFlagSet("enable", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	var rulesetFlag string
	addRulesetFlag(fs, &rulesetFlag)
	addRepoFlag(fs, &e.repo)
	addJSONFlag(fs, &e.json)
	if err := fs.Parse(args); err != nil {
		return err
	}
	name, err := resolveRulesetName(rulesetFlag, e.gitGet)
	if err != nil {
		return err
	}
	branch, ok, err := resolveBranchConfirmed(e, fs.Arg(0), "Freeze")
	if err != nil || !ok {
		return err
	}
	return freezeBranch(e, name, branch)
}

func cmdDisable(e env, args []string) error {
	fs := flag.NewFlagSet("disable", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	var rulesetFlag string
	addRulesetFlag(fs, &rulesetFlag)
	addRepoFlag(fs, &e.repo)
	addJSONFlag(fs, &e.json)
	if err := fs.Parse(args); err != nil {
		return err
	}
	name, err := resolveRulesetName(rulesetFlag, e.gitGet)
	if err != nil {
		return err
	}
	branch, ok, err := resolveBranchConfirmed(e, fs.Arg(0), "Unfreeze")
	if err != nil || !ok {
		return err
	}
	return unfreezeBranch(e, name, branch)
}

func cmdStatus(e env, args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	var rulesetFlag string
	addRulesetFlag(fs, &rulesetFlag)
	addRepoFlag(fs, &e.repo)
	addJSONFlag(fs, &e.json)
	if err := fs.Parse(args); err != nil {
		return err
	}
	name, err := resolveRulesetName(rulesetFlag, e.gitGet)
	if err != nil {
		return err
	}
	return showStatus(e, name)
}

func cmdConfig(e env, args []string) error {
	if len(args) == 0 {
		return errors.New("config: expected one of: get, set, unset")
	}
	action := args[0]
	fs := flag.NewFlagSet("config "+action, flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	var global bool
	fs.BoolVar(&global, "global", false, "operate on global git config (default: local)")
	fs.BoolVar(&global, "g", false, "shorthand for --global")
	if action == "get" {
		addJSONFlag(fs, &e.json)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	scope := scopeFromGlobalFlag(global)

	switch action {
	case "get":
		val, err := e.gitGet(gitConfigKey, scope)
		if err != nil {
			return err
		}
		if e.json {
			res := configResult{Key: gitConfigKey, Scope: string(scope)}
			if val != "" {
				res.Value = &val
			}
			return writeJSON(e.stdout, res)
		}
		if val == "" {
			return nil
		}
		fmt.Fprintln(e.stdout, val)
		return nil
	case "set":
		if fs.NArg() != 1 {
			return errors.New("config set: expected exactly one VALUE argument")
		}
		return e.gitSet(gitConfigKey, fs.Arg(0), scope)
	case "unset":
		return e.gitUnset(gitConfigKey, scope)
	default:
		return fmt.Errorf("config: unknown action %q (expected get, set, or unset)", action)
	}
}

func freezeBranch(e env, rulesetName, branch string) error {
	rc, err := e.newClient(e.repo)
	if err != nil {
		return err
	}
	summary, err := rc.findRuleset(rulesetName)
	if err != nil {
		return fmt.Errorf("list rulesets: %w", err)
	}
	res := branchResult{Repository: rc.nwo(), Ruleset: rulesetName, RulesetExists: true, Branch: branch}
	if summary == nil {
		created, err := offerCreateRuleset(e, rc, rulesetName)
		if err != nil {
			return err
		}
		if created == nil {
			if e.json {
				res.RulesetExists = false
				return writeJSON(e.stdout, res)
			}
			return nil
		}
		summary = created
		res.RulesetCreated = true
	}

	rs, err := rc.getRuleset(summary.ID)
	if err != nil {
		return fmt.Errorf("get ruleset: %w", err)
	}

	res.Ruleset = rs.Name
	ref := branchRef(branch)
	if sliceContains(rs.Conditions.RefName.Include, ref) {
		if e.json {
			res.Frozen = true
			return writeJSON(e.stdout, res)
		}
		fmt.Fprintf(e.stdout, "branch %q is already frozen in ruleset %q\n", branch, rs.Name)
		return nil
	}
	rs.Conditions.RefName.Include = append(rs.Conditions.RefName.Include, ref)

	if err := rc.updateRuleset(rs); err != nil {
		return fmt.Errorf("update ruleset: %w", err)
	}
	if e.json {
		res.Frozen, res.Changed = true, true
		return writeJSON(e.stdout, res)
	}
	fmt.Fprintf(e.stdout, "froze branch %q in ruleset %q (%s)\n", branch, rs.Name, rc.nwo())
	return nil
}

func unfreezeBranch(e env, rulesetName, branch string) error {
	rc, err := e.newClient(e.repo)
	if err != nil {
		return err
	}
	summary, err := rc.findRuleset(rulesetName)
	if err != nil {
		return fmt.Errorf("list rulesets: %w", err)
	}
	res := branchResult{Repository: rc.nwo(), Ruleset: rulesetName, RulesetExists: summary != nil, Branch: branch}
	if summary == nil {
		if e.json {
			return writeJSON(e.stdout, res)
		}
		fmt.Fprintf(e.stdout, "ruleset %q does not exist in %s; nothing to unfreeze\n", rulesetName, rc.nwo())
		return nil
	}
	rs, err := rc.getRuleset(summary.ID)
	if err != nil {
		return fmt.Errorf("get ruleset: %w", err)
	}

	res.Ruleset = rs.Name
	ref := branchRef(branch)
	idx := sliceIndex(rs.Conditions.RefName.Include, ref)
	if idx < 0 {
		if e.json {
			return writeJSON(e.stdout, res)
		}
		fmt.Fprintf(e.stdout, "branch %q is not frozen in ruleset %q\n", branch, rs.Name)
		return nil
	}
	rs.Conditions.RefName.Include = append(rs.Conditions.RefName.Include[:idx], rs.Conditions.RefName.Include[idx+1:]...)

	if err := rc.updateRuleset(rs); err != nil {
		return fmt.Errorf("update ruleset: %w", err)
	}
	if e.json {
		res.Changed = true
		return writeJSON(e.stdout, res)
	}
	fmt.Fprintf(e.stdout, "unfroze branch %q in ruleset %q (%s)\n", branch, rs.Name, rc.nwo())
	return nil
}

func showStatus(e env, rulesetName string) error {
	rc, err := e.newClient(e.repo)
	if err != nil {
		return err
	}
	summary, err := rc.findRuleset(rulesetName)
	if err != nil {
		return fmt.Errorf("list rulesets: %w", err)
	}
	if summary == nil {
		if e.json {
			return writeJSON(e.stdout, statusResult{
				Repository:     rc.nwo(),
				Ruleset:        rulesetName,
				FrozenBranches: []string{},
			})
		}
		fmt.Fprintf(e.stdout, "ruleset %q does not exist in %s\n", rulesetName, rc.nwo())
		return nil
	}
	rs, err := rc.getRuleset(summary.ID)
	if err != nil {
		return fmt.Errorf("get ruleset: %w", err)
	}
	if e.json {
		branches := make([]string, 0, len(rs.Conditions.RefName.Include))
		for _, ref := range rs.Conditions.RefName.Include {
			branches = append(branches, strings.TrimPrefix(ref, "refs/heads/"))
		}
		return writeJSON(e.stdout, statusResult{
			Repository:     rc.nwo(),
			Ruleset:        rs.Name,
			RulesetExists:  true,
			ID:             rs.ID,
			Enforcement:    rs.Enforcement,
			FrozenBranches: branches,
		})
	}
	fmt.Fprintf(e.stdout, "ruleset %q (id=%d, enforcement=%s) in %s\n", rs.Name, rs.ID, rs.Enforcement, rc.nwo())
	if len(rs.Conditions.RefName.Include) == 0 {
		fmt.Fprintln(e.stdout, "  no branches are frozen")
		return nil
	}
	fmt.Fprintln(e.stdout, "  frozen refs:")
	for _, ref := range rs.Conditions.RefName.Include {
		fmt.Fprintf(e.stdout, "    - %s\n", strings.TrimPrefix(ref, "refs/heads/"))
	}
	return nil
}

func offerCreateRuleset(e env, rc *repoClient, requestedName string) (*rulesetSummary, error) {
	fmt.Fprintf(e.stderr, "ruleset %q not found in %s\n", requestedName, rc.nwo())

	rulesets, err := rc.listRulesets()
	if err != nil {
		return nil, fmt.Errorf("list rulesets: %w", err)
	}
	if len(rulesets) > 0 {
		fmt.Fprintln(e.stderr, "\nExisting rulesets:")
		for _, rs := range rulesets {
			fmt.Fprintf(e.stderr, "  - %s\n", rs.Name)
		}
		fmt.Fprintf(e.stderr, "\nTo use one of these, rerun with --ruleset NAME,\n")
		fmt.Fprintf(e.stderr, "or set a new default with: gh freeze config set NAME\n")
	} else {
		fmt.Fprintln(e.stderr, "(this repository has no rulesets)")
	}
	fmt.Fprintln(e.stderr)

	ok, err := confirm(e.stdin, e.stderr, fmt.Sprintf("Create ruleset %q with default code-freeze parameters?", requestedName))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}

	created, err := rc.createRuleset(newRulesetBody(requestedName))
	if err != nil {
		return nil, fmt.Errorf("create ruleset: %w", err)
	}
	fmt.Fprintf(e.stderr, "created ruleset %q (id=%d)\n", created.Name, created.ID)
	return created, nil
}

func confirm(in io.Reader, out io.Writer, msg string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N]: ", msg)
	br, ok := in.(*bufio.Reader)
	if !ok {
		br = bufio.NewReader(in)
	}
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	line = strings.TrimSpace(line)
	return strings.EqualFold(line, "y") || strings.EqualFold(line, "yes"), nil
}

func sliceContains(s []string, v string) bool {
	return sliceIndex(s, v) >= 0
}

func sliceIndex(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}
