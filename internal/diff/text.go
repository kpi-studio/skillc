package diff

import (
	"fmt"
	"strings"
)

// contextLines is how much unchanged text surrounds each hunk, matching what
// `diff -u` shows by default.
const contextLines = 3

// maxDiffLines caps the quadratic LCS. A skill is prose; anything this long is
// not something a side-by-side diff would help with anyway.
const maxDiffLines = 5000

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type op struct {
	kind opKind
	text string
}

// Unified renders a unified diff between two versions of a file. It returns an
// empty string when they are identical.
func Unified(fromName, toName, from, to string) string {
	if from == to {
		return ""
	}

	fromLines, toLines := splitLines(from), splitLines(to)
	if len(fromLines) > maxDiffLines || len(toLines) > maxDiffLines {
		return fmt.Sprintf("--- %s\n+++ %s\n(files differ; too large to diff line by line)\n", fromName, toName)
	}

	hunks := hunksOf(diffLines(fromLines, toLines))
	if len(hunks) == 0 {
		return ""
	}

	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", fromName, toName)
	for _, h := range hunks {
		out.WriteString(h)
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	// A trailing newline produces an empty final element that is not a line.
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// diffLines walks the longest common subsequence of a and b, emitting one op
// per line of the merged result.
func diffLines(a, b []string) []op {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
				continue
			}
			lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
		}
	}

	ops := make([]op, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, op{opEqual, a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, op{opDelete, a[i]})
			i++
		default:
			ops = append(ops, op{opInsert, b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, op{opDelete, a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, op{opInsert, b[j]})
	}
	return ops
}

// hunksOf groups the ops into the changed regions plus their context.
func hunksOf(ops []op) []string {
	// Mark every changed op and the context around it, then emit each
	// contiguous run of marked ops as one hunk.
	include := make([]bool, len(ops))
	changed := false
	for i, o := range ops {
		if o.kind == opEqual {
			continue
		}
		changed = true
		for k := max(0, i-contextLines); k <= min(len(ops)-1, i+contextLines); k++ {
			include[k] = true
		}
	}
	if !changed {
		return nil
	}

	var hunks []string
	fromLine, toLine := 1, 1
	for i := 0; i < len(ops); {
		if !include[i] {
			advance(ops[i], &fromLine, &toLine)
			i++
			continue
		}
		start, startFrom, startTo := i, fromLine, toLine
		for i < len(ops) && include[i] {
			advance(ops[i], &fromLine, &toLine)
			i++
		}
		hunks = append(hunks, formatHunk(ops[start:i], startFrom, startTo))
	}
	return hunks
}

func advance(o op, fromLine, toLine *int) {
	switch o.kind {
	case opEqual:
		*fromLine++
		*toLine++
	case opDelete:
		*fromLine++
	case opInsert:
		*toLine++
	}
}

func formatHunk(ops []op, fromLine, toLine int) string {
	var fromCount, toCount int
	for _, o := range ops {
		switch o.kind {
		case opEqual:
			fromCount++
			toCount++
		case opDelete:
			fromCount++
		case opInsert:
			toCount++
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", fromLine, fromCount, toLine, toCount)
	for _, o := range ops {
		switch o.kind {
		case opEqual:
			out.WriteString(" ")
		case opDelete:
			out.WriteString("-")
		case opInsert:
			out.WriteString("+")
		}
		out.WriteString(o.text)
		out.WriteString("\n")
	}
	return out.String()
}
