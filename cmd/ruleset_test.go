package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"
)

// ---- shared test helpers ---------------------------------------------------

// fakeRESTClient is a stand-in for *api.RESTClient. It records every call,
// returns canned responses keyed by path, and can inject errors for specific
// paths. See copyJSON for how responses are delivered.
type fakeRESTClient struct {
	getResponses  map[string]any
	getErrs       map[string]error
	postResponses map[string]any
	postErrs      map[string]error
	putErrs       map[string]error
	calls         []fakeCall
}

type fakeCall struct {
	method string
	path   string
	body   []byte
}

func (f *fakeRESTClient) Get(path string, resp any) error {
	f.calls = append(f.calls, fakeCall{method: "GET", path: path})
	if err, ok := f.getErrs[path]; ok {
		return err
	}
	val, ok := f.getResponses[path]
	if !ok {
		return fmt.Errorf("fakeRESTClient: unexpected GET %s", path)
	}
	return copyJSON(val, resp)
}

func (f *fakeRESTClient) Post(path string, body io.Reader, resp any) error {
	var b []byte
	if body != nil {
		b, _ = io.ReadAll(body)
	}
	f.calls = append(f.calls, fakeCall{method: "POST", path: path, body: b})
	if err, ok := f.postErrs[path]; ok {
		return err
	}
	val, ok := f.postResponses[path]
	if !ok {
		return fmt.Errorf("fakeRESTClient: unexpected POST %s", path)
	}
	return copyJSON(val, resp)
}

func (f *fakeRESTClient) Put(path string, body io.Reader, resp any) error {
	var b []byte
	if body != nil {
		b, _ = io.ReadAll(body)
	}
	f.calls = append(f.calls, fakeCall{method: "PUT", path: path, body: b})
	if err, ok := f.putErrs[path]; ok {
		return err
	}
	// updateRuleset passes a *json.RawMessage just to satisfy the signature;
	// populate it with an empty object so decode doesn't choke.
	if rm, ok := resp.(*json.RawMessage); ok && rm != nil {
		*rm = json.RawMessage("{}")
	}
	return nil
}

// copyJSON moves a value into dst via a JSON round-trip. That matches what
// real go-gh does: it JSON-decodes an HTTP response body into the caller's
// destination pointer.
func copyJSON(src, dst any) error {
	buf, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return json.Unmarshal(buf, dst)
}

func (f *fakeRESTClient) callsByMethod(method string) []fakeCall {
	var out []fakeCall
	for _, c := range f.calls {
		if c.method == method {
			out = append(out, c)
		}
	}
	return out
}

// ---- template --------------------------------------------------------------

func TestNewRulesetBodyTopLevel(t *testing.T) {
	body := newRulesetBody("my-ruleset")

	if got := body["name"]; got != "my-ruleset" {
		t.Errorf("name = %v, want my-ruleset", got)
	}
	if got := body["target"]; got != "branch" {
		t.Errorf("target = %v, want branch", got)
	}
	if got := body["enforcement"]; got != "active" {
		t.Errorf("enforcement = %v, want active", got)
	}
}

func TestNewRulesetBodyIncludesAllExpectedRules(t *testing.T) {
	body := newRulesetBody("x")
	rules, ok := body["rules"].([]any)
	if !ok {
		t.Fatalf("rules is not []any, got %T", body["rules"])
	}
	seen := map[string]bool{}
	for _, r := range rules {
		seen[r.(map[string]any)["type"].(string)] = true
	}
	for _, want := range []string{"deletion", "non_fast_forward", "creation", "update", "pull_request"} {
		if !seen[want] {
			t.Errorf("missing rule %q, have %v", want, seen)
		}
	}
}

func TestNewRulesetBodyStartsWithEmptyIncludes(t *testing.T) {
	body := newRulesetBody("x")
	cond := body["conditions"].(map[string]any)
	rn := cond["ref_name"].(map[string]any)
	inc := rn["include"].([]any)
	if len(inc) != 0 {
		t.Errorf("include should start empty, got %v", inc)
	}
	exc := rn["exclude"].([]any)
	if len(exc) != 0 {
		t.Errorf("exclude should start empty, got %v", exc)
	}
}

func TestNewRulesetBodyPullRequestParameters(t *testing.T) {
	body := newRulesetBody("x")
	var pr map[string]any
	for _, r := range body["rules"].([]any) {
		rm := r.(map[string]any)
		if rm["type"] == "pull_request" {
			pr = rm
			break
		}
	}
	if pr == nil {
		t.Fatal("pull_request rule missing")
	}
	params := pr["parameters"].(map[string]any)
	if v := params["required_approving_review_count"].(float64); v != 0 {
		t.Errorf("required_approving_review_count = %v", v)
	}
	for _, key := range []string{
		"dismiss_stale_reviews_on_push",
		"require_code_owner_review",
		"require_last_push_approval",
		"require_last_push_approval",
		"required_review_thread_resolution",
	} {
		if params[key] == nil {
			t.Errorf("parameter %q missing", key)
		}
	}
	methods := params["allowed_merge_methods"].([]any)
	want := []string{"merge", "squash", "rebase"}
	if len(methods) != len(want) {
		t.Fatalf("allowed_merge_methods len = %d, want %d", len(methods), len(want))
	}
	for i, m := range methods {
		if m.(string) != want[i] {
			t.Errorf("allowed_merge_methods[%d] = %q, want %q", i, m, want[i])
		}
	}
}

func TestNewRulesetBodyIsIndependentAcrossCalls(t *testing.T) {
	a := newRulesetBody("a")
	b := newRulesetBody("b")

	// Mutating a must not leak into b.
	rulesA := a["rules"].([]any)
	a["rules"] = append(rulesA, map[string]any{"type": "injected"})
	a["name"] = "mutated"

	if b["name"] != "b" {
		t.Errorf("b.name leaked: %v", b["name"])
	}
	if n := len(b["rules"].([]any)); n != len(rulesA) {
		t.Errorf("b.rules len = %d, want %d", n, len(rulesA))
	}
}

func TestNewRulesetBodyMarshalsCleanly(t *testing.T) {
	body := newRulesetBody("x")
	buf, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back map[string]any
	if err := json.Unmarshal(buf, &back); err != nil {
		t.Fatalf("round-trip unmarshal: %v", err)
	}
	if back["name"] != "x" {
		t.Errorf("round-trip name = %v", back["name"])
	}
}

// ---- path helpers ----------------------------------------------------------

func TestRepoClientPaths(t *testing.T) {
	rc := newRepoClientWith(nil, "owner", "repo")
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"nwo", rc.nwo(), "owner/repo"},
		{"rulesetsPath", rc.rulesetsPath(), "repos/owner/repo/rulesets?per_page=100"},
		{"createPath", rc.createPath(), "repos/owner/repo/rulesets"},
		{"rulesetPath", rc.rulesetPath(42), "repos/owner/repo/rulesets/42"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestBranchRef(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"main", "refs/heads/main"},
		{"feat/foo", "refs/heads/feat/foo"},
		{"release/2026.04", "refs/heads/release/2026.04"},
	}
	for _, tc := range cases {
		if got := branchRef(tc.in); got != tc.want {
			t.Errorf("branchRef(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// ---- slice helpers ---------------------------------------------------------

func TestSliceIndex(t *testing.T) {
	cases := []struct {
		name string
		s    []string
		v    string
		want int
	}{
		{"nil", nil, "x", -1},
		{"empty", []string{}, "x", -1},
		{"miss", []string{"a", "b"}, "x", -1},
		{"first", []string{"a", "b", "c"}, "a", 0},
		{"middle", []string{"a", "b", "c"}, "b", 1},
		{"last", []string{"a", "b", "c"}, "c", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sliceIndex(tc.s, tc.v); got != tc.want {
				t.Errorf("sliceIndex = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSliceContains(t *testing.T) {
	if !sliceContains([]string{"a", "b"}, "a") {
		t.Error("expected true")
	}
	if sliceContains([]string{"a", "b"}, "z") {
		t.Error("expected false")
	}
	if sliceContains(nil, "x") {
		t.Error("nil slice should not contain")
	}
}

// ---- repoClient API methods ------------------------------------------------

func TestListRulesets(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{
				{ID: 1, Name: "one"},
				{ID: 2, Name: "two"},
			},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")

	got, err := rc.listRulesets()
	if err != nil {
		t.Fatalf("listRulesets: %v", err)
	}
	if len(got) != 2 || got[0].Name != "one" || got[1].Name != "two" {
		t.Errorf("got %+v", got)
	}
}

func TestListRulesetsPropagatesError(t *testing.T) {
	want := errors.New("boom")
	fake := &fakeRESTClient{
		getErrs: map[string]error{"repos/o/r/rulesets?per_page=100": want},
	}
	rc := newRepoClientWith(fake, "o", "r")
	if _, err := rc.listRulesets(); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestFindRulesetMatch(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{
				{ID: 1, Name: "one"},
				{ID: 2, Name: "two"},
			},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	got, err := rc.findRuleset("two")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestFindRulesetMiss(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets?per_page=100": []rulesetSummary{{ID: 1, Name: "one"}},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	got, err := rc.findRuleset("nope")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Errorf("expected nil for miss, got %+v", got)
	}
}

func TestGetRuleset(t *testing.T) {
	fake := &fakeRESTClient{
		getResponses: map[string]any{
			"repos/o/r/rulesets/7": map[string]any{
				"id":          7,
				"name":        "seven",
				"target":      "branch",
				"enforcement": "active",
				"conditions": map[string]any{
					"ref_name": map[string]any{
						"include": []string{"refs/heads/main"},
						"exclude": []string{},
					},
				},
				"rules":         []any{},
				"bypass_actors": []any{},
			},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	rs, err := rc.getRuleset(7)
	if err != nil {
		t.Fatal(err)
	}
	if rs.ID != 7 || rs.Name != "seven" {
		t.Errorf("got %+v", rs)
	}
	if got := rs.Conditions.RefName.Include; len(got) != 1 || got[0] != "refs/heads/main" {
		t.Errorf("include = %v", got)
	}
}

func TestCreateRulesetPostsAndParsesResponse(t *testing.T) {
	fake := &fakeRESTClient{
		postResponses: map[string]any{
			"repos/o/r/rulesets": map[string]any{"id": 99, "name": "new"},
		},
	}
	rc := newRepoClientWith(fake, "o", "r")
	created, err := rc.createRuleset(newRulesetBody("new"))
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 99 || created.Name != "new" {
		t.Errorf("created = %+v", created)
	}
	posts := fake.callsByMethod("POST")
	if len(posts) != 1 || posts[0].path != "repos/o/r/rulesets" {
		t.Fatalf("unexpected POST calls: %+v", posts)
	}
	var sent map[string]any
	if err := json.Unmarshal(posts[0].body, &sent); err != nil {
		t.Fatalf("post body: %v", err)
	}
	if sent["name"] != "new" {
		t.Errorf("body name = %v", sent["name"])
	}
	if sent["target"] != "branch" || sent["enforcement"] != "active" {
		t.Errorf("body missing baked template fields: %+v", sent)
	}
}

func TestCreateRulesetPropagatesError(t *testing.T) {
	want := errors.New("boom")
	fake := &fakeRESTClient{
		postErrs: map[string]error{"repos/o/r/rulesets": want},
	}
	rc := newRepoClientWith(fake, "o", "r")
	if _, err := rc.createRuleset(newRulesetBody("x")); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestUpdateRulesetSerializesPayload(t *testing.T) {
	fake := &fakeRESTClient{}
	rc := newRepoClientWith(fake, "o", "r")
	rs := &ruleset{
		ID:          42,
		Name:        "x",
		Target:      "branch",
		Enforcement: "active",
		Conditions: conditions{RefName: refName{
			Include: []string{"refs/heads/main", "refs/heads/release/1"},
			Exclude: []string{},
		}},
		Rules:        json.RawMessage(`[{"type":"deletion"}]`),
		BypassActors: json.RawMessage(`[]`),
	}
	if err := rc.updateRuleset(rs); err != nil {
		t.Fatal(err)
	}
	puts := fake.callsByMethod("PUT")
	if len(puts) != 1 || puts[0].path != "repos/o/r/rulesets/42" {
		t.Fatalf("unexpected PUT: %+v", puts)
	}

	var body map[string]any
	if err := json.Unmarshal(puts[0].body, &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["name"] != "x" {
		t.Errorf("name = %v", body["name"])
	}
	cond := body["conditions"].(map[string]any)
	rn := cond["ref_name"].(map[string]any)
	inc := rn["include"].([]any)
	if len(inc) != 2 || inc[0] != "refs/heads/main" || inc[1] != "refs/heads/release/1" {
		t.Errorf("include = %v", inc)
	}
	rules := body["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["type"] != "deletion" {
		t.Errorf("rules round-trip = %v", rules)
	}
}

func TestGetRulesetPropagatesError(t *testing.T) {
	want := errors.New("boom")
	fake := &fakeRESTClient{
		getErrs: map[string]error{"repos/o/r/rulesets/5": want},
	}
	rc := newRepoClientWith(fake, "o", "r")
	if _, err := rc.getRuleset(5); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestFindRulesetPropagatesError(t *testing.T) {
	want := errors.New("boom")
	fake := &fakeRESTClient{
		getErrs: map[string]error{"repos/o/r/rulesets?per_page=100": want},
	}
	rc := newRepoClientWith(fake, "o", "r")
	if _, err := rc.findRuleset("anything"); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestUpdateRulesetPropagatesError(t *testing.T) {
	want := errors.New("boom")
	fake := &fakeRESTClient{
		putErrs: map[string]error{"repos/o/r/rulesets/42": want},
	}
	rc := newRepoClientWith(fake, "o", "r")
	rs := &ruleset{
		ID:           42,
		Conditions:   conditions{RefName: refName{Include: []string{}, Exclude: []string{}}},
		Rules:        json.RawMessage(`[]`),
		BypassActors: json.RawMessage(`[]`),
	}
	if err := rc.updateRuleset(rs); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}
