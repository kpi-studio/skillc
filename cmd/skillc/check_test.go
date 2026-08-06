package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkableTemplate = `---
name: greet
params:
  who:
    type: string
    default: world
---
Hello {{who}}.
`

func runCheck(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"check"}, args...))

	err := cmd.Execute()
	if err == nil {
		return out.String(), 0
	}
	var exit *exitError
	if errors.As(err, &exit) {
		return out.String(), exit.code
	}
	t.Fatalf("check failed with a non-exit error: %v", err)
	return "", 0
}

func writeValues(t *testing.T, root, contents string) string {
	t.Helper()
	path := filepath.Join(root, "skill-params.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckCommandExitCodes(t *testing.T) {
	t.Run("clean exits 0", func(t *testing.T) {
		root := t.TempDir()
		dir := writeTemplate(t, root, "greet", checkableTemplate)

		out, code := runCheck(t, dir)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (output: %s)", code, out)
		}
		if out != "ok\n" {
			t.Fatalf("output = %q, want %q", out, "ok\n")
		}
	})

	t.Run("errors exit 1", func(t *testing.T) {
		root := t.TempDir()
		dir := writeTemplate(t, root, "greet", "---\nparams:\n  who:\n    type: string\n---\nhi {{who}}\n")

		out, code := runCheck(t, dir)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (output: %s)", code, out)
		}
		if !strings.Contains(out, "missing-required") {
			t.Fatalf("output = %q, want it to name the missing required param", out)
		}
	})

	t.Run("warnings exit 0 without --strict", func(t *testing.T) {
		root := t.TempDir()
		dir := writeTemplate(t, root, "greet", checkableTemplate)
		params := writeValues(t, root, "greet:\n  whom: world\n")

		out, code := runCheck(t, dir, "--params", params)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (output: %s)", code, out)
		}
		if !strings.Contains(out, "unknown-value") {
			t.Fatalf("output = %q, want it to report the unknown value", out)
		}
	})

	t.Run("warnings exit 2 with --strict", func(t *testing.T) {
		root := t.TempDir()
		dir := writeTemplate(t, root, "greet", checkableTemplate)
		params := writeValues(t, root, "greet:\n  whom: world\n")

		out, code := runCheck(t, dir, "--params", params, "--strict")
		if code != 2 {
			t.Fatalf("exit code = %d, want 2 (output: %s)", code, out)
		}
	})

	t.Run("errors still exit 1 with --strict", func(t *testing.T) {
		root := t.TempDir()
		dir := writeTemplate(t, root, "greet", "---\nparams:\n  who:\n    type: string\n---\nhi {{who}} {{whom}}\n")

		out, code := runCheck(t, dir, "--strict")
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (output: %s)", code, out)
		}
	})
}

func TestCheckCommandJSON(t *testing.T) {
	root := t.TempDir()
	dir := writeTemplate(t, root, "greet", "---\nparams:\n  who:\n    type: string\n---\nhi {{who}}\n")

	out, code := runCheck(t, dir, "--json")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}

	var report struct {
		Diagnostics []struct {
			Severity string `json:"severity"`
			Rule     string `json:"rule"`
			File     string `json:"file"`
			Line     int    `json:"line"`
			Param    string `json:"param"`
		} `json:"diagnostics"`
		Errors   int `json:"errors"`
		Warnings int `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if report.Errors != 1 || len(report.Diagnostics) != 1 {
		t.Fatalf("report = %d errors / %d diagnostics, want 1 / 1", report.Errors, len(report.Diagnostics))
	}
	d := report.Diagnostics[0]
	if d.Rule != "missing-required" || d.Severity != "error" || d.Param != "who" || d.Line == 0 {
		t.Fatalf("diagnostic = %+v, want an anchored missing-required error for who", d)
	}
	if !strings.HasSuffix(d.File, filepath.Join("greet", "SKILL.md")) {
		t.Errorf("File = %q, want the checked SKILL.md", d.File)
	}
}

func TestCheckCommandOnAGeneratedSkill(t *testing.T) {
	root := t.TempDir()
	dir := writeTemplate(t, root, "greet", checkableTemplate)
	outDir := filepath.Join(root, "out")

	if _, err := runRender(t, dir, "--out", outDir); err != nil {
		t.Fatalf("render failed: %v", err)
	}
	generated := filepath.Join(outDir, "greet")

	if out, code := runCheck(t, generated); code != 0 {
		t.Fatalf("checking a freshly rendered skill exited %d: %s", code, out)
	}

	// Hand-editing a placeholder back into a generated file must fail loudly:
	// a placeholder should never reach production.
	path := filepath.Join(generated, "SKILL.md")
	rendered, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(rendered, []byte("Hello world."), []byte("Hello {{who}}."), 1)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runCheck(t, generated)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (output: %s)", code, out)
	}
	if !strings.Contains(out, "residual-placeholder") {
		t.Fatalf("output = %q, want it to report the residual placeholder", out)
	}
}
