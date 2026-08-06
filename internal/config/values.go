package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// File is a parsed project values file — by convention
// `.claude/skill-params.yaml`. One file serves every skill in the project, so
// it is keyed by skill name:
//
//	linear-dev-loop:
//	  branch_prefix: "feat/"
//	  auto_merge: false
//	code-review:
//	  reviewer: alice
//
// Values are kept as YAML nodes rather than decoded eagerly: the skill's own
// parameter declarations decide what each one has to be, and reporting a type
// mismatch needs the node's line number.
type File struct {
	path   string
	skills map[string]map[string]*yaml.Node
}

// Path returns the file the values were loaded from.
func (f *File) Path() string { return f.path }

// Values returns the values declared for the named skill, and whether the file
// mentions it at all.
func (f *File) Values(skill string) (map[string]*yaml.Node, bool) {
	values, ok := f.skills[skill]
	return values, ok
}

// Load reads and parses a values file.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	file.path = path
	return file, nil
}

// Parse parses the contents of a values file.
func Parse(data []byte) (*File, error) {
	file := &File{skills: map[string]map[string]*yaml.Node{}}

	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if len(root.Content) == 0 {
		return file, nil // empty file: no values for anyone
	}

	mapping := root.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: values file must be a mapping of skill name to values", mapping.Line)
	}

	for i := 0; i+1 < len(mapping.Content); i += 2 {
		nameNode, valuesNode := mapping.Content[i], mapping.Content[i+1]
		if _, seen := file.skills[nameNode.Value]; seen {
			return nil, fmt.Errorf("line %d: duplicate entry for skill %q", nameNode.Line, nameNode.Value)
		}
		if valuesNode.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("line %d: values for skill %q must be a mapping of parameter name to value",
				valuesNode.Line, nameNode.Value)
		}

		values := make(map[string]*yaml.Node, len(valuesNode.Content)/2)
		for j := 0; j+1 < len(valuesNode.Content); j += 2 {
			key, value := valuesNode.Content[j], valuesNode.Content[j+1]
			if _, seen := values[key.Value]; seen {
				return nil, fmt.Errorf("line %d: skill %q declares %q twice", key.Line, nameNode.Value, key.Value)
			}
			values[key.Value] = value
		}
		file.skills[nameNode.Value] = values
	}
	return file, nil
}
