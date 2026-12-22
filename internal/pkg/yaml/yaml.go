// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

// Package yaml wraps sigs.k8s.io/yaml.
package yaml

import (
	k8syaml "sigs.k8s.io/yaml"
)

// Marshal marshals obj to YAML.
func Marshal(obj any) ([]byte, error) { return k8syaml.Marshal(obj) }

// Unmarshal unmarshals YAML into obj.
func Unmarshal(yamlBytes []byte, obj any) error { return k8syaml.Unmarshal(yamlBytes, obj) }

func UnmarshalStrict(yamlBytes []byte, obj any) error {
	return k8syaml.UnmarshalStrict(yamlBytes, obj)
}
