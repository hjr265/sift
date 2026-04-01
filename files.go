package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type FileInfo struct {
	Path    string
	Name    string
	Size    int64
	ModTime time.Time
	Score   float64
}

func ScanDir(dir string) ([]FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var files []FileInfo

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if e.Name() == ".sift.json" {
			continue
		}

		info, err := e.Info()
		if err != nil {
			continue
		}

		ageDays := now.Sub(info.ModTime()).Hours() / 24
		if ageDays < 0 {
			ageDays = 0
		}
		sizeMB := float64(info.Size()) / (1024 * 1024)

		f := FileInfo{
			Path:    filepath.Join(dir, e.Name()),
			Name:    e.Name(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Score:   ageDays * sizeMB,
		}
		files = append(files, f)
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Score > files[j].Score
	})

	return files, nil
}

func FormatSize(b int64) string {
	const (
		kb = 1024
		mb = kb * 1024
		gb = mb * 1024
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func FormatAge(t time.Time) string {
	days := int(time.Since(t).Hours() / 24)
	switch {
	case days == 0:
		return "today"
	case days == 1:
		return "1 day ago"
	case days < 30:
		return fmt.Sprintf("%d days ago", days)
	case days < 365:
		months := days / 30
		if months == 1 {
			return "1 month ago"
		}
		return fmt.Sprintf("%dmo ago", months)
	default:
		years := days / 365
		if years == 1 {
			return "1 year ago"
		}
		return fmt.Sprintf("%dy ago", years)
	}
}
