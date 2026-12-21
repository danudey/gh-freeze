# gh-freeze

A [GitHub CLI](https://cli.github.com/) extension that toggles a **code freeze**
on a branch by adding or removing it from a GitHub
[repository ruleset](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets).

When a branch is included in the freeze ruleset, GitHub enforces the rules the
ruleset defines — by default, blocking creation, deletion, force-pushes,
pushes, and requiring a pull request for any changes. Removing the branch
from the ruleset lifts the freeze.

## How it works

`gh-freeze` manages the `conditions.ref_name.include` list of a single
ruleset in your repository. Each branch is added as `refs/heads/<branch>`.

- `gh freeze enable` appends the branch to that list.
- `gh freeze disable` removes it.
- `gh freeze status` prints the branches currently in the list.

The ruleset name is resolved in this order:

1. The `--ruleset` / `-r` command-line flag
2. `git config freeze.ruleset` (local config takes precedence over global)
3. The built-in default `code-freeze`

If the named ruleset doesn't exist when you run `enable`, the tool lists
the repository's existing rulesets and offers to create a fresh one from
a baked-in template.

## Installation

Install it through `gh`:

```sh
gh extension install danudey/gh-freeze
```

Upgrade with:

```sh
gh extension upgrade freeze
```

To build from source locally:

```sh
git clone https://github.com/danudey/gh-freeze
cd gh-freeze
go build
gh extension install .
```

## Usage

By default, commands operate on the GitHub repository that the current
directory's `origin` remote points at. Pass `-R` / `--repo OWNER/REPO`
(or `HOST/OWNER/REPO`) to `enable`, `disable`, or `status` to target a
different repository:

```sh
gh freeze status -R acme/widgets
gh freeze enable --repo acme/widgets release/2026.04
```

If you omit `BRANCH`, the currently checked-out branch is used, and you're
asked to confirm first:

```
No branch specified. Freeze current branch "main"? [y/N]:
```

### Freeze a branch

```sh
# Freeze the currently checked-out branch (asks for confirmation)
gh freeze enable

# Freeze a specific branch
gh freeze enable release/2026.04

# Use a ruleset other than the configured default
gh freeze enable --ruleset hotfix-freeze main
```

If the ruleset doesn't exist yet, you'll be shown the existing rulesets
and asked whether to create the named one:

```
ruleset "code-freeze" not found in acme/widgets

Existing rulesets:
  - main-protection
  - nightly-window

To use one of these, rerun with --ruleset NAME,
or set a new default with: gh freeze config set NAME

Create ruleset "code-freeze" with default code-freeze parameters? [y/N]:
```

Answer `y` to create the ruleset from the baked-in template (block
creation, deletion, update, non-fast-forward, and require a pull
request), then add the branch to it.

### Unfreeze a branch

```sh
gh freeze disable                       # current branch (asks for confirmation)
gh freeze disable release/2026.04
gh freeze disable --ruleset hotfix-freeze main
```

Disabling a branch that isn't frozen, or disabling against a ruleset
that doesn't exist, exits cleanly with an informational message.

### Check what's frozen

```sh
gh freeze status
```

```
ruleset "code-freeze" (id=15468435, enforcement=active) in acme/widgets
  frozen refs:
    - main
    - release/2026.04
```

### JSON output

Pass `--json` to `enable`, `disable`, `status`, or `config get` to print a
JSON object on stdout instead of text. Prompts still go to stderr.

```sh
gh freeze status --json
```

```json
{
  "repository": "acme/widgets",
  "ruleset": "code-freeze",
  "ruleset_exists": true,
  "id": 15468435,
  "enforcement": "active",
  "frozen_branches": ["main", "release/2026.04"]
}
```

`enable` and `disable` print:

```json
{
  "repository": "acme/widgets",
  "ruleset": "code-freeze",
  "ruleset_exists": true,
  "ruleset_created": false,
  "branch": "main",
  "frozen": true,
  "changed": true
}
```

`changed` is `false` when the branch was already in the requested state.
`config get --json` prints `{"key", "scope", "value"}`; `value` is `null`
when the key is not set. If you decline the current-branch prompt, nothing
is printed.

### Manage the default ruleset name

The default ruleset name is stored in git config under `freeze.ruleset`.

```sh
# Read the current value (local config, then global)
gh freeze config get

# Set the default for this repository
gh freeze config set hotfix-freeze

# Set the default for every repository on this machine
gh freeze config set --global org-wide-freeze

# Remove the override and fall back to "code-freeze"
gh freeze config unset
gh freeze config unset --global
```

`--global` (or `-g`) applies the change to your user-level git config;
without it, the change is written to the current repository's config.

## Default ruleset template

When `gh-freeze` creates a new ruleset for you, it uses the following rules:

| Rule                     | Effect                                    |
| ------------------------ | ----------------------------------------- |
| `creation`               | Block branch creation                     |
| `deletion`               | Block branch deletion                     |
| `update`                 | Block direct pushes                       |
| `non_fast_forward`       | Block force-pushes                        |
| `pull_request`           | Require a pull request for any change     |

Enforcement is `active` and no bypass actors are configured. Once the
ruleset exists, you can edit it in the GitHub UI to suit your workflow;
`gh-freeze` will only touch `conditions.ref_name.include` from then on.

## Required permissions

The authenticated `gh` user needs permission to read and write rulesets
on the target repository. That typically means admin access, or a
fine-grained token with the "Administration" repository permission set
to read and write.

## License

MIT.
