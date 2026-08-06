// Package check validates a skill template and its project values without
// generating anything. It is built to run in a pre-commit hook and in CI, so it
// reports every problem it finds in one pass rather than stopping at the first.
package check

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/kpi-studio/skillc/internal/render"
	"github.com/kpi-studio/skillc/internal/skill"
	"gopkg.in/yaml.v3"
)

// Severity distinguishes what must be fixed from what merely ought to be.
type Severity string

const (
	// SeverityError marks a problem that makes the skill wrong.
	SeverityError Severity = "error"
	// SeverityWarning marks a smell that still renders.
	SeverityWarning Severity = "warning"
)

// The rules check can report. Every diagnostic carries one, so a consumer can
// filter without parsing prose.
const (
	RuleValueType              = "value-type"
	RuleMissingRequired        = "missing-required"
	RuleUnknownValue           = "unknown-value"
	RuleUnknownPlaceholder     = "unknown-placeholder"
	RuleUnsupportedPlaceholder = "unsupported-placeholder"
	RuleDeadParam              = "dead-param"
	RuleResidualPlaceholder    = "residual-placeholder"
)

// Diagnostic is one finding.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Rule     string   `json:"rule"`
	Message  string   `json:"message"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Param    string   `json:"param,omitempty"`
}

// Report is everything one check run found.
type Report struct {
	Diagnostics []Diagnostic `json:"diagnostics"`
	Errors      int          `json:"errors"`
	Warnings    int          `json:"warnings"`
}

func (r *Report) add(d Diagnostic) {
	r.Diagnostics = append(r.Diagnostics, d)
	if d.Severity == SeverityError {
		r.Errors++
	} else {
		r.Warnings++
	}
}

// Input is everything a check run needs.
type Input struct {
	// SkillPath is the SKILL.md being checked, used to anchor diagnostics.
	SkillPath string
	// Doc is that file, parsed.
	Doc *skill.Doc
	// Values are the project values for this skill, if any.
	Values map[string]*yaml.Node
	// ValuesPath is the file those values came from, used to anchor
	// diagnostics about them.
	ValuesPath string
}

// Run validates a skill and returns everything it found.
//
// A file skillc generated is held to a different standard: it should contain no
// placeholders at all, and nothing else about it is worth checking, since the
// template it came from is the thing to fix.
func Run(in Input) Report {
	var report Report
	placeholders := render.Placeholders(in.Doc.Bytes())

	if isGenerated(in.Doc) {
		for _, placeholder := range placeholders {
			report.add(Diagnostic{
				Severity: SeverityError,
				Rule:     RuleResidualPlaceholder,
				File:     in.SkillPath,
				Line:     placeholder.Line,
				Message: fmt.Sprintf("%s is left over in a generated file — re-render it from its template",
					placeholder.Raw),
			})
		}
		return report
	}

	referenced := checkPlaceholders(&report, in, placeholders)
	checkValues(&report, in)
	checkParams(&report, in, referenced)
	sortDiagnostics(report.Diagnostics)
	return report
}

// checkPlaceholders reports placeholders that no parameter backs, and returns
// the set of parameters that are actually used.
func checkPlaceholders(report *Report, in Input, placeholders []render.Placeholder) map[string]bool {
	referenced := make(map[string]bool, len(placeholders))
	for _, placeholder := range placeholders {
		if !placeholder.Simple() {
			report.add(Diagnostic{
				Severity: SeverityError,
				Rule:     RuleUnsupportedPlaceholder,
				File:     in.SkillPath,
				Line:     placeholder.Line,
				Message: fmt.Sprintf("%s is not a simple substitution — skillc supports bare {{param}} only",
					placeholder.Raw),
			})
			continue
		}
		referenced[placeholder.Name] = true
		if _, declared := in.Doc.Params.Get(placeholder.Name); !declared {
			report.add(Diagnostic{
				Severity: SeverityError,
				Rule:     RuleUnknownPlaceholder,
				File:     in.SkillPath,
				Line:     placeholder.Line,
				Param:    placeholder.Name,
				Message: fmt.Sprintf("{{%s}} matches no declared param%s",
					placeholder.Name, declaredSuffix(in.Doc.Params)),
			})
		}
	}
	return referenced
}

// checkValues reports values that name nothing and values of the wrong type.
func checkValues(report *Report, in Input) {
	for _, name := range sortedKeys(in.Values) {
		node := in.Values[name]
		param, declared := in.Doc.Params.Get(name)
		if !declared {
			report.add(Diagnostic{
				Severity: SeverityWarning,
				Rule:     RuleUnknownValue,
				File:     in.ValuesPath,
				Line:     node.Line,
				Param:    name,
				Message: fmt.Sprintf("%q is not a param of this skill%s — render will reject it",
					name, declaredSuffix(in.Doc.Params)),
			})
			continue
		}
		if _, err := skill.Coerce(param.Type, node); err != nil {
			report.add(Diagnostic{
				Severity: SeverityError,
				Rule:     RuleValueType,
				File:     in.ValuesPath,
				Line:     node.Line,
				Param:    name,
				Message:  fmt.Sprintf("%q is declared %s but its value %v", name, param.Type, err),
			})
		}
	}
}

// checkParams reports params that nothing supplies and params nothing uses.
func checkParams(report *Report, in Input, referenced map[string]bool) {
	for _, param := range in.Doc.Params {
		if _, provided := in.Values[param.Name]; param.Required && !provided {
			report.add(Diagnostic{
				Severity: SeverityError,
				Rule:     RuleMissingRequired,
				File:     in.SkillPath,
				Line:     param.Line,
				Param:    param.Name,
				Message:  fmt.Sprintf("%q is required (no default) and no value supplies it", param.Name),
			})
		}
		if !referenced[param.Name] {
			report.add(Diagnostic{
				Severity: SeverityWarning,
				Rule:     RuleDeadParam,
				File:     in.SkillPath,
				Line:     param.Line,
				Param:    param.Name,
				Message:  fmt.Sprintf("%q is declared but never used in the skill", param.Name),
			})
		}
	}
}

// isGenerated reports whether the document is a skillc output rather than a
// template, by looking for the provenance header at the top of its body.
func isGenerated(doc *skill.Doc) bool {
	body := bytes.TrimLeft(doc.Body(), "\r\n")
	return bytes.HasPrefix(body, []byte(render.HeaderPrefix))
}

func declaredSuffix(params skill.Params) string {
	if len(params) == 0 {
		return " (the skill declares none)"
	}
	return fmt.Sprintf(" (declared: %s)", strings.Join(params.Names(), ", "))
}

// sortDiagnostics orders findings the way a reader scans them: by file, then by
// line, then by rule, so output is stable across runs.
func sortDiagnostics(diagnostics []Diagnostic) {
	sort.SliceStable(diagnostics, func(i, j int) bool {
		a, b := diagnostics[i], diagnostics[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// WriteText renders the report for a human reader.
func (r Report) WriteText(w io.Writer) error {
	for _, d := range r.Diagnostics {
		location := d.File
		if d.Line > 0 {
			location = fmt.Sprintf("%s:%d", d.File, d.Line)
		}
		if _, err := fmt.Fprintf(w, "%s: %s: %s (%s)\n", location, d.Severity, d.Message, d.Rule); err != nil {
			return err
		}
	}

	if r.Errors == 0 && r.Warnings == 0 {
		_, err := fmt.Fprintln(w, "ok")
		return err
	}
	_, err := fmt.Fprintf(w, "%s, %s\n", plural(r.Errors, "error"), plural(r.Warnings, "warning"))
	return err
}

// WriteJSON renders the report for another tool to consume.
func (r Report) WriteJSON(w io.Writer) error {
	if r.Diagnostics == nil {
		r.Diagnostics = []Diagnostic{}
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(r)
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
