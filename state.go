package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Action string

const (
	ActionKeep   Action = "keep"
	ActionTrash  Action = "trash"
	ActionDelete Action = "delete"
	ActionMove   Action = "move"
	ActionSkip   Action = "skip"
	ActionTag    Action = "tag"
)

type Decision struct {
	Action    Action    `json:"action"`
	Tag       string    `json:"tag,omitempty"`
	Dest      string    `json:"dest,omitempty"`
	DecidedAt time.Time `json:"decided_at"`
}

type TagResolution struct {
	Action Action `json:"action"`
	Dest   string `json:"dest,omitempty"`
}

type State struct {
	Decisions      map[string]Decision      `json:"decisions"`
	Tags           map[string][]string      `json:"tags"`
	TagResolutions map[string]TagResolution  `json:"tag_resolutions"`
	RecentTags     []string                 `json:"recent_tags"`
}

func NewState() *State {
	return &State{
		Decisions:      make(map[string]Decision),
		Tags:           make(map[string][]string),
		TagResolutions: make(map[string]TagResolution),
	}
}

func statePath(dir string) string {
	return filepath.Join(dir, ".sift.json")
}

func LoadState(dir string) (*State, error) {
	path := statePath(dir)

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return NewState(), nil
	}
	if err != nil {
		return nil, err
	}

	s := NewState()
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	return s, nil
}

func SaveState(dir string, s *State) error {
	path := statePath(dir)

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
