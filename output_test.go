package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const fixtureHome = "/home/u"

func fixtureApplyStats() *Stats {
	stats := &Stats{}

	stats.beginEntry("/home/u/.bashrc", "/home/u/projects/dotfiles/bashrc", false)
	stats.record(Result{Dest: "/home/u/.bashrc", Source: "/home/u/projects/dotfiles/bashrc", Status: StatusCreated})

	stats.beginEntry("/home/u/.gitconfig", "/home/u/projects/dotfiles/gitconfig", false)
	stats.record(Result{Dest: "/home/u/.gitconfig", Source: "/home/u/projects/dotfiles/gitconfig", Status: StatusCreated})

	stats.beginEntry("/home/u/.tmux.conf", "/home/u/projects/dotfiles/tmux.conf", false)
	stats.record(Result{
		Dest:   "/home/u/.tmux.conf",
		Source: "/home/u/projects/dotfiles/tmux.conf",
		Status: StatusSkipped,
		Reason: "dest exists, use -f",
	})

	stats.beginEntry("/home/u/.zshrc", "/home/u/projects/dotfiles/zshrc", false)
	stats.record(Result{
		Dest:   "/home/u/.zshrc",
		Source: "/home/u/projects/dotfiles/zshrc",
		Status: StatusMissing,
		Reason: "source not found",
	})

	stats.beginEntry("/home/u/.config/nvim", "/home/u/projects/dotfiles/config/nvim", true)
	stats.record(Result{Dest: "/home/u/.config/nvim/init.lua", Source: "/home/u/projects/dotfiles/config/nvim/init.lua", Status: StatusCreated})
	stats.record(Result{Dest: "/home/u/.config/nvim/lua/plugins.lua", Source: "/home/u/projects/dotfiles/config/nvim/lua/plugins.lua", Status: StatusCreated})
	stats.record(Result{Dest: "/home/u/.config/nvim/lua/keymaps.lua", Source: "/home/u/projects/dotfiles/config/nvim/lua/keymaps.lua", Status: StatusUnchanged})

	return stats
}

func fixtureRemoveStats() *Stats {
	stats := &Stats{}

	stats.beginEntry("/home/u/.bashrc", "/home/u/projects/dotfiles/bashrc", false)
	stats.record(Result{Dest: "/home/u/.bashrc", Source: "/home/u/projects/dotfiles/bashrc", Status: StatusRemoved})

	stats.beginEntry("/home/u/.tmux.conf", "/home/u/projects/dotfiles/tmux.conf", false)
	stats.record(Result{
		Dest:   "/home/u/.tmux.conf",
		Source: "/home/u/projects/dotfiles/tmux.conf",
		Status: StatusNotManaged,
		Reason: "points elsewhere",
	})

	stats.beginEntry("/home/u/.zshrc", "/home/u/projects/dotfiles/zshrc", false)
	stats.record(Result{Dest: "/home/u/.zshrc", Source: "/home/u/projects/dotfiles/zshrc", Status: StatusAbsent})

	stats.beginEntry("/home/u/.config/nvim", "/home/u/projects/dotfiles/config/nvim", true)
	stats.record(Result{Dest: "/home/u/.config/nvim/init.lua", Source: "/home/u/projects/dotfiles/config/nvim/init.lua", Status: StatusRemoved})
	stats.record(Result{
		Dest:   "/home/u/.config/nvim/lua/plugins.lua",
		Source: "/home/u/projects/dotfiles/config/nvim/lua/plugins.lua",
		Status: StatusNotManaged,
		Reason: "not a symlink",
	})

	return stats
}

func fixtureFailureStats() *Stats {
	stats := fixtureApplyStats()
	stats.beginEntry("/home/u/.config/app", "/home/u/projects/dotfiles/app", false)
	stats.record(Result{
		Dest:   "/home/u/.config/app",
		Source: "/home/u/projects/dotfiles/app",
		Status: StatusFailed,
		Reason: "permission denied",
	})
	return stats
}

// fixtureRecursiveFailureStats has failures of differing path lengths inside a
// recursive entry, which is where entry-sized columns used to put the arrows in
// different places.
func fixtureRecursiveFailureStats() *Stats {
	stats := &Stats{}
	stats.beginEntry("/home/u/.config/nvim", "/home/u/projects/dotfiles/config/nvim", true)
	stats.record(Result{
		Dest:   "/home/u/.config/nvim/init.lua",
		Source: "/home/u/projects/dotfiles/config/nvim/init.lua",
		Status: StatusFailed,
		Reason: "permission denied",
	})
	stats.record(Result{
		Dest:   "/home/u/.config/nvim/lua/plugins.lua",
		Source: "/home/u/projects/dotfiles/config/nvim/lua/plugins.lua",
		Status: StatusFailed,
		Reason: "permission denied",
	})
	return stats
}

func TestRenderRecursiveFailuresAlign(t *testing.T) {
	renderer, _, errOut := newTestRenderer()
	stats := fixtureRecursiveFailureStats()

	renderer.Failures(stats, ModeApply, false)

	checkGolden(t, "apply_recursive_failures.golden", errOut.String())
}

func newTestRenderer() (*Renderer, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return &Renderer{
		out:  stream{w: &out, home: fixtureHome},
		errs: stream{w: &errOut, home: fixtureHome},
	}, &out, &errOut
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden file: %v (run UPDATE_GOLDEN=1 go test ./... to create it)", err)
	}
	if got != string(want) {
		t.Errorf("output does not match %s\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func TestRenderApplyVerbose(t *testing.T) {
	renderer, out, _ := newTestRenderer()
	stats := fixtureApplyStats()

	renderer.Details(stats, ModeApply, false)
	renderer.Summary(stats, ModeApply, false, true)

	checkGolden(t, "apply_verbose.golden", out.String())
}

func TestRenderApplySummary(t *testing.T) {
	renderer, out, _ := newTestRenderer()
	stats := fixtureApplyStats()

	renderer.Summary(stats, ModeApply, false, false)

	checkGolden(t, "apply_summary.golden", out.String())
}

func TestRenderApplyFailures(t *testing.T) {
	renderer, out, errOut := newTestRenderer()
	stats := fixtureFailureStats()

	renderer.Details(stats, ModeApply, false)
	renderer.Failures(stats, ModeApply, false)
	renderer.Summary(stats, ModeApply, false, true)

	checkGolden(t, "apply_failures.golden", "--- stdout ---\n"+out.String()+"--- stderr ---\n"+errOut.String())
}

func TestRenderDryRunVerbose(t *testing.T) {
	renderer, out, _ := newTestRenderer()
	stats := fixtureApplyStats()

	renderer.Details(stats, ModeApply, true)
	renderer.Summary(stats, ModeApply, true, true)

	checkGolden(t, "dryrun_verbose.golden", out.String())
}

func TestRenderRemoveVerbose(t *testing.T) {
	renderer, out, _ := newTestRenderer()
	stats := fixtureRemoveStats()

	renderer.Details(stats, ModeRemove, false)
	renderer.Summary(stats, ModeRemove, false, true)

	checkGolden(t, "remove_verbose.golden", out.String())
}

func TestRenderSummaryOnlyHasNoDetailLines(t *testing.T) {
	renderer, out, _ := newTestRenderer()
	stats := fixtureApplyStats()

	renderer.Summary(stats, ModeApply, false, false)

	if bytes.Contains(out.Bytes(), []byte("→")) {
		t.Errorf("summary-only output contains detail lines:\n%s", out.String())
	}
}

func TestColorEnabled(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(key string) string { return vars[key] }
	}

	tests := []struct {
		name string
		env  map[string]string
		tty  bool
		want bool
	}{
		{name: "terminal without env", env: map[string]string{}, tty: true, want: true},
		{name: "pipe without env", env: map[string]string{}, tty: false, want: false},
		{name: "NO_COLOR wins over terminal", env: map[string]string{"NO_COLOR": "1"}, tty: true, want: false},
		{name: "CLICOLOR_FORCE wins over pipe", env: map[string]string{"CLICOLOR_FORCE": "1"}, tty: false, want: true},
		{name: "CLICOLOR_FORCE zero is ignored", env: map[string]string{"CLICOLOR_FORCE": "0"}, tty: true, want: true},
		{name: "dumb terminal", env: map[string]string{"TERM": "dumb"}, tty: true, want: false},
		{name: "NO_COLOR beats CLICOLOR_FORCE", env: map[string]string{"NO_COLOR": "1", "CLICOLOR_FORCE": "1"}, tty: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := colorEnabled(env(tt.env), tt.tty); got != tt.want {
				t.Errorf("colorEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAbbrevPath(t *testing.T) {
	s := stream{home: "/home/u"}

	tests := []struct {
		input string
		want  string
	}{
		{input: "/home/u/.bashrc", want: "~/.bashrc"},
		{input: "/home/u", want: "~"},
		{input: "/home/other/.bashrc", want: "/home/other/.bashrc"},
		{input: "/etc/hosts", want: "/etc/hosts"},
		{input: "/home/username/.bashrc", want: "/home/username/.bashrc"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := s.abbrev(tt.input); got != tt.want {
				t.Errorf("abbrev(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestResolveLinkTarget(t *testing.T) {
	tests := []struct {
		name string
		dest string
		link string
		want string
	}{
		{name: "absolute target", dest: "/home/u/.bashrc", link: "/home/u/dotfiles/bashrc", want: "/home/u/dotfiles/bashrc"},
		{name: "relative target", dest: "/home/u/.config/nvim/init.lua", link: "../../dotfiles/nvim/init.lua", want: "/home/u/.config/nvim/../../dotfiles/nvim/init.lua"},
		{name: "same directory", dest: "/home/u/.bashrc", link: "dotfiles/bashrc", want: "/home/u/dotfiles/bashrc"},
		{name: "dot dot is preserved", dest: "/dots/dest", link: "/dots/hop/../rc", want: "/dots/hop/../rc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveLinkTarget(tt.dest, tt.link); got != tt.want {
				t.Errorf("resolveLinkTarget(%q, %q) = %q, want %q", tt.dest, tt.link, got, tt.want)
			}
		})
	}
}

// Color is decided per stream: a redirected stderr must stay free of escape
// codes even when stdout is still a terminal.
func TestColorIsDecidedPerStream(t *testing.T) {
	var out, errOut bytes.Buffer
	renderer := &Renderer{
		out:  stream{w: &out, home: fixtureHome, color: true},
		errs: stream{w: &errOut, home: fixtureHome, color: false},
	}

	stats := fixtureFailureStats()
	renderer.Details(stats, ModeApply, false)
	renderer.Failures(stats, ModeApply, false)

	if !bytes.Contains(out.Bytes(), []byte(ansiGreen)) {
		t.Error("stdout detail lines should be colored")
	}
	if bytes.Contains(errOut.Bytes(), []byte("\x1b[")) {
		t.Errorf("stderr must not contain escape codes, got %q", errOut.String())
	}
}
