package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/repository"
)

// rulesetTemplateJSON is the baked-in default body used when creating a new
// ruleset. It mirrors the sample in code-freeze.json but ships inside the
// binary so the tool works without any accompanying files.
const rulesetTemplateJSON = `{
  "target": "branch",
  "enforcement": "active",
  "conditions": {
    "ref_name": {
      "exclude": [],
      "include": []
    }
  },
  "rules": [
    {"type": "deletion"},
    {"type": "non_fast_forward"},
    {"type": "creation"},
    {"type": "update"},
    {
      "type": "pull_request",
      "parameters": {
        "required_approving_review_count": 0,
        "dismiss_stale_reviews_on_push": false,
        "required_reviewers": [],
        "require_code_owner_review": false,
        "require_last_push_approval": false,
        "required_review_thread_resolution": false,
        "allowed_merge_methods": ["merge", "squash", "rebase"]
      }
    }
  ],
  "bypass_actors": []
}`

func newRulesetBody(name string) map[string]any {
	var body map[string]any
	if err := json.Unmarshal([]byte(rulesetTemplateJSON), &body); err != nil {
		// The template is a compile-time constant; a parse failure is a bug.
		panic(fmt.Errorf("invalid baked ruleset template: %w", err))
	}
	body["name"] = name
	return body
}

// restClient is the subset of the go-gh REST client that repoClient uses.
// Abstracting it lets tests supply a fake without talking to GitHub.
// *api.RESTClient satisfies this interface because `any` is an alias for
// `interface{}`.
type restClient interface {
	Get(path string, resp any) error
	Post(path string, body io.Reader, resp any) error
	Put(path string, body io.Reader, resp any) error
}

type rulesetSummary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Target      string `json:"target"`
	Enforcement string `json:"enforcement"`
}

type ruleset struct {
	ID           int64           `json:"id"`
	Name         string          `json:"name"`
	Target       string          `json:"target"`
	Enforcement  string          `json:"enforcement"`
	Conditions   conditions      `json:"conditions"`
	Rules        json.RawMessage `json:"rules"`
	BypassActors json.RawMessage `json:"bypass_actors"`
}

type conditions struct {
	RefName refName `json:"ref_name"`
}

type refName struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type repoClient struct {
	rest  restClient
	owner string
	name  string
}

// newRepoClient builds a client for the given repository ("OWNER/REPO" or
// "HOST/OWNER/REPO"). An empty string means the repository of the current
// directory, as gh itself resolves it.
func newRepoClient(repoArg string) (*repoClient, error) {
	var (
		repo repository.Repository
		err  error
	)
	if repoArg != "" {
		repo, err = repository.Parse(repoArg)
		if err != nil {
			return nil, fmt.Errorf("parse --repo %q: %w", repoArg, err)
		}
	} else {
		repo, err = repository.Current()
		if err != nil {
			return nil, fmt.Errorf("determine current repository (use --repo OWNER/REPO to specify one): %w", err)
		}
	}
	c, err := api.NewRESTClient(api.ClientOptions{Host: repo.Host})
	if err != nil {
		return nil, fmt.Errorf("create REST client: %w", err)
	}
	return newRepoClientWith(c, repo.Owner, repo.Name), nil
}

func newRepoClientWith(rest restClient, owner, name string) *repoClient {
	return &repoClient{rest: rest, owner: owner, name: name}
}

func (r *repoClient) nwo() string {
	return r.owner + "/" + r.name
}

func (r *repoClient) rulesetsPath() string {
	return fmt.Sprintf("repos/%s/%s/rulesets?per_page=100", r.owner, r.name)
}

func (r *repoClient) createPath() string {
	return fmt.Sprintf("repos/%s/%s/rulesets", r.owner, r.name)
}

func (r *repoClient) rulesetPath(id int64) string {
	return fmt.Sprintf("repos/%s/%s/rulesets/%d", r.owner, r.name, id)
}

func (r *repoClient) listRulesets() ([]rulesetSummary, error) {
	var list []rulesetSummary
	if err := r.rest.Get(r.rulesetsPath(), &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *repoClient) findRuleset(name string) (*rulesetSummary, error) {
	rulesets, err := r.listRulesets()
	if err != nil {
		return nil, err
	}
	for i := range rulesets {
		if rulesets[i].Name == name {
			return &rulesets[i], nil
		}
	}
	return nil, nil
}

func (r *repoClient) getRuleset(id int64) (*ruleset, error) {
	var rs ruleset
	if err := r.rest.Get(r.rulesetPath(id), &rs); err != nil {
		return nil, err
	}
	return &rs, nil
}

func (r *repoClient) createRuleset(body map[string]any) (*rulesetSummary, error) {
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var created rulesetSummary
	if err := r.rest.Post(r.createPath(), bytes.NewReader(buf), &created); err != nil {
		return nil, err
	}
	return &created, nil
}

func (r *repoClient) updateRuleset(rs *ruleset) error {
	payload := map[string]any{
		"name":          rs.Name,
		"target":        rs.Target,
		"enforcement":   rs.Enforcement,
		"conditions":    rs.Conditions,
		"rules":         rs.Rules,
		"bypass_actors": rs.BypassActors,
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var discard json.RawMessage
	return r.rest.Put(r.rulesetPath(rs.ID), bytes.NewReader(buf), &discard)
}
