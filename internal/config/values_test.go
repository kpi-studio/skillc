package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const valuesFile = `linear-dev-loop:
  branch_prefix: "agent/"
  auto_merge: true
  required_checks: [lint, test]

code-review:
  reviewer: alice
`

func TestParseKeepsValuesPerSkill(t *testing.T) {
	file, err := Parse([]byte(valuesFile))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	values, ok := file.Values("linear-dev-loop")
	if !ok {
		t.Fatal("Values(linear-dev-loop) not found")
	}
	if got := len(values); got != 3 {
		t.Fatalf("got %d values, want 3", got)
	}
	if got := values["branch_prefix"].Value; got != "agent/" {
		t.Errorf("branch_prefix = %q, want %q", got, "agent/")
	}
	if got := values["branch_prefix"].Line; got != 2 {
		t.Errorf("branch_prefix line = %d, want 2", got)
	}
	if got := len(values["required_checks"].Content); got != 2 {
		t.Errorf("required_checks has %d items, want 2", got)
	}

	if _, ok := file.Values("code-review"); !ok {
		t.Error("Values(code-review) not found")
	}
	if _, ok := file.Values("absent"); ok {
		t.Error("Values(absent) unexpectedly found")
	}
}

func TestParseEmptyFile(t *testing.T) {
	file, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if _, ok := file.Values("anything"); ok {
		t.Error("an empty values file reported values")
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantMsg string
	}{
		{"top level is a list", "- a\n- b\n", "must be a mapping of skill name to values"},
		{"skill values are a scalar", "linear-dev-loop: nope\n", "must be a mapping of parameter name to value"},
		{"invalid YAML", "a: [\n", "invalid YAML"},
		{"duplicate parameter", "s:\n  p: 1\n  p: 2\n", "declares \"p\" twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.src))
			if err == nil {
				t.Fatal("Parse() succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("Parse() error = %q, want it to contain %q", err, tt.wantMsg)
			}
		})
	}
}

func TestLoadReportsThePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "skill-params.yaml")
	if err := os.WriteFile(path, []byte(valuesFile), 0o644); err != nil {
		t.Fatal(err)
	}

	file, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if file.Path() != path {
		t.Errorf("Path() = %q, want %q", file.Path(), path)
	}
}
