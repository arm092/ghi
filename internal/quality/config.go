package quality

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type RuleConfig struct {
	Severity string `json:"severity"`
	Style    string `json:"style,omitempty"`
}

type Config struct {
	Version int                   `json:"version"`
	Exclude []string              `json:"exclude"`
	Rules   map[string]RuleConfig `json:"rules"`
}

var defaultRules = map[string]RuleConfig{
	"naming_type":         {Severity: "off"},
	"naming_member":       {Severity: "off"},
	"naming_variable":     {Severity: "off"},
	"naming_namespace":    {Severity: "off"},
	"naming_file":         {Severity: "off"},
	"file_organization":   {Severity: "off"},
	"unused_import":       {Severity: "error"},
	"unused_local":        {Severity: "error"},
	"unused_parameter":    {Severity: "warning"},
	"unreachable":         {Severity: "error"},
	"empty_catch":         {Severity: "warning"},
	"identical_condition": {Severity: "warning"},
	"identical_branch":    {Severity: "warning"},
	"naming":              {Severity: "warning", Style: "camel"},
}

func loadConfig(root string) (Config, error) {
	config := Config{Version: 1, Exclude: []string{".git/**", ".ghi/**", "vendor/**", "bin/**", "node_modules/**", "tests/fixtures/**"}, Rules: map[string]RuleConfig{}}
	for name, rule := range defaultRules {
		config.Rules[name] = rule
	}
	data, err := os.ReadFile(filepath.Join(root, "quality.json"))
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return Config{}, err
	}
	var supplied Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&supplied); err != nil {
		return Config{}, fmt.Errorf("invalid quality.json: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Config{}, fmt.Errorf("invalid quality.json: trailing data")
	}
	if supplied.Version != 1 {
		return Config{}, fmt.Errorf("unsupported quality.json version %d", supplied.Version)
	}
	for name, rule := range supplied.Rules {
		if _, ok := defaultRules[name]; !ok {
			return Config{}, fmt.Errorf("unknown rule %q", name)
		}
		if rule.Severity == "" {
			rule.Severity = config.Rules[name].Severity
		}
		switch rule.Severity {
		case "error", "warning", "off":
		default:
			return Config{}, fmt.Errorf("invalid severity for %q", name)
		}
		if name == "naming" {
			if rule.Style != "" && rule.Style != "camel" && rule.Style != "snake" {
				return Config{}, fmt.Errorf("invalid naming style")
			}
		} else if rule.Style != "" {
			return Config{}, fmt.Errorf("style only applies to naming")
		}
		if rule.Style == "" {
			rule.Style = config.Rules[name].Style
		}
		config.Rules[name] = rule
	}
	for _, pattern := range supplied.Exclude {
		if pattern == "" || filepath.IsAbs(pattern) || strings.Contains(pattern, "..") {
			return Config{}, fmt.Errorf("invalid exclusion pattern %q", pattern)
		}
		if _, err := path.Match(strings.TrimSuffix(pattern, "/**"), "candidate"); err != nil {
			return Config{}, fmt.Errorf("invalid exclusion pattern %q: %w", pattern, err)
		}
		config.Exclude = append(config.Exclude, filepath.ToSlash(pattern))
	}
	return config, nil
}

func (c Config) excluded(rel string) bool {
	rel = filepath.ToSlash(rel)
	for _, pattern := range c.Exclude {
		if strings.HasSuffix(pattern, "/**") {
			prefix := strings.TrimSuffix(pattern, "/**")
			if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
				return true
			}
		}
		if matched, _ := path.Match(pattern, rel); matched {
			return true
		}
	}
	return false
}
