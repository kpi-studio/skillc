package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// skillFile is the one file skillc reads from a template directory and the one
// it writes into the output directory.
const skillFile = "SKILL.md"

// defaultTemplatesDir is where skill templates live: under the user's home, not
// in the project. A template is written once and shared by every project on the
// machine — only the instances and the values that produced them are per
// project. It falls back to a project-relative path on the rare system with no
// resolvable home directory.
func defaultTemplatesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".claude", "skill-templates")
	}
	return filepath.Join(home, ".claude", "skill-templates")
}

// resolveTemplate turns a command argument into a template directory and the
// skill name derived from it.
//
// A bare name — `skillc render hello` — is looked up under templatesDir.
// Anything containing a path separator is taken literally, which is the escape
// hatch for a template that lives outside the configured directory:
// `skillc render ./drafts/hello`.
func resolveTemplate(arg, templatesDir string) (dir, name string, err error) {
	bare := !strings.ContainsAny(arg, `/\`) && arg != "." && arg != ".."

	dir = expandHome(arg)
	if bare {
		dir = filepath.Join(expandHome(templatesDir), arg)
	}

	name = filepath.Base(filepath.Clean(dir))
	if name == "." || name == string(filepath.Separator) {
		return "", "", fmt.Errorf("cannot derive a skill name from %q", arg)
	}

	if _, err := os.Stat(filepath.Join(dir, skillFile)); err != nil {
		if bare {
			return "", "", fmt.Errorf("no template %q in %s — pass a path to use one elsewhere, "+
				"or point --templates at another directory", arg, expandHome(templatesDir))
		}
		return "", "", fmt.Errorf("no %s in %s", skillFile, dir)
	}
	return dir, name, nil
}

// expandHome resolves a leading ~ so a quoted path from a script behaves like
// one the shell already expanded.
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, strings.TrimPrefix(path[1:], "/"))
}
