# shellcheck shell=bash
# core/fixtures/lib/inproc-drive.sh -- the drives lib/inproc.sh does not carry: an in-process pass named as the PARENT of
# the programs it starts, and preclassify.sh, which refuses by signalling its own pid. Source it after lib/inproc.sh (or
# lib/mutant.sh): with fx_inproc undefined it returns 1. The caller sets WORK, its scratch directory.
#
#   inproc_mark <log subject> [<pass dir>]
#       call it inside the pass's own subshell, before the drive. Under the invocation counter (FXCOUNT_LOG) it appends
#       the `#inproc` row and exports FXCOUNT_PARENT as the pass's id, so a counted child names this pass as its parent
#       (scripts/validate-fixture-invocations.sh, THE IN-PROCESS PARENT MARKER). The id is the name of <pass dir>, a
#       `mktemp -d "$WORK/i.XXXXXX"`; with none given one is made. Uncounted, it does nothing.
#   prec_drive <log subject> <preclassify.sh> [args...]
#       one pass of that preclassify.sh: its stdout, stderr and exit. The pass is marked and counted under <log subject>,
#       which differs from the driven path when that path is a copy.
#   drive_note <exit> <what>
#       the exits no subject answers with (97-99, 125-127) are the drive's own failure: recorded in $WORK/drive.broken.
#       Returns <exit>. A call site that accepts any non-zero, or an empty output, cannot tell such an exit from an answer.
#   drive_check <fixture>
#       before report_end: FIXTURE BROKEN and exit 2 when any drive was recorded, else nothing.
#
# A fixture whose PATH stubs mktemp sets DRIVE_MKTEMP to the real one.
declare -F fx_inproc >/dev/null 2>&1 || { echo "inproc-drive.sh: fx_inproc is not defined; source lib/inproc.sh or lib/mutant.sh first" >&2; return 1; }

drive_note() {
  case "$1" in 9[789]|12[567]) printf 'exit %s from the drive of %s\n' "$1" "$2" >> "${WORK:?}/drive.broken" ;; esac
  return "$1"
}
drive_check() {
  [ -e "${WORK:?}/drive.broken" ] || return 0
  echo "FIXTURE BROKEN: $1: an in-process drive failed before its subject answered:" >&2
  sort -u "$WORK/drive.broken" >&2
  exit 2
}
inproc_mark() {
  local d="${2:-}"
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  [ -n "$d" ] || d="$("${DRIVE_MKTEMP:-mktemp}" -d "${WORK:?}/i.XXXXXX")" || { echo "inproc_mark: mktemp failed" >&2; exit 98; }
  printf '#inproc\t%s\t\t%s\t%s\n' "${d##*/}" "${FXCOUNT_PARENT:-}" "$1" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="${d##*/}"
}
# preclassify.sh ends a run with `kill -USR1 $$`, and in a subshell `$$` is the fixture's pid; bash 3.2 has no $BASHPID.
# So the pass is a background subshell handed its own pid over a fifo, with `kill` shadowed to aim that one signal at
# itself, where the subject's own trap turns it into exit 2. This shell traps USR1 as a guard. inproc_run would put a
# second subshell between the two, so its reset is repeated here. `dirname` is shadowed because preclassify.sh reads
# setup-sites.md beside "$0", and "$0" is the fixture here.
prec_drive() {
  local log="$1" s="$2" d rc
  shift 2
  trap : USR1
  d="$("${DRIVE_MKTEMP:-mktemp}" -d "${WORK:?}/i.XXXXXX")" && mkfifo "$d.f" \
    || { echo "prec_drive: mktemp or mkfifo failed" >&2; drive_note 98 "$s"; return 98; }
  ( PCX_P=$$; PCX_S="$s"; PCX_LOG="$log"
    read -r PCX_SELF < "$d.f" || exit 97
    export PCX_SELF PCX_P PCX_S PCX_LOG
    [ -n "${AI_DLC_RECONCILE_MEMO:-}" ] || export AI_DLC_RECONCILE_MEMO="$d"
    inproc_mark "$log" "$d"
    IFS=$' \t\n'
    for _pcx_f in $(compgen -A function); do [ "$_pcx_f" = fx_inproc ] || unset -f "$_pcx_f"; done
    _pcx_x=" $(compgen -e) "; _pcx_x="${_pcx_x//$'\n'/ }"
    for _pcx_v in $(compgen -v); do
      case "$_pcx_x" in *" $_pcx_v "*) continue ;; esac
      case "$_pcx_v" in
        _pcx_x|_pcx_v|BASH|BASH_*|BASHOPTS|BASHPID|COMP_WORDBREAKS|DIRSTACK|EUID|FUNCNAME|GROUPS|HISTCMD|HOSTNAME|HOSTTYPE) continue ;;
        IFS|LINENO|MACHTYPE|OPTERR|OPTIND|OSTYPE|PIPESTATUS|PPID|PS4|PWD|OLDPWD|RANDOM|SECONDS|SHELL|SHELLOPTS|SHLVL|TERM|UID|_) continue ;;
      esac
      unset "$_pcx_v" 2>/dev/null
    done
    unset _pcx_x _pcx_v; OPTIND=1
    set +eufx +o pipefail
    hash -r
    fx_inproc "$PCX_LOG"
    . "${PCX_S%/*}/preclassify.sh" || exit 126
    unset -f fx_inproc
    kill() { if [ "${1:-}" = -USR1 ] && [ "${2:-}" = "$PCX_P" ]; then builtin kill -USR1 "$PCX_SELF"; else builtin kill "$@"; fi; }
    dirname() { if [ "$#" -eq 1 ] && [ "$1" = "$0" ]; then printf '%s\n' "${PCX_S%/*}"; else command dirname "$@"; fi; }
    prec_main "$@" ) &
  printf '%s\n' "$!" > "$d.f"
  wait "$!"; rc=$?
  rm -f "$d.f"
  drive_note "$rc" "$s"
  return "$rc"
}
