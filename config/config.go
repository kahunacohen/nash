// Package config stores where the songs folder is, in $XDG_CONFIG_HOME/nash/config.yaml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// EnvDir is the environment variable that overrides the configured songs folder.
const EnvDir = "NASH_DIR"

// Config is the content of config.yaml.
type Config struct {
	SongsDir string `yaml:"songs_dir"`
}

// Path returns the config file path.
func Path() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "nash", "config.yaml"), nil
}

// Load reads the config file. A missing file gives an empty Config.
func Load() (Config, error) {
	var c Config
	p, err := Path()
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", p, err)
	}
	return c, nil
}

// Save writes the config file, creating its folder.
func Save(c Config) (string, error) {
	p, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return "", err
	}
	return p, os.WriteFile(p, data, 0o644)
}

// SongsDir resolves the songs folder: flag value, then NASH_DIR, then the config file.
func SongsDir(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	if env := os.Getenv(EnvDir); env != "" {
		return filepath.Abs(env)
	}
	c, err := Load()
	if err != nil {
		return "", err
	}
	if c.SongsDir == "" {
		return "", errors.New("no songs folder is set: run `nash init <dir>`, or use --dir or NASH_DIR")
	}
	return c.SongsDir, nil
}
