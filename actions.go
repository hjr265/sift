package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CommitResult struct {
	Applied int
	Skipped int
	Errors  []string
}

func CommitActions(dir string, state *State) CommitResult {
	var result CommitResult

	for name, d := range state.Decisions {
		path := filepath.Join(dir, name)

		if _, err := os.Stat(path); os.IsNotExist(err) {
			result.Skipped++
			continue
		}

		var err error
		switch d.Action {
		case ActionTrash:
			err = TrashFile(path)
		case ActionDelete:
			err = os.Remove(path)
		case ActionKeep:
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

	return result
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
