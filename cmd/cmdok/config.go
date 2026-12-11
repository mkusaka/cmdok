package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Config struct {
	Rules []Rule `yaml:"rules"`
}

type Rule struct {
	Command    string   `yaml:"command"`
	ArgsPrefix []string `yaml:"argsPrefix,omitempty"`
	UnlessArgs []string `yaml:"unlessArgs,omitempty"` // skip the rule if any arg is one of these (or "<flag>=...")
	Agent      string   `yaml:"agent,omitempty"`
	Action     string   `yaml:"action,omitempty"` // deny (default) | warn
	Reason     string   `yaml:"reason,omitempty"`
	Suggest    string   `yaml:"suggest,omitempty"`
}

func (r Rule) matches(name string, args []string, agent string) bool {
	if r.Command != name || (r.Agent != "" && r.Agent != agent) || len(args) < len(r.ArgsPrefix) {
		return false
	}
	for i, a := range r.ArgsPrefix {
		if args[i] != a {
			return false
		}
	}
	for _, arg := range args[len(r.ArgsPrefix):] {
		for _, u := range r.UnlessArgs {
			if arg == u || strings.HasPrefix(arg, u+"=") {
				return false
			}
		}
	}
	return true
}

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

func configPath() string {
	if p := os.Getenv("CMDOK_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "cmdok", "config.yaml")
	}
	return filepath.Join(home(), ".config", "cmdok", "config.yaml")
}

func shimDir() string {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "cmdok", "shims")
	}
	return filepath.Join(home(), ".local", "share", "cmdok", "shims")
}

// loadConfig returns an empty config when the file does not exist.
func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i, r := range c.Rules {
		if err := validCommand(r.Command); err != nil {
			return nil, fmt.Errorf("%s: rules[%d].command: %w", path, i, err)
		}
		if r.Action != "" && r.Action != "deny" && r.Action != "warn" {
			return nil, fmt.Errorf("%s: rules[%d].action must be deny or warn", path, i)
		}
	}
	return &c, nil
}

func validCommand(name string) error {
	if name == "" || name == "." || name == ".." || name == "cmdok" || strings.ContainsRune(name, '/') {
		return fmt.Errorf("invalid command name %q", name)
	}
	return nil
}

// ponytail: rewriting drops YAML comments; edit the file by hand if you keep comments.
func saveConfig(path string, c *Config) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
