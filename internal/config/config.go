package config

import (
	"os"

	"go.yaml.in/yaml/v4"
)

type Config struct {
	Version int     `yaml:"version"`
	Layers  []Layer `yaml:"layers"`
}

type Layer struct {
	Name          string   `yaml:"name"`
	Path          string   `yaml:"path"`
	ForbidImports []string `yaml:"forbid_imports"`
	RequireFiles  []string `yaml:"require_files"`
	FixHint       string   `yaml:"fix_hint"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}
