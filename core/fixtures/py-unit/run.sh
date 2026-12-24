#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# py-unit -- the Python package core/scripts/ai_dlc/ passes its own unit tests, started the way every core script starts
# it (core/scripts/py-exec.sh), and the two ways that start is refused say so with status 2.
#
# The tests are the package's. This fixture asserts that they RAN: a discovery that finds none fails it.
#
# Exit: 0 every assertion holds, 1 one regressed, 2 the harness could not run.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/py-home.sh" || { echo "FIXTURE BROKEN: cannot source lib/py-home.sh" >&2; exit 2; }

if ! fx_py_home "$HERE"; then
  echo "SKIP: py-unit: this tree does not carry the Python package yet (a core fixture may arrive before its subject). Nothing was asserted."
  fx_skip_exit "$HERE"
fi
S="$AI_DLC_PY_HOME"
# Named again where a cell needs it, and nowhere else: left exported it would stand behind every cell below.
unset AI_DLC_PY_HOME
. "$S/py-exec.sh" || { echo "FIXTURE BROKEN: cannot source $S/py-exec.sh" >&2; exit 2; }

WORK="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/empty" || exit 2

# cell <label> <want status> <want extended regex, matched on one whole line> [<second regex>]: the last run's $WORK/out and $rc.
cell() {
  local label="$1" want="$2" why="" re; shift 2
  [ "$rc" -eq "$want" ] || why="exit $rc, want $want"
  for re in "$@"; do grep -qxE -- "$re" "$WORK/out" || why="${why:+$why; }no line matches: $re"; done
  if [ -z "$why" ]; then ok "$label"; else bad "$label ($why)"; sed 's/^/        /' "$WORK/out" | tail -40; fi
}
# oneline <label>: the refusal is exactly one line, so it cannot be a traceback that happens to hold the text.
oneline() { if [ "$(grep -c '' "$WORK/out")" -eq 1 ]; then ok "$1"; else bad "$1 (not one line)"; cat "$WORK/out"; fi; }

# --- the package's own tests, and the same call one property apart ---------------------------------------------------
ai_dlc_py "$S" --unit-tests > "$WORK/out" 2>&1; rc=$?
cell "U1 the unit tests run and pass" 0 'Ran [1-9][0-9]* tests? in .*' 'OK( .*)?'
read -r ran skipped < <(awk '/^Ran [0-9]+ test/ { n = $2 } /^OK/ && match($0, /skipped=[0-9]+/) { s = substr($0, RSTART + 8, RLENGTH - 8) }
  END { print n + 0, s + 0 }' "$WORK/out")
if [ "$ran" -gt "$skipped" ]; then ok "U1 not every test was skipped"; else bad "U1 not every test was skipped ($ran run, $skipped skipped)"; fi
( PATH="$WORK/empty"; ai_dlc_py "$S" --unit-tests ) > "$WORK/out" 2>&1; rc=$?
cell "U2 with no python3 on PATH the same call names the floor" 2 '.*no python3 on PATH; ai-dlc needs Python 3\.9 or newer'
oneline "U2 in one line"
# Two files named python3 that cannot be started: not executable; executable, its interpreter absent (bash says so first).
mkdir -p "$WORK/plain" "$WORK/broken" && printf 'x\n' > "$WORK/plain/python3" \
  && printf '#!/nonexistent/python\n' > "$WORK/broken/python3" && chmod +x "$WORK/broken/python3" || exit 2
( PATH="$WORK/plain"; ai_dlc_py "$S" --unit-tests ) > "$WORK/out" 2>&1; rc=$?
cell "U4 a python3 that is not executable is no python3" 2 '.*no python3 on PATH; ai-dlc needs Python 3\.9 or newer'
oneline "U4 in one line"
( PATH="$WORK/broken"; ai_dlc_py "$S" --unit-tests ) > "$WORK/out" 2>&1; rc=$?
cell "U5 nor is one the shell cannot start" 2 '.*no python3 on PATH; ai-dlc needs Python 3\.9 or newer'
ai_dlc_py "$WORK/empty" --unit-tests > "$WORK/out" 2>&1; rc=$?
cell "U3 a directory with no package is named" 2 "py-exec\.sh: no $WORK/empty/ai_dlc/__main__\.py"
oneline "U3 in one line"
( set -e; ai_dlc_py "$WORK/empty" --unit-tests ) > "$WORK/out" 2>&-; rc=$?
cell "U6 with stderr closed a missing package is still status 2" 2
( set -e; PATH="$WORK/plain"; ai_dlc_py "$S" --unit-tests ) > "$WORK/out" 2>&-; rc=$?
cell "U7 and so is a missing python3" 2

# --- a throwaway package whose one module prints where it was started from -------------------------------------------
P="$WORK/real/scripts"
mkdir -p "$P/ai_dlc" "$WORK/real/.claude" || exit 2
cp "$S/py-exec.sh" "$P/" && cp "$S/ai_dlc/__init__.py" "$S/ai_dlc/__main__.py" "$S/ai_dlc/root.py" "$P/ai_dlc/" \
  || { echo "FIXTURE BROKEN: could not copy the package's entry" >&2; exit 2; }
printf 'from ai_dlc import root\ndef main(argv):\n    print("dir", root.scripts_dir())\n    print("root", root.resolve())\n    print("args", argv)\n    return 7\n' \
  > "$P/ai_dlc/where.py"
mkdir -p "$WORK/real/work"; ln -s real "$WORK/link" || exit 2
( cd "$WORK/link/work" && ai_dlc_py ../scripts where 'a b' "" ) > "$WORK/out" 2>&1; rc=$?
cell "R1 a relative directory from a linked cwd is named through the link; arguments and status pass through" 7 \
  "dir $WORK/link/scripts" "root $WORK/link" "args \['a b', ''\]"

# --- the wrapper form of py-exec.sh's header, in its four states -----------------------------------------------------
wrapper() { # wrapper <dir>
  mkdir -p "$1" && cat > "$1/probe.sh" <<'WRAP'
#!/usr/bin/env bash
probe_main() {
  local d
  case "${BASH_SOURCE[0]}" in */*) d="${BASH_SOURCE[0]%/*}" ;; *) d=. ;; esac
  { [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || d="${AI_DLC_PY_HOME:-}"
  { [ -n "$d" ] && [ -f "$d/py-exec.sh" ] && [ -f "$d/ai_dlc/__main__.py" ]; } || {
    echo "probe.sh: no py-exec.sh and ai_dlc/ beside this script and AI_DLC_PY_HOME names none" >&2; return 2; }
  . "$d/py-exec.sh"; ai_dlc_py "$d" where "$@"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
probe_main "$@"
WRAP
}
# The setting names a second copy, so the directory each state prints says which package ran.
H="$WORK/home"; mkdir -p "$H" && cp -R "$P/." "$H/" || exit 2
wrapper "$P"; wrapper "$WORK/alone"; wrapper "$WORK/half"; cp "$S/py-exec.sh" "$WORK/half/" || exit 2
AI_DLC_PY_HOME="$H" bash "$P/probe.sh" x > "$WORK/out" 2>&1; rc=$?
cell "W1 both beside the wrapper: its own package runs, whatever the setting says" 7 "dir $P" "args \['x'\]"
AI_DLC_PY_HOME="$H" bash "$WORK/alone/probe.sh" x > "$WORK/out" 2>&1; rc=$?
cell "W2 neither beside it: the setting's package runs" 7 "dir $H" "args \['x'\]"
AI_DLC_PY_HOME="$H" bash "$WORK/half/probe.sh" x > "$WORK/out" 2>&1; rc=$?
cell "W3 only py-exec.sh beside it: the setting's package runs" 7 "dir $H" "args \['x'\]"
bash "$WORK/alone/probe.sh" x > "$WORK/out" 2>&1; rc=$?
cell "W4 neither beside it and no setting: refused" 2 'probe\.sh: no py-exec\.sh and ai_dlc/ beside this script and AI_DLC_PY_HOME names none'
oneline "W4 in one line"

# --- fx_py_home answers for the tree the fixture runs in -------------------------------------------------------------
# home <root> <fixture dir>: what fx_py_home sets and says for a fixture in that tree.
home() { ( fx_py_home "$1/$2"; r=$?; echo "set ${AI_DLC_PY_HOME:-nothing}"; exit "$r" ) > "$WORK/out" 2>&1; rc=$?; }
mkdir -p "$WORK/dist/core/fixtures/f" "$WORK/dist/core/scripts" "$WORK/cons/tests/fixtures/f" "$WORK/cons/scripts/ai-dlc" \
  "$WORK/none/core/fixtures/f" "$WORK/none/core/scripts/ai_dlc" || exit 2
cp -R "$P/." "$WORK/dist/core/scripts/" && cp -R "$P/." "$WORK/cons/scripts/ai-dlc/" && cp "$P/py-exec.sh" "$WORK/none/core/scripts/" || exit 2
home "$WORK/dist" core/fixtures/f
cell "H1 the distribution layout: core/scripts" 0 "set $WORK/dist/core/scripts"
home "$WORK/cons" tests/fixtures/f
cell "H2 the consumer layout: scripts/ai-dlc" 0 "set $WORK/cons/scripts/ai-dlc"
home "$WORK/none" core/fixtures/f
cell "H3 no package in that directory: refused, nothing set" 1 \
  "fx_py_home: $WORK/none/core/scripts lacks py-exec\.sh or ai_dlc/__main__\.py" "set nothing"

report_end py-unit 20
