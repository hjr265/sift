package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// TrashFile moves a file to the FreeDesktop.org trash.
func TrashFile(path string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	trashFiles := filepath.Join(home, ".local", "share", "Trash", "files")
	trashInfo := filepath.Join(home, ".local", "share", "Trash", "info")

	if err := os.MkdirAll(trashFiles, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(trashInfo, 0700); err != nil {
		return err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	base := filepath.Base(path)
	destFile := filepath.Join(trashFiles, base)
	destInfo := filepath.Join(trashInfo, base+".trashinfo")

	// Handle name collisions in trash.
	for i := 1; fileExists(destFile); i++ {
		ext := filepath.Ext(base)
		name := base[:len(base)-len(ext)]
		destFile = filepath.Join(trashFiles, fmt.Sprintf("%s.%d%s", name, i, ext))
		destInfo = filepath.Join(trashInfo, fmt.Sprintf("%s.%d%s.trashinfo", name, i, ext))
	}

	infoContent := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		absPath,
		time.Now().Format("2006-01-02T15:04:05"),
	)

	if err := os.WriteFile(destInfo, []byte(infoContent), 0600); err != nil {
		return err
	}

	if err := os.Rename(absPath, destFile); err != nil {
		os.Remove(destInfo)
		return err
	}

	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
