package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templatesRoot writes one template into a fresh directory and returns it.
func templatesRoot(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(checkableTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestResolveTemplateByBareName(t *testing.T) {
	root := templatesRoot(t, "greet")

	dir, name, err := resolveTemplate("greet", root)
	if err != nil {
		t.Fatalf("resolveTemplate() error = %v", err)
	}
	if want := filepath.Join(root, "greet"); dir != want {
		t.Errorf("dir = %q, want %q", dir, want)
	}
	if name != "greet" {
		t.Errorf("name = %q, want %q", name, "greet")
	}
}

func TestResolveTemplateByPathIgnoresTheTemplatesDir(t *testing.T) {
	root := templatesRoot(t, "greet")
	elsewhere := templatesRoot(t, "greet")

	dir, name, err := resolveTemplate(filepath.Join(elsewhere, "greet"), root)
	if err != nil {
		t.Fatalf("resolveTemplate() error = %v", err)
	}
	if want := filepath.Join(elsewhere, "greet"); dir != want {
		t.Errorf("dir = %q, want the path as given (%q)", dir, want)
	}
	if name != "greet" {
		t.Errorf("name = %q, want %q", name, "greet")
	}
}

func TestResolveTemplateErrors(t *testing.T) {
	root := templatesRoot(t, "greet")

	t.Run("bare name that does not exist", func(t *testing.T) {
		_, _, err := resolveTemplate("absent", root)
		if err == nil {
			t.Fatal("resolveTemplate() succeeded on a name with no template")
		}
		for _, want := range []string{`no template "absent"`, root, "--templates"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want it to mention %q", err, want)
			}
		}
	})

	t.Run("path with no SKILL.md", func(t *testing.T) {
		empty := t.TempDir()
		_, _, err := resolveTemplate(filepath.Join(empty, "nothing"), root)
		if err == nil {
			t.Fatal("resolveTemplate() succeeded on a path with no SKILL.md")
		}
		if !strings.Contains(err.Error(), "no SKILL.md in") {
			t.Errorf("error = %q, want it to say the file is missing", err)
		}
	})
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory on this system")
	}

	tests := map[string]string{
		"~":            home,
		"~/templates":  filepath.Join(home, "templates"),
		"/absolute":    "/absolute",
		"relative/dir": "relative/dir",
		"~notmine":     "~notmine", // another user's home is not ours to guess
	}
	for in, want := range tests {
		if got := expandHome(in); got != want {
			t.Errorf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultTemplatesDirIsUnderHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory on this system")
	}
	if want := filepath.Join(home, ".claude", "skill-templates"); defaultTemplatesDir() != want {
		t.Fatalf("defaultTemplatesDir() = %q, want %q", defaultTemplatesDir(), want)
	}
}

func TestRenderAndCheckAcceptABareName(t *testing.T) {
	templates := templatesRoot(t, "greet")
	outDir := filepath.Join(t.TempDir(), "skills")

	stdout, err := runRender(t, "greet", "--templates", templates, "--out", outDir)
	if err != nil {
		t.Fatalf("render by bare name failed: %v (%s)", err, stdout)
	}
	rendered, err := os.ReadFile(filepath.Join(outDir, "greet", "SKILL.md"))
	if err != nil {
		t.Fatalf("reading the rendered skill: %v", err)
	}
	if !strings.Contains(string(rendered), "Hello world.") {
		t.Errorf("rendered skill = %q, want the substituted body", rendered)
	}

	out, code := runCheck(t, "greet", "--templates", templates)
	if code != 0 {
		t.Fatalf("check by bare name exited %d: %s", code, out)
	}

	// The escape hatch: a path still reaches a template outside the
	// configured directory — here, the generated instance.
	out, code = runCheck(t, filepath.Join(outDir, "greet"), "--templates", templates)
	if code != 0 {
		t.Fatalf("check by path exited %d: %s", code, out)
	}
}

func TestRenderRejectsAnUnknownBareName(t *testing.T) {
	templates := templatesRoot(t, "greet")

	_, err := runRender(t, "absent", "--templates", templates)
	if err == nil {
		t.Fatal("render succeeded on a template that does not exist")
	}
	if !strings.Contains(err.Error(), `no template "absent"`) {
		t.Fatalf("error = %q, want it to name the missing template", err)
	}
}
