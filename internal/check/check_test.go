package check

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kpi-studio/skillc/internal/config"
	"github.com/kpi-studio/skillc/internal/render"
	"github.com/kpi-studio/skillc/internal/skill"
	"gopkg.in/yaml.v3"
)

// cleanTemplate declares two params, both used, one with a default.
const cleanTemplate = `---
name: greet
params:
  who:
    type: string
  loudly:
    type: bool
    default: false
---
Hello {{who}} (loud: {{loudly}}).
`

func run(t *testing.T, template, values string) Report {
	t.Helper()
	doc, err := skill.Parse([]byte(template))
	if err != nil {
		t.Fatalf("parsing the template: %v", err)
	}
	return Run(Input{
		SkillPath:  "SKILL.md",
		Doc:        doc,
		Values:     parseValues(t, values),
		ValuesPath: "skill-params.yaml",
	})
}

func parseValues(t *testing.T, values string) map[string]*yaml.Node {
	t.Helper()
	if values == "" {
		return nil
	}
	indented := "greet:\n  " + strings.ReplaceAll(strings.TrimRight(values, "\n"), "\n", "\n  ") + "\n"
	file, err := config.Parse([]byte(indented))
	if err != nil {
		t.Fatalf("parsing the values: %v", err)
	}
	parsed, _ := file.Values("greet")
	return parsed
}

// rules lists the rule of every diagnostic, so tests assert on findings rather
// than on prose.
func rules(report Report) []string {
	found := make([]string, len(report.Diagnostics))
	for i, d := range report.Diagnostics {
		found[i] = string(d.Severity) + ":" + d.Rule
	}
	return found
}

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		template string
		values   string
		want     []string
	}{
		{
			name:     "clean",
			template: cleanTemplate,
			values:   "who: world\n",
			want:     nil,
		},
		{
			name:     "required param with no value",
			template: cleanTemplate,
			want:     []string{"error:missing-required"},
		},
		{
			name:     "value of the wrong type",
			template: cleanTemplate,
			values:   "who: world\nloudly: maybe\n",
			want:     []string{"error:value-type"},
		},
		{
			name:     "value naming no param",
			template: cleanTemplate,
			values:   "who: world\nwhom: world\n",
			want:     []string{"warning:unknown-value"},
		},
		{
			name:     "placeholder naming no param",
			template: "---\nparams:\n  who:\n    type: string\n    default: world\n---\nhi {{who}} {{whom}}\n",
			want:     []string{"error:unknown-placeholder"},
		},
		{
			name:     "unsupported placeholder",
			template: "---\nparams:\n  who:\n    type: string\n    default: world\n---\n{{if who}}{{who}}{{end}}\n",
			want:     []string{"error:unsupported-placeholder", "error:unsupported-placeholder"},
		},
		{
			name:     "param nothing uses",
			template: "---\nparams:\n  who:\n    type: string\n    default: world\n  unused:\n    type: int\n    default: 1\n---\nhi {{who}}\n",
			want:     []string{"warning:dead-param"},
		},
		{
			name:     "several problems at once",
			template: "---\nparams:\n  who:\n    type: string\n  unused:\n    type: int\n    default: 1\n---\nhi {{whom}}\n",
			values:   "typo: 1\n",
			want: []string{
				"warning:dead-param",
				"error:missing-required",
				"warning:dead-param",
				"error:unknown-placeholder",
				"warning:unknown-value",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := run(t, tt.template, tt.values)
			got := rules(report)
			if len(got) != len(tt.want) {
				t.Fatalf("diagnostics = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("diagnostics = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestRunCountsSeverities(t *testing.T) {
	report := run(t, cleanTemplate, "typo: 1\n")
	if report.Errors != 1 {
		t.Errorf("Errors = %d, want 1 (the missing required param)", report.Errors)
	}
	if report.Warnings != 1 {
		t.Errorf("Warnings = %d, want 1 (the unknown value)", report.Warnings)
	}
}

func TestDiagnosticsAreAnchored(t *testing.T) {
	report := run(t, cleanTemplate, "who: world\nloudly: maybe\n")
	if len(report.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one", rules(report))
	}
	d := report.Diagnostics[0]
	if d.File != "skill-params.yaml" {
		t.Errorf("File = %q, want the values file", d.File)
	}
	if d.Line != 3 {
		t.Errorf("Line = %d, want 3 (where loudly is set)", d.Line)
	}
	if d.Param != "loudly" {
		t.Errorf("Param = %q, want %q", d.Param, "loudly")
	}
}

func TestGeneratedFileMustHaveNoPlaceholders(t *testing.T) {
	doc, err := skill.Parse([]byte(cleanTemplate))
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := render.Render(doc, "greet", parseValues(t, "who: world\n"))
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	t.Run("clean output passes", func(t *testing.T) {
		out, err := skill.Parse(rendered)
		if err != nil {
			t.Fatal(err)
		}
		report := Run(Input{SkillPath: "out/SKILL.md", Doc: out})
		if len(report.Diagnostics) != 0 {
			t.Fatalf("a freshly rendered skill reported %v", rules(report))
		}
	})

	t.Run("residual placeholder fails", func(t *testing.T) {
		tampered := bytes.Replace(rendered, []byte("Hello world"), []byte("Hello {{who}}"), 1)
		out, err := skill.Parse(tampered)
		if err != nil {
			t.Fatal(err)
		}
		report := Run(Input{SkillPath: "out/SKILL.md", Doc: out})
		if got := rules(report); len(got) != 1 || got[0] != "error:residual-placeholder" {
			t.Fatalf("diagnostics = %v, want one residual-placeholder error", got)
		}
	})
}

func TestWriteText(t *testing.T) {
	var out bytes.Buffer
	if err := run(t, cleanTemplate, "typo: 1\n").WriteText(&out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"SKILL.md:4: error:",
		"(missing-required)",
		"skill-params.yaml:2: warning:",
		"(unknown-value)",
		"1 error, 1 warning\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output is missing %q:\n%s", want, got)
		}
	}
}

func TestWriteTextWhenClean(t *testing.T) {
	var out bytes.Buffer
	if err := run(t, cleanTemplate, "who: world\n").WriteText(&out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "ok\n" {
		t.Fatalf("output = %q, want %q", got, "ok\n")
	}
}

func TestWriteJSON(t *testing.T) {
	var out bytes.Buffer
	if err := run(t, cleanTemplate, "typo: 1\n").WriteJSON(&out); err != nil {
		t.Fatal(err)
	}

	var decoded Report
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out.String())
	}
	if decoded.Errors != 1 || decoded.Warnings != 1 {
		t.Errorf("decoded = %d errors / %d warnings, want 1 / 1", decoded.Errors, decoded.Warnings)
	}
	if len(decoded.Diagnostics) != 2 {
		t.Fatalf("decoded %d diagnostics, want 2", len(decoded.Diagnostics))
	}
	if decoded.Diagnostics[0].Rule == "" || decoded.Diagnostics[0].Severity == "" {
		t.Errorf("diagnostic is missing its rule or severity: %+v", decoded.Diagnostics[0])
	}
}

func TestWriteJSONWhenCleanEmitsAnArrayNotNull(t *testing.T) {
	var out bytes.Buffer
	if err := run(t, cleanTemplate, "who: world\n").WriteJSON(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"diagnostics": []`) {
		t.Fatalf("clean report should carry an empty array, got:\n%s", out.String())
	}
}
