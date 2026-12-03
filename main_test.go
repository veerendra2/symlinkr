package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lastResult returns the most recently recorded result.
func lastResult(t *testing.T, stats *Stats) Result {
	t.Helper()
	if len(stats.Entries) == 0 || len(stats.Entries[len(stats.Entries)-1].Results) == 0 {
		t.Fatal("no results recorded")
	}
	entry := stats.Entries[len(stats.Entries)-1]
	return entry.Results[len(entry.Results)-1]
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "expand tilde",
			input:    "~/test",
			expected: filepath.Join(home, "test"),
		},
		{
			name:     "expand env var",
			input:    "$HOME/test",
			expected: filepath.Join(home, "test"),
		},
		{
			name:     "literal path",
			input:    "/usr/local/bin",
			expected: "/usr/local/bin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := expandPath(tt.input)
			if err != nil {
				t.Fatalf("expandPath() error = %v", err)
			}
			if result != tt.expected {
				t.Errorf("expandPath() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestConfigParsing(t *testing.T) {
	tmpDir := t.TempDir()
	rootDir := filepath.Join(tmpDir, "dotfiles")
	if err := os.Mkdir(rootDir, 0755); err != nil {
		t.Fatal(err)
	}

	configContent := `root_dir: ` + rootDir + `
force_overwrite: false

symlinks:
  - ~/.bashrc: bashrc
  - ~/.config/nvim: config/nvim
    recursive: true
`

	configPath := filepath.Join(tmpDir, "test.yaml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if cfg.RootDir != rootDir {
		t.Errorf("RootDir = %v, want %v", cfg.RootDir, rootDir)
	}

	if cfg.ForceOverwrite != false {
		t.Errorf("ForceOverwrite = %v, want false", cfg.ForceOverwrite)
	}

	if len(cfg.Symlinks) != 2 {
		t.Fatalf("len(Symlinks) = %v, want 2", len(cfg.Symlinks))
	}

	if cfg.Symlinks[1].Recursive != true {
		t.Errorf("Symlinks[1].Recursive = %v, want true", cfg.Symlinks[1].Recursive)
	}

	t.Run("reject path traversal", func(t *testing.T) {
		traversalConfig := `root_dir: ` + rootDir + `
symlinks:
  - ~/.evil: ../outside
`
		configPath := filepath.Join(tmpDir, "traversal.yaml")
		if err := os.WriteFile(configPath, []byte(traversalConfig), 0644); err != nil {
			t.Fatal(err)
		}

		_, err := LoadConfig(configPath)
		if err == nil {
			t.Error("LoadConfig() expected error for path traversal, got nil")
		}
	})
}

func TestResolveConfigPath(t *testing.T) {
	tests := []struct {
		name     string
		flagPath string
		files    []string
		dirs     []string
		expected string
	}{
		{name: "explicit path wins", flagPath: "custom.yaml", files: []string{"symlinkr.yaml"}, expected: "custom.yaml"},
		{name: "fallback to yml", flagPath: "", files: []string{"symlinkr.yml"}, expected: "symlinkr.yml"},
		{name: "yaml preferred over yml", flagPath: "", files: []string{"symlinkr.yaml", "symlinkr.yml"}, expected: "symlinkr.yaml"},
		{name: "default when neither exists", flagPath: "", files: nil, expected: "symlinkr.yaml"},
		{name: "directory named yaml does not block yml", flagPath: "", dirs: []string{"symlinkr.yaml"}, files: []string{"symlinkr.yml"}, expected: "symlinkr.yml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			t.Chdir(tmpDir)
			for _, d := range tt.dirs {
				if err := os.Mkdir(filepath.Join(tmpDir, d), 0755); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range tt.files {
				if err := os.WriteFile(filepath.Join(tmpDir, f), nil, 0644); err != nil {
					t.Fatal(err)
				}
			}

			if got := resolveConfigPath(tt.flagPath); got != tt.expected {
				t.Errorf("resolveConfigPath() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestSymlinkOperations(t *testing.T) {
	tmpDir := t.TempDir()

	sourceFile := filepath.Join(tmpDir, "source.txt")
	if err := os.WriteFile(sourceFile, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("create symlink", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dest.txt")
		stats := &Stats{}

		CreateSymlink(sourceFile, destFile, false, false, stats)

		info, err := os.Lstat(destFile)
		if err != nil {
			t.Fatal(err)
		}

		if info.Mode()&os.ModeSymlink == 0 {
			t.Error("destination is not a symlink")
		}

		if stats.Created != 1 {
			t.Errorf("stats.Created = %d, want 1", stats.Created)
		}
	})

	t.Run("skip existing correct symlink", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dest2.txt")
		stats := &Stats{}

		if err := os.Symlink(sourceFile, destFile); err != nil {
			t.Fatal(err)
		}

		CreateSymlink(sourceFile, destFile, false, false, stats)

		if stats.Unchanged != 1 {
			t.Errorf("stats.Unchanged = %d, want 1", stats.Unchanged)
		}
		if stats.Created != 0 {
			t.Errorf("stats.Created = %d, want 0 for an already correct symlink", stats.Created)
		}
	})

	t.Run("skip on existing non-symlink without force", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dest3.txt")
		if err := os.WriteFile(destFile, []byte("existing"), 0644); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}

		CreateSymlink(sourceFile, destFile, false, false, stats)

		if stats.Skipped != 1 {
			t.Errorf("stats.Skipped = %d, want 1", stats.Skipped)
		}
		if data, err := os.ReadFile(destFile); err != nil || string(data) != "existing" {
			t.Errorf("existing file was modified: %q, %v", data, err)
		}
	})

	t.Run("overwrite existing non-symlink with force", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dest4.txt")
		if err := os.WriteFile(destFile, []byte("existing"), 0644); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}

		CreateSymlink(sourceFile, destFile, true, false, stats)

		info, err := os.Lstat(destFile)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("expected %s to be symlink after force overwrite", destFile)
		}
		if stats.Created != 1 {
			t.Errorf("stats.Created = %d, want 1", stats.Created)
		}
	})
}

func TestRecursiveSymlinkOperations(t *testing.T) {
	tmpDir := t.TempDir()

	sourceDir := filepath.Join(tmpDir, "source")
	subDir := filepath.Join(sourceDir, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	file1 := filepath.Join(sourceDir, "file1.txt")
	file2 := filepath.Join(subDir, "file2.txt")
	if err := os.WriteFile(file1, []byte("content1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file2, []byte("content2"), 0644); err != nil {
		t.Fatal(err)
	}

	destDir := filepath.Join(tmpDir, "dest")

	t.Run("create recursive", func(t *testing.T) {
		stats := &Stats{}
		CreateRecursive(sourceDir, destDir, false, false, stats)

		destFile1 := filepath.Join(destDir, "file1.txt")
		destFile2 := filepath.Join(destDir, "sub", "file2.txt")

		info1, err := os.Lstat(destFile1)
		if err != nil || info1.Mode()&os.ModeSymlink == 0 {
			t.Errorf("expected %s to be symlink", destFile1)
		}

		info2, err := os.Lstat(destFile2)
		if err != nil || info2.Mode()&os.ModeSymlink == 0 {
			t.Errorf("expected %s to be symlink", destFile2)
		}

		if stats.Created != 2 {
			t.Errorf("stats.Created = %d, want 2", stats.Created)
		}
	})

	t.Run("remove recursive", func(t *testing.T) {
		stats := &Stats{}
		RemoveRecursive(sourceDir, destDir, false, stats)

		destFile1 := filepath.Join(destDir, "file1.txt")
		if _, err := os.Lstat(destFile1); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed", destFile1)
		}

		if stats.Removed != 2 {
			t.Errorf("stats.Removed = %d, want 2", stats.Removed)
		}
	})
}

func TestRemoveRecursivePreservesUnmanagedSymlinks(t *testing.T) {
	tmpDir := t.TempDir()
	sourceDir := filepath.Join(tmpDir, "source")
	destDir := filepath.Join(tmpDir, "dest")
	if err := os.MkdirAll(filepath.Join(sourceDir, "empty"), 0755); err != nil {
		t.Fatal(err)
	}

	sourceFile := filepath.Join(sourceDir, "managed")
	if err := os.WriteFile(sourceFile, []byte("managed"), 0644); err != nil {
		t.Fatal(err)
	}
	replacedSource := filepath.Join(sourceDir, "replaced")
	if err := os.WriteFile(replacedSource, []byte("replaced"), 0644); err != nil {
		t.Fatal(err)
	}
	unmanagedSource := filepath.Join(tmpDir, "unmanaged")
	if err := os.WriteFile(unmanagedSource, []byte("unmanaged"), 0644); err != nil {
		t.Fatal(err)
	}

	CreateRecursive(sourceDir, destDir, false, false, &Stats{})

	replacedLink := filepath.Join(destDir, "replaced")
	if err := os.Remove(replacedLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(unmanagedSource, replacedLink); err != nil {
		t.Fatal(err)
	}
	unmanagedLink := filepath.Join(destDir, "unmanaged")
	if err := os.Symlink(unmanagedSource, unmanagedLink); err != nil {
		t.Fatal(err)
	}

	stats := &Stats{}
	RemoveRecursive(sourceDir, destDir, false, stats)

	if _, err := os.Lstat(filepath.Join(destDir, "managed")); !os.IsNotExist(err) {
		t.Error("managed symlink was not removed")
	}
	if _, err := os.Lstat(unmanagedLink); err != nil {
		t.Errorf("unmanaged symlink was removed: %v", err)
	}
	if _, err := os.Lstat(replacedLink); err != nil {
		t.Errorf("symlink with an unmanaged target was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "empty")); err != nil {
		t.Errorf("empty destination directory was removed: %v", err)
	}
	if stats.Removed != 1 {
		t.Errorf("stats.Removed = %d, want 1", stats.Removed)
	}
	if stats.NotManaged != 1 {
		t.Errorf("stats.NotManaged = %d, want 1", stats.NotManaged)
	}
}

func TestRemoveSymlinkPreservesUnmanagedTarget(t *testing.T) {
	tmpDir := t.TempDir()

	sourceFile := filepath.Join(tmpDir, "source.txt")
	if err := os.WriteFile(sourceFile, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	foreignFile := filepath.Join(tmpDir, "foreign.txt")
	if err := os.WriteFile(foreignFile, []byte("foreign"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("absent", func(t *testing.T) {
		stats := &Stats{}
		RemoveSymlink(sourceFile, filepath.Join(tmpDir, "missing.txt"), false, stats)
		if stats.Absent != 1 {
			t.Errorf("stats.Absent = %d, want 1", stats.Absent)
		}
	})

	t.Run("not a symlink", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "regular.txt")
		if err := os.WriteFile(destFile, []byte("regular"), 0644); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}
		RemoveSymlink(sourceFile, destFile, false, stats)

		if stats.NotManaged != 1 {
			t.Errorf("stats.NotManaged = %d, want 1", stats.NotManaged)
		}
		if _, err := os.Lstat(destFile); err != nil {
			t.Errorf("regular file was removed: %v", err)
		}
	})

	t.Run("symlink to another target", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "foreign-link.txt")
		if err := os.Symlink(foreignFile, destFile); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}
		RemoveSymlink(sourceFile, destFile, false, stats)

		if stats.NotManaged != 1 {
			t.Errorf("stats.NotManaged = %d, want 1", stats.NotManaged)
		}
		if _, err := os.Lstat(destFile); err != nil {
			t.Errorf("symlink with a foreign target was removed: %v", err)
		}
	})

	t.Run("managed link", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "managed-link.txt")
		if err := os.Symlink(sourceFile, destFile); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}
		RemoveSymlink(sourceFile, destFile, false, stats)

		if stats.Removed != 1 {
			t.Errorf("stats.Removed = %d, want 1", stats.Removed)
		}
		if _, err := os.Lstat(destFile); !os.IsNotExist(err) {
			t.Errorf("managed link was not removed: %v", err)
		}
	})

	t.Run("dry run keeps the link", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dry-link.txt")
		if err := os.Symlink(sourceFile, destFile); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}
		RemoveSymlink(sourceFile, destFile, true, stats)

		if stats.Removed != 1 {
			t.Errorf("stats.Removed = %d, want 1", stats.Removed)
		}
		if _, err := os.Lstat(destFile); err != nil {
			t.Errorf("dry run removed the link: %v", err)
		}
	})
}

func TestSamePath(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}

	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{name: "identical", a: "/work/source/file", b: "/work/source/file", want: true},
		{name: "differing", a: "/work/source/file", b: "/work/source/other", want: false},
		{name: "cleaned", a: "/work/source/../source/file", b: "/work/source/file", want: true},
		{name: "relative vs absolute", a: filepath.Join("source", "file"), b: filepath.Join(cwd, "source", "file"), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := samePath(tt.a, tt.b); got != tt.want {
				t.Errorf("samePath(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

// ".." after a symlinked directory means the kernel's parent, not the lexical
// one, so ownership has to be decided by asking the filesystem.
func TestSameFileResolvesDotDotThroughSymlink(t *testing.T) {
	root := t.TempDir()
	dots := filepath.Join(root, "dots")
	other := filepath.Join(root, "other")
	for _, dir := range []string{dots, filepath.Join(other, "sub")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(other, "sub"), filepath.Join(dots, "hop")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rc"} {
		if err := os.WriteFile(filepath.Join(dots, name), []byte("dots"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(other, name), []byte("other"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	dest := filepath.Join(root, "dest")
	// Built by concatenation: filepath.Join would collapse ".." lexically.
	link := filepath.Join(dots, "hop") + string(filepath.Separator) + ".." + string(filepath.Separator) + "rc"
	target := resolveLinkTarget(dest, link)

	if sameFile(target, filepath.Join(dots, "rc")) {
		t.Errorf("sameFile(%q, dots/rc) = true, but the link resolves into other/", target)
	}
	if !sameFile(target, filepath.Join(other, "rc")) {
		t.Errorf("sameFile(%q, other/rc) = false, want true", target)
	}
}

// A dry run has to be safe to run against real dotfiles, so it must leave every
// kind of destination untouched while still reporting what it would do.
func TestCreateSymlinkDryRunLeavesDestinationUntouched(t *testing.T) {
	tmpDir := t.TempDir()
	sourceFile := filepath.Join(tmpDir, "source.txt")
	if err := os.WriteFile(sourceFile, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("missing destination stays missing", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dry-new.txt")
		stats := &Stats{}

		CreateSymlink(sourceFile, destFile, false, true, stats)

		if stats.Created != 1 {
			t.Errorf("stats.Created = %d, want 1", stats.Created)
		}
		if _, err := os.Lstat(destFile); !os.IsNotExist(err) {
			t.Errorf("dry run created %s", destFile)
		}
	})

	t.Run("forced replacement reports what it would delete", func(t *testing.T) {
		destFile := filepath.Join(tmpDir, "dry-forced.txt")
		if err := os.WriteFile(destFile, []byte("precious"), 0644); err != nil {
			t.Fatal(err)
		}
		stats := &Stats{}

		CreateSymlink(sourceFile, destFile, true, true, stats)

		if stats.Created != 1 {
			t.Errorf("stats.Created = %d, want 1", stats.Created)
		}
		if data, err := os.ReadFile(destFile); err != nil || string(data) != "precious" {
			t.Errorf("dry run modified %s: %q, %v", destFile, data, err)
		}
		if got := lastResult(t, stats).Reason; got != "replaced file" {
			t.Errorf("reason = %q, want %q", got, "replaced file")
		}
	})
}

func TestCreateSymlinkMissingSource(t *testing.T) {
	tmpDir := t.TempDir()
	destFile := filepath.Join(tmpDir, "dest.txt")
	stats := &Stats{}

	CreateSymlink(filepath.Join(tmpDir, "absent.txt"), destFile, false, false, stats)

	if stats.Missing != 1 {
		t.Errorf("stats.Missing = %d, want 1", stats.Missing)
	}
	if stats.Failed != 0 {
		t.Errorf("stats.Failed = %d, want 0", stats.Failed)
	}
	if _, err := os.Lstat(destFile); !os.IsNotExist(err) {
		t.Errorf("created %s despite a missing source", destFile)
	}
}

func TestCreateSymlinkForceReplaces(t *testing.T) {
	tmpDir := t.TempDir()
	sourceFile := filepath.Join(tmpDir, "source.txt")
	if err := os.WriteFile(sourceFile, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		prepare    func(t *testing.T, dest string)
		wantReason string
	}{
		{
			name: "file",
			prepare: func(t *testing.T, dest string) {
				if err := os.WriteFile(dest, []byte("existing"), 0644); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "replaced file",
		},
		{
			name: "directory",
			prepare: func(t *testing.T, dest string) {
				if err := os.MkdirAll(filepath.Join(dest, "nested"), 0755); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "replaced directory",
		},
		{
			name: "foreign symlink",
			prepare: func(t *testing.T, dest string) {
				if err := os.Symlink(filepath.Join(tmpDir, "elsewhere"), dest); err != nil {
					t.Fatal(err)
				}
			},
			wantReason: "replaced symlink",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			destFile := filepath.Join(tmpDir, "force-"+strings.ReplaceAll(tt.name, " ", "-"))
			tt.prepare(t, destFile)
			stats := &Stats{}

			CreateSymlink(sourceFile, destFile, true, false, stats)

			if stats.Created != 1 {
				t.Fatalf("stats.Created = %d, want 1", stats.Created)
			}
			if got := lastResult(t, stats).Reason; got != tt.wantReason {
				t.Errorf("reason = %q, want %q", got, tt.wantReason)
			}
			link, err := os.Readlink(destFile)
			if err != nil {
				t.Fatalf("destination is not a symlink: %v", err)
			}
			if link != sourceFile {
				t.Errorf("link target = %q, want %q", link, sourceFile)
			}
		})
	}
}

func TestCreateRecursiveDryRunLeavesDestinationUntouched(t *testing.T) {
	tmpDir := t.TempDir()
	sourceDir := filepath.Join(tmpDir, "source")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "file.txt"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	destDir := filepath.Join(tmpDir, "dest")
	stats := &Stats{}

	CreateRecursive(sourceDir, destDir, false, true, stats)

	if stats.Created != 1 {
		t.Errorf("stats.Created = %d, want 1", stats.Created)
	}
	if _, err := os.Lstat(destDir); !os.IsNotExist(err) {
		t.Errorf("dry run created %s", destDir)
	}
}

func TestCreateRecursiveMissingSourceIsMissingNotFailed(t *testing.T) {
	tmpDir := t.TempDir()
	destDir := filepath.Join(tmpDir, "dest")
	stats := &Stats{}

	CreateRecursive(filepath.Join(tmpDir, "absent"), destDir, false, false, stats)

	if stats.Missing != 1 {
		t.Errorf("stats.Missing = %d, want 1", stats.Missing)
	}
	if stats.Failed != 0 {
		t.Errorf("stats.Failed = %d, want 0", stats.Failed)
	}
	if _, err := os.Lstat(destDir); !os.IsNotExist(err) {
		t.Errorf("created %s despite a missing source", destDir)
	}
}

// A relative root_dir used to leave source paths relative, and os.Symlink
// stores a relative target against the destination's directory, so the link
// pointed somewhere else entirely.
func TestExpandPathsMakesSourceAbsolute(t *testing.T) {
	root := t.TempDir()
	dotfiles := filepath.Join(root, "dotfiles")
	if err := os.MkdirAll(dotfiles, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dotfiles, "bashrc"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(root)

	cfg := &Config{
		RootDir: "dotfiles",
		Symlinks: []Symlink{
			{Dest: filepath.Join(root, "dest"), Source: "bashrc"},
		},
	}
	if err := cfg.expandPaths(); err != nil {
		t.Fatalf("expandPaths() error = %v", err)
	}

	if !filepath.IsAbs(cfg.Symlinks[0].Source) {
		t.Errorf("source = %q, want an absolute path", cfg.Symlinks[0].Source)
	}
	if want := filepath.Join(dotfiles, "bashrc"); cfg.Symlinks[0].Source != want {
		t.Errorf("source = %q, want %q", cfg.Symlinks[0].Source, want)
	}
}
