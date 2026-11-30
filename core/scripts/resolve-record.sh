#!/usr/bin/env bash
# resolve-record.sh -- the ONE resolution rule for a pass's `resolves_divergence:` record path. SOURCE this file; it
# prints nothing and runs nothing.
# resolve_record <record> <pass file>: sets RESOLVED_REC. A record that names an existing file from the CURRENT
# working directory, or an absolute record, is taken as written; any other is the record's basename in the pass
# file's directory. The answer therefore depends on the caller's working directory exactly as the convergence
# validator's always has: run from the project root, `_bmad-output/planning-artifacts/s<N>/x.md` and a bare `x.md`
# beside a pass in s<N>/ name one file. Forks dirname/basename only when it rewrites, and returns in a global, so a
# caller spends no command substitution on it.
# Sourced on first use by: validate-adversarial-convergence.sh (arms F, F CDIV, the reopen door, M CAP) and
# merge-adversarial-shards.sh (cross-shard resolves_divergence agreement); each resolves it beside itself.
resolve_record() {
  RESOLVED_REC="$1"
  [ -f "$1" ] || [ -z "${1##/*}" ] || RESOLVED_REC="$(dirname "$2")/$(basename "$1")"
}
