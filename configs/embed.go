package configs

import _ "embed"

// ExamplePolicyYAML embeds policy.example.yaml so `gdg --init-config` works from any working directory.
//
//go:embed policy.example.yaml
var ExamplePolicyYAML []byte
