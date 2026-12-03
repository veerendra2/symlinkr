# Symlinkr

A declarative symlink manager. One YAML file describes which paths should be symlinks; symlinkr converges the filesystem toward that description and reports what it found.

## Language

### Configuration

**Root directory**:
The base directory containing every **source**. A **source** that resolves outside it is rejected.
_Avoid_: root, base path

**Entry**:
One item in `symlinks[]`: a **destination** mapped to a **source**, optionally **recursive**.
_Avoid_: rule, mapping, item, config line

**Source**:
The path inside the **root directory** that a **destination** should point at.
_Avoid_: target, origin, origin file

**Destination**:
The path that should become a symlink.
_Avoid_: dest, link path, target

**Recursive entry**:
An **entry** whose **destination** mirrors the **source** directory tree with one symlink per file, instead of a single directory symlink.
_Avoid_: mirror mode, deep mode

### Modes

**Apply**:
The default mode: make every **destination** a symlink to its **source**.
_Avoid_: install, sync, link

**Remove**:
The `-r` mode: delete **managed links**.
_Avoid_: uninstall, clean, delete

**Dry run**:
Report the **statuses** a real run would produce, without touching the filesystem.
_Avoid_: plan, preview, test mode

### Outcomes

**Status**:
The outcome recorded for one link in one run. Every link in every run has exactly one.

**Created**:
The **destination** is now a symlink to the **source**; it was either absent or pointed somewhere else.

**Unchanged**:
The **destination** is already a symlink pointing at the expected **source**, so nothing was done.

**Skipped**:
The **destination** exists as something other than a symlink, and force is off.

**Missing**:
The **source** does not exist, so no link was attempted.

**Failed**:
An operation was attempted and returned an error.

**Removed**:
A **managed link** was deleted.

**Absent**:
During **remove**, nothing exists at the **destination**.

**Not managed**:
During **remove**, something exists at the **destination** but is not a **managed link**, so it was left alone.

**Managed link**:
A **destination** symlink whose resolved target is exactly the expected **source**. Removal only ever deletes managed links; every other path is left alone.
_Avoid_: owned link, our link, tracked link
