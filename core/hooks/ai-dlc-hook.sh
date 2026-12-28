#!/usr/bin/env bash
# The one hook entry file. The settings register it once per harness event, with the event's name as its
# one argument. It reads nothing: the payload on standard input goes to the hook program untouched.
# It finds `launch` in the Go tree under the project directory the harness names and runs
#   launch ai-dlc-hook <Event>
# When it cannot, it says what is missing on standard error and exits 2 on PreToolUse, which refuses the
# tool call, and 1 on any other event, which stops nothing. Started with no event it exits 2.
set -u
shopt -s execfail                     # an exec that fails returns here, so the exit stays this file's to choose
event="${1:-}"
if [ -z "$event" ]; then
  echo "ai-dlc-hook: started with no event name; nothing can be answered" >&2
  exit 2
fi
fail() {
  echo "ai-dlc-hook: $1" >&2
  [ "$event" != "PreToolUse" ] || exit 2
  exit 1
}
project="${CLAUDE_PROJECT_DIR:-}"
[ -n "$project" ] || fail "CLAUDE_PROJECT_DIR is not set, so the Go tree cannot be found"
name="ai-dlc"
for tree in "$project/core/scripts/go" "$project/scripts/$name/go"; do
  if [ -f "$tree/launch" ]; then
    exec "$tree/launch" ai-dlc-hook "$@"
    fail "$tree/launch cannot be started"
  fi
done
why="no launch file in the Go tree under $project (looked in core/scripts/go and in the installed scripts directory)"
# An update that was stopped while it replaced the tree leaves the old one beside its place. While this file refuses, no
# session can type the way out, so it is said here, for a terminal outside the session. $tree is the installed place.
# Each command does nothing when the tree is back by the time it is typed: an update may still be running.
# The git one puts back only files that are missing, so an edit is never written over, and it drops a GIT_DIR that names
# another project.
if [ ! -e "$tree" ] && [ ! -L "$tree" ] && [ -f "$tree.outgoing/launch" ]; then
  way="$(printf '[ -e %q ] || mv %q %q' "$tree" "$tree.outgoing" "$tree")"
  fail "$why. An update was stopped here, or is still running. If it was stopped: in a terminal outside the session type: $way  Then run the update again"
elif [ -d "${tree%/go}" ]; then
  way="$(printf '[ -e %q ] || env -u GIT_DIR git -C %q ls-files -z -d -- %q | env -u GIT_DIR xargs -0 git -C %q checkout --' \
    "$tree/launch" "$project" "scripts/$name/go" "$project")"
  fail "$why. In a terminal outside the session type: $way  If an update was stopped, run it again"
fi
fail "$why"
