package main

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	DefaultDir        string   `toml:"default_dir"`
	SkipResurfaceDays int      `toml:"skip_resurface_days"`
	MaxHashFileSizeMB int      `toml:"max_hash_file_size_mb"`
	DefaultDeleteMode string   `toml:"default_delete_mode"`
	Favorites         favorites `toml:"favorites"`
}

type favorites struct {
	Destinations []string `toml:"destinations"`
}

func DefaultConfig() Config {
	return Config{
		DefaultDir:        "~/Downloads",
		SkipResurfaceDays: 30,
		MaxHashFileSizeMB: 500,
		DefaultDeleteMode: "trash",
	}
}

func LoadConfig() Config {
	cfg := DefaultConfig()

	home, err := os.UserHomeDir()
	if err != nil {
		return cfg
	}

	path := filepath.Join(home, ".config", "sift", "config.toml")
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg
	}

	return cfg
}

func expandHome(path string) string {
	if len(path) < 2 || path[:2] != "~/" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[2:])
}
