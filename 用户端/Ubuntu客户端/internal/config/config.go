package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the local service configuration.
type Config struct {
	ListenAddr    string `yaml:"listen_addr"`
	CloudBaseURL  string `yaml:"cloud_base_url"`
	DataDir       string `yaml:"data_dir"`
	WebDir        string `yaml:"web_dir"`
	RetentionDays int    `yaml:"retention_days"`
	VNCURL        string `yaml:"vnc_url"`
	DSHBin        string `yaml:"dsh_bin"`
	WorkspaceDir  string `yaml:"workspace_dir"`
}

// Default returns production-oriented defaults.
func Default() Config {
	return Config{
		ListenAddr:    ":8088",
		CloudBaseURL:  "https://api.datanexus-agent.com",
		DataDir:       "/var/lib/browser-agent",
		WebDir:        "/opt/browser-agent/web",
		RetentionDays: 3,
		VNCURL:        "http://127.0.0.1:6080",
		DSHBin:        "dsh",
		WorkspaceDir:  "/var/lib/browser-agent/workspace",
	}
}

// Load reads a YAML config file. A missing file yields defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, cfg.Validate()
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg, cfg.Validate()
}

// Validate rejects configurations the service cannot run with.
func (c Config) Validate() error {
	if c.ListenAddr == "" {
		return errors.New("listen_addr is required")
	}
	if c.DataDir == "" {
		return errors.New("data_dir is required")
	}
	if c.WebDir == "" {
		return errors.New("web_dir is required")
	}
	if c.RetentionDays < 0 {
		return errors.New("retention_days must be >= 0")
	}
	for name, raw := range map[string]string{
		"cloud_base_url": c.CloudBaseURL,
		"vnc_url":        c.VNCURL,
	} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("%s is invalid: %q", name, raw)
		}
	}
	return nil
}
