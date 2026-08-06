# skillc

`skillc` is a compiler for Claude Code skills: you write a skill once as a
template with typed parameters, and instantiate it per project with a small
values file.

It renders `SKILL.md` files from templates, checks that the declared parameters
and their values agree, and detects drift between a template and the instances
generated from it.

## Install

```sh
go install github.com/kpi-studio/skillc/cmd/skillc@latest
```

## Usage

```sh
skillc version
skillc render <template-dir> [--params .claude/skill-params.yaml] [--out .claude/skills/]
skillc check  <template-dir> [--params .claude/skill-params.yaml] [--strict] [--json]
```

`render` reads `<template-dir>/SKILL.md`, resolves its declared parameters from
the project values file (falling back to the defaults in the frontmatter), and
writes `<out>/<template-name>/SKILL.md`.

A template declares its parameters in the frontmatter, alongside the fields
Claude Code already understands:

```yaml
---
name: linear-dev-loop
description: Ship the next ready ticket from {{project}}.
params:
  project:
    type: string          # no default: required at render time
  branch_prefix:
    type: string
    default: "feat/"
  required_checks:
    type: list
    default: [lint, test, build]
---
```

and the project supplies values, keyed by skill name:

```yaml
# .claude/skill-params.yaml
linear-dev-loop:
  project: skillc
  branch_prefix: "agent/"
```

Substitution is `{{param}}` and nothing else — no conditionals, no loops, no
pipelines. A template that branches is two templates. Claude Code's own `$0`
and `$ARGUMENTS` pass through untouched.

`check` validates a template and its values without generating anything — built
for a pre-commit hook or a CI job. It exits `0` when clean, `1` on errors, and
`2` on warnings under `--strict`; `--json` emits the same report for another
tool to consume.

More commands (`diff`) land as the toolchain grows.

## Development

```sh
make test    # go test ./...
make lint    # golangci-lint run
make build   # build ./cmd/skillc
```
