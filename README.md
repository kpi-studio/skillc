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
```

More commands (`render`, `check`, `diff`) land as the toolchain grows.

## Development

```sh
make test    # go test ./...
make lint    # golangci-lint run
make build   # build ./cmd/skillc
```
