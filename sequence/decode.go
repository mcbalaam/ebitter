// Package sequence compiles YAML scenarios into independently runnable,
// sequential operations. Loading validates configuration without starting work.
package sequence

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Decode strictly decodes an operation's mapping into config. Unknown struct
// fields and duplicate mapping keys, including nested keys, are errors. A nil
// node means an empty mapping. Config should be a pointer to a configuration
// struct; YAML tags define its accepted fields.
func Decode(node *yaml.Node, config any) error {
	if node == nil {
		node = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("expected configuration mapping")
	}
	if err := validateYAML(node, make(map[*yaml.Node]bool)); err != nil {
		return err
	}
	data, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	return decoder.Decode(config)
}

// Validate the original node tree as well as decoded structs: yaml.Node fields
// intentionally defer decoding, and would otherwise hide duplicate keys.
func validateYAML(node *yaml.Node, visiting map[*yaml.Node]bool) error {
	if node == nil {
		return fmt.Errorf("nil YAML node")
	}
	if visiting[node] {
		return fmt.Errorf("cyclic YAML alias")
	}
	visiting[node] = true
	defer delete(visiting, node)
	if node.Kind == yaml.AliasNode {
		return validateYAML(node.Alias, visiting)
	}
	if node.Kind == yaml.MappingNode {
		if len(node.Content)%2 != 0 {
			return fmt.Errorf("invalid YAML mapping")
		}
		keys := make(map[string]bool, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode {
				return fmt.Errorf("mapping keys must be scalars at line %d", key.Line)
			}
			if keys[key.Value] {
				return fmt.Errorf("duplicate key %q at line %d", key.Value, key.Line)
			}
			keys[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := validateYAML(child, visiting); err != nil {
			return err
		}
	}
	return nil
}

// Every invocation receives its own tree. Factories and validators may retain
// or modify their input without changing the compiled script or other runners.
func cloneNode(node *yaml.Node) *yaml.Node {
	return cloneYAML(node, make(map[*yaml.Node]*yaml.Node))
}

func cloneYAML(node *yaml.Node, copies map[*yaml.Node]*yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if copy, ok := copies[node]; ok {
		return copy
	}
	copy := *node
	copies[node] = &copy
	if node.Content != nil {
		copy.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			copy.Content[i] = cloneYAML(child, copies)
		}
	}
	copy.Alias = cloneYAML(node.Alias, copies)
	return &copy
}
