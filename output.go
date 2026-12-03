package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Status is the outcome recorded for one link in one run.
type Status int

const (
	StatusCreated Status = iota
	StatusUnchanged
	StatusSkipped
	StatusMissing
	StatusFailed
	StatusRemoved
	StatusAbsent
	StatusNotManaged
)

// Mode selects which statuses a summary reports.
type Mode int

const (
	ModeApply Mode = iota
	ModeRemove
)

// maxColumnWidth caps the destination and source columns so one long path
// cannot push every arrow off to the right.
const maxColumnWidth = 40

const (
	ansiReset  = "\x1b[0m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiBlue   = "\x1b[34m"
)

var statusWords = map[Status]string{
	StatusCreated:    "created",
	StatusUnchanged:  "unchanged",
	StatusSkipped:    "skipped",
	StatusMissing:    "missing",
	StatusFailed:     "failed",
	StatusRemoved:    "removed",
	StatusAbsent:     "absent",
	StatusNotManaged: "not managed",
}

var dryRunWords = map[Status]string{
	StatusCreated:    "create",
	StatusUnchanged:  "unchanged",
	StatusSkipped:    "skip",
	StatusMissing:    "missing",
	StatusFailed:     "fail",
	StatusRemoved:    "remove",
	StatusAbsent:     "absent",
	StatusNotManaged: "not managed",
}

var statusGlyphs = map[Status]string{
	StatusCreated:    "✓",
	StatusUnchanged:  "•",
	StatusSkipped:    "⊘",
	StatusMissing:    "⚠",
	StatusFailed:     "✗",
	StatusRemoved:    "-",
	StatusAbsent:     "○",
	StatusNotManaged: "⊘",
}

var statusColors = map[Status]string{
	StatusCreated:    ansiGreen,
	StatusUnchanged:  ansiBlue,
	StatusSkipped:    ansiYellow,
	StatusMissing:    ansiYellow,
	StatusFailed:     ansiRed,
	StatusRemoved:    ansiGreen,
	StatusAbsent:     ansiYellow,
	StatusNotManaged: ansiYellow,
}

// dryRunActionable lists the statuses that describe a change a real run would
// make, so a dry-run summary can say "to create" instead of "create".
var dryRunActionable = map[Status]bool{
	StatusCreated: true,
	StatusSkipped: true,
	StatusRemoved: true,
}

// Result is what happened to one destination during one run.
type Result struct {
	Dest   string
	Source string
	Status Status
	Reason string
}

// EntryResult groups the results belonging to one config entry. Recursive
// entries have one result per file, non-recursive entries have exactly one.
type EntryResult struct {
	Dest      string
	Source    string
	Recursive bool
	Results   []Result
}

// Stats accumulates results for a whole run.
type Stats struct {
	Created    int
	Unchanged  int
	Skipped    int
	Missing    int
	Failed     int
	Removed    int
	Absent     int
	NotManaged int

	Entries []EntryResult
	open    int
}

// beginEntry opens a new group; every result recorded afterwards joins it.
func (s *Stats) beginEntry(dest, source string, recursive bool) {
	s.Entries = append(s.Entries, EntryResult{Dest: dest, Source: source, Recursive: recursive})
	s.open = len(s.Entries) - 1
}

// record appends a result to the open group and bumps its counter.
func (s *Stats) record(res Result) {
	if len(s.Entries) == 0 {
		s.beginEntry(res.Dest, res.Source, false)
	}
	s.Entries[s.open].Results = append(s.Entries[s.open].Results, res)

	switch res.Status {
	case StatusCreated:
		s.Created++
	case StatusUnchanged:
		s.Unchanged++
	case StatusSkipped:
		s.Skipped++
	case StatusMissing:
		s.Missing++
	case StatusFailed:
		s.Failed++
	case StatusRemoved:
		s.Removed++
	case StatusAbsent:
		s.Absent++
	case StatusNotManaged:
		s.NotManaged++
	}
}

func (s *Stats) count(status Status) int {
	switch status {
	case StatusCreated:
		return s.Created
	case StatusUnchanged:
		return s.Unchanged
	case StatusSkipped:
		return s.Skipped
	case StatusMissing:
		return s.Missing
	case StatusFailed:
		return s.Failed
	case StatusRemoved:
		return s.Removed
	case StatusAbsent:
		return s.Absent
	case StatusNotManaged:
		return s.NotManaged
	}
	return 0
}

// stream is one output stream plus its own color decision. Color is decided
// per stream so that redirecting one of them to a file keeps that file free of
// escape codes, which a single decision taken from stdout cannot guarantee.
type stream struct {
	w     io.Writer
	home  string
	color bool
}

func newStream(w io.Writer, home string) stream {
	return stream{w: w, home: home, color: colorEnabled(os.Getenv, isTerminal(w))}
}

// Renderer writes the human-facing output. Detail lines go to out, failures go
// to errs so they survive any amount of piping.
type Renderer struct {
	out  stream
	errs stream
}

// NewRenderer builds a renderer for the given streams, enabling color on each
// one only when that stream is a terminal and the environment allows it.
func NewRenderer(w, errW io.Writer) *Renderer {
	home, _ := os.UserHomeDir()
	return &Renderer{out: newStream(w, home), errs: newStream(errW, home)}
}

// colorEnabled applies the usual conventions: NO_COLOR wins, CLICOLOR_FORCE
// overrides a non-terminal, a dumb terminal disables color.
func colorEnabled(getenv func(string) string, tty bool) bool {
	if getenv("NO_COLOR") != "" {
		return false
	}
	if v := getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if getenv("TERM") == "dumb" {
		return false
	}
	return tty
}

// isTerminal reports whether w is a character device. A redirected stream is a
// file or a pipe, so this is enough to keep escape codes out of logs. It does
// accept /dev/null, which is only ever true for a stream whose bytes are being
// thrown away.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// print and printf write the report. Terminal write errors are not actionable,
// so they are deliberately dropped.
func (s stream) print(args ...any)              { _, _ = fmt.Fprintln(s.w, args...) }
func (s stream) printf(format string, a ...any) { _, _ = fmt.Fprintf(s.w, format, a...) }

// abbrev shortens a path under the home directory to start with "~".
func (s stream) abbrev(path string) string {
	if s.home == "" {
		return path
	}
	if path == s.home {
		return "~"
	}
	if strings.HasPrefix(path, s.home+string(filepath.Separator)) {
		return "~" + path[len(s.home):]
	}
	return path
}

func (s stream) word(status Status, dryRun bool) string {
	if dryRun {
		if word, ok := dryRunWords[status]; ok {
			return word
		}
	}
	return statusWords[status]
}

func (s stream) paint(text, color string) string {
	if !s.color || color == "" {
		return text
	}
	return color + text + ansiReset
}

func (s stream) statusTag(status Status, dryRun bool, width int) string {
	return fmt.Sprintf("%s %-*s", s.paint(statusGlyphs[status], statusColors[status]), width, s.word(status, dryRun))
}

func (s stream) linkLine(res Result, mode Mode, statusW, destW, sourceW int, dryRun bool) string {
	line := fmt.Sprintf("  %s  %-*s  %s %-*s",
		s.statusTag(res.Status, dryRun, statusW),
		destW, s.abbrev(res.Dest),
		s.paint(arrowFor(mode), ansiDim), sourceW, s.abbrev(res.Source))
	if res.Reason != "" {
		line += "  " + s.paint("("+res.Reason+")", ansiDim)
	}
	return strings.TrimRight(line, " ")
}

// relPath is a child's path relative to its entry destination.
func (s stream) relPath(base, dest string) string {
	rel, err := filepath.Rel(base, dest)
	if err != nil {
		return s.abbrev(dest)
	}
	return rel
}

// arrowFor points from destination to source when applying, and back again
// when removing.
func arrowFor(mode Mode) string {
	if mode == ModeRemove {
		return "←"
	}
	return "→"
}

// columns sizes the status, destination and source columns for a whole run so
// arrows line up everywhere. Recursive entries print a directory header sized
// from the entry itself, so the entry paths set the widths.
func (r *Renderer) columns(stats *Stats, dryRun bool) (statusW, destW, sourceW int) {
	for _, entry := range stats.Entries {
		for _, res := range entry.Results {
			statusW = max(statusW, len(r.out.word(res.Status, dryRun)))
		}
		destW = max(destW, len(r.out.abbrev(entry.Dest)))
		sourceW = max(sourceW, len(r.out.abbrev(entry.Source)))
	}
	return statusW, min(destW, maxColumnWidth), min(sourceW, maxColumnWidth)
}

// columnsFor sizes the columns from the results themselves. Failures print the
// full path of each link, which for a recursive entry is longer than the entry
// directory, so they cannot reuse the detail widths.
func (r *Renderer) columnsFor(results []Result, dryRun bool) (statusW, destW, sourceW int) {
	for _, res := range results {
		statusW = max(statusW, len(r.out.word(res.Status, dryRun)))
		destW = max(destW, len(r.out.abbrev(res.Dest)))
		sourceW = max(sourceW, len(r.out.abbrev(res.Source)))
	}
	return statusW, min(destW, maxColumnWidth), min(sourceW, maxColumnWidth)
}

// Details writes one line per link. A recursive entry states its directory
// mapping once in a header, then lists each file relative to it.
func (r *Renderer) Details(stats *Stats, mode Mode, dryRun bool) {
	out := r.out
	statusW, destW, sourceW := r.columns(stats, dryRun)
	wrote := false

	for _, entry := range stats.Entries {
		if !entry.Recursive {
			for _, res := range entry.Results {
				if res.Status == StatusFailed {
					continue
				}
				out.print(out.linkLine(res, mode, statusW, destW, sourceW, dryRun))
				wrote = true
			}
			continue
		}

		if wrote {
			out.print()
		}
		header := fmt.Sprintf("  %-*s  %s %-*s  %s",
			destW, out.abbrev(entry.Dest),
			out.paint(arrowFor(mode), ansiDim), sourceW, out.abbrev(entry.Source),
			out.paint("(recursive)", ansiDim))
		out.print(strings.TrimRight(header, " "))
		wrote = true

		childW := 0
		for _, res := range entry.Results {
			if res.Status == StatusFailed {
				continue
			}
			if n := len(out.relPath(entry.Dest, res.Dest)); n > childW {
				childW = n
			}
		}
		for _, res := range entry.Results {
			if res.Status == StatusFailed {
				continue
			}
			line := fmt.Sprintf("    %s  %-*s",
				out.statusTag(res.Status, dryRun, statusW), childW, out.relPath(entry.Dest, res.Dest))
			if res.Reason != "" {
				line += "  " + out.paint("("+res.Reason+")", ansiDim)
			}
			out.print(strings.TrimRight(line, " "))
		}
	}
}

// Failures writes failed links to the error stream. It runs at every
// verbosity level: a failure the user cannot see is a bug.
func (r *Renderer) Failures(stats *Stats, mode Mode, dryRun bool) {
	var failed []Result
	for _, entry := range stats.Entries {
		for _, res := range entry.Results {
			if res.Status == StatusFailed {
				failed = append(failed, res)
			}
		}
	}
	if len(failed) == 0 {
		return
	}

	// Failed links widen the detail columns when they need to. A recursive child
	// prints its full path, which is longer than the entry directory the detail
	// widths are measured from, so the entry widths alone would leave the arrows
	// of two failures in different columns.
	statusW, destW, sourceW := r.columns(stats, dryRun)
	failedStatusW, failedDestW, failedSourceW := r.columnsFor(failed, dryRun)
	statusW = max(statusW, failedStatusW)
	destW = max(destW, failedDestW)
	sourceW = max(sourceW, failedSourceW)

	for _, res := range failed {
		r.errs.print(r.errs.linkLine(res, mode, statusW, destW, sourceW, dryRun))
	}
}

// Summary writes the one-line result summary plus any hints.
func (r *Renderer) Summary(stats *Stats, mode Mode, dryRun, spaced bool) {
	out := r.out
	if spaced {
		out.print()
	}

	order := []Status{StatusCreated, StatusUnchanged, StatusSkipped, StatusMissing, StatusFailed}
	if mode == ModeRemove {
		order = []Status{StatusRemoved, StatusAbsent, StatusNotManaged, StatusFailed}
	}

	var parts []string
	for _, status := range order {
		n := stats.count(status)
		if n == 0 {
			continue
		}
		word := out.word(status, dryRun)
		if dryRun && dryRunActionable[status] {
			word = "to " + word
		}
		parts = append(parts, fmt.Sprintf("%s %d %s", out.paint(statusGlyphs[status], statusColors[status]), n, word))
	}

	if len(parts) == 0 {
		out.print("nothing to do")
		return
	}
	out.print(strings.Join(parts, "  "))

	if mode == ModeApply && stats.Skipped > 0 {
		if stats.Skipped == 1 {
			out.print("\nhint: 1 destination already exists and was left alone, use -f to overwrite")
		} else {
			out.printf("\nhint: %d destinations already exist and were left alone, use -f to overwrite\n", stats.Skipped)
		}
	}
}
