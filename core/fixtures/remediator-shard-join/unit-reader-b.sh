#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# remediator-shard-join/unit-reader-b.sh -- the reader-level cells of half B, asked IN PROCESS. Driven by run.sh;
# the header block is run.sh's.
#
# Families: L1-L4, J, D, A, B2 and SJ0 (one subject world), PS5 PS6 PS9 PS12, SP1-SP20, LW1-LW6, AW, CP1/CP3-CP9, MKP,
# D5/D6, H1/H2, UF1. Each cell asserts the decision its end-to-end cell in run.sh asserted, through
# the SAME lib.sh predicate, unchanged. What changes is how a predicate's `bash <subject>` runs: the `bash` function
# below catches the five subjects by path and runs each in a subshell of this process --
#   the join                            join_main, the join sourced once here
#   the remediation guard hook         hook_pretool_head, the hook sourced in the subshell (its top level reads
#                                       CLAUDE_PROJECT_DIR and stamps TIMESTAMP through `date`, so per call)
#   the derivation-capture hook         the hook sourced in the subshell with no arguments, as its CLI has
#   validate-artifact-derivations.sh    sourced in the subshell with the CLI's arguments
#   validate-adversarial-convergence.sh the same (H1/H2); it resolves its siblings from BASH_SOURCE, not $0
# -- and every other program, and every program a subject itself starts, as a child, exactly as before. The subshell
# first reduces its names to what a CLI child starts with (ub_scrub): the exported environment, a VAR=x prefix
# included, plus the join's own top-level names; and `set +o pipefail`, which lib.sh sets and no subject does.
#
# WHAT A SUBSHELL CANNOT REPRODUCE, and why it does not move a decision here:
# - hook_pretool_head is arms 0-2L only. A dispatched (agent_id) Edit/Write/MultiEdit ends inside it, exactly as the
#   CLI does. A LEAD payload (no agent_id) or a Read falls past arm 2L in the CLI and through the end of the function
#   here; only arms 2 and 2L write the artifact or verdict ledger, so L1's "the lead's subject-file edit adds one
#   agent_id "" row and a Read adds none" is the same decision either way. No cell here reads a lead drive's hook output.
# SEAM-B cells below hold each in-process route byte-identical to the CLI on one passing and one refusing input.
# CLI-B cells keep ONE end-to-end pass and refusal per join mode this half owns (clause 6): UB_CLI=1 in front of
# the same predicate runs every subject as a child.
#
# Exit: 0 every cell passed, 1 a cell failed, 2 the fixture could not run.
set -u
NAME="remediator-shard-join-reader-b"
UB_HERE="$(cd "$(dirname "$0")" && pwd)"
[ -f "$UB_HERE/lib.sh" ] || { echo "FIXTURE BROKEN: lib.sh is absent beside $0; nothing was asserted" >&2; exit 2; }
# shellcheck source=/dev/null
. "$UB_HERE/lib.sh" > /dev/null || { echo "FIXTURE BROKEN: sourcing lib.sh failed" >&2; exit 2; }
MUT_LIB="$(cd "$HERE/../lib" 2>/dev/null && pwd)/mutant.sh"
[ -f "$MUT_LIB" ] || { echo "FIXTURE BROKEN: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
# shellcheck source=/dev/null
. "$MUT_LIB"
# each in-process pass of a subject below is logged by fx_inproc (lib/mutant.sh) under its root-relative path
UB_ROOT="$PWD"; RSJ_J=core/scripts/join-remediator-shards.sh; RSJ_H=core/hooks/ai-dlc-gate-remediation-guard.sh
# ub_capmark: an `#inproc` marker for one in-process pass of the capture hook, written beside the fx_inproc row it
# pairs with, so the validator the hook starts as a program names that pass as its parent. The counter is a file
# because every pass runs in a subshell; UB_CAPMARK survives ub_scrub by its UB_ prefix.
UB_CAPMARK="$WORK/.ub-capmark.n"
ub_capmark() { # <subject path, exactly as fx_inproc was given it>
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  local n=0
  { read -r n < "$UB_CAPMARK"; } 2>/dev/null || n=0
  n=$((n + 1)); printf '%s\n' "$n" > "$UB_CAPMARK"
  printf '#inproc\t%s\t\t%s\t%s\n' "c$$.$n" "${FXCOUNT_PARENT:-}" "$1" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="c$$.$n"
}

# ------------------------------------------------------------------------- the in-process route
UB_V0=" $(compgen -v | tr '\n' ' ') "; UB_F0=" $(compgen -A function | tr '\n' ' ') "
# shellcheck source=/dev/null
fx_inproc "$JOIN" && . "$JOIN" || { echo "FIXTURE BROKEN: sourcing $JOIN failed" >&2; exit 2; }
declare -F join_main >/dev/null || { echo "FIXTURE BROKEN: $JOIN defined no join_main when sourced; nothing was asserted" >&2; exit 2; }
# The join's own top-level names: what sourcing it added, measured, never hand-listed.
UB_JV=""; for _ub in $(compgen -v); do case "$UB_V0" in *" $_ub "*) ;; *) UB_JV="$UB_JV $_ub" ;; esac; done
UB_JF=""; for _ub in $(compgen -A function); do case "$UB_F0" in *" $_ub "*) ;; *) UB_JF="$UB_JF $_ub" ;; esac; done
case " $UB_JV " in *" refuse_n "*) ;; *) echo "FIXTURE BROKEN: the join's measured top-level names lack refuse_n" >&2; exit 2 ;; esac
ub_scrub() { # <keep vars> <keep funcs> -- this subshell's names reduced to a CLI child's
  local _uv _ue
  _ue=" $(compgen -e | tr '\n' ' ') "
  for _uv in $(compgen -v); do
    case "$_uv" in
      BASH*|IFS|OPTIND|OPTERR|OPTARG|PPID|UID|EUID|SHELLOPTS|HISTCMD|LINENO|RANDOM|SECONDS|FUNCNAME|PIPESTATUS|GROUPS|DIRSTACK|HOSTTYPE|MACHTYPE|OSTYPE|HOSTNAME|SHLVL|PWD|OLDPWD|_|SRCDIR|UB_*|_uv|_ue|PS1|PS2|PS4) continue ;;
    esac
    case "$_ue" in *" $_uv "*) continue ;; esac
    case " $1 " in *" $_uv "*) continue ;; esac
    unset -v "$_uv" 2>/dev/null; unset -v "$_uv" 2>/dev/null
  done
  for _uv in $(compgen -A function); do
    case " $2 bash fx_inproc ub_scrub ub_capmark " in *" $_uv "*) ;; *) unset -f "$_uv" ;; esac
  done
}
bash() {
  [ -z "${UB_CLI:-}" ] || { command bash "$@"; return; }
  # a start a routed subject makes from inside its own in-process call (the join runs the seal and the worklist) is
  # routed the same way, in a subshell of that call; every other child start is a real one
  if [ -n "${UB_IN:-}" ]; then case "${1:-}" in "${SRCDIR:-/nonexistent/rj}/content-seal.sh"|"${SRCDIR:-/nonexistent/rj}/serial-remediation-worklist.sh") ;; *) command bash "$@"; return ;; esac; fi
  case "${1:-}" in
    "${JOIN:-/nonexistent/rj}") UB_K=join ;;
    */ai-dlc-gate-remediation-guard.sh) UB_K=hook ;;
    */ai-dlc-derivation-capture.sh) UB_K=cap ;;
    */validate-artifact-derivations.sh|*/validate-adversarial-convergence.sh) UB_K=dval ;;
    "${SRCDIR:-/nonexistent/rj}/content-seal.sh") UB_K=seal ;;
    "${SRCDIR:-/nonexistent/rj}/serial-remediation-worklist.sh") UB_K=srw ;;
    *) command bash "$@"; return ;;
  esac
  UB_F="$1"; shift
  (
    UB_IN=1; set +o pipefail
    case "$UB_K" in
      seal) ub_scrub "" ""; unset -v SRCDIR; . "${UB_F%/*}/content-seal.sh" || exit 125; fx_inproc "$UB_ROOT/core/scripts/content-seal.sh"; seal_main "$@" ;;
      srw) ub_scrub "" ""; unset -v SRCDIR; . "${UB_F%/*}/serial-remediation-worklist.sh" || exit 125; fx_inproc "$UB_ROOT/core/scripts/serial-remediation-worklist.sh"; srw_main "$@" ;;
      join) fx_inproc $RSJ_J; ub_scrub "$UB_JV" "$UB_JF"; join_main "$@" ;;
      hook) fx_inproc $RSJ_H; ub_scrub "" ""; set --; ( . "$UB_F"; grg_config; fx_inproc "$UB_ROOT/core/hooks/ai-dlc-gate-remediation-guard.sh"; hook_pretool_head ) ;;
      cap) ub_scrub "" ""; set --; . "${UB_F%/*}/ai-dlc-derivation-capture.sh"; [[ "$UB_F" != */core/* ]] || { fx_inproc "$UB_ROOT/core/hooks/ai-dlc-derivation-capture.sh"; ub_capmark "$UB_ROOT/core/hooks/ai-dlc-derivation-capture.sh"; }; adc_main ;; # wrapped: sourcing defines adc_main only
      dval)
        # A pass is logged only when the file is the subject itself ($DVAL, $CONV): a world's installed copy and
        # p_vcrash's crash-injected copy are no pass of it. Decided before ub_scrub, which unsets DVAL and CONV.
        UB_P=""; case "$UB_F" in "$DVAL") UB_P="$DVAL" ;; "$CONV") UB_P="$CONV" ;; esac
        case "$UB_F" in
          */validate-artifact-derivations.sh) ub_scrub "" ""; . "${UB_F%/*}/validate-artifact-derivations.sh"; [ -z "$UB_P" ] || fx_inproc "$UB_ROOT/core/scripts/validate-artifact-derivations.sh"; vad_cli "$@" ;; # the loadable validator: sourcing runs nothing
          *) [ -z "$UB_P" ] || fx_inproc "$UB_P"; ub_scrub "" ""; ( . "$UB_F"; vac_main "$@" ) ;; # wrapped: sourcing defines vac_main only
        esac ;;
    esac
  )
}

# ------------------------------------------------------------------------- SEAM-B: each route byte-identical to the CLI
sj_world_pass() { local w; w="$(new_world)"; three_writers "$w"; part "$w" 01 2.1; part "$w" 02 2.2; part "$w" 03 3.1; stamp "$w"; printf '%s' "$w"; }
ub_join() { # <cli 0|1> <world> <cell tag> args... -> "rc|output", run on a fresh copy of the world
  local c="$1" d o rc t="$3"; d="$(mktemp -d "$WORK/ub.XXXXXX")" && cp -R "$2" "$d/w" || return 1
  shift 3
  if [ "$c" = 1 ]; then o="$(FXCELL="cli-b-join-$t" UB_CLI=1 AI_DLC_PROJECT_ROOT="$d/w" bash "$JOIN" "$@" 2>&1)"; rc=$?
  else o="$(AI_DLC_PROJECT_ROOT="$d/w" bash "$JOIN" "$@" 2>&1)"; rc=$?; fi
  printf '%s|%s' "$rc" "${o//$d/WORLD}"
}
_w="$(sj_world_pass)"; _u="$(jnow)"
_pa=(--sprint 305 --artifact stories --pass 1 --artifact-path "$SLOT" --since 2000-01-01T00:00:00Z --until "$_u")
_ra=(--sprint 305 --artifact stories --pass 1 --since 2000-01-01T00:00:00Z --until "$_u")
_pi="$(ub_join 0 "$_w" pass "${_pa[@]}")"; _pc="$(ub_join 1 "$_w" pass "${_pa[@]}")"
_ri="$(ub_join 0 "$_w" refuse "${_ra[@]}")"; _rc="$(ub_join 1 "$_w" refuse "${_ra[@]}")"
if [ "${_pc%%|*}" = 0 ] && [ "${_rc%%|*}" = 2 ] && [ "$_pi" = "$_pc" ] && [ "$_ri" = "$_rc" ] && [ "$_pc" != "$_rc" ]; then
  ok "SEAM-B-JOIN: the bash override's in-process join (scrubbed names, pipefail off) answers byte-identically to the CLI child on a passing join (rc 0) and a refusing one (rc 2), and the two differ"
else
  bad "SEAM-B-JOIN: pass cli=[${_pc%%|*}] equal=$([ "$_pi" = "$_pc" ] && echo y || echo n); refuse cli=[${_rc%%|*}] equal=$([ "$_ri" = "$_rc" ] && echo y || echo n)"
fi
ub_hook() { # <cli 0|1> <agent> [ts] -> the world's ledger rows (ts and root removed when unpinned) and the hook's stdout|rc
  local w o rc; w="$(new_world)"
  jq -nc --arg f "$w/$REL/$S21" --arg a "$2" '{session_id:"t", tool_name:"Edit", transcript_path:"", tool_input:{file_path:$f}} + (if $a == "" then {} else {agent_id:$a} end)' > "$WORK/ubh.payload"
  if [ -n "${3:-}" ]; then
    if [ "$1" = 1 ]; then o="$(FXCELL=cli-b-hook-pinned UB_CLI=1 FIX_DRIVE_TS="$3" PATH="$DSHIM:$PATH" CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/ubh.payload" 2>&1)"; rc=$?
    else o="$(FIX_DRIVE_TS="$3" PATH="$DSHIM:$PATH" CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/ubh.payload" 2>&1)"; rc=$?; fi
    jq -c 'del(.root)' "$w/_bmad-output/planning-artifacts/.artifact-writes.jsonl" 2>/dev/null | sed "s#$w#WORLD#g"
  else
    if [ "$1" = 1 ]; then o="$(FXCELL=cli-b-hook-unpinned UB_CLI=1 CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/ubh.payload" 2>&1)"; rc=$?
    else o="$(CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/ubh.payload" 2>&1)"; rc=$?; fi
    jq -c 'del(.ts, .root)' "$w/_bmad-output/planning-artifacts/.artifact-writes.jsonl" 2>/dev/null | sed "s#$w#WORLD#g"
  fi
  printf '%s|%s' "${o//$w/WORLD}" "$rc"
}
_hi="$(ub_hook 0 "$AG1" 2026-06-01T00:05:00Z)"; _hc="$(ub_hook 1 "$AG1" 2026-06-01T00:05:00Z)"
_ui="$(ub_hook 0 "$AG2")"; _uc="$(ub_hook 1 "$AG2")"
if [ "$_hi" = "$_hc" ] && [ "$_ui" = "$_uc" ] && [ "$_hc" != "$_uc" ] && grep -qF '"ts":"2026-06-01T00:05:00Z"' <<<"$_hc"; then
  ok "SEAM-B-HOOK: the override's in-process hook writes the CLI hook's ledger row byte-for-byte (root aside) with the date shim's pinned ts reaching the hook's TIMESTAMP, and the same for an unpinned drive"
else
  bad "SEAM-B-HOOK: pinned in=[$_hi] cli=[$_hc]; unpinned in=[$_ui] cli=[$_uc]"
fi
ub_cap() { # <cli 0|1> -> the D5 world's stale control (rc 2) and accepted document-naming part (rc 0), "rc:rc|stderr"
  local w c e1 e2 r1 r2
  w="$(deriv_world)" || { printf 'NOWORLD'; return; }
  c="$w/_bmad-output/ctl.md"
  printf '```derived\n$ grep -c Repaired %s\n5\n```\n' "$DOCREL" > "$c"
  if [ "$1" = 1 ]; then FXCELL=cli-b-cap-stale UB_CLI=1 capture "$DHOOK" "$w" "$c"; else capture "$DHOOK" "$w" "$c"; fi; r1=$CAP_RC; e1="$(sed -e "s#$w#WORLD#g" -e 's#ai-dlc-derivcap\.[A-Za-z0-9]*#DERIVCAP#g' "$CAP_ERR")"
  fence_part "$w" "$DOCREL"
  if [ "$1" = 1 ]; then FXCELL=cli-b-cap-doc UB_CLI=1 capture "$DHOOK" "$w" "$w/$RDREL/2.md"; else capture "$DHOOK" "$w" "$w/$RDREL/2.md"; fi; r2=$CAP_RC; e2="$(cat "$CAP_ERR")"
  printf '%s:%s|%s|%s' "$r1" "$r2" "$e1" "$e2"
}
_ci="$(ub_cap 0)"; _cc="$(ub_cap 1)"
if [ "${_cc%%|*}" = "2:0" ] && [ "$_ci" = "$_cc" ] && grep -qF "is not backed by" <<<"$_cc"; then
  ok "SEAM-B-CAPTURE: the derivation-capture hook sourced in process refuses D5's stale control (rc 2, the same stderr) and accepts the document-naming part (rc 0, silent), byte-identically to the CLI hook"
else
  bad "SEAM-B-CAPTURE: in=[${_ci%%|*}] cli=[${_cc%%|*}] equal=$([ "$_ci" = "$_cc" ] && echo y || echo n)"
fi
ub_dval() { # <cli 0|1> <world> <target> [<cell id>] -> "rc|output"; the CLI start (the world's installed copy, which the
  # invocation judge counts against core/scripts/validate-artifact-derivations.sh) carries FXCELL=<cell id>
  local o rc; o="$( cd "$2" && FXCELL="${4:-}" UB_CLI="${1#0}" AI_DLC_PROJECT_ROOT="$2" bash "$2/scripts/ai-dlc/validate-artifact-derivations.sh" "$3" 2>&1 )"; rc=$?
  printf '%s|%s' "$rc" "${o//$2/WORLD}"
}
_dw="$(deriv_world)" && printf '```derived\n$ grep -c Goals %s\n7\n```\n' "$DOCREL" > "$_dw/$SLOT/stale.md"
_vpi="$(ub_dval 0 "$_dw" "$SLOT/architecture-impact.md")"; _vpc="$(ub_dval 1 "$_dw" "$SLOT/architecture-impact.md" cli-b-dval-pass)"
_vri="$(ub_dval 0 "$_dw" "$SLOT/stale.md")"; _vrc="$(ub_dval 1 "$_dw" "$SLOT/stale.md" cli-b-dval-stale)"
if [ "${_vpc%%|*}" = 0 ] && [ "${_vrc%%|*}" = 1 ] && [ "$_vpi" = "$_vpc" ] && [ "$_vri" = "$_vrc" ]; then
  ok "SEAM-B-DVAL: validate-artifact-derivations.sh sourced in process answers a reproducing file (rc 0) and a stale one (rc 1) byte-identically to the CLI"
else
  bad "SEAM-B-DVAL: pass cli rc=${_vpc%%|*} equal=$([ "$_vpi" = "$_vpc" ] && echo y || echo n); stale cli rc=${_vrc%%|*} equal=$([ "$_vri" = "$_vrc" ] && echo y || echo n)"
fi

# THE THREE-WRITER LEDGER, BUILT ONCE. three_writers drives the real hook three times per world; here the three
# rows are driven ONCE into a template world and appended to each later world with `root` (the world's physical
# path, which content-seal.sh filters on) rewritten for it. SEAM-B-TPL holds a copied world equal to a
# hook-driven one over the whole tree, ts aside, and its control shows the comparison sees `root`.
UB_TW="$(new_world)" && three_writers "$UB_TW" || { echo "FIXTURE BROKEN: the template three-writer world did not build" >&2; exit 2; }
UB_TL="$UB_TW/_bmad-output/planning-artifacts/.artifact-writes.jsonl"
[ "$(grep -c . "$UB_TL")" = 3 ] || { echo "FIXTURE BROKEN: the template ledger holds $(grep -c . "$UB_TL") rows, not 3" >&2; exit 2; }
ub_tw_copy() { # <world> [keep-root] -- append the template rows, root rewritten unless keep-root
  local r; r="$(cd "$1" && pwd -P)" || return 1
  if [ -n "${2:-}" ]; then cat "$UB_TL" >> "$1/_bmad-output/planning-artifacts/.artifact-writes.jsonl"
  else jq -c --arg r "$r" '.root = $r' "$UB_TL" >> "$1/_bmad-output/planning-artifacts/.artifact-writes.jsonl"; fi
}
ub_tree() { # <world> -> every file's relative path and bytes, the ledger's ts and the world's path normalised
  local f; ( cd "$1" && find . -type f | LC_ALL=C sort ) | while IFS= read -r f; do
    printf '== %s\n' "$f"
    case "$f" in *.jsonl) jq -c '.ts = "TS"' "$1/$f" | sed "s#$(cd "$1" && pwd -P)#WORLD#g" ;; *) cat "$1/$f" ;; esac
  done
}
_ta="$(new_world)"; three_writers "$_ta"; _tb="$(new_world)"; ub_tw_copy "$_tb"; _tc="$(new_world)"; ub_tw_copy "$_tc" keep
_tA="$(ub_tree "$_ta")"; _tB="$(ub_tree "$_tb")"; _tC="$(ub_tree "$_tc")"
if [ "$_tA" = "$_tB" ] && [ "$_tA" != "$_tC" ] && grep -qF '"root":"WORLD"' <<<"$_tA"; then
  ok "SEAM-B-TPL: a world given the template's three rows (root rewritten) equals a world the hook drove three times, whole tree, ts aside; the same copy with root left as the template's differs"
else
  bad "SEAM-B-TPL: driven=copied $([ "$_tA" = "$_tB" ] && echo y || echo n); control (root kept) differs $([ "$_tA" != "$_tC" ] && echo y || echo n)"
fi
three_writers() { ub_tw_copy "$1"; }

# WORLDS BUILT ONCE (fixture-mutants.md clause 4). The world a predicate joins is built by one
# lib.sh builder (unwm_build, uw_build, uwamb_build, uwshard_build, sibw_build, untilfut_build, deriv_world,
# subj_world). ub_tpl builds a world the
# first time its key is asked and snapshots it beside it; every later ask moves the used world aside and restores the
# snapshot AT THE SAME PATH, because the ledger's root and transcript_path and the split manifests are absolute. A CLI-B
# run (UB_CLI set) builds every world afresh, so its hook rows come from the CLI hook.
ub_tpl() { # <key> <builder> [args] -> the world path
  local f="$WORK/ub-tpl.$1" b="$2" w; shift 2
  if [ -n "${UB_CLI:-}" ]; then ub_build "$b" "$@"; return; fi
  if [ -s "$f" ]; then
    w="$(cat "$f")"
    if [ -e "$w" ]; then mv "$w" "$(mktemp -d "$WORK/ub-used.XXXXXX")/w" || return 1; fi
    cp -Rp "$w.tpl" "$w" || return 1
  else
    w="$(ub_build "$b" "$@")" && [ -n "$w" ] && [ -d "$w" ] || return 1
    cp -Rp "$w" "$w.tpl" || return 1
    printf '%s' "$w" > "$f"
  fi
  printf '%s' "$w"
}
# ub_build <builder> [args]: each builder called by its literal name, and the rename below spelled `name() body`, so
# P2 (scripts/validate-fixture-invocations.sh) resolves every command word here to a non-entry.
ub_build() {
  local b="$1"; shift
  case "$b" in
    _ub_orig_unwm_build) _ub_orig_unwm_build "$@" ;;
    _ub_orig_uw_build) _ub_orig_uw_build "$@" ;;
    _ub_orig_uwamb_build) _ub_orig_uwamb_build "$@" ;;
    _ub_orig_uwshard_build) _ub_orig_uwshard_build "$@" ;;
    _ub_orig_sibw_build) _ub_orig_sibw_build "$@" ;;
    _ub_orig_untilfut_build) _ub_orig_untilfut_build "$@" ;;
    _ub_orig_deriv_world) _ub_orig_deriv_world "$@" ;;
    _ub_orig_subj_world) _ub_orig_subj_world "$@" ;;
    *) echo "FIXTURE BROKEN: ub_tpl has no builder $b" >&2; return 2 ;;
  esac
}
for _f in unwm_build uw_build uwamb_build uwshard_build sibw_build untilfut_build deriv_world subj_world; do
  declare -F "$_f" > /dev/null || { echo "FIXTURE BROKEN: lib.sh defines no $_f" >&2; exit 2; }
  UB_DF="$(declare -f "$_f")"; UB_DP="$_f () "
  [ "${UB_DF#$UB_DP}" != "$UB_DF" ] || { echo "FIXTURE BROKEN: declare -f $_f does not open with '$UB_DP'" >&2; exit 2; }
  eval "_ub_orig_${_f}() ${UB_DF#$UB_DP}"
done
unwm_build() { ub_tpl unwm _ub_orig_unwm_build; }
uw_build() { ub_tpl "uw-$(printf '%s|' "$@" | cksum | cut -d' ' -f1)" _ub_orig_uw_build "$@"; }
uwamb_build() { ub_tpl uwamb _ub_orig_uwamb_build; }
uwshard_build() { ub_tpl uwshard _ub_orig_uwshard_build; }
sibw_build() { ub_tpl "sib-$(printf '%s|' "$@" | cksum | cut -d' ' -f1)" _ub_orig_sibw_build "$@"; }
untilfut_build() { ub_tpl untilfut _ub_orig_untilfut_build; }
deriv_world() { ub_tpl deriv _ub_orig_deriv_world; }
# subj_world reads SJRD SJPA SPECREL and SJSD: all in the key.
subj_world() { ub_tpl "sj-$(printf '%s|' "$SJRD" "$SJPA" "$SPECREL" "$SJSD" | cksum | cut -d' ' -f1)" _ub_orig_subj_world; }

# L1-L3: the ledger, as the REAL hook writes it.
w="$(new_world)"; three_writers "$w"
drive "$w" Edit "$w/$REL/$S21" ""                     # the LEAD: no agent_id
drive "$w" Read "$w/$REL/$S22" "$AG1"                 # not an edit
L="$w/_bmad-output/planning-artifacts/.artifact-writes.jsonl"
if [ -f "$L" ]; then
  n_rows="$(grep -c . "$L")" || n_rows=0
  n_kind="$(jq -r 'select(.kind == "artifact-write") | .path' "$L" | sort -u | grep -c .)" || n_kind=0
  n_path="$(jq -r '.path' "$L" | grep -c "^$REL/")" || n_path=0
  n_lead="$(jq -r 'select(.agent_id == "") | .path' "$L" | grep -cx "$REL/$S21")" || n_lead=0
  if [ "$n_rows" -eq 4 ] && [ "$n_kind" -eq 3 ] && [ "$n_path" -eq 4 ] && [ "$n_lead" -eq 1 ]; then
    ok "L1: three dispatched edits (absolute, relative, absolute) -> 3 rows, kind artifact-write, ONE path spelling; the lead's edit of a subject file adds one agent_id \"\" row (a sanctioned lead re-render, BL-1293) and a Read adds none"
  else
    bad "L1: the hook wrote rows=$n_rows paths=$n_kind normalized=$n_path lead=$n_lead, expected 4/3/4/1: $(cat "$L")"
  fi
else
  bad "L1: the real hook wrote no .artifact-writes.jsonl for three dispatched edits"
fi
[ ! -e "$w/_bmad-output/gate-adjudication/.verdict-writes.jsonl" ] \
  && ok "L2: planning-artifact writes never reach .verdict-writes.jsonl, whose earliest row is the binding epoch" \
  || bad "L2: a planning-artifact write reached .verdict-writes.jsonl -- it moves the verdict binding's epoch"
w2="$(new_world)"
drive "$w2" Write "$w2/_bmad-output/gate-adjudication/story-20260811T193044Z.verdict.json" "$AG1"
if [ -f "$w2/_bmad-output/gate-adjudication/.verdict-writes.jsonl" ] \
   && [ ! -e "$w2/_bmad-output/planning-artifacts/.artifact-writes.jsonl" ]; then
  ok "L3: the mirror -- a dispatched verdict write lands in .verdict-writes.jsonl and not in the artifact ledger (the route is by path, both ways)"
else
  bad "L3: a dispatched verdict write did not route to .verdict-writes.jsonl alone"
fi

# L4: the hook's three evidence keys, on both ledgers. A payload carrying tool_use_id and the parent
# transcript_path -> the row carries that id and path; agent_transcript true exactly when
# <transcript minus .jsonl>/subagents/agent-<id>.jsonl exists; a payload with no tool_use_id -> the key
# present and EMPTY. The allow is unchanged: hook stdout and rc are byte-equal for the keyed and the
# keyless payload of the same write.
l4_check() { # <hook> -> 0 when every property holds; L4_MSG names what was read
  local HOOK="$1" w tp L V l4 l4v want l4k l4n
  w="$(new_world)"; tp="$w/projects/sess-9.jsonl"; mkdir -p "$w/projects/sess-9/subagents"
  : > "$w/projects/sess-9/subagents/agent-$AG1.jsonl"
  drive "$w" Edit "$w/$REL/$S21" "$AG1" toolu_L4A "$tp"
  drive "$w" Edit "$w/$REL/$S22" "$AG2" toolu_L4B "$tp"
  drive "$w" Edit "$w/$REL/$S31" "$AG3"
  drive "$w" Write "$w/_bmad-output/gate-adjudication/story-20260811T193044Z.verdict.json" "$AG1" toolu_L4V "$tp"
  L="$w/_bmad-output/planning-artifacts/.artifact-writes.jsonl"; V="$w/_bmad-output/gate-adjudication/.verdict-writes.jsonl"
  l4="$(jq -rs '[.[] | [.agent_id, (.tool_use_id | tostring), (.transcript_path | tostring), (.agent_transcript | tostring)] | join(",")] | join(" ")' "$L" 2>/dev/null)"
  l4v="$(jq -rs '[.[] | [(.tool_use_id | tostring), (.agent_transcript | tostring)] | join(",")] | join(" ")' "$V" 2>/dev/null)"
  want="$AG1,toolu_L4A,$tp,true $AG2,toolu_L4B,$tp,false $AG3,,,false"
  jq -nc --arg f "$w/$REL/$S21" --arg tp "$tp" --arg a "$AG1" '{session_id:"t", tool_name:"Edit", transcript_path:$tp, tool_use_id:"toolu_L4C", agent_id:$a, tool_input:{file_path:$f}}' > "$WORK/l4k.json"
  jq -nc --arg f "$w/$REL/$S21" --arg a "$AG1" '{session_id:"t", tool_name:"Edit", transcript_path:"", agent_id:$a, tool_input:{file_path:$f}}' > "$WORK/l4n.json"
  CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/l4k.json" > "$WORK/l4k.out" 2>&1; l4k=$?
  CLAUDE_PROJECT_DIR="$w" bash "$HOOK" < "$WORK/l4n.json" > "$WORK/l4n.out" 2>&1; l4n=$?
  L4_MSG="rows [$l4] want [$want]; verdict row [$l4v] want [toolu_L4V,true]; hook rc keyed=$l4k keyless=$l4n; stdout equal: $(cmp -s "$WORK/l4k.out" "$WORK/l4n.out" && echo yes || echo no)"
  [ "$l4" = "$want" ] && [ "$l4v" = "toolu_L4V,true" ] && [ "$l4k" -eq 0 ] && [ "$l4n" -eq 0 ] && cmp -s "$WORK/l4k.out" "$WORK/l4n.out"
}
if l4_check "$HOOK"; then
  ok "L4: tool_use_id and transcript_path recorded from the payload on both ledgers, an absent id an EMPTY key, agent_transcript true only where the agent's own transcript exists; the allow byte-identical with and without the keys"
else
  bad "L4: $L4_MSG"
fi

p_disjoint "$JOIN"  && ok "J1: three disjoint writers and three parts (real s305 repair blocks, no agent id) -> JOINED, 3 parts / 3 writers" \
  || bad "J1: a disjoint shard set did not join (rc=$RC): $(cat "$JO")"
p_overlap "$JOIN"   && ok "J2: one file written by two agents under two path spellings -> REFUSED 'more than one agent', nothing written" \
  || bad "J2: a two-writer file was not refused by the overlap arm (rc=$RC): $(cat "$JO")"
p_missing "$JOIN"   && ok "J3: a writer whose part never arrived -> REFUSED 'cited by no shard record -- a missing shard', nothing written" \
  || bad "J3: a missing part was not refused (rc=$RC): $(cat "$JO")"
p_unwritten "$JOIN" && ok "J4: a part citing a file no agent wrote -> REFUSED 'which no dispatched agent wrote', nothing written" \
  || bad "J4: a part citing an unwritten file was not refused (rc=$RC): $(cat "$JO")"
p_epics "$JOIN"     && ok "J6: a shard whose part cites ONLY epics/epics.md (a real s310 block), with --artifact-path the sprint slot -> JOINED, 4 parts / 4 writers" \
  || bad "J6: an epics-only shard did not join under the sprint slot (rc=$RC): $(cat "$JO")"
p_shardrow "$JOIN"  && ok "J7: remediators' own part-file writes under s305/shards/ are ledger rows and are not read as a missing shard -> JOINED" \
  || bad "J7: a part-file write under shards/ was read as an artifact write (rc=$RC): $(cat "$JO")"
p_roundsreturn "$JOIN" && ok "J8: a round-dispatcher's s305/rounds/<round>.return write is the round's own machinery, not a missing shard -> JOINED, 3 parts / 3 writers" \
  || bad "J8: a rounds/<round>.return write was read as an artifact write (rc=$RC): $(cat "$JO")"
p_roundslane "$JOIN"   && ok "J9: two part records written at s305/rounds/<round>/lane-N.md (one absolute, one relative) are not read as a missing shard -> JOINED, 3 parts / 3 writers" \
  || bad "J9: a part record under rounds/ was read as an artifact write (rc=$RC): $(cat "$JO")"
p_roundsonly "$JOIN"   && ok "J10: a remediator whose ONLY record sits under s305/rounds/ -> its story write is REFUSED 'cited by no shard record -- a missing shard', and no rounds/ row is named" \
  || bad "J10: a remediator with no part under shards/ was not refused as a missing shard, or a rounds/ row was named (rc=$RC): $(cat "$JO")"
p_bothdirs "$JOIN"  && ok "J5: shards/stories-p1/ (adversary) beside shards/stories-repair-p1/ for the same pass -> the join reads only its own dir, 3 parts" \
  || bad "J5: the join read the adversary shard dir of the same pass (rc=$RC): $(cat "$JO")"
p_docjoin "$JOIN"    && ok "D1: --document, three section writers and three parts -> JOINED, 3 parts / 3 writers, the document ASSEMBLED with all three edits, sections/ cleared, the record opening with the J2 link triple (root-relative artifact, split sha before, assembled sha after)" \
  || bad "D1: a disjoint section repair did not join and assemble (rc=$RC): $(cat "$JO")"
p_docoverlap "$JOIN" && ok "D2: --document, one section copy written by two agents -> REFUSED 'more than one agent', no record, the document untouched" \
  || bad "D2: two writers on one section were not refused, or the document moved (rc=$RC): $(cat "$JO")"
p_asmrefuse "$JOIN"  && ok "D3: --document over a document written in place after the split -> the assembler's REFUSED line, exit 2, NO record written" \
  || bad "D3: an assembly refusal did not stop the join before its record (rc=$RC): $(cat "$JO")"
p_filesguard "$JOIN" && ok "D4: the same split dir joined WITHOUT --document -> REFUSED 'was split by section', nothing written" \
  || bad "D4: a files-mode join accepted a section-split repair dir (rc=$RC): $(cat "$JO")"
p_absroot "$JOIN"    && ok "A1: a part citing its file ABSOLUTELY under the root -> JOINED, 1 part / 1 writer" \
  || bad "A1: an absolute citation under the root did not join (rc=$RC): $(cat "$JO")"
p_absforeign "$JOIN" && ok "A2: the same file cited under a FOREIGN root -> REFUSED 'which no dispatched agent wrote', nothing written" \
  || bad "A2: a foreign-root citation was not refused as unwritten (rc=$RC): $(cat "$JO")"
p_absslash "$JOIN"   && ok "A4: AI_DLC_PROJECT_ROOT with a trailing slash, an absolute citation -> JOINED" \
  || bad "A4: a trailing-slash root's absolute citation did not join (rc=$RC): $(cat "$JO")"
p_absdouble "$JOIN"  && ok "A7: an absolute citation carrying a doubled slash (a TMPDIR ending in /) -> JOINED" \
  || bad "A7: a doubled-slash absolute citation did not join (rc=$RC): $(cat "$JO")"
p_basecite "$JOIN"   && ok "A5: control -- a bare basename citation still resolves -> JOINED" \
  || bad "A5: a basename citation stopped resolving (rc=$RC): $(cat "$JO")"
if p_unwrittenmsg "$JOIN"; then ok "A6: the UNWRITTEN refusal names the Bash cause and the re-dispatch, and not hand-assembly"
else bad "A6: the UNWRITTEN refusal line does not name the Bash cause and the re-dispatch, or names hand-assembly: $(cat "$JO")"; fi
# A8-A11 (BL-803): the UNWRITTEN remedy read from the ledger with the time filter dropped; A6 is the NONE control.
if p_uwbefore "$JOIN"; then ok "A8: the cited file written only BEFORE --since, at three ts by two agents neither of them the part's writer -> the LATEST row's ts and agent, the record-rewrite remedy, and no Bash cause"
else bad "A8: the before-window remedy is not the latest row's, or still names the Bash cause (rc=$RC): $(cat "$JO")"; fi
p_uwafter "$JOIN" && ok "A9: the cited file written only AFTER --until -> the EARLIEST after-window row and the new --until remedy" \
  || bad "A9: the after-window remedy is absent or not the earliest row's (rc=$RC): $(cat "$JO")"
p_uwaside "$JOIN" && ok "A10: a --rerun part citing a file whose only in-window row the re-run superseded, a rounds/<round>.return row in the window -> the set-aside remedy naming that row, and no rounds/ row named" \
  || bad "A10: the set-aside remedy is absent (rc=$RC): $(cat "$JO")"
p_uwboth "$JOIN" && ok "A11: a before- and an after-window row -> the BEFORE clause, then '; also ' and the AFTER clause" \
  || bad "A11: both window sides were not named, joined by '; also ' (rc=$RC): $(cat "$JO")"
if p_uwamb "$JOIN"; then ok "A12: a cited basename resolving to two paths once the time filter is dropped -> exactly the NONE clause"
else bad "A12: the ambiguous-once-untimed remedy is not exactly the NONE clause (rc=$RC): $(cat "$JO")"; fi
p_sjaside "$JOIN" && ok "A13: subject mode, a part citing the prd.md written IN PLACE, no --rerun -> the no-rerun set-aside clause, and no '(a --rerun supersedes it)'" \
  || bad "A13: the subject-mode set-aside remedy is not the no-rerun text (rc=$RC): $(cat "$JO")"
if p_uwshard "$JOIN"; then ok "A14: a token that is a /-suffix only of a path under shards/, and one only of a path under rounds/, each written in the window -> exactly the NONE clause for both"
else bad "A14: the shards/ row reached the remedy lookup (rc=$RC): $(cat "$JO")"; fi
if p_sjrraside "$JOIN"; then ok "A15: subject mode WITH --rerun (A13's in-place prd.md row, another section re-run) -> exactly the rerun set-aside clause, '(a --rerun supersedes it)' included"
else bad "A15: the subject-mode --rerun set-aside remedy is not the rerun text (rc=$RC): $(cat "$JO")"; fi

# ---- subject mode. B2 first: a dispatched Write of the SPEC under specs/s9/ is a ledger row, and a
# Write under specs/ outside a sprint slot is not (the near-miss).
SJW="$(subj_world)"
if [ -n "$SJW" ]; then
  drive "$SJW" Write "$SJW/$SPECREL" "$AG1"
  drive "$SJW" Write "$SJW/_bmad-output/specs/README.md" "$AG2"
  n_spec="$(grep -c "\"path\":\"$SPECREL\"" "$SJW/$SJPA/.artifact-writes.jsonl" 2>/dev/null)" || n_spec=0
  n_near="$(grep -c '"path":"_bmad-output/specs/README.md"' "$SJW/$SJPA/.artifact-writes.jsonl" 2>/dev/null)" || n_near=0
  [ "$n_spec" -eq 1 ] && [ "$n_near" -eq 0 ] \
    && ok "B2: the real hook ledgers a dispatched Write of specs/s9/kernel/SPEC.md (1 row) and not one of specs/README.md (0)" \
    || bad "B2: SPEC rows=$n_spec (want 1), specs/README.md rows=$n_near (want 0)"
  n_sec="$(awk -F'\t' '$1 == "part" && $7 != "-"' "$SJW/$SJRD/.subject" | grep -c .)" || n_sec=0
  n_whole="$(awk -F'\t' '$1 == "part" && $7 == "-"' "$SJW/$SJRD/.subject" | grep -c .)" || n_whole=0
  [ "$n_sec" -ge 2 ] && [ "$n_whole" -ge 1 ] \
    && ok "SJ0: the subject seed splits into $n_sec section part(s) and $n_whole whole-file part(s), so both join paths are reachable" \
    || bad "SJ0: FIXTURE BROKEN -- $n_sec section / $n_whole whole-file part(s)"
else
  bad "SJ0: FIXTURE BROKEN -- the subject world did not build"
fi

p_partydoc "$JOIN" && ok "PS5: seats x sections -- a document split into prd-party-repair-p1, joined with --document -> JOINED, sources resolved" \
  || bad "PS5: a section-sharded party repair did not join (rc=$RC): $(cat "$JO")"
p_sjpartysrc "$JOIN" && ok "PS6: --subject --pass party, every part citing a seat file sprint 9 lacks -> REFUSED 'names no seat file' (SJ5 is its ALLOW twin)" \
  || bad "PS6: a subject party repair accepted an unresolvable source (rc=$RC): $(cat "$JO")"
p_partymarked "$JOIN" && ok "PS9: every CITED seat file ends in seat-complete:, the uncited architect-1 does not -> JOINED (the belt is scoped to cited seats)" \
  || bad "PS9: a party repair over finished cited seats did not join (rc=$RC): $(cat "$JO")"
p_partyx4 "$JOIN" && ok "PS12: an earlier step's pre-marker seat cited beside marked architecture seats -> JOINED (its step has no marker)" \
  || bad "PS12: a pre-marker seat of another step was refused (rc=$RC): $(cat "$JO")"

p_specstale "$JOIN" && ok "SP1: --escalations, a spec memlog with a decision AFTER its last phrased Render -> rc 2, REFUSED naming the memlog and '1 (decision) entry(ies) after the last render'" \
  || bad "SP1: a decision after the last re-derived render was not refused (rc=$RC): $(cat "$JO")"
p_specfresh "$JOIN" && ok "SP2: the same memlog with its last decision before the phrased Render -> rc 0, 'rendered through its last decision', ESCALATED-COUNT still printed" \
  || bad "SP2: a rendered-through memlog was refused or its line was not printed (rc=$RC): $(cat "$JO")"
p_spechand "$JOIN" && ok "SP3: an unphrased '(event) Render' (a hand edit's disclosure) then a decision -> rc 0, SPEC-RENDER: SKIP, never read as rendered" \
  || bad "SP3: an unphrased Render line was read as a render (rc=$RC): $(cat "$JO")"
p_specnone "$JOIN" && ok "SP4: no specs directory in the world -> rc 0, SPEC-RENDER: SKIP naming the absent memlog glob" \
  || bad "SP4: an absent spec memlog was refused or not skipped visibly (rc=$RC): $(cat "$JO")"
p_spectwo "$JOIN" && ok "SP5: two memlogs under specs/s305/, one stale -> rc 0, SPEC-RENDER: SKIP naming 2 memlogs (the kernel is exactly one)" \
  || bad "SP5: two spec memlogs were not skipped as ambiguous (rc=$RC): $(cat "$JO")"
p_specother "$JOIN" && ok "SP9: --escalations, a stale memlog in the world but a record citing no specs/s305/ path -> rc 0, the 'cites no specs/s305/ file' SKIP, ESCALATED-COUNT printed" \
  || bad "SP9: a record that repaired no SPEC was judged against the sprint memlog (rc=$RC): $(cat "$JO")"
p_specunread "$JOIN" && ok "SP10: --escalations, a cited stale memlog made unreadable -> rc 2, 'the memlog could not be read' (SKIP SP10 (root) when uid 0)" \
  || bad "SP10: an unreadable memlog was not refused (rc=$RC): $(cat "$JO")"
p_specserial "$JOIN" && ok "SP11: --escalations, a joined record whose terminated serial block alone cites the spec memlog: a decision it appended after the last phrased Render is REFUSED naming the memlog; the Render written after it (before --mark-repair) passes, rendered through" \
  || bad "SP11: the serial block's stale SPEC was not refused, or its rendered SPEC was (rc=$RC): $(cat "$JO")"
p_sjspecstale "$JOIN" && ok "SP6: --subject, the SPEC part's memlog holds a decision after its last phrased Render -> rc 0, the record written, SPEC-RENDER: DEFERRED naming the memlog (the SPEC part's appender owes the render before its mark; the record modes refuse a stale SPEC)" \
  || bad "SP6: subject mode did not defer a stale SPEC memlog (rc=$RC): $(cat "$JO")"
p_sjspecfresh "$JOIN" && ok "SP7: --subject, the same memlog rendered through its last decision -> JOINED, the record written, SPEC-RENDER: rendered through its last decision" \
  || bad "SP7: subject mode refused or did not report a rendered-through SPEC memlog (rc=$RC): $(cat "$JO")"
p_sjspecnone "$JOIN" && ok "SP8: --subject, the SPEC part's memlog does not exist -> JOINED, SPEC-RENDER: SKIP naming that it does not exist" \
  || bad "SP8: subject mode did not skip a missing SPEC memlog visibly (rc=$RC): $(cat "$JO")"
p_sjrenderfake && ok "SP12: --subject (SP7's run), a phrased Render line since the memlog's last commit and no SPEC.md Write row by any dispatch -> SPEC-RENDER: DEFERRED naming the Correction remedy" \
  || bad "SP12: an Edit-only render was not deferred as a Hand-edit: $(cat "$WORK/sp7.out" 2>/dev/null)"
p_sjrenderwrite "$JOIN" && ok "SP13: --subject, the same memlog with the SPEC part's whole-file Write of SPEC.md in the window -> JOINED, 1 Render line and 1 Write dispatch, no DEFERRED" \
  || bad "SP13: a written render was deferred or not reported (rc=$RC): $(cat "$JO")"
p_sjrenderfloor "$JOIN" && ok "SP14: --subject, an Edit-only Render line already COMMITTED and a window appending a Hand-edit -> JOINED, 0 Render lines judged since the commit, no DEFERRED (the floor)" \
  || bad "SP14: a committed Render line was judged (rc=$RC): $(cat "$JO")"
p_specrenderfake "$JOIN" && ok "SP15: --escalations, a never-committed memlog whose Render line no dispatch's SPEC.md Write accounts for -> rc 2, REFUSED with the Correction remedy, ESCALATED-COUNT printed" \
  || bad "SP15: the record mode accepted an unwritten Render line (rc=$RC): $(cat "$JO")"
p_speccorrected "$JOIN" && ok "SP16: --escalations, the Correction path: an Edit-only Render line named by a later '(event) Correction ... line 2', a re-render's SPEC.md Write and a new Render -> rc 0, 1 uncorrected Render line against 1 Write row (the remedy exits the arm)" \
  || bad "SP16: the Correction path did not clear the render-write arm (rc=$RC): $(cat "$JO")"
p_specuncorrected "$JOIN" && ok "SP17: --escalations, SP16 without its Correction line and with no ledger row on the memlog -> rc 2, 2 uncorrected Render lines against 1 Write row, the remedy naming the sanctioned lead re-render" \
  || bad "SP17: an uncorrected second Render line was accepted (rc=$RC): $(cat "$JO")"
p_sjrenderedits "$JOIN" && ok "SP18: --subject, graph s325:49's true render (memlog Edit, SPEC.md Write, memlog Edit, five SPEC.md Edits, one agent, through the real hook) -> JOINED, 1 uncorrected Render line against 1 Write row, no DEFERRED (SPEC.md Edit rows beside a Write do not defer)" \
  || bad "SP18: a true render with SPEC.md Edit rows beside its Write was deferred or not reported (rc=$RC): $(cat "$JO")"
p_sjrendercorrectonly "$JOIN" && ok "SP19: --subject, a Correction-only exit (committed floor, an Edit-only Render line, a Correction naming it, no new Render, no SPEC.md Write) -> SPEC-RENDER: DEFERRED, 1 uncorrected Render line against 0 Write rows (a Correction discounts only when a Render follows it)" \
  || bad "SP19: a Correction with no re-render cleared the render-write arm (rc=$RC): $(cat "$JO")"
p_specredispatch "$JOIN" && ok "SP20: --escalations, the step's exit: a first dispatch's 'edit: n/a' record citing no specs path, its Render line with no SPEC.md Write -> rc 2, the uncorrected-Render refusal (the write arm judges every record); the one re-dispatch (Correction of line 3, SPEC.md Write, new Render, its own record citing the memlog) -> the refused record AND the new one rc 0, 1 uncorrected Render line against 1 Write row" \
  || bad "SP20: an n/a first record was not refused, or the one re-dispatch did not move the refused record and the new one to rc 0 (rc=$RC): $(cat "$JO")"
# LW1-LW7: a lead re-render is sanctioned (BL-1293), the lead's writes driven through the shipping guard and seal recorder.
LW_CTL=""
p_lwrerender "$JOIN" && ok "LW1: --subject, the SPEC part's agent renders (SPEC.md Write, Render p1) and the LEAD re-renders (SPEC.md Write and memlog Edit through the real guard and seal hook, Render p2); controls: 1 lead guard row and 1 lead seal row on SPEC.md -> JOINED, 2 Render lines against 2 Write rows, 1 write of the memlog (the agent's), no DEFERRED" \
  || bad "LW1: a sanctioned lead re-render was deferred or its rows are missing (rows [$LW_CTL], expected [1 1 0 1 1], rc=$RC): $(cat "$JO")"
p_lwnowrite "$JOIN" && ok "LW2: --subject, LW1 with the lead's SPEC.md Write denied (its guard row, no seal row) and its Render line appended -> SPEC-RENDER: DEFERRED, 2 Render lines against 1 Write row, the sanctioned-re-render remedy" \
  || bad "LW2: a lead Render line with no completed lead Write was not deferred (rows [$LW_CTL], expected [1 0 0 1 1], rc=$RC): $(cat "$JO")"
p_lwdouble "$JOIN" && ok "LW3: --subject, one agent SPEC.md Write sealed by the real recorder (actor agent) and two Render lines -> SPEC-RENDER: DEFERRED, 2 against 1 (the agent's own seal row is not a second Write)" \
  || bad "LW3: an agent's seal row was counted as a second Write (rows [$LW_CTL], expected [0 0 1 0 0], rc=$RC): $(cat "$JO")"
p_lwgap "$JOIN" && ok "LW4: --subject, the KNOWN GAP the join's header documents: an agent's Edit-only Render line and a lead SPEC.md Write with no lead Render line -> JOINED, 1 Render line against 1 Write row, no DEFERRED" \
  || bad "LW4: the documented gap (a lead Write covering an agent's false Render) did not read as documented (rows [$LW_CTL], expected [1 1 0 0 0], rc=$RC): $(cat "$JO")"
p_lwleadrows && ok "LW5: lead writes through the real guard to a story, a shard part, a -repair record and SPEC.md -> exactly 2 rows, agent_id \"\", on the story and SPEC.md; the shard part and the record leave none" \
  || bad "LW5: the lead's subject-file rows are not exactly the story and SPEC.md: [$LW_CTL]"
p_lwnotwrite "$JOIN" && ok "LW7: --subject, the lead EDITS SPEC.md (guard and seal rows, tool Edit) and WRITES the memlog whole (guard and seal rows, tool Write) and appends Render p2 -> SPEC-RENDER: DEFERRED, 2 Render lines against 1 Write row (a lead seal row counts only as a Write of SPEC.md)" \
  || bad "LW7: a lead SPEC.md Edit or memlog Write was counted as a render (rows [$LW_CTL], expected [0 0 0 1 1 1 1], rc=$RC): $(cat "$JO")"
p_lwcheckpart "$JOIN" && ok "LW6: --check-part on a part whose cited story's ONLY ledger row is the lead's -> rc 2, the no-row citation refusal; once AG1's row on it exists -> rc 0, CHECK-PART:" \
  || bad "LW6: a lead-only row satisfied a part citation, or an agent row did not (rc=$RC): $(cat "$JO")"

p_agentwrites "$JOIN" && ok "AW1: --agent-writes <subject> over a ledger where a joined writer edited A, B and (earlier) D, a post-join non-subject edited F and the subject edited C and D -> exactly C, D and the not-covered trailer; an unknown agent -> the trailer alone, rc 0; an extra flag -> REFUSED rc 2" \
  || bad "AW1: --agent-writes did not print exactly the subject's paths plus the trailer, or the zero-row and extra-flag cases failed (rc=$RC): $(cat "$JO")"

if p_checkpart "$JOIN"; then ok "CP1: --check-part on a 'siblings: checked' part and on a text-fence part -> rc 0 and they join (the field is ignored); a set-aside part -> rc 2 with the join's own set-aside line byte-for-byte; an extra flag -> REFUSED"
else bad "CP1: --check-part did not reproduce the join's classifier (rc=$RC): $(cat "$JO")"; fi


# CP3 / CP4: --check-part's two tree arms (CHECK-PART-MARK v1). The live run joins each offender world once
# (the join's own refusal is the reference); the predicates ask --check-part only.
if cp_party_build "$JOIN" && p_cpparty "$JOIN"; then ok "CP3: --check-part on a party part sourcing the round-one part file 01.md#F-1 -> rc 2 with the join's own NOFILE line byte-for-byte; the seat-file source architecture-dev-1.md#F-1 -> rc 0, CHECK-PART:"
else bad "CP3: --check-part did not resolve a party part's sources as the join does (rc=$RC, join line '${CP3_JL:-}'): $(cat "$JO")"; fi
if cp_ledger_build "$JOIN" && p_cpledger "$JOIN"; then ok "CP4: --check-part on an edit: line whose note carries the bare token CLAUDE.md (the join refuses it UNWRITTEN) -> rc 2 naming CLAUDE.md and no other token; the same note naming no file -> rc 0, CHECK-PART:"
else bad "CP4: --check-part did not refuse an edit: token no ledger row names (rc=$RC): $(cat "$JO")"; fi
if p_cpsibling "$JOIN"; then ok "CP8: --check-part on a part in a story worktree beside the project root, citing by absolute path a file of that worktree its ledger has no row for -> rc 2, one REFUSED: line, the path cut to _bmad-output/...; the same part citing a file with a row -> rc 0, CHECK-PART:"
else bad "CP8: --check-part did not cut an absolute citation at the part's own worktree (rc=$RC): $(cat "$JO")"; fi
if p_cpfields "$JOIN"; then ok "CP5: --check-part on a part with no derivation: field, one with no advisor: line, and one deferring derivations in a files-mode dir -> rc 2 with each of the join's own lines byte-for-byte; the deferring part in a dir carrying .subject -> rc 0, CHECK-PART:"
else bad "CP5: --check-part did not judge the part fields as the join does (rc=$RC): $(cat "$JO")"; fi
if p_cpesconly "$JOIN"; then ok "CP9: a part whose only entry is escalated, stating neither check line, beside a repaired part that owes nothing -> the join refuses it for its missing advisor: and derivations: lines and nothing else, and --check-part rc 2 prints the same two lines byte-for-byte; the same part with both lines -> rc 0, CHECK-PART:"
else bad "CP9: an escalated-only part was not held to the advisor: and derivations: lines (rc=$RC): $(cat "$JO")"; fi
if p_cpnoedit "$JOIN"; then ok "CP6: an edit: n/a (no edit; ...) line carrying Ghost_Notes.md, which no ledger row names -> the join JOINS and --check-part rc 0; the same token on a real edit: line -> the join refuses Ghost_Notes.md UNWRITTEN, spelled as written; on edit: n/a (insertion) -> --check-part rc 2 naming it"
else bad "CP6: a no-edit edit: line's token was not dropped, or a real or n/a (insertion) one was (rc=$RC): $(cat "$JO")"; fi
echo "HERMETIC-CONSUMED core/scripts/wait-for-deliverable.sh"  # CP7 marks through it in process (lib.sh wfd_run)
echo "HERMETIC-CONSUMED core/scripts/validate-artifact-derivations.sh"  # wfd_run loads it beside the mark
if p_cpentryless "$JOIN" "$SRCDIR/wait-for-deliverable.sh"; then ok "CP7: an entry-less lane-1.md (a title and a note) in stories-serial-repair-p1/ beside a real lane-2 -> the lane join JOINS both, --check-part rc 0 and the real --mark writes findings=0 and the lane join JOINS the sealed lane-1; the same lane-1 with an entry heading over prose, as an H1, bold, list or off-label entry, or with one body per entry rule (a severity word, a heading after the title, a list item, an emphasis opener, a label), the entry-less bytes as lane-1.md in round-one stories-repair-p1/, and as 01.md in the lane dir -> rc 2 with arm H's three lines"
else bad "CP7: an entry-less lane part was refused, or a near-miss was not (rc=$RC): $(cat "$JO")"; fi
# MKP: END TO END. CP3's and CP4's offenders, marked through the REAL wait-for-deliverable.sh --mark, whose sibling
# is the REAL join (header terms 5 and 8), never a stand-in: exit 64, the part byte-unchanged (cmp), the join's own
# refusal line relayed with the mark's remedy; each corrected near-miss MARKED. <wfd> is the mark to drive.
mkp_go() { # <wfd> <part> -> RC, $JO, $WORK/mkp.before
  cp "$2" "$WORK/mkp.before" || return 1
  wfd_run "$1" --mark "$2" stories remediator 01 findings=1 > "$JO" 2>&1; RC=$?
}
mkp_refused() { # <part> <the join's refusal line>
  [ "$RC" -eq 64 ] && cmp -s "$WORK/mkp.before" "$1" && has "$JO" "$2" \
    && has "$JO" "the join's own check, refused '$1'; fix it in your file with Edit, then run the same --mark again"
}
mkp_marked() { # <part>
  [ "$RC" -eq 0 ] && has "$JO" "MARKED " && ! has "$JO" "REFUSED" && ! cmp -s "$WORK/mkp.before" "$1" \
    && tail -1 "$1" | grep -q '^seat-complete: .* remediator 01 sha=[0-9a-f]\{64\} findings=1$'
}
p_mkpart() { # <wfd> -> 0 iff both offenders refuse and both near-misses mark
  local wf="$1" p ok=1
  [ -n "${CP3_JL:-}" ] && [ -n "${CP4_W:-}" ] || return 1
  p="$CP3_W/$PRD/01.md"                                   # the party part sourcing a round-one part file
  ppart "$CP3_W" 01 2.1 "01.md#F-1"; stamp "$CP3_W"; mkp_go "$wf" "$p"; mkp_refused "$p" "$CP3_JL" || ok=0
  ppart "$CP3_W" 01 2.1 "architecture-dev-1.md#F-1"; stamp "$CP3_W"; mkp_go "$wf" "$p"; mkp_marked "$p" || ok=0
  p="$CP4_W/$SLOT/shards/stories-repair-p1/01.md"         # the bare CLAUDE.md token on an edit: line
  printf '### F-4 — MAJOR\n- disposition: repaired\n%s%s\n%s\n- derivation: n/a (no factual claim)\n- claim now asserted: the title reads loads on demand.\n%s\n' \
    "$SIBW_EDIT" "$CP4_NOTE" "$SIB_INS" "$CHK_LINES" > "$p"
  mkp_go "$wf" "$p"; mkp_refused "$p" "REFUSED: $CP4_TXT" || ok=0
  printf '### F-4 — MAJOR\n- disposition: repaired\n%s (the rule is in the project rules)\n%s\n- derivation: n/a (no factual claim)\n- claim now asserted: the title reads loads on demand.\n%s\n' \
    "$SIBW_EDIT" "$SIB_INS" "$CHK_LINES" > "$p"
  mkp_go "$wf" "$p"; mkp_marked "$p" || ok=0
  [ "$ok" = 1 ]
}
MKP_WFD="$SRCDIR/wait-for-deliverable.sh"
if p_mkpart "$MKP_WFD"; then ok "MKP: END TO END through the real wait-for-deliverable.sh --mark and the real join --check-part: a party part sourcing 01.md#F-1 and an edit: line carrying the bare token CLAUDE.md -> exit 64, the part byte-unchanged, the join's own refusal line relayed with the mark's remedy; the seat-file source and the note naming no file -> MARKED"
else bad "MKP: a real --check-part refusal did not flow through --mark (rc=$RC): $(head -5 "$JO")"; fi

echo "HERMETIC-CONSUMED core/hooks/ai-dlc-derivation-capture.sh"
if p_derivdoc "$DHOOK"; then ok "D5: a part whose derivation names the DOCUMENT -> the capture hook accepts it (a stale control in the same world refused), the join assembles, the sprint-dir re-run skips the 2 frozen records -> rc 0, and the joined record named as a file reproduces"
else bad "D5: a document-naming part derivation did not survive capture, join and the gate re-run (hook rc=${CAP_RC:-?}, join rc=$RC, derivations rc=${DV_RC:-?}): $(cat "$CAP_ERR" "$JO" "$DV_OUT" 2>/dev/null)"; fi
if p_derivsec "$DHOOK"; then ok "D6: a part whose derivation names the SECTION FILE -> the capture hook refuses it 'reads the section copy'; written past the hook, the joined record run as a file -> rc 1, and --all over the sprint dir -> rc 1, 2 stale"
else bad "D6: a section-file part derivation was accepted at write time, or did not go stale at the join (hook rc=${CAP_RC:-?}, join rc=$RC, derivations rc=${DV_RC:-?}): $(cat "$CAP_ERR" "$JO" "$DV_OUT" 2>/dev/null)"; fi


# H1/H2: arm H before and after the join, on a series the record repairs.
w="$(new_world)"; three_writers "$w"
part "$w" 01 2.1; part "$w" 02 2.2; part "$w" 03 3.1
pa="$w/_bmad-output/planning-artifacts/s305"
pass_file() { # <n> <major> <verdict> <invoked_at>
  printf '# stories -- adversarial pass %s\n\n<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: ai-dlc-adversary-review\ninvoked_at: %s\ntool_use_id: toolu_01K5RNiCukf8wk54ucijhh%s\nmode: subagent\nlead_role: .claude/skills/ai-dlc/steps/stories-test-strategy.md\nfindings_critical: 0\nfindings_critical_prior_scope: 0\nfindings_major: %s\nfindings_major_underived: 0\nfindings_minor: 0\nverdict: %s\nSKILL_INVOCATION_PROVENANCE_END -->\n' \
    "$1" "$4" "$1" "$2" "$3" > "$pa/stories-adversarial-p$1.md"
}
pass_file 1 3 EXIT_CONDITION_NOT_MET 2026-08-24T15:08:19Z
pass_file 2 0 EXIT_CONDITION_MET 2026-08-24T15:30:09Z
echo "HERMETIC-CONSUMED core/scripts/validate-adversarial-convergence.sh"  # SEAM-B-CONV, H1 and H2 drive it below
bash "$CONV" --series "$pa/stories-adversarial-p" > "$WORK/h1.out" 2>&1; h1=$?
FXCELL=cli-b-conv-h1 UB_CLI=1 command bash "$CONV" --series "$pa/stories-adversarial-p" > "$WORK/h1.cli" 2>&1; h1c=$?
run_join "$JOIN" "$w"; jrc=$RC
bash "$CONV" --series "$pa/stories-adversarial-p" > "$WORK/h2.out" 2>&1; h2=$?
FXCELL=cli-b-conv-h2 UB_CLI=1 command bash "$CONV" --series "$pa/stories-adversarial-p" > "$WORK/h2.cli" 2>&1; h2c=$?
# SEAM-B-CONV: the convergence validator sourced in process answers H1's refusal and H2's pass byte-identically to
# the CLI child, on the same world, and the two answers differ.
if [ "$h1" = "$h1c" ] && [ "$h2" = "$h2c" ] && cmp -s "$WORK/h1.out" "$WORK/h1.cli" && cmp -s "$WORK/h2.out" "$WORK/h2.cli" \
   && [ "$h1c" -eq 1 ] && [ "$h2c" -eq 0 ]; then
  ok "SEAM-B-CONV: validate-adversarial-convergence.sh sourced in process answers arm H's refusal (rc 1) and its pass (rc 0) byte-identically to the CLI"
else
  bad "SEAM-B-CONV: before in=$h1 cli=$h1c equal=$(cmp -s "$WORK/h1.out" "$WORK/h1.cli" && echo y || echo n); after in=$h2 cli=$h2c equal=$(cmp -s "$WORK/h2.out" "$WORK/h2.cli" && echo y || echo n)"
fi
if [ "$h1" -eq 1 ] && has "$WORK/h1.out" "H -- REPAIR-RECORD"; then
  ok "H1: before the join arm H names the missing repair record (the parts in shards/ are invisible to its non-recursive glob)"
else
  bad "H1: before the join arm H did not name the missing record (rc=$h1): $(cat "$WORK/h1.out")"
fi
if [ "$jrc" -eq 0 ] && [ "$h2" -eq 0 ] && ! has "$WORK/h2.out" "H -- REPAIR-RECORD"; then
  ok "H2: after the join the SAME series passes the convergence gate -- the joined record reads structured to arm H"
else
  bad "H2: after the join (rc=$jrc) the convergence gate did not pass (rc=$h2): $(cat "$WORK/h2.out")"
fi
# CLI-B: the CLI twin of each join mode this half owns is the same predicate asked in process above; the CLI itself
# answers once per outcome in the SEAM-B cells (cells.decl), never once per mode.
# ---- BL-807, claim 2: an --until later than the join's own clock + 120s is refused; one inside the slack proceeds.
p_untilfut "$JOIN" 3600
if [ "$RC" -eq 2 ] && has "$JO" "$FUT_TXT" && ! has "$JO" "JOINED:"; then
  p_untilfut "$JOIN" 60; _u60=$RC; p_untilfut "$JOIN" 0; _u0=$RC
  if [ "$_u60$_u0" = 00 ]; then ok "UF1: --until now+1h -> REFUSED with the take-it-from-date remedy; now+60s and now -> JOINED"
  else bad "UF1: an --until inside the slack did not join (now+60s rc=$_u60, now rc=$_u0)"; fi
else
  bad "UF1: an --until one hour ahead was not refused (rc=$RC): $(head -2 "$JO" | tr '\n' ' ')"
fi

echo "$NAME: $fails failure(s)"
[ "$fails" -eq 0 ]
