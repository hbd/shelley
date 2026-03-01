package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
}

type fileConfig struct {
	APIKey  string `toml:"api_key"`
	BaseURL string `toml:"base_url"`
	Model   string `toml:"model"`
}

func Load() (Config, error) {
	cfg := Config{
		BaseURL: "https://inference.baseten.co/v1",
		Model:   "zai-org/GLM-5",
	}

	// Load from config file first (lower priority)
	if home, err := os.UserHomeDir(); err == nil {
		path := filepath.Join(home, ".config", "shelley", "config.toml")
		if data, err := os.ReadFile(path); err == nil {
			var fc fileConfig
			if err := toml.Unmarshal(data, &fc); err == nil {
				if fc.APIKey != "" {
					cfg.APIKey = fc.APIKey
				}
				if fc.BaseURL != "" {
					cfg.BaseURL = fc.BaseURL
				}
				if fc.Model != "" {
					cfg.Model = fc.Model
				}
			}
		}
	}

	// Env vars override file config
	for _, key := range []string{"SHELLEY_API_KEY", "BASETEN_API_KEY", "OPENAI_API_KEY"} {
		if v := os.Getenv(key); v != "" {
			cfg.APIKey = v
			break
		}
	}
	if url := os.Getenv("SHELLEY_BASE_URL"); url != "" {
		cfg.BaseURL = url
	}
	if model := os.Getenv("SHELLEY_MODEL"); model != "" {
		cfg.Model = model
	}

	if cfg.APIKey == "" {
		return cfg, fmt.Errorf("no API key found: set SHELLEY_API_KEY, OPENAI_API_KEY, or BASETEN_API_KEY, or add api_key to ~/.config/shelley/config.toml")
	}

	return cfg, nil
}
