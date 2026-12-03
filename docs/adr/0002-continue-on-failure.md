# Continue on failure

A run attempts every link and reports every outcome, even when some of them fail. The first failure does not end the run; failures are written to stderr as they are found, the summary is written to stdout, and the process exits `1` if any link failed. Applying a config is a batch of independent operations on independent paths, so the useful result of a bad run is a complete list of what went wrong, not the first item of it. Stopping early also makes the fix-and-retry loop slow: you repair one entry, re-run, and discover the next one. Because applying is idempotent, a partial run is not a broken state — it is progress, and running again picks up the rest. The exit code still carries the failure for scripts, so nothing has to parse the output to know the run was incomplete.

## Considered Options

- Fail fast: return on the first error and exit. Simplest control flow, but it hides the rest of the batch and turns one broken config into several runs.
- Validate everything, then apply: a pre-flight pass over every destination before touching anything. It doubles the filesystem work, races with anything changing paths in between, and a missing source is already reported as `missing` rather than as a failure, so most of what it would catch is not fatal in the first place.
- Continue, collect, exit non-zero: chosen.
