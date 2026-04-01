package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type FileInfo struct {
	Path      string
	Name      string
	Size      int64
	ModTime   time.Time
	Score     float64
	Hash      string // SHA256, computed lazily
	DupOf     string // name of exact duplicate original
	NameDupOf string // name of name-similar file
}

// nameDupRe matches patterns like "file (1).pdf", "file (2).txt".
var nameDupRe = regexp.MustCompile(`^(.+?)\s*\((\d+)\)(\.[^.]*)?$`)

// stripCopySuffix returns the canonical name without a copy suffix.
// "report (1).pdf" -> "report.pdf", "report.pdf" -> "report.pdf"
func stripCopySuffix(name string) string {
	m := nameDupRe.FindStringSubmatch(name)
	if m == nil {
		return name
	}
	return m[1] + m[3] // base + ext
}

// isCopyVariant returns true if the name has a (N) copy suffix.
func isCopyVariant(name string) bool {
	return nameDupRe.MatchString(name)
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

	// Detect name duplicates.
	// Build a map from canonical name to list of indices.
	canonical := make(map[string][]int)
	for i, f := range files {
		canon := strings.ToLower(stripCopySuffix(f.Name))
		canonical[canon] = append(canonical[canon], i)
	}
	for _, indices := range canonical {
		if len(indices) < 2 {
			continue
		}
		// Find the "original" — the one without a (N) suffix, or the oldest.
		origIdx := indices[0]
		for _, idx := range indices {
			if !isCopyVariant(files[idx].Name) {
				origIdx = idx
				break
			}
		}
		for _, idx := range indices {
			if idx != origIdx {
				files[idx].NameDupOf = files[origIdx].Name
			}
		}
	}

	// Apply duplicate multiplier to score.
	for i := range files {
		if files[i].NameDupOf != "" {
			files[i].Score *= 1.5
		}
		// Exact duplicate multiplier (2.0) is applied later when hash is known.
	}

	// Sort: highest score first.
	// For name-duplicates with same canonical name: newer first, then (N) variant first.
	sort.Slice(files, func(i, j int) bool {
		if files[i].Score != files[j].Score {
			return files[i].Score > files[j].Score
		}
		// Same score: newer first.
		if !files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].ModTime.After(files[j].ModTime)
		}
		// Same age: copy variant first.
		ci := isCopyVariant(files[i].Name)
		cj := isCopyVariant(files[j].Name)
		if ci != cj {
			return ci
		}
		return files[i].Name < files[j].Name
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
