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

func runDiff(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"diff"}, args...))

	err := cmd.Execute()
	if err == nil {
		return out.String(), 0
	}
	var exit *exitError
	if errors.As(err, &exit) {
		return out.String(), exit.code
	}
	t.Fatalf("diff failed with a non-exit error: %v", err)
	return "", 0
}

// renderedProject writes a template, renders it, and returns the two directories.
func renderedProject(t *testing.T) (root, templates, instances string) {
	t.Helper()
	root = t.TempDir()
	dir := writeTemplate(t, root, "greet", checkableTemplate)
	templates = filepath.Dir(dir)
	instances = filepath.Join(root, "out")

	if _, err := runRender(t, dir, "--out", instances); err != nil {
		t.Fatalf("render failed: %v", err)
	}
	return root, templates, instances
}

func TestDiffCommandUpToDate(t *testing.T) {
	_, templates, instances := renderedProject(t)

	out, code := runDiff(t, "--templates", templates, "--instances", instances)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (output: %s)", code, out)
	}
	if !strings.Contains(out, "up-to-date") {
		t.Fatalf("output = %q, want it to report up-to-date", out)
	}
}

func TestDiffCommandStaleExitsNonZero(t *testing.T) {
	root, templates, instances := renderedProject(t)

	moved := strings.Replace(checkableTemplate, "Hello {{who}}.", "Howdy {{who}}.", 1)
	writeTemplate(t, root, "greet", moved)

	out, code := runDiff(t, "--templates", templates, "--instances", instances, "--show")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (output: %s)", code, out)
	}
	if !strings.Contains(out, "stale") {
		t.Fatalf("output = %q, want it to report the stale instance", out)
	}
	if !strings.Contains(out, "+Howdy world.") {
		t.Fatalf("--show did not include the diff:\n%s", out)
	}
}

func TestDiffCommandDirtyExitsNonZero(t *testing.T) {
	_, templates, instances := renderedProject(t)

	path := filepath.Join(instances, "greet", "SKILL.md")
	generated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(generated, []byte("Hello world."), []byte("Hello world, edited."), 1)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}

	out, code := runDiff(t, "--templates", templates, "--instances", instances)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (output: %s)", code, out)
	}
	if !strings.Contains(out, "dirty") {
		t.Fatalf("output = %q, want it to report the hand edit", out)
	}
}

func TestDiffCommandJSON(t *testing.T) {
	root, templates, instances := renderedProject(t)
	writeTemplate(t, root, "greet", strings.Replace(checkableTemplate, "Hello", "Howdy", 1))

	out, code := runDiff(t, "--templates", templates, "--instances", instances, "--json")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}

	var report struct {
		Instances []struct {
			Instance     string `json:"instance"`
			Template     string `json:"template"`
			State        string `json:"state"`
			RecordedHash string `json:"recorded_hash"`
			CurrentHash  string `json:"current_hash"`
		} `json:"instances"`
		Stale int `json:"stale"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if report.Stale != 1 || len(report.Instances) != 1 {
		t.Fatalf("report = %+v, want one stale instance", report)
	}
	instance := report.Instances[0]
	if instance.State != "stale" || instance.Template != "greet" {
		t.Fatalf("instance = %+v, want a stale greet", instance)
	}
	if instance.RecordedHash == instance.CurrentHash || instance.CurrentHash == "" {
		t.Errorf("instance = %+v, want two different hashes", instance)
	}
}

func TestDiffCommandOnAnEmptyTree(t *testing.T) {
	root := t.TempDir()
	out, code := runDiff(t, "--templates", filepath.Join(root, "templates"), "--instances", filepath.Join(root, "out"))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 with nothing to check (output: %s)", code, out)
	}
}
