package main

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	DefaultDir        string      `toml:"default_dir"`
	SkipResurfaceDays int         `toml:"skip_resurface_days"`
	DefaultDeleteMode string      `toml:"default_delete_mode"`
	Favorites         favorites   `toml:"favorites"`
	FileManager       fileManager `toml:"file_manager"`
}

type fileManager struct {
	Enabled bool   `toml:"enabled"`
	Command string `toml:"command"`
}

type favorites struct {
	Destinations []string `toml:"destinations"`
}

func DefaultConfig() Config {
	return Config{
		DefaultDir:        "~/Downloads",
		SkipResurfaceDays: 30,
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

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sift", "config.toml")
}

func SaveConfig(cfg Config) error {
	path := configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(cfg)
}

func (cfg *Config) AddFavorite(dest string) bool {
	expanded := expandHome(dest)
	for _, d := range cfg.Favorites.Destinations {
		if expandHome(d) == expanded {
			return false
		}
	}
	cfg.Favorites.Destinations = append(cfg.Favorites.Destinations, compactHome(dest))
	return true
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

func compactHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if len(path) >= len(home) && path[:len(home)] == home {
		return "~" + path[len(home):]
	}
	return path
}
