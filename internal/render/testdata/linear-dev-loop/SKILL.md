---
name: linear-dev-loop
description: Ship the next ready ticket from {{project}}.
allowed-tools: [Bash, Read, Edit]

# Template parameters.
params:
  project:
    type: string
  branch_prefix:
    type: string
    default: "feat/"
  required_checks:
    type: list
    default: [lint, test, build]
  auto_merge:
    type: bool
    default: false
  max_attempts:
    type: int
    default: 3

# How chatty to be.
verbosity: quiet
---

# linear-dev-loop

Branch off with the `{{branch_prefix}}` prefix.

Run {{required_checks}} before declaring victory. Auto-merge is
{{auto_merge}}; give up after {{max_attempts}} attempts.

Claude Code's own placeholders pass straight through: $0, $ARGUMENTS.
