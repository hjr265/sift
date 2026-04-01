# sift

Is your `~/Downloads` more cluttered than a junk drawer at a hoarder's garage sale? But you're not quite unhinged enough to `rm -rf` it? Then this is the tool you need.

Sift is a terminal UI for triaging cluttered directories -- one file at a time, like sorting a stack of papers into piles and putting each pile away. It works on any directory, but let's be honest, it was built for `~/Downloads`.

## Install

```bash
go install github.com/hjr265/sift@latest
```

## Usage

```bash
sift                  # defaults to ~/Downloads
sift ~/Downloads
sift /path/to/messy/folder
```

Sift presents files one at a time, scored by age and size (biggest, oldest junk first). For each file, pick an action:

| Key | Action |
|-----|--------|
| `D` | Trash (recoverable) |
| `X` | Permanent delete |
| `M` | Move (opens destination picker) |
| `K` | Keep (never show again) |
| `S` | Skip (resurface after 30 days) |
| `T` | Tag (group files into piles) |
| `R` | Re-apply last used tag |
| `:` | Open commands menu |
| `Q` | Done sorting |
| `Esc` | Save and quit (resume later) |

Nothing touches disk until you confirm at the summary screen.

## Layout

Two-pane layout: file card on the left, live stats and tag piles on the right.

```
╭──────────────────────────────┬────────────────────────╮
│                              │ Tags                   │
│  ~ Possible duplicate of:    │                        │
│    report-final.pdf          │ taxes-2024   5  890MB  │
│                              │ work         3  120MB  │
│  report-final (1).pdf        │                        │
│  2.3 MB  8mo ago             │ Stats                  │
│                              │                        │
│  File 3 of 47                │ Remaining  44          │
│                              │ Decided     3          │
│                              │                        │
│                              │ Trash    2  1.2 GB     │
│                              │ Keep     1  340 KB     │
├──────────────────────────────┴────────────────────────┤
│  [D] Trash  [X] Delete  [M] Move  [K] Keep  ...       │
╰───────────────────────────────────────────────────────╯
```

## Features

- **Tagging** -- Group related files into piles (e.g. "taxes-2024"), then decide what to do with the whole pile at once (move, trash, delete, keep).
- **Duplicate detection** -- Triggered via the commands menu (`:`). Groups files by size, hashes only candidates, and marks exact duplicates with a warning banner. Name-similar duplicates (e.g. `file.pdf` and `file (1).pdf`) are detected automatically at scan time.
- **Destination picker** -- Fuzzy-searchable list of favorites and `~/` subdirectories. Optionally integrates with external file managers (ranger, yazi, lf, nnn).
- **Conflict resolution** -- When moving a file to a destination where it already exists, choose to leave it, overwrite, or rename the copy.
- **Session persistence** -- State is saved to `.sift.json` in the target directory. Quit with `Esc` and resume later. Skipped files resurface after a configurable number of days.
- **Commands menu** -- Press `:` during triage to scan for duplicates, sort by size or age, clear skips, or export a session report.

## Configuration

Sift reads `~/.config/sift/config.toml`:

```toml
default_dir = "~/Downloads"
skip_resurface_days = 30
default_delete_mode = "trash"

[favorites]
destinations = [
    "~/Documents",
    "~/Projects",
    "~/Archive",
]

[file_manager]
enabled = true
command = "ranger"   # or "yazi", "lf", "nnn"
```

## How It Works

1. **Scan** -- Reads the target directory, scores each file by `age_days * size_mb`, and sorts highest first.
2. **Triage** -- Present files one at a time. Each action is recorded as a decision.
3. **Tag resolution** -- After triage, decide what to do with each tag pile.
4. **Summary** -- Review all decisions before anything touches disk.
5. **Commit** -- Execute all actions (trash, delete, move) in one pass.

## License

MIT
