package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SyncConfig holds DNS-based sync settings.
type SyncConfig struct {
	Domain       string `json:"domain"`
	ZoneID       string `json:"zone_id"`
	Prefix       string `json:"prefix"`
	AgeRecipient string `json:"age_recipient"`
}

// Config holds the application configuration.
type Config struct {
	Buckets []Bucket    `json:"buckets"`
	Sync    *SyncConfig `json:"sync,omitempty"`
}

// DefaultConfig returns a config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		Buckets: []Bucket{
			{
				Name:        "versions",
				Description: "Software version strings, build identifiers, rebase tracking, and release notes",
				Keywords:    []string{"version", "rebase", "release", "build", "deploy", "iv10", "iv11"},
				SubBuckets: []SubBucket{
					{Name: "d-rebase", Description: "D-rebase version strings and tracking", Keywords: []string{"d rebase", "d-rebase", "drebase"}},
					{Name: "p-rebase", Description: "P-rebase version strings and tracking", Keywords: []string{"p rebase", "p-rebase", "prebase"}},
				},
			},
			{
				Name:        "todo",
				Description: "Tasks, reminders, and things to follow up on",
				Type:        BucketTypeTask,
				Keywords:    []string{"todo", "task", "reminder", "fixme", "hack"},
			},
			{
				Name:        "inbox",
				Description: "Uncategorized notes that don't fit other buckets",
				Keywords:    nil,
			},
		},
	}
}

// Load reads config from the given path. Returns default config if file doesn't exist.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes config to disk as JSON.
func Save(cfg Config, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// FindBucket returns the bucket with the given name, or nil if not found.
func (c Config) FindBucket(name string) *Bucket {
	for i := range c.Buckets {
		if c.Buckets[i].Name == name {
			return &c.Buckets[i]
		}
	}
	return nil
}
