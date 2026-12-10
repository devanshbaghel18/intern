package prompts

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed *.prompt.md *.schema.json
var FS embed.FS

// Template bundles a versioned prompt template and its strict output JSON Schema.
type Template struct {
	Name    string
	Version string
	System  string
	Schema  json.RawMessage
}

var registry = map[string]string{
	"profile_extraction":      "v1",
	"resume_analysis":         "v1",
	"resume_job_matching":     "v1",
	"resume_tailoring":        "v1",
	"cover_letter_generation": "v1",
	"answer_generation":       "v1",
	"question_classification": "v1",
}

// Load retrieves a version-controlled prompt template and JSON Schema by name.
func Load(name string) (Template, error) {
	ver, ok := registry[name]
	if !ok {
		return Template{}, fmt.Errorf("unknown prompt template %q", name)
	}
	sysBytes, err := FS.ReadFile(name + ".prompt.md")
	if err != nil {
		return Template{}, fmt.Errorf("read prompt %s: %w", name, err)
	}
	schemaBytes, err := FS.ReadFile(name + ".schema.json")
	if err != nil {
		return Template{}, fmt.Errorf("read schema %s: %w", name, err)
	}
	return Template{
		Name:    name,
		Version: ver,
		System:  string(sysBytes),
		Schema:  json.RawMessage(schemaBytes),
	}, nil
}

// Names returns all registered prompt template names.
func Names() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	return out
}
