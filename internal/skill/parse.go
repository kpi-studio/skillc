package skill

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

const frontmatterDelimiter = "---"

// paramsKey is the single frontmatter key skillc owns. Every other key belongs
// to Claude Code and must survive a parse/re-serialize round trip untouched.
const paramsKey = "params"

// Doc is a parsed SKILL.md: the raw file, the boundaries of its YAML
// frontmatter, and the typed parameters skillc found in it.
//
// A Doc never rewrites YAML. Everything it hands back is a byte slice of the
// original file, so round-tripping preserves key order, quoting style,
// indentation and comments exactly.
type Doc struct {
	raw []byte

	// frontmatter content lives at raw[fmStart:fmEnd]; the body starts at
	// bodyStart, just past the closing delimiter line.
	fmStart   int
	fmEnd     int
	bodyStart int

	// the params block, when present, spans raw[paramsStart:paramsEnd].
	paramsStart int
	paramsEnd   int

	// HasParams reports whether the frontmatter declares a params block. A
	// skill without one is not a template — that is valid, not an error.
	HasParams bool

	// Params holds the declared parameters in frontmatter order.
	Params Params
}

// Bytes returns the original file, unmodified.
func (d *Doc) Bytes() []byte { return d.raw }

// Frontmatter returns the raw YAML frontmatter, without the --- delimiters.
func (d *Doc) Frontmatter() []byte { return d.raw[d.fmStart:d.fmEnd] }

// Body returns everything after the closing frontmatter delimiter.
func (d *Doc) Body() []byte { return d.raw[d.bodyStart:] }

// FrontmatterWithoutParams returns the frontmatter with the params block
// excised and every other byte preserved. When the document declares no
// params it is identical to Frontmatter.
func (d *Doc) FrontmatterWithoutParams() []byte {
	if !d.HasParams {
		return d.Frontmatter()
	}
	out := make([]byte, 0, d.fmEnd-d.fmStart)
	out = append(out, d.raw[d.fmStart:d.paramsStart]...)
	out = append(out, d.raw[d.paramsEnd:d.fmEnd]...)
	return out
}

// ParseFile reads and parses the SKILL.md at path.
func ParseFile(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

// Parse reads a SKILL.md and extracts its typed parameter declarations.
func Parse(data []byte) (*Doc, error) {
	fmStart, fmEnd, bodyStart, err := splitFrontmatter(data)
	if err != nil {
		return nil, err
	}

	doc := &Doc{raw: data, fmStart: fmStart, fmEnd: fmEnd, bodyStart: bodyStart}

	// Frontmatter line N (1-based) is file line N+lineOffset.
	lineOffset := bytes.Count(data[:fmStart], []byte("\n"))
	lineStarts := lineStartOffsets(data, fmStart, fmEnd)

	var root yaml.Node
	if err := yaml.Unmarshal(data[fmStart:fmEnd], &root); err != nil {
		return nil, &ParseError{Msg: fmt.Sprintf("invalid YAML frontmatter: %v", err)}
	}
	if len(root.Content) == 0 {
		// Empty or comment-only frontmatter: nothing to declare.
		return doc, nil
	}
	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil, parseErrorf(mapping.Line+lineOffset, "frontmatter must be a YAML mapping")
	}

	keyIndex := -1
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == paramsKey {
			keyIndex = i
			break
		}
	}
	if keyIndex < 0 {
		// Not a template. Perfectly valid.
		return doc, nil
	}

	keyNode, valueNode := mapping.Content[keyIndex], mapping.Content[keyIndex+1]
	params, err := parseParams(valueNode, lineOffset)
	if err != nil {
		return nil, err
	}
	doc.HasParams = true
	doc.Params = params

	var nextKeyLine int
	if keyIndex+2 < len(mapping.Content) {
		nextKeyLine = mapping.Content[keyIndex+2].Line
	}
	doc.paramsStart, doc.paramsEnd = paramsBlockExtent(data, lineStarts, fmEnd, keyNode.Line, nextKeyLine)

	return doc, nil
}

func parseParams(node *yaml.Node, lineOffset int) (Params, error) {
	if node.Kind != yaml.MappingNode {
		return nil, parseErrorf(node.Line+lineOffset, "params must be a mapping of parameter names to declarations")
	}

	params := make(Params, 0, len(node.Content)/2)
	seen := make(map[string]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		nameNode, declNode := node.Content[i], node.Content[i+1]
		name := nameNode.Value
		if seen[name] {
			return nil, parseErrorf(nameNode.Line+lineOffset, "duplicate parameter %q", name)
		}
		seen[name] = true

		param, err := parseParam(name, declNode, lineOffset)
		if err != nil {
			return nil, err
		}
		param.Line = nameNode.Line + lineOffset
		params = append(params, param)
	}
	return params, nil
}

func parseParam(name string, node *yaml.Node, lineOffset int) (Param, error) {
	if node.Kind != yaml.MappingNode {
		return Param{}, parseErrorf(node.Line+lineOffset, "parameter %q must be a mapping declaring at least a type", name)
	}

	param := Param{Name: name, Required: true}
	var typeNode, defaultNode *yaml.Node
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		switch key.Value {
		case "type":
			typeNode = value
		case "default":
			defaultNode = value
		default:
			return Param{}, parseErrorf(key.Line+lineOffset,
				"parameter %q: unknown field %q (expected \"type\" or \"default\")", name, key.Value)
		}
	}

	if typeNode == nil {
		return Param{}, parseErrorf(node.Line+lineOffset, "parameter %q: missing required field \"type\"", name)
	}
	param.Type = Type(typeNode.Value)
	if typeNode.Kind != yaml.ScalarNode || !param.Type.valid() {
		return Param{}, parseErrorf(typeNode.Line+lineOffset,
			"parameter %q: unknown type %q (expected one of %s)", name, typeNode.Value, joinTypes())
	}

	if defaultNode == nil {
		return param, nil
	}
	value, err := decodeDefault(param.Type, defaultNode)
	if err != nil {
		return Param{}, parseErrorf(defaultNode.Line+lineOffset, "parameter %q: default %v", name, err)
	}
	param.Default = value
	param.Required = false
	return param, nil
}

// Coerce converts a YAML node to the Go value implied by t — string, bool, int
// or []string — refusing anything YAML would otherwise silently convert. It is
// the same check applied to frontmatter defaults, exported so that project
// values files are validated identically.
func Coerce(t Type, node *yaml.Node) (any, error) { return decodeDefault(t, node) }

// decodeDefault converts a default node to the Go value implied by t, refusing
// anything YAML would otherwise coerce (a bare `yes` is not a string).
func decodeDefault(t Type, node *yaml.Node) (any, error) {
	switch t {
	case TypeString:
		if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
			return nil, fmt.Errorf("must be a string, got %s", describe(node))
		}
		return node.Value, nil
	case TypeBool:
		if node.Kind != yaml.ScalarNode || node.Tag != "!!bool" {
			return nil, fmt.Errorf("must be a bool, got %s", describe(node))
		}
		var v bool
		if err := node.Decode(&v); err != nil {
			return nil, fmt.Errorf("must be a bool, got %q", node.Value)
		}
		return v, nil
	case TypeInt:
		if node.Kind != yaml.ScalarNode || node.Tag != "!!int" {
			return nil, fmt.Errorf("must be an int, got %s", describe(node))
		}
		var v int
		if err := node.Decode(&v); err != nil {
			return nil, fmt.Errorf("must be an int, got %q", node.Value)
		}
		return v, nil
	case TypeList:
		if node.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("must be a list, got %s", describe(node))
		}
		items := make([]string, 0, len(node.Content))
		for _, item := range node.Content {
			if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
				return nil, fmt.Errorf("must be a list of strings, got %s in the list", describe(item))
			}
			items = append(items, item.Value)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown type %q", t)
	}
}

// describe names a node's YAML type the way a user would recognise it.
func describe(node *yaml.Node) string {
	switch node.Kind {
	case yaml.SequenceNode:
		return "a list"
	case yaml.MappingNode:
		return "a mapping"
	}
	switch node.Tag {
	case "!!str":
		return fmt.Sprintf("the string %q", node.Value)
	case "!!bool":
		return fmt.Sprintf("the bool %s", node.Value)
	case "!!int":
		return fmt.Sprintf("the int %s", node.Value)
	case "!!float":
		return fmt.Sprintf("the float %s", node.Value)
	case "!!null":
		return "null"
	default:
		return fmt.Sprintf("%q", node.Value)
	}
}

func joinTypes() string {
	names := make([]string, len(KnownTypes))
	for i, t := range KnownTypes {
		names[i] = string(t)
	}
	return strings.Join(names, ", ")
}

// splitFrontmatter locates the YAML frontmatter delimited by --- lines. It
// returns the offsets of the frontmatter content and of the body that follows
// the closing delimiter.
func splitFrontmatter(data []byte) (fmStart, fmEnd, bodyStart int, err error) {
	offset := 0
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		offset = 3
	}

	first, next, ok := cutLine(data[offset:])
	if !ok || next == 0 || string(trimCR(first)) != frontmatterDelimiter {
		return 0, 0, 0, &ParseError{Line: 1, Msg: "missing YAML frontmatter: the file must start with a --- line"}
	}
	fmStart = offset + next

	pos, line := fmStart, 2
	for pos < len(data) {
		cur, next, _ := cutLine(data[pos:])
		if string(trimCR(cur)) == frontmatterDelimiter {
			if next == 0 {
				return fmStart, pos, len(data), nil
			}
			return fmStart, pos, pos + next, nil
		}
		if next == 0 {
			break
		}
		pos += next
		line++
	}
	return 0, 0, 0, &ParseError{Line: line, Msg: "unterminated YAML frontmatter: no closing --- line"}
}

// cutLine splits off the first line of s. next is the offset just past the
// line's newline, or 0 when the line runs to the end of the input.
func cutLine(s []byte) (line []byte, next int, ok bool) {
	if len(s) == 0 {
		return nil, 0, false
	}
	if i := bytes.IndexByte(s, '\n'); i >= 0 {
		return s[:i], i + 1, true
	}
	return s, 0, true
}

func trimCR(s []byte) []byte { return bytes.TrimSuffix(s, []byte("\r")) }

// lineStartOffsets maps a 1-based frontmatter line number to its absolute
// offset in data. Index 0 is unused so lineStarts[n] is line n.
func lineStartOffsets(data []byte, fmStart, fmEnd int) []int {
	starts := []int{0, fmStart}
	for pos := fmStart; pos < fmEnd; {
		i := bytes.IndexByte(data[pos:fmEnd], '\n')
		if i < 0 {
			break
		}
		pos += i + 1
		starts = append(starts, pos)
	}
	return starts
}

// paramsBlockExtent returns the absolute byte range covering the params block,
// extended over the comment lines that introduce it and stopping short of the
// comment lines that introduce the following key — so excising it leaves every
// other author's comment where they put it.
func paramsBlockExtent(data []byte, lineStarts []int, fmEnd, keyLine, nextKeyLine int) (start, end int) {
	lineAt := func(n int) int {
		if n < 1 {
			return lineStarts[1]
		}
		if n >= len(lineStarts) {
			return fmEnd
		}
		return lineStarts[n]
	}

	startLine := keyLine
	for startLine > 1 && isCommentLine(data, lineAt(startLine-1), lineAt(startLine)) {
		startLine--
	}
	start = lineAt(startLine)

	end = fmEnd
	if nextKeyLine > 0 {
		endLine := nextKeyLine
		for endLine > keyLine+1 && isCommentOrBlankLine(data, lineAt(endLine-1), lineAt(endLine)) {
			endLine--
		}
		// Excising a block that both follows and precedes a blank separator
		// line would leave two of them behind. Absorb one.
		if startLine > 1 && isBlankLine(data, lineAt(startLine-1), lineAt(startLine)) &&
			isBlankLine(data, lineAt(endLine), lineAt(endLine+1)) {
			endLine++
		}
		end = lineAt(endLine)
	}
	return start, end
}

func isCommentLine(data []byte, start, end int) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data[start:end], " \t"), []byte("#"))
}

func isBlankLine(data []byte, start, end int) bool {
	return start < end && len(bytes.TrimSpace(data[start:end])) == 0
}

func isCommentOrBlankLine(data []byte, start, end int) bool {
	trimmed := bytes.TrimSpace(data[start:end])
	return len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("#"))
}
