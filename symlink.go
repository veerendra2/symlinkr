package main

import (
	"io/fs"
	"os"
	"path/filepath"
)

// resolveLinkTarget resolves a relative symlink target against the directory
// holding the link. It deliberately does not clean the result: collapsing ".."
// lexically is wrong when an earlier component is a symlink, so that is left to
// sameFile, which asks the kernel.
func resolveLinkTarget(dest, link string) string {
	if filepath.IsAbs(link) {
		return link
	}
	return filepath.Dir(dest) + string(filepath.Separator) + link
}

// sameFile reports whether a link target and the configured source are the same
// filesystem object. Comparing stat results lets the kernel resolve ".." and
// symlinked directories, which string cleaning gets wrong: with /dots/hop
// pointing at /other/sub, the target /dots/hop/../rc is /other/rc, not
// /dots/rc. When either side is missing there is no object to compare, so the
// paths are compared as written.
func sameFile(target, source string) bool {
	targetInfo, targetErr := os.Stat(target)
	sourceInfo, sourceErr := os.Stat(source)
	if targetErr == nil && sourceErr == nil {
		return os.SameFile(targetInfo, sourceInfo)
	}
	return samePath(target, source)
}

// samePath reports whether two paths name the same location. Config paths are
// cleaned but not made absolute, so one side of a comparison can be relative
// while the other is not; comparing them as written would call a valid link
// unmanaged and refuse to touch it.
func samePath(a, b string) bool {
	aAbs, aErr := filepath.Abs(a)
	bAbs, bErr := filepath.Abs(b)
	if aErr != nil || bErr != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return aAbs == bAbs
}

// CreateSymlink makes dest a symlink to source and records what happened.
func CreateSymlink(source, dest string, force, dryRun bool, stats *Stats) {
	if _, err := os.Lstat(source); err != nil {
		if os.IsNotExist(err) {
			stats.record(Result{Dest: dest, Source: source, Status: StatusMissing, Reason: "source not found"})
			return
		}
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: err.Error()})
		return
	}

	// reason describes what this create replaces. A dry run would otherwise
	// show a destructive -f replacement as a plain "create".
	var reason string

	destInfo, err := os.Lstat(dest)
	switch {
	case err == nil && destInfo.Mode()&os.ModeSymlink != 0:
		link, readErr := os.Readlink(dest)
		if readErr != nil {
			stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: readErr.Error()})
			return
		}
		if sameFile(resolveLinkTarget(dest, link), source) {
			stats.record(Result{Dest: dest, Source: source, Status: StatusUnchanged})
			return
		}
		reason = "replaced symlink"
		if !dryRun {
			if rmErr := os.Remove(dest); rmErr != nil {
				stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: rmErr.Error()})
				return
			}
		}

	case err == nil:
		if !force {
			stats.record(Result{Dest: dest, Source: source, Status: StatusSkipped, Reason: "dest exists, use -f"})
			return
		}
		reason = "replaced file"
		if destInfo.IsDir() {
			reason = "replaced directory"
		}
		if !dryRun {
			if rmErr := os.RemoveAll(dest); rmErr != nil {
				stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: rmErr.Error()})
				return
			}
		}

	case os.IsNotExist(err):

	default:
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: err.Error()})
		return
	}

	if dryRun {
		stats.record(Result{Dest: dest, Source: source, Status: StatusCreated, Reason: reason})
		return
	}

	if mkErr := os.MkdirAll(filepath.Dir(dest), 0755); mkErr != nil {
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: mkErr.Error()})
		return
	}
	if linkErr := os.Symlink(source, dest); linkErr != nil {
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: linkErr.Error()})
		return
	}

	stats.record(Result{Dest: dest, Source: source, Status: StatusCreated, Reason: reason})
}

// CreateRecursive mirrors sourceDir into destDir with one symlink per file.
// Directories are created but not reported: the output is about links.
func CreateRecursive(sourceDir, destDir string, force, dryRun bool, stats *Stats) {
	walkErr := filepath.WalkDir(sourceDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// An absent source directory is the same user mistake as an absent
			// source file, and both are reported as missing rather than failed.
			if path == sourceDir && os.IsNotExist(err) {
				stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusMissing, Reason: "source not found"})
				return nil
			}
			stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: err.Error()})
			return nil
		}

		relPath, relErr := filepath.Rel(sourceDir, path)
		if relErr != nil {
			stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: relErr.Error()})
			return nil
		}
		destPath := filepath.Join(destDir, relPath)

		if d.IsDir() {
			if dryRun {
				return nil
			}
			if mkErr := os.MkdirAll(destPath, 0755); mkErr != nil {
				stats.record(Result{Dest: destPath, Source: path, Status: StatusFailed, Reason: mkErr.Error()})
			}
			return nil
		}

		CreateSymlink(path, destPath, force, dryRun, stats)
		return nil
	})

	if walkErr != nil {
		stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: walkErr.Error()})
	}
}

// RemoveSymlink deletes dest only when it is a managed link pointing at
// source. Anything else is reported and left untouched.
func RemoveSymlink(source, dest string, dryRun bool, stats *Stats) {
	info, err := os.Lstat(dest)
	if os.IsNotExist(err) {
		stats.record(Result{Dest: dest, Source: source, Status: StatusAbsent})
		return
	}
	if err != nil {
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: err.Error()})
		return
	}
	if info.Mode()&os.ModeSymlink == 0 {
		stats.record(Result{Dest: dest, Source: source, Status: StatusNotManaged, Reason: "not a symlink"})
		return
	}

	link, readErr := os.Readlink(dest)
	if readErr != nil {
		stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: readErr.Error()})
		return
	}
	if !sameFile(resolveLinkTarget(dest, link), source) {
		stats.record(Result{Dest: dest, Source: source, Status: StatusNotManaged, Reason: "points elsewhere"})
		return
	}

	if !dryRun {
		if rmErr := os.Remove(dest); rmErr != nil {
			stats.record(Result{Dest: dest, Source: source, Status: StatusFailed, Reason: rmErr.Error()})
			return
		}
	}

	stats.record(Result{Dest: dest, Source: source, Status: StatusRemoved})
}

// RemoveRecursive removes managed links for the files currently in sourceDir.
// The walk only decides which destinations are worth looking at; RemoveSymlink
// revalidates each one immediately before deleting it, so a destination that
// changes mid-run is left alone.
func RemoveRecursive(sourceDir, destDir string, dryRun bool, stats *Stats) {
	type candidate struct {
		source string
		dest   string
	}
	var candidates []candidate

	walkErr := filepath.WalkDir(sourceDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: err.Error()})
			return nil
		}

		relPath, relErr := filepath.Rel(sourceDir, path)
		if relErr != nil {
			stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: relErr.Error()})
			return nil
		}
		if d.IsDir() {
			return nil
		}

		candidates = append(candidates, candidate{source: path, dest: filepath.Join(destDir, relPath)})
		return nil
	})

	if walkErr != nil {
		stats.record(Result{Dest: destDir, Source: sourceDir, Status: StatusFailed, Reason: walkErr.Error()})
	}

	for _, c := range candidates {
		RemoveSymlink(c.source, c.dest, dryRun, stats)
	}
}
