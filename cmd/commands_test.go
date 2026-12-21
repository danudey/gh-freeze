package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

// newTestEnv builds an env whose git/stream dependencies are all stubbed.
// Callers override individual fields before passing it to the code under test.
func newTestEnv(stdin string, rc *repoClient) (env, *bytes.Buffer, *bytes.Buffer) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	e := env{
		stdout: stdout,
		stderr: stderr,
		stdin:  strings.NewReader(stdin),
		gitGet: func(string, gitConfigScope) (string, error) {
			return "", nil
		},
		gitSet: func(string, string, gitConfigScope) error {
			return nil
		},
		gitUnset: func(string, gitConfigScope) error {
			return nil
		},
		curBranch: func() (string, error) {
			return "unit-test-branch", nil
		},
		newClient: func(string) (*repoClient, error) {
			return rc, nil
		},
	}
	return e, stdout, stderr
}

// ---- resolveRulesetName ----------------------------------------------------

func TestResolveRulesetNameFlagWins(t *testing.T) {
	get := func(string, gitConfigScope) (string, error) { return "from-config", nil }
	got, err := resolveRulesetName("from-flag", get)
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-flag" {
		t.Errorf("got %q", got)
	}
}

func TestResolveRulesetNameFallsBackToConfig(t *testing.T) {
	var seenKey string
	var seenScope gitConfigScope
	get := func(key string, scope gitConfigScope) (string, error) {
		seenKey, seenScope = key, scope
		return "from-config", nil
	}
	got, err := resolveRulesetName("", get)
	if err != nil {
		t.Fatal(err)
	}
	if got != "from-config" {
		t.Errorf("got %q", got)
	}
	if seenKey != gitConfigKey {
		t.Errorf("queried key = %q, want %q", seenKey, gitConfigKey)
	}
	if seenScope != scopeAny {
		t.Errorf("queried scope = %q, want %q (so local-then-global precedence applies)", seenScope, scopeAny)
	}
}

func TestResolveRulesetNameFallsBackToDefault(t *testing.T) {
	get := func(string, gitConfigScope) (string, error) { return "", nil }
	got, err := resolveRulesetName("", get)
	if err != nil {
		t.Fatal(err)
	}
	if got != defaultRulesetName {
		t.Errorf("got %q, want %q", got, defaultRulesetName)
	}
}

func TestResolveRulesetNamePropagatesConfigError(t *testing.T) {
	want := errors.New("boom")
	get := func(string, gitConfigScope) (string, error) { return "", want }
	_, err := resolveRulesetName("", get)
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

// ---- confirm ---------------------------------------------------------------

func TestConfirmAcceptsY(t *testing.T) {
	var out bytes.Buffer
	ok, err := confirm(strings.NewReader("y\n"), &out, "Proceed?")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("expected yes")
	}
	if !strings.Contains(out.String(), "Proceed?") {
		t.Errorf("prompt not written: %q", out.String())
	}
	if !strings.Contains(out.String(), "[y/N]:") {
		t.Errorf("default-hint not written: %q", out.String())
	}
}

func TestConfirmAcceptsYes(t *testing.T) {
	ok, err := confirm(strings.NewReader("yes\n"), io.Discard, "")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("expected yes")
	}
}

func TestConfirmCaseInsensitive(t *testing.T) {
	ok, err := confirm(strings.NewReader("Y\n"), io.Discard, "")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("expected yes for uppercase Y")
	}
}

func TestConfirmRejectsN(t *testing.T) {
	ok, err := confirm(strings.NewReader("n\n"), io.Discard, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("expected no")
	}
}

func TestConfirmRejectsEmpty(t *testing.T) {
	ok, err := confirm(strings.NewReader("\n"), io.Discard, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("empty input is the default (no)")
	}
}

func TestConfirmRejectsEOF(t *testing.T) {
	ok, err := confirm(strings.NewReader(""), io.Discard, "")
	if err != nil {
		t.Fatalf("EOF should not be an error, got: %v", err)
	}
	if ok {
		t.Error("EOF is the default (no)")
	}
}

func TestConfirmRejectsOtherInputs(t *testing.T) {
	for _, in := range []string{"maybe\n", "1\n", "nope\n"} {
		ok, err := confirm(strings.NewReader(in), io.Discard, "")
		if err != nil {
			t.Errorf("%q: %v", in, err)
		}
		if ok {
			t.Errorf("%q should be rejected", in)
		}
	}
}

// ---- cmdConfig -------------------------------------------------------------

func TestCmdConfigGetPrintsValue(t *testing.T) {
	e, stdout, _ := newTestEnv("", nil)
	e.gitGet = func(key string, scope gitConfigScope) (string, error) {
		if key != gitConfigKey {
			t.Errorf("key = %q", key)
		}
		if scope != scopeLocal {
			t.Errorf("scope = %q, want local (no --global flag)", scope)
		}
		return "got-it", nil
	}
	if err := cmdConfig(e, []string{"get"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(stdout.String()) != "got-it" {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestCmdConfigGetEmptyPrintsNothing(t *testing.T) {
	e, stdout, _ := newTestEnv("", nil)
	e.gitGet = func(string, gitConfigScope) (string, error) { return "", nil }
	if err := cmdConfig(e, []string{"get"}); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

func TestCmdConfigGetGlobal(t *testing.T) {
	var seenScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitGet = func(_ string, scope gitConfigScope) (string, error) {
		seenScope = scope
		return "", nil
	}
	if err := cmdConfig(e, []string{"get", "--global"}); err != nil {
		t.Fatal(err)
	}
	if seenScope != scopeGlobal {
		t.Errorf("scope = %q, want global", seenScope)
	}
}

func TestCmdConfigGetShortGlobal(t *testing.T) {
	var seenScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitGet = func(_ string, scope gitConfigScope) (string, error) {
		seenScope = scope
		return "", nil
	}
	if err := cmdConfig(e, []string{"get", "-g"}); err != nil {
		t.Fatal(err)
	}
	if seenScope != scopeGlobal {
		t.Errorf("scope = %q, want global", seenScope)
	}
}

func TestCmdConfigSet(t *testing.T) {
	var gotKey, gotVal string
	var gotScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitSet = func(key, val string, scope gitConfigScope) error {
		gotKey, gotVal, gotScope = key, val, scope
		return nil
	}
	if err := cmdConfig(e, []string{"set", "my-ruleset"}); err != nil {
		t.Fatal(err)
	}
	if gotKey != gitConfigKey || gotVal != "my-ruleset" || gotScope != scopeLocal {
		t.Errorf("key=%q val=%q scope=%q", gotKey, gotVal, gotScope)
	}
}

func TestCmdConfigSetGlobal(t *testing.T) {
	var gotScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitSet = func(_, _ string, scope gitConfigScope) error {
		gotScope = scope
		return nil
	}
	if err := cmdConfig(e, []string{"set", "--global", "name"}); err != nil {
		t.Fatal(err)
	}
	if gotScope != scopeGlobal {
		t.Errorf("scope = %q", gotScope)
	}
}

func TestCmdConfigSetRequiresValue(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdConfig(e, []string{"set"})
	if err == nil || !strings.Contains(err.Error(), "expected exactly one VALUE") {
		t.Errorf("err = %v", err)
	}
}

func TestCmdConfigSetRejectsMultipleValues(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdConfig(e, []string{"set", "a", "b"})
	if err == nil {
		t.Error("expected error for two values")
	}
}

func TestCmdConfigUnset(t *testing.T) {
	called := false
	var gotScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitUnset = func(key string, scope gitConfigScope) error {
		called = true
		gotScope = scope
		if key != gitConfigKey {
			t.Errorf("key = %q", key)
		}
		return nil
	}
	if err := cmdConfig(e, []string{"unset"}); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("gitUnset not invoked")
	}
	if gotScope != scopeLocal {
		t.Errorf("scope = %q, want local", gotScope)
	}
}

func TestCmdConfigUnsetGlobal(t *testing.T) {
	var gotScope gitConfigScope
	e, _, _ := newTestEnv("", nil)
	e.gitUnset = func(_ string, scope gitConfigScope) error {
		gotScope = scope
		return nil
	}
	if err := cmdConfig(e, []string{"unset", "--global"}); err != nil {
		t.Fatal(err)
	}
	if gotScope != scopeGlobal {
		t.Errorf("scope = %q", gotScope)
	}
}

func TestCmdConfigNoAction(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdConfig(e, nil)
	if err == nil || !strings.Contains(err.Error(), "get, set, unset") {
		t.Errorf("err = %v", err)
	}
}

func TestCmdConfigUnknownAction(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdConfig(e, []string{"wat"})
	if err == nil || !strings.Contains(err.Error(), "unknown action") {
		t.Errorf("err = %v", err)
	}
}

func TestCmdConfigPropagatesSetError(t *testing.T) {
	want := errors.New("boom")
	e, _, _ := newTestEnv("", nil)
	e.gitSet = func(string, string, gitConfigScope) error { return want }
	err := cmdConfig(e, []string{"set", "x"})
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

// ---- freezeBranch ---------------------------------------------------------

// rulesetInRepo seeds the fake client with a ruleset discoverable by listRulesets
// and getRuleset at the right paths.
func rulesetInRepo(fake *fakeRESTClient, id int64, name string, include []string) *ruleset {
	rs := &ruleset{
		ID:           id,
		Name:         name,
		Target:       "branch",
		Enforcement:  "active",
		Conditions:   conditions{RefName: refName{Include: append([]string(nil), include...), Exclude: []string{}}},
		Rules:        json.RawMessage(`[]`),
		BypassActors: json.RawMessage(`[]`),
	}
	if fake.getResponses == nil {
		fake.getResponses = map[string]any{}
	}
	fake.getResponses["repos/o/r/rulesets?per_page=100"] = []rulesetSummary{{ID: id, Name: name}}
	fake.getResponses["repos/o/r/rulesets/"+itoa(id)] = rs
	return rs
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func putBody(t *testing.T, fake *fakeRESTClient) map[string]any {
	t.Helper()
	puts := fake.callsByMethod("PUT")
	if len(puts) != 1 {
		t.Fatalf("expected 1 PUT, got %d", len(puts))
	}
	var body map[string]any
	if err := json.Unmarshal(puts[0].body, &body); err != nil {
		t.Fatalf("put body: %v", err)
	}
	return body
}

func includesFromPutBody(t *testing.T, body map[string]any) []string {
	t.Helper()
	raw := body["conditions"].(map[string]any)["ref_name"].(map[string]any)["include"].([]any)
	got := make([]string, len(raw))
	for i, r := range raw {
		got[i] = r.(string)
	}
	return got
}

func TestFreezeBranchAddsRef(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	body := putBody(t, fake)
	got := includesFromPutBody(t, body)
	if len(got) != 1 || got[0] != "refs/heads/main" {
		t.Errorf("include = %v, want [refs/heads/main]", got)
	}
	if !strings.Contains(stdout.String(), `froze branch "main"`) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestFreezeBranchPreservesExistingIncludes(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", []string{"refs/heads/other"})
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	got := includesFromPutBody(t, putBody(t, fake))
	if len(got) != 2 || got[0] != "refs/heads/other" || got[1] != "refs/heads/main" {
		t.Errorf("include = %v", got)
	}
}

func TestFreezeBranchAlreadyFrozenSkipsPut(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", []string{"refs/heads/main"})
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	if puts := fake.callsByMethod("PUT"); len(puts) != 0 {
		t.Errorf("expected no PUT, got %+v", puts)
	}
	if !strings.Contains(stdout.String(), "already frozen") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestFreezeBranchMissingRulesetUserAccepts(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
		postResponses: map[string]any{
			"repos/o/r/rulesets": map[string]any{"id": 777, "name": "code-freeze"},
		},
	}
	// After creation, the subsequent getRuleset needs a response.
	fake.getResponses["repos/o/r/rulesets/777"] = &ruleset{
		ID:           777,
		Name:         "code-freeze",
		Target:       "branch",
		Enforcement:  "active",
		Conditions:   conditions{RefName: refName{Include: []string{}, Exclude: []string{}}},
		Rules:        json.RawMessage(`[]`),
		BypassActors: json.RawMessage(`[]`),
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, stderr := newTestEnv("y\n", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	if posts := fake.callsByMethod("POST"); len(posts) != 1 {
		t.Fatalf("expected 1 POST (create), got %d", len(posts))
	}
	if puts := fake.callsByMethod("PUT"); len(puts) != 1 {
		t.Fatalf("expected 1 PUT (update), got %d", len(puts))
	}
	if !strings.Contains(stderr.String(), "not found") {
		t.Errorf("stderr missing 'not found': %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "froze branch") {
		t.Errorf("stdout missing 'froze branch': %q", stdout.String())
	}
}

func TestFreezeBranchMissingRulesetUserDeclines(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("n\n", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	if posts := fake.callsByMethod("POST"); len(posts) != 0 {
		t.Errorf("expected no POST when user declines, got %+v", posts)
	}
	if puts := fake.callsByMethod("PUT"); len(puts) != 0 {
		t.Errorf("expected no PUT when user declines, got %+v", puts)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

func TestFreezeBranchMissingRulesetListsExisting(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{
				{ID: 1, Name: "alt-one"},
				{ID: 2, Name: "alt-two"},
			},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, stderr := newTestEnv("n\n", rc)

	if err := freezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	msg := stderr.String()
	if !strings.Contains(msg, "alt-one") || !strings.Contains(msg, "alt-two") {
		t.Errorf("stderr should list existing rulesets, got %q", msg)
	}
	if !strings.Contains(msg, "--ruleset NAME") {
		t.Errorf("stderr should suggest --ruleset, got %q", msg)
	}
}

func TestFreezeBranchPropagatesListError(t *testing.T) {
	fake := &fakeRESTClient{
		getErrs: map[string]error{"repos/o/r/rulesets?per_page=100": errors.New("boom")},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)
	err := freezeBranch(e, "code-freeze", "main")
	if err == nil || !strings.Contains(err.Error(), "list rulesets") {
		t.Errorf("err = %v", err)
	}
}

func TestFreezeBranchPropagatesNewClientError(t *testing.T) {
	want := errors.New("auth")
	e, _, _ := newTestEnv("", nil)
	e.newClient = func(string) (*repoClient, error) { return nil, want }
	if err := freezeBranch(e, "code-freeze", "main"); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestFreezeBranchPropagatesGetRulesetError(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{{ID: 10, Name: "code-freeze"}},
		},
		getErrs: map[string]error{
			"repos/o/r/rulesets/10": errors.New("boom"),
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)

	err := freezeBranch(e, "code-freeze", "main")
	if err == nil || !strings.Contains(err.Error(), "get ruleset") {
		t.Errorf("err = %v", err)
	}
}

func TestFreezeBranchPropagatesUpdateError(t *testing.T) {
	fake := &fakeRESTClient{
		putErrs: map[string]error{"repos/o/r/rulesets/10": errors.New("boom")},
	}
	rulesetInRepo(fake, 10, "code-freeze", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)

	err := freezeBranch(e, "code-freeze", "main")
	if err == nil || !strings.Contains(err.Error(), "update ruleset") {
		t.Errorf("err = %v", err)
	}
}

// ---- unfreezeBranch --------------------------------------------------------

func TestUnfreezeBranchRemovesRef(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", []string{"refs/heads/main", "refs/heads/other"})
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := unfreezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	got := includesFromPutBody(t, putBody(t, fake))
	if len(got) != 1 || got[0] != "refs/heads/other" {
		t.Errorf("include = %v, want [refs/heads/other]", got)
	}
	if !strings.Contains(stdout.String(), "unfroze branch") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestUnfreezeBranchNotFrozenSkipsPut(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", []string{"refs/heads/other"})
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := unfreezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	if puts := fake.callsByMethod("PUT"); len(puts) != 0 {
		t.Errorf("expected no PUT, got %+v", puts)
	}
	if !strings.Contains(stdout.String(), "not frozen") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestUnfreezeBranchMissingRuleset(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := unfreezeBranch(e, "code-freeze", "main"); err != nil {
		t.Fatal(err)
	}
	if puts := fake.callsByMethod("PUT"); len(puts) != 0 {
		t.Errorf("expected no PUT, got %+v", puts)
	}
	if !strings.Contains(stdout.String(), "does not exist") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestUnfreezeBranchPropagatesGetRulesetError(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{{ID: 10, Name: "code-freeze"}},
		},
		getErrs: map[string]error{"repos/o/r/rulesets/10": errors.New("boom")},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)
	if err := unfreezeBranch(e, "code-freeze", "main"); err == nil {
		t.Error("expected error")
	}
}

func TestUnfreezeBranchPropagatesNewClientError(t *testing.T) {
	want := errors.New("auth")
	e, _, _ := newTestEnv("", nil)
	e.newClient = func(string) (*repoClient, error) { return nil, want }
	if err := unfreezeBranch(e, "code-freeze", "main"); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

// ---- showStatus ------------------------------------------------------------

func TestShowStatusListsRefs(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", []string{"refs/heads/main", "refs/heads/release/1"})
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := showStatus(e, "code-freeze"); err != nil {
		t.Fatal(err)
	}
	out := stdout.String()
	if !strings.Contains(out, "code-freeze") {
		t.Errorf("stdout missing ruleset name: %q", out)
	}
	if !strings.Contains(out, "    - main") {
		t.Errorf("stdout missing main: %q", out)
	}
	if !strings.Contains(out, "    - release/1") {
		t.Errorf("stdout missing release/1: %q", out)
	}
	// refs/heads/ prefix should be stripped for display.
	if strings.Contains(out, "refs/heads/main") {
		t.Errorf("stdout should strip refs/heads/: %q", out)
	}
}

func TestShowStatusEmptyRuleset(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 10, "code-freeze", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := showStatus(e, "code-freeze"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "no branches are frozen") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestShowStatusMissingRuleset(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := showStatus(e, "code-freeze"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "does not exist") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestShowStatusPropagatesNewClientError(t *testing.T) {
	want := errors.New("auth")
	e, _, _ := newTestEnv("", nil)
	e.newClient = func(string) (*repoClient, error) { return nil, want }
	if err := showStatus(e, "code-freeze"); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestShowStatusPropagatesGetRulesetError(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{{ID: 10, Name: "code-freeze"}},
		},
		getErrs: map[string]error{"repos/o/r/rulesets/10": errors.New("boom")},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)
	if err := showStatus(e, "code-freeze"); err == nil {
		t.Error("expected error")
	}
}

// ---- offerCreateRuleset ----------------------------------------------------

func TestOfferCreateRulesetDeclineReturnsNil(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, stderr := newTestEnv("n\n", rc)

	created, err := offerCreateRuleset(e, rc, "code-freeze")
	if err != nil {
		t.Fatal(err)
	}
	if created != nil {
		t.Errorf("expected nil, got %+v", created)
	}
	if !strings.Contains(stderr.String(), "(this repository has no rulesets)") {
		t.Errorf("stderr missing empty-hint: %q", stderr.String())
	}
}

func TestOfferCreateRulesetAcceptCreates(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
		postResponses: map[string]any{
			"repos/o/r/rulesets": map[string]any{"id": 55, "name": "code-freeze"},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("y\n", rc)

	created, err := offerCreateRuleset(e, rc, "code-freeze")
	if err != nil {
		t.Fatal(err)
	}
	if created == nil || created.ID != 55 || created.Name != "code-freeze" {
		t.Errorf("got %+v", created)
	}
}

func TestOfferCreateRulesetCreateError(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
		},
		postErrs: map[string]error{"repos/o/r/rulesets": errors.New("boom")},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("y\n", rc)

	_, err := offerCreateRuleset(e, rc, "code-freeze")
	if err == nil || !strings.Contains(err.Error(), "create ruleset") {
		t.Errorf("err = %v", err)
	}
}

func TestOfferCreateRulesetPropagatesListError(t *testing.T) {
	fake := &fakeRESTClient{
		getErrs: map[string]error{"repos/o/r/rulesets?per_page=100": errors.New("boom")},
	}
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("n\n", rc)

	_, err := offerCreateRuleset(e, rc, "code-freeze")
	if err == nil || !strings.Contains(err.Error(), "list rulesets") {
		t.Errorf("err = %v", err)
	}
}

// ---- cmdEnable wiring ------------------------------------------------------

func TestCmdEnableWiresFlagAndBranchArg(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "alt", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)
	// If cmdEnable calls curBranch when BRANCH arg is given, fail.
	e.curBranch = func() (string, error) {
		t.Error("curBranch must not be called when BRANCH arg provided")
		return "", nil
	}

	if err := cmdEnable(e, []string{"--ruleset", "alt", "feat/x"}); err != nil {
		t.Fatal(err)
	}
	got := includesFromPutBody(t, putBody(t, fake))
	if len(got) != 1 || got[0] != "refs/heads/feat/x" {
		t.Errorf("include = %v", got)
	}
}

func TestCmdEnableUsesCurrentBranchWhenOmitted(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "code-freeze", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, _, stderr := newTestEnv("y\n", rc)
	e.curBranch = func() (string, error) { return "from-git", nil }

	if err := cmdEnable(e, nil); err != nil {
		t.Fatal(err)
	}
	got := includesFromPutBody(t, putBody(t, fake))
	if len(got) != 1 || got[0] != "refs/heads/from-git" {
		t.Errorf("include = %v", got)
	}
	if !strings.Contains(stderr.String(), `Freeze current branch "from-git"?`) {
		t.Errorf("expected confirmation prompt, stderr = %q", stderr.String())
	}
}

func TestCmdEnableDefaultBranchDeclinedDoesNothing(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "code-freeze", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, _, stderr := newTestEnv("n\n", rc)
	e.curBranch = func() (string, error) { return "from-git", nil }
	e.newClient = func(string) (*repoClient, error) {
		t.Error("newClient must not be called after the user declines")
		return rc, nil
	}

	if err := cmdEnable(e, nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("expected no API calls, got %+v", fake.calls)
	}
	if !strings.Contains(stderr.String(), "aborted") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestCmdDisableDefaultBranchAsksForConfirmation(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "code-freeze", []string{"refs/heads/from-git"})
	rc := newRepoClientWith(fake, "o", "r")
	e, _, stderr := newTestEnv("y\n", rc)
	e.curBranch = func() (string, error) { return "from-git", nil }

	if err := cmdDisable(e, nil); err != nil {
		t.Fatal(err)
	}
	if got := includesFromPutBody(t, putBody(t, fake)); len(got) != 0 {
		t.Errorf("include = %v", got)
	}
	if !strings.Contains(stderr.String(), `Unfreeze current branch "from-git"?`) {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestCmdEnableDefaultBranchPropagatesGitError(t *testing.T) {
	want := errors.New("detached")
	e, _, _ := newTestEnv("y\n", nil)
	e.curBranch = func() (string, error) { return "", want }
	if err := cmdEnable(e, nil); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestRepoFlagPassedToNewClient(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(env) error
	}{
		{"enable long", func(e env) error { return cmdEnable(e, []string{"--repo", "acme/widgets", "main"}) }},
		{"enable short", func(e env) error { return cmdEnable(e, []string{"-R", "acme/widgets", "main"}) }},
		{"disable", func(e env) error { return cmdDisable(e, []string{"-R", "acme/widgets", "main"}) }},
		{"status", func(e env) error { return cmdStatus(e, []string{"-R", "acme/widgets"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeRESTClient{}
			rulesetInRepo(fake, 7, "code-freeze", nil)
			rc := newRepoClientWith(fake, "o", "r")
			e, _, _ := newTestEnv("", rc)
			var gotRepo string
			e.newClient = func(repo string) (*repoClient, error) {
				gotRepo = repo
				return rc, nil
			}
			if err := tc.run(e); err != nil {
				t.Fatal(err)
			}
			if gotRepo != "acme/widgets" {
				t.Errorf("newClient repo = %q, want acme/widgets", gotRepo)
			}
		})
	}
}

func TestDefaultBranchPromptMentionsRepo(t *testing.T) {
	e, _, stderr := newTestEnv("n\n", nil)
	e.repo = "acme/widgets"
	if _, ok, err := resolveBranchConfirmed(e, "", "Freeze"); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !strings.Contains(stderr.String(), "in acme/widgets?") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestConfirmSharedBufferedReaderAcrossPrompts(t *testing.T) {
	in := bufio.NewReader(strings.NewReader("y\nn\n"))
	first, _ := confirm(in, io.Discard, "")
	second, _ := confirm(in, io.Discard, "")
	if !first || second {
		t.Errorf("first=%v second=%v, want true,false", first, second)
	}
}

func TestCmdEnableUsesShortRulesetFlag(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "alt", nil)
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)

	if err := cmdEnable(e, []string{"-r", "alt", "main"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.callsByMethod("PUT")) != 1 {
		t.Error("expected PUT with short -r flag resolved to 'alt'")
	}
}

// ---- cmdDisable + cmdStatus wiring ----------------------------------------

func TestCmdDisableUsesFlagAndArg(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "alt", []string{"refs/heads/main"})
	rc := newRepoClientWith(fake, "o", "r")
	e, _, _ := newTestEnv("", rc)

	if err := cmdDisable(e, []string{"--ruleset", "alt", "main"}); err != nil {
		t.Fatal(err)
	}
	got := includesFromPutBody(t, putBody(t, fake))
	if len(got) != 0 {
		t.Errorf("include = %v, want empty", got)
	}
}

func TestCmdEnableFlagParseError(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdEnable(e, []string{"--nonexistent"})
	if err == nil {
		t.Error("expected flag parse error")
	}
}

func TestCmdDisableFlagParseError(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdDisable(e, []string{"--nonexistent"})
	if err == nil {
		t.Error("expected flag parse error")
	}
}

func TestCmdStatusFlagParseError(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdStatus(e, []string{"--nonexistent"})
	if err == nil {
		t.Error("expected flag parse error")
	}
}

func TestCmdConfigFlagParseError(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	err := cmdConfig(e, []string{"get", "--nonexistent"})
	if err == nil {
		t.Error("expected flag parse error")
	}
}

func TestCmdStatusPrintsFromResolvedName(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "alt", []string{"refs/heads/main"})
	rc := newRepoClientWith(fake, "o", "r")
	e, stdout, _ := newTestEnv("", rc)

	if err := cmdStatus(e, []string{"-r", "alt"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"alt"`) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

// ---- --json output ---------------------------------------------------------

func decodeJSON[T any](t *testing.T, buf *bytes.Buffer) T {
	t.Helper()
	var v T
	dec := json.NewDecoder(buf)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode %q: %v", buf.String(), err)
	}
	return v
}

func TestCmdStatusJSON(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "code-freeze", []string{"refs/heads/main", "refs/heads/release/1"})
	e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

	if err := cmdStatus(e, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[statusResult](t, stdout)
	if got.Repository != "o/r" || got.Ruleset != "code-freeze" || !got.RulesetExists ||
		got.ID != 7 || got.Enforcement != "active" ||
		len(got.FrozenBranches) != 2 || got.FrozenBranches[0] != "main" || got.FrozenBranches[1] != "release/1" {
		t.Errorf("got %+v", got)
	}
}

func TestCmdStatusJSONEmptyListIsArray(t *testing.T) {
	fake := &fakeRESTClient{}
	rulesetInRepo(fake, 7, "code-freeze", nil)
	e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

	if err := cmdStatus(e, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"frozen_branches": []`) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestCmdStatusJSONMissingRuleset(t *testing.T) {
	fake := &fakeRESTClient{getResponses: map[string]any{
		"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
	}}
	e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

	if err := cmdStatus(e, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[statusResult](t, stdout)
	if got.RulesetExists || got.Ruleset != "code-freeze" || got.FrozenBranches == nil {
		t.Errorf("got %+v", got)
	}
}

func TestCmdEnableJSON(t *testing.T) {
	for _, tc := range []struct {
		name        string
		include     []string
		wantChanged bool
	}{
		{"freezes", nil, true},
		{"already frozen", []string{"refs/heads/main"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeRESTClient{}
			rulesetInRepo(fake, 7, "code-freeze", tc.include)
			e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

			if err := cmdEnable(e, []string{"--json", "main"}); err != nil {
				t.Fatal(err)
			}
			got := decodeJSON[branchResult](t, stdout)
			want := branchResult{Repository: "o/r", Ruleset: "code-freeze", RulesetExists: true,
				Branch: "main", Frozen: true, Changed: tc.wantChanged}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCmdEnableJSONCreatesRuleset(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
			"repos/o/r/rulesets/42":           &ruleset{ID: 42, Name: "code-freeze", Rules: json.RawMessage(`[]`), BypassActors: json.RawMessage(`[]`)},
		},
		postResponses: map[string]any{"repos/o/r/rulesets": rulesetSummary{ID: 42, Name: "code-freeze"}},
	}
	e, stdout, _ := newTestEnv("y\n", newRepoClientWith(fake, "o", "r"))

	if err := cmdEnable(e, []string{"--json", "main"}); err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[branchResult](t, stdout)
	if !got.RulesetCreated || !got.RulesetExists || !got.Frozen || !got.Changed {
		t.Errorf("got %+v", got)
	}
}

func TestCmdEnableJSONDeclinedCreate(t *testing.T) {
	fake := &fakeRESTClient{getResponses: map[string]any{
		"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
	}}
	e, stdout, _ := newTestEnv("n\n", newRepoClientWith(fake, "o", "r"))

	if err := cmdEnable(e, []string{"--json", "main"}); err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[branchResult](t, stdout)
	if got.RulesetExists || got.Frozen || got.Changed {
		t.Errorf("got %+v", got)
	}
}

func TestCmdDisableJSON(t *testing.T) {
	for _, tc := range []struct {
		name        string
		include     []string
		wantChanged bool
	}{
		{"unfreezes", []string{"refs/heads/main"}, true},
		{"not frozen", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeRESTClient{}
			rulesetInRepo(fake, 7, "code-freeze", tc.include)
			e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

			if err := cmdDisable(e, []string{"--json", "main"}); err != nil {
				t.Fatal(err)
			}
			got := decodeJSON[branchResult](t, stdout)
			want := branchResult{Repository: "o/r", Ruleset: "code-freeze", RulesetExists: true,
				Branch: "main", Changed: tc.wantChanged}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCmdDisableJSONMissingRuleset(t *testing.T) {
	fake := &fakeRESTClient{getResponses: map[string]any{
		"repos/o/r/rulesets?per_page=100": []rulesetSummary{},
	}}
	e, stdout, _ := newTestEnv("", newRepoClientWith(fake, "o", "r"))

	if err := cmdDisable(e, []string{"--json", "main"}); err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[branchResult](t, stdout)
	if got.RulesetExists || got.Changed {
		t.Errorf("got %+v", got)
	}
}

func TestCmdConfigGetJSON(t *testing.T) {
	for _, tc := range []struct {
		name      string
		args      []string
		val       string
		wantScope string
		wantNull  bool
	}{
		{"set local", []string{"get", "--json"}, "x", "local", false},
		{"unset global", []string{"get", "--global", "--json"}, "", "global", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, stdout, _ := newTestEnv("", nil)
			e.gitGet = func(string, gitConfigScope) (string, error) { return tc.val, nil }
			if err := cmdConfig(e, tc.args); err != nil {
				t.Fatal(err)
			}
			if tc.wantNull && !strings.Contains(stdout.String(), `"value": null`) {
				t.Errorf("stdout = %q", stdout.String())
			}
			got := decodeJSON[configResult](t, stdout)
			if got.Key != gitConfigKey || got.Scope != tc.wantScope {
				t.Errorf("got %+v", got)
			}
			if !tc.wantNull && (got.Value == nil || *got.Value != tc.val) {
				t.Errorf("value = %v", got.Value)
			}
		})
	}
}

func TestCmdConfigSetRejectsJSON(t *testing.T) {
	e, _, _ := newTestEnv("", nil)
	if err := cmdConfig(e, []string{"set", "--json", "x"}); err == nil {
		t.Error("expected --json to be rejected for config set")
	}
}
