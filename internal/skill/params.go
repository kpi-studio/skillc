package skill

import "fmt"

// Type is one of the parameter types skillc understands. The set is
// deliberately small: anything richer belongs in the skill body, not in the
// frontmatter.
type Type string

// The parameter types supported in v1. Nested structures and maps are
// deliberately absent.
const (
	TypeString Type = "string"
	TypeBool   Type = "bool"
	TypeInt    Type = "int"
	TypeList   Type = "list"
)

// KnownTypes lists every supported type, in declaration order, for error
// messages.
var KnownTypes = []Type{TypeString, TypeBool, TypeInt, TypeList}

func (t Type) valid() bool {
	for _, known := range KnownTypes {
		if t == known {
			return true
		}
	}
	return false
}

// Param is a single typed parameter declared in a skill template's
// frontmatter.
//
// Default holds the declared default, already converted to the Go type implied
// by Type: string, bool, int or []string. It is nil when Required is true.
type Param struct {
	Name     string
	Type     Type
	Default  any
	Required bool
	// Line is the 1-based line in the source file where the parameter is
	// declared, for error reporting.
	Line int
}

// Params is the ordered set of parameters a template declares. Order follows
// the frontmatter, so rendering and diagnostics stay stable.
type Params []Param

// Get returns the parameter with the given name.
func (p Params) Get(name string) (Param, bool) {
	for _, param := range p {
		if param.Name == name {
			return param, true
		}
	}
	return Param{}, false
}

// Names returns the parameter names in declaration order.
func (p Params) Names() []string {
	names := make([]string, len(p))
	for i, param := range p {
		names[i] = param.Name
	}
	return names
}

// Required returns the parameters that have no default and so must be supplied
// at instantiation time.
func (p Params) Required() Params {
	var required Params
	for _, param := range p {
		if param.Required {
			required = append(required, param)
		}
	}
	return required
}

// ParseError is a parse failure anchored to a line in the source file.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

func parseErrorf(line int, format string, args ...any) *ParseError {
	return &ParseError{Line: line, Msg: fmt.Sprintf(format, args...)}
}
