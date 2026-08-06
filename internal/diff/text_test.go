package diff

import (
	"strings"
	"testing"
)

func TestUnifiedOnIdenticalInput(t *testing.T) {
	if got := Unified("a", "b", "same\n", "same\n"); got != "" {
		t.Fatalf("Unified() = %q, want empty for identical input", got)
	}
}

func TestUnifiedShowsTheChange(t *testing.T) {
	from := "one\ntwo\nthree\n"
	to := "one\nTWO\nthree\n"

	got := Unified("old", "new", from, to)
	for _, want := range []string{"--- old\n", "+++ new\n", "@@ -1,3 +1,3 @@\n", " one\n", "-two\n", "+TWO\n", " three\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("diff is missing %q:\n%s", want, got)
		}
	}
}

func TestUnifiedHandlesInsertionAndDeletion(t *testing.T) {
	got := Unified("old", "new", "a\nb\nc\n", "a\nc\nd\n")
	if !strings.Contains(got, "-b\n") {
		t.Errorf("deletion is missing:\n%s", got)
	}
	if !strings.Contains(got, "+d\n") {
		t.Errorf("insertion is missing:\n%s", got)
	}
}

func TestUnifiedTrimsUnchangedRegionsToContext(t *testing.T) {
	var from, to strings.Builder
	for i := 0; i < 40; i++ {
		from.WriteString("line\n")
		to.WriteString("line\n")
	}
	from.WriteString("tail\n")
	to.WriteString("TAIL\n")

	got := Unified("old", "new", from.String(), to.String())
	if lines := strings.Count(got, "\n"); lines > 12 {
		t.Fatalf("diff kept %d lines, want only the change plus context:\n%s", lines, got)
	}
	if !strings.Contains(got, "-tail\n") || !strings.Contains(got, "+TAIL\n") {
		t.Fatalf("diff does not show the change:\n%s", got)
	}
}

func TestUnifiedEmitsSeparateHunks(t *testing.T) {
	var from, to strings.Builder
	from.WriteString("head\n")
	to.WriteString("HEAD\n")
	for i := 0; i < 20; i++ {
		from.WriteString("line\n")
		to.WriteString("line\n")
	}
	from.WriteString("tail\n")
	to.WriteString("TAIL\n")

	got := Unified("old", "new", from.String(), to.String())
	if n := strings.Count(got, "@@ "); n != 2 {
		t.Fatalf("got %d hunks, want 2:\n%s", n, got)
	}
}

func TestUnifiedGivesUpOnHugeInput(t *testing.T) {
	huge := strings.Repeat("line\n", maxDiffLines+1)
	got := Unified("old", "new", huge, huge+"extra\n")
	if !strings.Contains(got, "too large to diff") {
		t.Fatalf("Unified() = %q, want the give-up message", got)
	}
}

func TestUnifiedHandlesEmptySides(t *testing.T) {
	if got := Unified("old", "new", "", "a\n"); !strings.Contains(got, "+a\n") {
		t.Errorf("adding to an empty file: %q", got)
	}
	if got := Unified("old", "new", "a\n", ""); !strings.Contains(got, "-a\n") {
		t.Errorf("emptying a file: %q", got)
	}
}
