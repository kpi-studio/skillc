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
skillc render <template> [--templates ~/.claude/skill-templates] [--params .claude/skill-params.yaml] [--out .claude/skills/]
skillc check  <template> [--templates ~/.claude/skill-templates] [--params .claude/skill-params.yaml] [--strict] [--json]
skillc diff   [--templates ~/.claude/skill-templates] [--instances .claude/skills] [--show] [--json]
```

Templates live under your home — `~/.claude/skill-templates/<name>/SKILL.md` —
because a template is written once and shared by every project on the machine.
Only the instances and the values that produced them are per project.

So `<template>` is normally just a name:

```sh
skillc render hello        # ~/.claude/skill-templates/hello → .claude/skills/hello/SKILL.md
skillc check hello
```

An argument containing a path separator is taken literally instead, which is how
you reach a template elsewhere or inspect a generated instance:

```sh
skillc render ./drafts/hello
skillc check .claude/skills/hello
```

`--templates` overrides where a bare name is looked up.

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

and each project supplies its own values, keyed by skill name:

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

`diff` is the `terraform plan` of the toolchain: it reads the provenance header
of every generated skill and reports where each one stands.

| state        | meaning                                                             |
| ------------ | ------------------------------------------------------------------- |
| `up-to-date` | re-rendering would change nothing                                   |
| `stale`      | the template moved on after the instance was generated              |
| `dirty`      | the template is unchanged but the generated file was edited by hand |
| `orphan`     | the template it came from no longer exists                          |

It exits `1` on anything stale or dirty, so it can gate CI. `--show` adds a
unified diff of what a re-render would change; `--json` emits the same report
for another tool. Hand-written skills sitting next to generated ones are left
alone.

## Development

```sh
make test    # go test ./...
make lint    # golangci-lint run
make build   # build ./cmd/skillc
```
