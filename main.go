package main

import (
	"flag"
	"fmt"
	"os"
)

var (
	version   = "dev"
	revision  = "none"
	date      = "unknown"
	buildUser = "unknown"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "", "Config file path")
	flag.StringVar(&configPath, "c", "", "Config file path (shorthand)")
	remove := flag.Bool("r", false, "Remove mode (uninstall)")
	force := flag.Bool("f", false, "Force overwrite existing files")
	dryRun := flag.Bool("dry-run", false, "Preview changes without executing")
	verbose := flag.Bool("verbose", false, "Show per-item details")
	flag.BoolVar(verbose, "V", false, "Show per-item details (shorthand)")
	showVersion := flag.Bool("version", false, "Show version information")
	flag.BoolVar(showVersion, "v", false, "Show version information (shorthand)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "symlinkr - Declarative symlink manager\n\n")
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  symlinkr [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fmt.Fprintf(os.Stderr, "  -c, --config <path>  Config file path (default: symlinkr.yaml or symlinkr.yml)\n")
		fmt.Fprintf(os.Stderr, "  -r                   Uninstall mode (remove all symlinks)\n")
		fmt.Fprintf(os.Stderr, "  -f                   Force overwrite existing files\n")
		fmt.Fprintf(os.Stderr, "      --dry-run        Preview changes without applying them\n")
		fmt.Fprintf(os.Stderr, "  -V, --verbose        List every link instead of only the summary\n")
		fmt.Fprintf(os.Stderr, "  -v, --version        Show version information\n\n")
		fmt.Fprintf(os.Stderr, "Examples:\n")
		fmt.Fprintf(os.Stderr, "  symlinkr                              # Apply config, print a summary\n")
		fmt.Fprintf(os.Stderr, "  symlinkr -V                           # Apply config, list every link\n")
		fmt.Fprintf(os.Stderr, "  symlinkr --dry-run                    # Preview changes, apply nothing\n")
		fmt.Fprintf(os.Stderr, "  symlinkr --config ~/dotfiles.yaml     # Custom config\n")
		fmt.Fprintf(os.Stderr, "  symlinkr -f                           # Force overwrite\n")
		fmt.Fprintf(os.Stderr, "  symlinkr -r                           # Uninstall\n")
		fmt.Fprintf(os.Stderr, "  symlinkr -r --dry-run                 # Preview uninstall\n")
	}

	flag.Parse()

	if *showVersion {
		fmt.Printf("symlinkr %s (commit: %s, built at: %s by %s)\n", version, revision, date, buildUser)
		os.Exit(0)
	}

	cfg, err := LoadConfig(resolveConfigPath(configPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	forceMode := *force
	if cfg.ForceOverwrite && !forceMode {
		forceMode = true
	}

	stats := &Stats{}
	mode := ModeApply

	if *remove {
		mode = ModeRemove
		runRemoveMode(cfg, *dryRun, stats)
	} else {
		runApplyMode(cfg, forceMode, *dryRun, stats)
	}

	renderer := NewRenderer(os.Stdout, os.Stderr)
	detailed := *verbose || *dryRun
	if detailed {
		renderer.Details(stats, mode, *dryRun)
	}
	renderer.Failures(stats, mode, *dryRun)
	renderer.Summary(stats, mode, *dryRun, detailed)

	if stats.Failed > 0 {
		os.Exit(1)
	}
}

// resolveConfigPath returns flagPath if set, otherwise symlinkr.yaml if it
// exists, then symlinkr.yml. When neither exists it returns symlinkr.yaml,
// so the missing-config error stays the same.
func resolveConfigPath(flagPath string) string {
	if flagPath != "" {
		return flagPath
	}

	if info, err := os.Stat("symlinkr.yaml"); err == nil && info.Mode().IsRegular() {
		return "symlinkr.yaml"
	}

	if info, err := os.Stat("symlinkr.yml"); err == nil && info.Mode().IsRegular() {
		return "symlinkr.yml"
	}

	return "symlinkr.yaml"
}

func runApplyMode(cfg *Config, force, dryRun bool, stats *Stats) {
	for _, entry := range cfg.Symlinks {
		stats.beginEntry(entry.Dest, entry.Source, entry.Recursive)
		if entry.Recursive {
			CreateRecursive(entry.Source, entry.Dest, force, dryRun, stats)
		} else {
			CreateSymlink(entry.Source, entry.Dest, force, dryRun, stats)
		}
	}
}

func runRemoveMode(cfg *Config, dryRun bool, stats *Stats) {
	for _, entry := range cfg.Symlinks {
		stats.beginEntry(entry.Dest, entry.Source, entry.Recursive)
		if entry.Recursive {
			RemoveRecursive(entry.Source, entry.Dest, dryRun, stats)
		} else {
			RemoveSymlink(entry.Source, entry.Dest, dryRun, stats)
		}
	}
}
