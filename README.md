# Symlinkr

<p align="center">
  <img src="logo.png" alt="Symlinkr Logo" width="300"/>
  <br>
</p>
<p align="center">Declarative symlink manager</p>

<p align="center">
  <a href="https://github.com/veerendra2/symlinkr/actions"><img src="https://github.com/veerendra2/symlinkr/workflows/CI/badge.svg" alt="Build Status"></a>
  <a href="https://github.com/veerendra2/symlinkr/releases"><img src="https://img.shields.io/github/v/release/veerendra2/symlinkr" alt="Release"></a>
  <a href="https://github.com/veerendra2/symlinkr/blob/main/LICENSE"><img src="https://img.shields.io/github/license/veerendra2/symlinkr" alt="License"></a>
  <a href="https://github.com/veerendra2/symlinkr/stargazers"><img src="https://img.shields.io/github/stars/veerendra2/symlinkr" alt="Stars"></a>
  <a href="https://github.com/veerendra2/symlinkr/network/members"><img src="https://img.shields.io/github/forks/veerendra2/symlinkr" alt="Forks"></a>
  <a href="https://github.com/veerendra2/homebrew-tap"><img src="https://img.shields.io/badge/homebrew-tap-blue?style=flat&logo=homebrew&logoColor=white" alt="Homebrew"></a>
  <a href="https://github.com/veerendra2/symlinkr/releases"><img src="https://img.shields.io/badge/archs-amd64%20%7C%20arm64-blue?style=flat" alt="Architectures"></a>
</p>

> _Inspired by [mise dotfiles](https://mise.jdx.dev/dotfiles.html)_

## Installation

**Via Homebrew:**

```bash
brew tap veerendra2/homebrew-tap
brew install symlinkr
```

**Or download from [GitHub Releases](https://github.com/veerendra2/symlinkr/releases)**

## Usage

```bash
symlinkr - Declarative symlink manager

Usage:
  symlinkr [flags]

Flags:
  -c, --config <path>  Config file path (default: symlinkr.yaml or symlinkr.yml)
  -r                   Uninstall mode (remove all symlinks)
  -f                   Force overwrite existing files
      --dry-run        Preview changes without applying them
  -V, --verbose        List every link instead of only the summary
  -v, --version        Show version information

Examples:
  symlinkr                              # Apply config, print a summary
  symlinkr -V                           # Apply config, list every link
  symlinkr --dry-run                    # Preview changes, apply nothing
  symlinkr --config ~/dotfiles.yaml     # Custom config
  symlinkr -f                           # Force overwrite
  symlinkr -r                           # Uninstall
  symlinkr -r --dry-run                 # Preview uninstall
```

### Output

```bash
# Preview what a fresh run would do
$ symlinkr --dry-run
  ✓ create   ~/.bashrc       → ~/projects/dotfiles/bashrc
  ✓ create   ~/.gitconfig    → ~/projects/dotfiles/gitconfig
  ✓ create   ~/.tmux.conf    → ~/projects/dotfiles/tmux.conf
  ⚠ missing  ~/.zshrc        → ~/projects/dotfiles/zshrc        (source not found)

  ~/.config/nvim  → ~/projects/dotfiles/config/nvim  (recursive)
    ✓ create   init.lua
    ✓ create   lua/plugins.lua

✓ 5 to create  ⚠ 1 missing

# Apply it
$ symlinkr
✓ 5 created  ⚠ 1 missing

# Running it again is safe
$ symlinkr
• 5 unchanged  ⚠ 1 missing

# -V lists every link
$ symlinkr -V
  • unchanged  ~/.bashrc       → ~/projects/dotfiles/bashrc
  • unchanged  ~/.gitconfig    → ~/projects/dotfiles/gitconfig
  • unchanged  ~/.tmux.conf    → ~/projects/dotfiles/tmux.conf
  ⚠ missing    ~/.zshrc        → ~/projects/dotfiles/zshrc        (source not found)

  ~/.config/nvim  → ~/projects/dotfiles/config/nvim  (recursive)
    • unchanged  init.lua
    • unchanged  lua/plugins.lua

• 5 unchanged  ⚠ 1 missing

# -r removes what it created
$ symlinkr -r
- 5 removed  ○ 1 absent
```

Failures go to stderr and exit with status `1`.

### Configuration

Default config file: `symlinkr.yaml`, falling back to `symlinkr.yml`.

```yaml
root_dir: "~/projects/dotfiles"
force_overwrite: false

symlinks:
  - ~/.bashrc: bashrc
  - ~/.gitconfig: gitconfig
  - ~/.config/nvim: config/nvim
    recursive: true
```

| Field                  | Type    | Required | Description                                                                                                      |
| :--------------------- | :------ | :------- | :--------------------------------------------------------------------------------------------------------------- |
| `root_dir`             | string  | Yes      | Base directory containing source files. Supports `~` and `$VAR` / `${VAR}`.                                      |
| `force_overwrite`      | boolean | No       | Remove and overwrite non-symlink targets. Overridden by `-f` flag (default: `false`).                            |
| `symlinks`             | list    | Yes      | List of `destination: source` mappings. Destination supports `~` and env vars; source is relative to `root_dir`. |
| `symlinks[].recursive` | boolean | No       | When `true`, mirrors directory tree with individual file symlinks (default: `false`).                            |

#### Recursive Behavior

**Without `recursive`** - Creates single directory symlink:

```bash
~/.config/nvim → ~/dotfiles/config/nvim
```

**With `recursive: true`** - Creates directory structure with individual file symlinks:

```bash
~/.config/nvim/init.lua → ~/dotfiles/config/nvim/init.lua
~/.config/nvim/lua/plugins.lua → ~/dotfiles/config/nvim/lua/plugins.lua
```

### Use Case: Dotfiles Management

`symlinkr` is a lightweight single binary, a good fit for managing dotfiles repositories.

You can drop the standalone binary and a `symlinkr.yaml` config directly into your dotfiles repository or install script:

```bash
dotfiles/
├── bin/
│   └── symlinkr
├── config/
│   └── nvim/
├── bashrc
├── gitconfig
└── symlinkr.yaml
```

Bootstrap a new machine with a single command:

```bash
./bin/symlinkr --config ./symlinkr.yaml
```

### Important Notes & Gotchas

- **Stateless**: `symlinkr` does not store state or maintain a registry of created links. It evaluates the YAML config against the current filesystem. Removing an entry from your config will not automatically delete its existing symlink on `-r`.
- **Removal checks ownership**: `-r` deletes a destination only when it is a symlink pointing at the configured source. Regular files, directories, and links pointing elsewhere are reported as `not managed` and left alone.
- **No automatic backups**: Existing regular files or directories at destination paths are skipped by default. Using `-f` or `force_overwrite: true` permanently removes them without creating `.bak` files.
- **Root confinement**: Source paths must reside inside `root_dir`. Any path attempting to escape `root_dir` (e.g. `../file`) is rejected.

## Development

Build and test using [Taskfile](https://taskfile.dev/):

```bash
task build    # Build binary
task test     # Run tests
task lint     # Run linter
```
