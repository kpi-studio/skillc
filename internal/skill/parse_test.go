package skill

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const templateSkill = `---
name: linear-dev-loop
description: Pull the next ready ticket and ship it.
allowed-tools: Bash, Read, Edit
params:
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
  reviewer:
    type: string
---

# Body

Prefix branches with {{branch_prefix}}.
`

func TestParseValidTemplate(t *testing.T) {
	doc, err := Parse([]byte(templateSkill))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !doc.HasParams {
		t.Fatal("HasParams = false, want true")
	}

	want := Params{
		{Name: "branch_prefix", Type: TypeString, Default: "feat/", Line: 6},
		{Name: "required_checks", Type: TypeList, Default: []string{"lint", "test", "build"}, Line: 9},
		{Name: "auto_merge", Type: TypeBool, Default: false, Line: 12},
		{Name: "max_attempts", Type: TypeInt, Default: 3, Line: 15},
		{Name: "reviewer", Type: TypeString, Required: true, Line: 18},
	}
	if !reflect.DeepEqual(doc.Params, want) {
		t.Fatalf("Params =\n%#v\nwant\n%#v", doc.Params, want)
	}

	if got := doc.Params.Required().Names(); !reflect.DeepEqual(got, []string{"reviewer"}) {
		t.Fatalf("Required().Names() = %v, want [reviewer]", got)
	}
	if _, ok := doc.Params.Get("auto_merge"); !ok {
		t.Fatal("Get(auto_merge) not found")
	}
	if _, ok := doc.Params.Get("nope"); ok {
		t.Fatal("Get(nope) unexpectedly found")
	}

	if got, want := string(doc.Body()), "\n# Body\n\nPrefix branches with {{branch_prefix}}.\n"; got != want {
		t.Fatalf("Body() = %q, want %q", got, want)
	}
}

func TestParseSkillWithoutParamsIsValid(t *testing.T) {
	src := `---
name: plain-skill
description: Not a template.
---

Body.
`
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if doc.HasParams {
		t.Fatal("HasParams = true, want false for a skill with no params block")
	}
	if len(doc.Params) != 0 {
		t.Fatalf("Params = %v, want empty", doc.Params)
	}
	if got := string(doc.FrontmatterWithoutParams()); got != string(doc.Frontmatter()) {
		t.Fatalf("FrontmatterWithoutParams() = %q, want it unchanged", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantLine int
		wantMsg  string
	}{
		{
			name:     "unknown type",
			src:      "---\nname: x\nparams:\n  p:\n    type: duration\n---\n",
			wantLine: 5,
			wantMsg:  `unknown type "duration"`,
		},
		{
			name:     "missing type",
			src:      "---\nname: x\nparams:\n  p:\n    default: hi\n---\n",
			wantLine: 5,
			wantMsg:  `missing required field "type"`,
		},
		{
			name:     "unknown field",
			src:      "---\nname: x\nparams:\n  p:\n    type: string\n    describe: nope\n---\n",
			wantLine: 6,
			wantMsg:  `unknown field "describe"`,
		},
		{
			name:     "string default given an int",
			src:      "---\nparams:\n  p:\n    type: string\n    default: 3\n---\n",
			wantLine: 5,
			wantMsg:  "default must be a string, got the int 3",
		},
		{
			name:     "bool default given a string",
			src:      "---\nparams:\n  p:\n    type: bool\n    default: \"yes\"\n---\n",
			wantLine: 5,
			wantMsg:  `default must be a bool, got the string "yes"`,
		},
		{
			name:     "int default given a float",
			src:      "---\nparams:\n  p:\n    type: int\n    default: 1.5\n---\n",
			wantLine: 5,
			wantMsg:  "default must be an int, got the float 1.5",
		},
		{
			name:     "list default given a scalar",
			src:      "---\nparams:\n  p:\n    type: list\n    default: lint\n---\n",
			wantLine: 5,
			wantMsg:  `default must be a list, got the string "lint"`,
		},
		{
			name:     "list default with a non-string item",
			src:      "---\nparams:\n  p:\n    type: list\n    default: [lint, 2]\n---\n",
			wantLine: 5,
			wantMsg:  "default must be a list of strings",
		},
		{
			name:     "null default",
			src:      "---\nparams:\n  p:\n    type: string\n    default:\n---\n",
			wantLine: 5,
			wantMsg:  "default must be a string, got null",
		},
		{
			name:     "param declaration is not a mapping",
			src:      "---\nparams:\n  p: string\n---\n",
			wantLine: 3,
			wantMsg:  `parameter "p" must be a mapping`,
		},
		{
			name:     "params is not a mapping",
			src:      "---\nparams: [a, b]\n---\n",
			wantLine: 2,
			wantMsg:  "params must be a mapping",
		},
		{
			name:     "missing frontmatter",
			src:      "# Just markdown\n",
			wantLine: 1,
			wantMsg:  "missing YAML frontmatter",
		},
		{
			name:     "unterminated frontmatter",
			src:      "---\nname: x\ndescription: y\n",
			wantLine: 4,
			wantMsg:  "unterminated YAML frontmatter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.src))
			if err == nil {
				t.Fatal("Parse() succeeded, want an error")
			}
			var perr *ParseError
			if !errors.As(err, &perr) {
				t.Fatalf("Parse() error = %v (%T), want a *ParseError", err, err)
			}
			if perr.Line != tt.wantLine {
				t.Errorf("error line = %d, want %d (err: %v)", perr.Line, tt.wantLine, perr)
			}
			if !strings.Contains(perr.Error(), tt.wantMsg) {
				t.Errorf("error = %q, want it to contain %q", perr.Error(), tt.wantMsg)
			}
		})
	}
}

func TestParseRejectsDuplicateParam(t *testing.T) {
	src := "---\nparams:\n  p:\n    type: string\n  p:\n    type: int\n---\n"
	if _, err := Parse([]byte(src)); err == nil {
		t.Fatal("Parse() succeeded on a duplicate parameter, want an error")
	}
}

func TestBytesRoundTripsExactly(t *testing.T) {
	for name, src := range map[string]string{
		"template":  templateSkill,
		"plain":     "---\nname: x\n---\nbody\n",
		"crlf":      "---\r\nname: x\r\nparams:\r\n  p:\r\n    type: string\r\n---\r\nbody\r\n",
		"no-body":   "---\nname: x\n---\n",
		"body-only": "---\nname: x\n---",
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := Parse([]byte(src))
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if got := string(doc.Bytes()); got != src {
				t.Fatalf("Bytes() = %q, want %q", got, src)
			}
			if !strings.HasSuffix(src, string(doc.Body())) {
				t.Fatalf("Body() = %q, which is not a suffix of the source", doc.Body())
			}
		})
	}
}

func TestFrontmatterWithoutParamsPreservesEverythingElse(t *testing.T) {
	src := `---
# Which skill this is.
name: linear-dev-loop
description: >-
  A folded
  description.
allowed-tools: [Bash, Read]

# Template parameters.
params:
  branch_prefix:
    type: string
    default: "feat/"

# How noisy to be.
verbosity: quiet
---
body
`
	want := `# Which skill this is.
name: linear-dev-loop
description: >-
  A folded
  description.
allowed-tools: [Bash, Read]

# How noisy to be.
verbosity: quiet
`

	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got := string(doc.FrontmatterWithoutParams()); got != want {
		t.Fatalf("FrontmatterWithoutParams() =\n%q\nwant\n%q", got, want)
	}
}

func TestFrontmatterWithoutParamsWhenParamsIsLast(t *testing.T) {
	src := "---\nname: x\nparams:\n  p:\n    type: string\n---\nbody\n"
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got, want := string(doc.FrontmatterWithoutParams()), "name: x\n"; got != want {
		t.Fatalf("FrontmatterWithoutParams() = %q, want %q", got, want)
	}
}
