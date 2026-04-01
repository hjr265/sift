package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type CommitResult struct {
	Applied    int
	Skipped    int
	Errors     []string
	MovedDests []string // unique destinations that had successful moves
}

func CommitActions(dir string, state *State, cfg *Config, moveResolutions map[string]MoveResolution) CommitResult {
	var result CommitResult
	movedTo := make(map[string]bool)

	for name, d := range state.Decisions {
		path := filepath.Join(dir, name)

		if _, err := os.Stat(path); os.IsNotExist(err) {
			result.Skipped++
			continue
		}

		// For tagged files, resolve to the tag's action.
		action := d.Action
		dest := d.Dest
		if action == ActionTag && d.Tag != "" {
			if res, ok := state.TagResolutions[d.Tag]; ok {
				action = res.Action
				dest = res.Dest
			} else {
				// Unresolved tag — skip.
				continue
			}
		}

		var err error
		switch action {
		case ActionTrash:
			err = TrashFile(path)
		case ActionDelete:
			err = os.Remove(path)
		case ActionMove:
			res := moveResolutions[name]
			if res == ResLeave {
				// User chose to leave the file in place.
				continue
			}
			err = moveFileWithResolution(path, dest, res)
			if err == nil {
				movedTo[dest] = true
			}
		case ActionKeep, ActionSkip:
			// Nothing to do on disk.
		default:
			continue
		}

		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", name, err))
		} else {
			result.Applied++
		}
	}

	// Auto-add new destinations to favorites.
	for dest := range movedTo {
		if cfg.AddFavorite(dest) {
			result.MovedDests = append(result.MovedDests, dest)
		}
	}
	if len(result.MovedDests) > 0 {
		SaveConfig(*cfg)
	}

	return result
}

func moveFileWithResolution(src, dest string, res MoveResolution) error {
	dest = expandHome(dest)
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}

	destPath := filepath.Join(dest, filepath.Base(src))

	if fileExists(destPath) {
		switch res {
		case ResOverwrite:
			if err := os.Remove(destPath); err != nil {
				return err
			}
		case ResRename:
			destPath = uniqueName(destPath)
		default:
			// Default to rename for safety if no resolution was set.
			destPath = uniqueName(destPath)
		}
	}

	err := os.Rename(src, destPath)
	if err == nil {
		return nil
	}

	// Fall back to copy+delete for cross-device moves.
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) && errors.Is(linkErr.Err, syscall.EXDEV) {
		return copyAndDelete(src, destPath)
	}
	return err
}

func uniqueName(path string) string {
	ext := filepath.Ext(path)
	base := path[:len(path)-len(ext)]
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !fileExists(candidate) {
			return candidate
		}
	}
}

func copyAndDelete(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY, info.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		os.Remove(dst)
		return err
	}
	out.Close()
	in.Close()

	return os.Remove(src)
}

func FormatCommitResult(r CommitResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Applied %d actions.", r.Applied)
	if r.Skipped > 0 {
		fmt.Fprintf(&b, " Skipped %d missing files.", r.Skipped)
	}
	for _, e := range r.Errors {
		fmt.Fprintf(&b, "\n  Error: %s", e)
	}
	return b.String()
}
