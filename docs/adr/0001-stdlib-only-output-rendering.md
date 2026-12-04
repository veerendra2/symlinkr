# Stdlib-only output rendering

The CLI output needs column alignment, an arrow, status glyphs and color, which is the kind of work usually delegated to a styling library. We render it with the standard library alone: `fmt` padding for columns, ANSI escape constants for color, and `os.Stdout.Stat()` + `ModeCharDevice` for TTY detection. Symlinkr's product story is a dependency-free single binary you can drop into a dotfiles repo, and the whole renderer is under a hundred lines, so a styling dependency would cost more than it saves.

## Considered Options

- `golang.org/x/term` for TTY and width detection: `os.Stdout.Stat()` covers TTY detection on linux and darwin, which are the only release targets.
- `fatih/color` / `muesli/termenv`: handle `NO_COLOR` and color degradation, which we get from a handful of environment checks.
- `lipgloss` / `jedib0t/go-pretty`: full layout engines, disproportionate for four padded columns.
