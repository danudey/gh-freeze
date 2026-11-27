package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// minEnv returns an env that captures output and wires up dependency stubs
// that all return errors. That's enough for dispatch tests: they just need
// to verify which command is routed to, and the command body failing fast
// is fine.
func minEnv() (env, *bytes.Buffer, *bytes.Buffer) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	errStub := errors.New("stub")
	e := env{
		stdout:    stdout,
		stderr:    stderr,
		stdin:     strings.NewReader(""),
		gitGet:    func(string, gitConfigScope) (string, error) { return "", errStub },
		gitSet:    func(string, string, gitConfigScope) error { return errStub },
		gitUnset:  func(string, gitConfigScope) error { return errStub },
		curBranch: func() (string, error) { return "", errStub },
		newClient: func(string) (*repoClient, error) { return nil, errStub },
	}
	return e, stdout, stderr
}

func TestRunNoArgsPrintsUsage(t *testing.T) {
	e, stdout, _ := minEnv()
	if err := run(e, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(stdout.String(), "gh-freeze") {
		t.Errorf("stdout missing 'gh-freeze': %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("stdout missing 'Usage:': %q", stdout.String())
	}
}

func TestRunHelpArgs(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		t.Run(arg, func(t *testing.T) {
			e, stdout, _ := minEnv()
			if err := run(e, []string{arg}); err != nil {
				t.Fatalf("run: %v", err)
			}
			if !strings.Contains(stdout.String(), "Usage:") {
				t.Errorf("stdout missing 'Usage:': %q", stdout.String())
			}
		})
	}
}

func TestRunUnknownCommand(t *testing.T) {
	e, _, _ := minEnv()
	err := run(e, []string{"bogus"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("err = %v, want 'unknown command'", err)
	}
	if !strings.Contains(err.Error(), `"bogus"`) {
		t.Errorf("err should quote the bad command name, got: %v", err)
	}
}

func TestRunDispatchesAliases(t *testing.T) {
	// cmdEnable/Disable/Status/Config each call into dependencies that we
	// don't wire up here, so we can't run them successfully. Instead, we
	// verify that dispatch routes by observing that "on"/"off" produce the
	// same error as "enable"/"disable" would for an un-wired env. In
	// practice each will fail at gitGet (nil), which is enough to confirm
	// that dispatch matched the alias rather than returning "unknown command".
	for _, arg := range []string{"on", "off", "status", "enable", "disable"} {
		t.Run(arg, func(t *testing.T) {
			e, _, _ := minEnv()
			err := run(e, []string{arg})
			if err == nil {
				t.Fatalf("expected dispatch to reach command body and error on missing env")
			}
			if strings.Contains(err.Error(), "unknown command") {
				t.Errorf("dispatch treated %q as unknown: %v", arg, err)
			}
		})
	}
}

func TestRunConfigDispatch(t *testing.T) {
	e, _, _ := minEnv()
	// No sub-action → cmdConfig returns its own validation error, not "unknown command".
	err := run(e, []string{"config"})
	if err == nil || strings.Contains(err.Error(), "unknown command") {
		t.Errorf("expected cmdConfig validation error, got: %v", err)
	}
}

func TestPrintUsageMentionsEverything(t *testing.T) {
	var buf bytes.Buffer
	printUsage(&buf)
	s := buf.String()
	wantSubstrings := []string{
		"gh freeze enable",
		"gh freeze disable",
		"gh freeze status",
		"gh freeze config  get",
		"gh freeze config  set",
		"gh freeze config  unset",
		"--global",
		"freeze.ruleset",
		defaultRulesetName,
		"--ruleset",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(s, want) {
			t.Errorf("usage missing %q", want)
		}
	}
}

func TestPrintUsageWritesToGivenWriter(t *testing.T) {
	printUsage(io.Discard) // must not panic with non-buffer writer
}

func TestDefaultEnvWiresRealFunctions(t *testing.T) {
	e := defaultEnv()
	if e.stdout == nil || e.stderr == nil || e.stdin == nil {
		t.Error("streams not set")
	}
	if e.gitGet == nil || e.gitSet == nil || e.gitUnset == nil {
		t.Error("git functions not set")
	}
	if e.curBranch == nil {
		t.Error("curBranch not set")
	}
	if e.newClient == nil {
		t.Error("newClient not set")
	}
}
