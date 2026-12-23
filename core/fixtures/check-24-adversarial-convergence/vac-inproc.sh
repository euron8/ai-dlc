# shellcheck shell=bash
# vac-inproc.sh -- sourced by receipt-bl733.sh, receipt-bl736.sh, receipt-bl814.sh and receipt-bl1175c.sh (BL-878).
# rcpt_sub <script> <entry function> <args...> answers what `bash <script> <args...>` prints (stdout, stderr) and exits with;
# rcpt_vac <validator> <args...> is that for the validator (vac_main).
#
# IN PROCESS WHEN THE SUBJECT IS WRAPPED: a script with BOTH its `<entry>() {` line and the column-0 source guard is
# SOURCED in a subshell, which the guard stops after defining the entry, and the entry is called there; its `exit`, `set -u`
# and EXIT trap end with that subshell. The subshell first drops every unexported variable and every function (fx_inproc
# kept) and turns pipefail off, so the call starts as the program would; exported variables, GIT_CEILING_DIRECTORIES and
# TMPDIR included, reach it as they reach a program. A script with NEITHER half predates the wrap and runs as a process:
# `bash <script> <args>`. EXACTLY ONE half: the validator still runs as a process, so a receipt scoring a respelled copy answers as
# it did; any other script is a harness failure.
# A HARNESS FAILURE (one half; a script that does not source, 125; one that exits while loading; no entry function, 127) also writes a line to
# $RCPT_WORLD_DIR/.harness-bad, on which run.sh ends FIXTURE BROKEN whatever this receipt made of the status.
# The fixture's run.sh gates a pre-wrap validator (SKIP on a consumer) before it starts any receipt.
# lib/mutant.sh is guarded: absent, fx_inproc is a no-op, so the archived `verify:` lines still run a receipt standalone.
_rv_lib="$(cd "$(dirname "${BASH_SOURCE[0]}")/../lib" 2>/dev/null && pwd)" || _rv_lib=""
if [ -n "$_rv_lib" ] && [ -f "$_rv_lib/mutant.sh" ]; then . "$_rv_lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }; fi
declare -F fx_inproc >/dev/null 2>&1 || fx_inproc() { return 0; }
unset _rv_lib
_rv_mark() { # as run.sh's ip_mark: one `#inproc` parent marker per pass of a counted run, its id left in _rv_id
  local n=0 c="${TMPDIR:-/tmp}/.rcpt-inproc-n.$$"
  _rv_id=""; [ -n "${FXCOUNT_LOG:-}" ] || return 0
  [ -f "$c" ] && read -r n < "$c"
  n=$((n + 1)); printf '%s\n' "$n" > "$c"; _rv_id="i$$.r$n"
  printf '#inproc\t%s\t\t%s\t%s\n' "$_rv_id" "${FXCOUNT_PARENT:-}" "$1" 2>/dev/null >> "$FXCOUNT_LOG" || :
}
_rv_broken() { # <why>
  echo "receipt: HARNESS: $1" >&2
  [ -z "${RCPT_WORLD_DIR:-}" ] || { mkdir -p "$RCPT_WORLD_DIR" && echo "$1" >> "$RCPT_WORLD_DIR/.harness-bad"; }
}
rcpt_vac() { local _vr_f="$1"; shift; rcpt_sub "$_vr_f" vac_main "$@"; } # rcpt_vac <validator> <args...>
rcpt_sub() { # rcpt_sub <script> <entry function> <args...>
  local _vr_s="$1" _vr_e="$2" _vr_d=1 _vr_g=1
  shift 2
  [ -f "$_vr_s" ] || { _rv_broken "$_vr_s is absent"; return 125; }
  grep -q "^$_vr_e() {\$" "$_vr_s" 2>/dev/null && _vr_d=0
  grep -qxF -e '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' -e 'if [ "${BASH_SOURCE[0]}" = "$0" ]; then' "$_vr_s" 2>/dev/null && _vr_g=0
  case "$_vr_d$_vr_g$_vr_e" in
    00*) ;;
    11*|??vac_main) bash "$_vr_s" "$@"; return ;;
    *) _rv_broken "$_vr_s carries exactly one of its $_vr_e line and the column-0 source guard"; return 125 ;;
  esac
  ( set +o pipefail +u
    _vr_keep='^(BASH.*|IFS|OPTIND|OPTERR|LINENO|RANDOM|SRANDOM|SECONDS|EPOCH.*|PIPESTATUS|FUNCNAME|GROUPS|EUID|UID|PPID|SHELLOPTS|HOSTNAME|HOSTTYPE|MACHTYPE|OSTYPE|DIRSTACK|PS[0-9]|SHLVL|PWD|OLDPWD|HOME|PATH|TMPDIR|_vr_.*)$'
    _vr_exp=" $(compgen -e | tr '\n' ' ') "
    for _vr_i in 1 2 3 4 5 6 7 8; do # a caller's local, unset, uncovers the caller's caller's binding: repeat
      _vr_n=0
      for _vr_v in $(compgen -v); do
        [[ $_vr_v =~ $_vr_keep ]] && continue
        case "$_vr_exp" in *" $_vr_v "*) continue ;; esac
        unset "$_vr_v" 2>/dev/null && _vr_n=$((_vr_n + 1))
      done
      [ "$_vr_n" -eq 0 ] && break
    done
    for _vr_v in $(compgen -A function); do case "$_vr_v" in fx_inproc|_rv_mark|_rv_broken) ;; *) unset -f "$_vr_v" ;; esac; done
    _vr_l="$_vr_s"; trap '_rv_broken "$_vr_l exited while loading"' EXIT # an exit during the source ends this subshell here; cleared once
    # loaded. _vr_l is no local: bash 3.2 drops the function's locals before it runs the trap.
    . "$_vr_s" || { trap - EXIT; _rv_broken "cannot source $_vr_s"; exit 125; }
    declare -F "$_vr_e" >/dev/null || { trap - EXIT; _rv_broken "$_vr_s defines no $_vr_e"; exit 127; }
    trap - EXIT
    case "$_vr_s" in */core/scripts/*) ;; *) unset FXCOUNT_LOG ;; esac # a pass is logged only under a declared path
    _rv_mark "$_vr_s"; [ -z "$_rv_id" ] || export FXCOUNT_PARENT="$_rv_id"
    set -- "$_vr_e" "$@"; unset -f _rv_mark _rv_broken; unset _rv_id _vr_l _vr_e _vr_f _vr_d _vr_g _vr_keep _vr_exp _vr_i _vr_n _vr_v
    fx_inproc "$_vr_s"; unset _vr_s; "$@" )
}
