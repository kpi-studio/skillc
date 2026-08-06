package diff

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kpi-studio/skillc/internal/config"
	"github.com/kpi-studio/skillc/internal/render"
	"github.com/kpi-studio/skillc/internal/skill"
)

const template = `---
name: greet
params:
  who:
    type: string
    default: world
---
Hello {{who}}.
`

// project lays out a templates dir and an instances dir, and returns both.
type project struct {
	root      string
	templates string
	instances string
	values    *config.File
}

func newProject(t *testing.T) *project {
	t.Helper()
	root := t.TempDir()
	p := &project{
		root:      root,
		templates: filepath.Join(root, "templates"),
		instances: filepath.Join(root, "skills"),
	}
	return p
}

func (p *project) writeTemplate(t *testing.T, name, source string) {
	t.Helper()
	dir := filepath.Join(p.templates, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

// generate renders a template into the instances directory, the way `skillc
// render` would.
func (p *project) generate(t *testing.T, name string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(p.templates, name, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := skill.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := render.Render(doc, name, valuesFor(p.values, name))
	if err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(p.instances, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(path, rendered, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func (p *project) run(t *testing.T, show bool) Report {
	t.Helper()
	instances, err := FindInstances(p.instances)
	if err != nil {
		t.Fatalf("FindInstances() error = %v", err)
	}
	return Run(Options{TemplatesDir: p.templates, Instances: instances, Values: p.values, Show: show})
}

func TestUpToDate(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")

	report := p.run(t, false)
	if len(report.Instances) != 1 || report.Instances[0].State != StateUpToDate {
		t.Fatalf("report = %+v, want one up-to-date instance", report.Instances)
	}
	if report.Failed() {
		t.Error("Failed() = true for an up-to-date project")
	}
}

func TestStaleWhenTheTemplateMovesOn(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")
	p.writeTemplate(t, "greet", strings.Replace(template, "Hello {{who}}.", "Hello {{who}}!!", 1))

	report := p.run(t, true)
	if len(report.Instances) != 1 {
		t.Fatalf("got %d instances, want 1", len(report.Instances))
	}
	instance := report.Instances[0]
	if instance.State != StateStale {
		t.Fatalf("State = %q, want %q (detail: %s)", instance.State, StateStale, instance.Detail)
	}
	if instance.RecordedHash == instance.CurrentHash {
		t.Error("a stale instance should record a hash different from the template's")
	}
	if !strings.Contains(instance.Diff, "+Hello world!!") {
		t.Errorf("--show diff does not show what would change:\n%s", instance.Diff)
	}
	if !report.Failed() {
		t.Error("Failed() = false with a stale instance")
	}
}

func TestDirtyWhenTheGeneratedFileIsEditedByHand(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	path := p.generate(t, "greet")

	generated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(generated, []byte("Hello world."), []byte("Hello world, and also cats."), 1)
	if err := os.WriteFile(path, tampered, 0o644); err != nil {
		t.Fatal(err)
	}

	report := p.run(t, true)
	instance := report.Instances[0]
	if instance.State != StateDirty {
		t.Fatalf("State = %q, want %q (detail: %s)", instance.State, StateDirty, instance.Detail)
	}
	if instance.RecordedHash != instance.CurrentHash {
		t.Error("a dirty instance's template hash should still match")
	}
	if !strings.Contains(instance.Diff, "-Hello world, and also cats.") {
		t.Errorf("--show diff does not show the hand edit:\n%s", instance.Diff)
	}
	if !report.Failed() {
		t.Error("Failed() = false with a dirty instance")
	}
}

func TestOrphanWhenTheTemplateIsGone(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")
	if err := os.RemoveAll(filepath.Join(p.templates, "greet")); err != nil {
		t.Fatal(err)
	}

	report := p.run(t, false)
	if got := report.Instances[0].State; got != StateOrphan {
		t.Fatalf("State = %q, want %q", got, StateOrphan)
	}
	if report.Failed() {
		t.Error("Failed() = true for an orphan alone; deleting a template is deliberate")
	}
}

func TestHandWrittenSkillsAreIgnored(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")

	dir := filepath.Join(p.instances, "handwritten")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: handwritten\n---\nBy hand.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := p.run(t, false)
	if len(report.Instances) != 1 {
		t.Fatalf("got %d instances, want only the generated one: %+v", len(report.Instances), report.Instances)
	}
}

func TestValuesAreUsedWhenReRendering(t *testing.T) {
	p := newProject(t)
	values, err := config.Parse([]byte("greet:\n  who: skillc\n"))
	if err != nil {
		t.Fatal(err)
	}
	p.values = values

	p.writeTemplate(t, "greet", template)
	path := p.generate(t, "greet")

	generated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(generated, []byte("Hello skillc.")) {
		t.Fatalf("the fixture did not use the project value:\n%s", generated)
	}

	// Re-rendering with the same values must agree with what is on disk;
	// without them, the default would make the instance look dirty.
	if got := p.run(t, false).Instances[0].State; got != StateUpToDate {
		t.Fatalf("State = %q, want %q", got, StateUpToDate)
	}

	p.values = nil
	if got := p.run(t, false).Instances[0].State; got != StateDirty {
		t.Fatalf("State without values = %q, want %q", got, StateDirty)
	}
}

func TestUnparseableInstanceIsAnError(t *testing.T) {
	p := newProject(t)
	dir := filepath.Join(p.instances, "broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("no frontmatter here\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := p.run(t, false)
	if got := report.Instances[0].State; got != StateError {
		t.Fatalf("State = %q, want %q", got, StateError)
	}
	if !report.Failed() {
		t.Error("Failed() = false with an unevaluable instance")
	}
}

func TestFindInstancesAcceptsGlobs(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")

	found, err := FindInstances(filepath.Join(p.instances, "*"))
	if err != nil {
		t.Fatalf("FindInstances() error = %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("found %v, want the one generated SKILL.md", found)
	}
}

func TestWriteText(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")

	var out bytes.Buffer
	if err := p.run(t, false).WriteText(&out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"INSTANCE", "TEMPLATE", "STATE", "greet", "up-to-date", "1 up-to-date, 0 stale"} {
		if !strings.Contains(got, want) {
			t.Errorf("table is missing %q:\n%s", want, got)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	p := newProject(t)
	p.writeTemplate(t, "greet", template)
	p.generate(t, "greet")
	p.writeTemplate(t, "greet", strings.Replace(template, "Hello", "Howdy", 1))

	var out bytes.Buffer
	if err := p.run(t, false).WriteJSON(&out); err != nil {
		t.Fatal(err)
	}

	var decoded Report
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out.String())
	}
	if decoded.Stale != 1 || len(decoded.Instances) != 1 {
		t.Fatalf("decoded = %+v, want one stale instance", decoded)
	}
	if decoded.Instances[0].Template != "greet" || decoded.Instances[0].CurrentHash == "" {
		t.Errorf("instance = %+v, want the template name and its current hash", decoded.Instances[0])
	}
}

func TestWriteJSONWhenEmptyEmitsAnArrayNotNull(t *testing.T) {
	var out bytes.Buffer
	if err := (Report{}).WriteJSON(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"instances": []`) {
		t.Fatalf("empty report should carry an empty array, got:\n%s", out.String())
	}
}
