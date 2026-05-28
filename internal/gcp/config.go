package gcp

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	BillingProject string   `json:"billing_project"`
	BillingDataset string   `json:"billing_dataset"`
	Projects       []string `json:"projects"`
}

func LoadConfig() (Config, string, error) {
	// 1. Check local directory
	localPath := ".gcp-ai.json"
	if _, err := os.Stat(localPath); err == nil {
		return loadFromFile(localPath)
	}

	// 2. Check home directory
	home, err := os.UserHomeDir()
	if err == nil {
		homePath := filepath.Join(home, ".gcp-ai.json")
		if _, err := os.Stat(homePath); err == nil {
			return loadFromFile(homePath)
		}
	}

	return Config{}, "", os.ErrNotExist
}

func loadFromFile(path string) (Config, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, "", err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, "", err
	}
	return cfg, path, nil
}

func SaveConfig(cfg Config, local bool) (string, error) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}

	var path string
	if local {
		path = ".gcp-ai.json"
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, ".gcp-ai.json")
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return "", err
	}
	return path, nil
}
