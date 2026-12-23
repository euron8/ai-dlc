#!/usr/bin/env bash
# extension-check-adoption — exercise reconcile/adopt-extension-checks.sh, the remedy
# for validate-gate-manifest.sh's GM1 (UNLOADABLE) arm.
#
# Exit 0 iff:
#   - the dry-run names exactly the unanchored ids, and NEITHER the already-adopted
#     entry, NOR the out-of-scope entry, NOR the extension that augments a core check
#   - the alphabetic id (`## Check XVH —`) is among them — the shape a narrower
#     heading grammar could not see
#   - `--apply` without `--gate-types` is REFUSED (2), never a half-write
#   - `--apply --gate-types <not in the manifest's enum>` is REFUSED (2)
#   - `--apply --gate-types planning` writes anchors AND frontmatter, and
#     validate-gate-manifest.sh then exits 0
#   - re-running --apply is a no-op (level-triggered, idempotent)
#   - NON-VACUITY: stripping the written `gate_types:` back out turns the tree ORPHAN,
#     which is what proves the atomicity requirement is real rather than decoration
#
# BOTH SUBJECTS ARE ASKED IN PROCESS: adopt-extension-checks.sh is loaded once (aec_main) and
# validate-gate-manifest.sh is sourced per ask (vgm_main). Three program starts of the first remain, one per
# distinct exit (cells.decl), each compared with the in-process pass on the same input.
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"

T=""
for cand in \
  "$DIR/../../skills/ai-dlc-update/reconcile/adopt-extension-checks.sh" \
  "$DIR/../../../.claude/skills/ai-dlc-update/reconcile/adopt-extension-checks.sh" \
  "$DIR/../../core/skills/ai-dlc-update/reconcile/adopt-extension-checks.sh"; do
  [ -f "$cand" ] && T="$cand" && break
done
[ -n "$T" ] || { echo "run.sh: could not locate adopt-extension-checks.sh" >&2; exit 2; }

V=""
for cand in \
  "$DIR/../../scripts/validate-gate-manifest.sh" \
  "$DIR/../../../scripts/ai-dlc/validate-gate-manifest.sh" \
  "$DIR/../../core/scripts/validate-gate-manifest.sh"; do
  [ -f "$cand" ] && V="$cand" && break
done
[ -n "$V" ] || { echo "run.sh: could not locate validate-gate-manifest.sh" >&2; exit 2; }

# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$DIR/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# THE PRE-WRAP GATE, ahead of every HERMETIC-CONSUMED line. Exactly one half of the wrap (the `<entry>() {` line, the
# column-0 source guard) is a respelled subject this fixture cannot drive: it FAILs unloaded, sections 1-7 are not asked,
# and section 9, which asks neither subject, still runs; a sibling with neither half gets no line of its own there, so no
# SKIP hides the FAIL. With no half-wrapped subject, one with neither half predates the wrap: the run ends there, with
# the SKIP as its last line and nothing asserted, the form core/scripts/hermetic-run.sh (HR_STORE) reports as PENDING on
# a consumer. No consumed line, assertion or banner may print before that SKIP.
wrap_halves() { # <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_th="$(wrap_halves "$T" aec_main)" || exit 2
_vh="$(wrap_halves "$V" vgm_main)" || exit 2
_pre=""
[ "$_th" != 00 ] || _pre="$T"
[ "$_vh" != 00 ] || _pre="${_pre:+$_pre and }$V"
case "$_th $_vh" in *10*|*01*) _pre="" ;; esac
if [ -n "$_pre" ]; then
  printf 'extension-check-adoption: SKIP (nothing asserted: no in-process wrap in %s)\n' "$_pre"
  fx_skip_exit "$DIR"
fi
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/adopt-extension-checks.sh"
echo "HERMETIC-CONSUMED core/scripts/validate-gate-manifest.sh"
case "$_th" in 11|00) : ;; *) bad "$T carries one half of the in-process wrap (aec_main line, column-0 source guard: $_th) -- a respelled subject this fixture cannot drive" ;; esac
case "$_vh" in 11|00) : ;; *) bad "$V carries one half of the in-process wrap (vgm_main line, column-0 source guard: $_vh) -- a respelled subject this fixture cannot drive" ;; esac
ASK=0
[ "$fails" -ne 0 ] || ASK=1

echo "extension-check-adoption:"
if [ "$ASK" = 1 ]; then # sections 1-7, closed above section 9
# The load sources the subject in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
trap 'echo "FIXTURE BROKEN: loading $T ended the run" >&2; exit 2' EXIT
inproc_load "$T" || { echo "FIXTURE BROKEN: inproc_load of $T failed" >&2; exit 2; }
trap - EXIT

# One seeded world, copied per use.
SEED="$(bash "$DIR/seed.sh")" || { echo "FIXTURE BROKEN: seed.sh failed" >&2; exit 2; }
W="$(mktemp -d "${TMPDIR:-/tmp}/extension-check-adoption-w.XXXXXX")" || { rm -rf "$SEED"; echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$SEED" "$W"' EXIT
world() { cp -R "$SEED" "$W/$1" || { echo "FIXTURE BROKEN: cannot copy the seeded world to $W/$1" >&2; exit 2; }; }

# ran <status>: 125, 126 and 127 are the harness failing to run a subject, never a subject's answer.
ran() { case "$1" in 125|126|127) echo "FIXTURE BROKEN: a subject did not run in process (status $1)" >&2; exit 2 ;; esac; }
# aec <pass> [args...]: one in-process pass, kept as $W/t-<pass>.{out,err,rc}; its status is the subject's.
aec() {
  local p="$W/t-$1" r; shift
  inproc_run "$T" aec_main "$@" > "$p.out" 2> "$p.err"; r=$?
  echo "$r" > "$p.rc"
  [ "$r" -lt 125 ] || cat "$p.err" >&2
  ran "$r"
  return "$r"
}
# vgm [args...]: the manifest validator in process. The cleared INPROC_LOADED ends with the subshell, so the pass is
# counted on the validator's own row and the loaded subject stays loaded.
vgm() { ( INPROC_LOADED=""; inproc_run "$V" vgm_main "$@" ); }
# twin <cell> <exit> <out|err> <text> [args...]: the subject as a program against the pass aec kept as <cell>. Holds when
# stdout, stderr and exit are byte-identical, the exit is <exit>, and the named stream carries <text>, so two runs that
# both said nothing cannot agree.
twin() {
  local c="$1" want="$2" st="$3" text="$4" p="$W/t-$1" k r=""; shift 4
  FXCELL="$c" bash "$T" "$@" > "$p.cli.out" 2> "$p.cli.err"; echo $? > "$p.cli.rc"
  for k in out err rc; do cmp -s "$p.$k" "$p.cli.$k" || r="$r $k-differs"; done
  [ "$(cat "$p.cli.rc")" = "$want" ] || r="$r exit-$(cat "$p.cli.rc")-not-$want"
  grep -qF -- "$text" "$p.cli.$st" || r="$r $st-lacks-the-text"
  if [ -z "$r" ]; then
    ok "$c: started as a program it exits $want, says '$text', and is byte-identical to its in-process pass"
  else
    bad "$c: the program start and its in-process pass:$r"
    for k in out err rc; do diff "$p.$k" "$p.cli.$k" | sed 's/^/        /'; done
  fi
}
# The operator's answer to the NEEDS DECISION row: the entry really is a check and its
# `kind:` was wrong. Applied explicitly rather than seeded already-correct, so the path
# under test is the whole remedy — report the decision, take the answer, then adopt.
decide() { perl -0pi -e 's/^kind: step-domain$/kind: check/m' \
             "$1/.claude/skills/ai-dlc/extensions/checks/out-of-scope.md"; }

# --- 1. the dry-run's subject set --------------------------------------------------
world r; R="$W/r"; S="$R/.claude/skills/ai-dlc"
aec cli-dry "$R"; g=$?
OUT="$(cat "$W/t-cli-dry.out" "$W/t-cli-dry.err")"
[ "$g" -eq 1 ] && ok "dry-run with work outstanding exits 1" \
               || bad "dry-run exited $g, expected 1"
twin cli-dry 1 out "NEEDS DECISION" "$R"

for want in 915 919b XVH; do
  grep -qF -- "$want" <<<"$OUT" && ok "dry-run names adoptable id '$want'" \
                                || bad "dry-run did not name '$want'"
done
grep -qF -- "XVH" <<<"$OUT" \
  && ok "ALPHABETIC id is in the subject set (the shape a narrower heading grammar cannot see)" \
  || bad "the alphabetic id was invisible — the grammar has forked from GM1's"

# The three over-fire controls. Each is a DIFFERENT reason to be out of scope, so a
# rule that collapses them shows up here rather than in production.
grep -qF -- "930" <<<"$OUT" && bad "OVER-FIRE: the already-adopted check was reported as adoptable" \
                            || ok "OVER-FIRE CONTROL: an already-anchored+declared check is not reported"
grep -qF -- "950" <<<"$OUT" && bad "OVER-FIRE: an entry hooking a DIFFERENT step file was reported" \
                            || ok "OVER-FIRE CONTROL: an entry hooking another step file is out of scope (GM1 does not count it either)"
# The kind mismatch is NOT an over-fire control: GM1 counts it, so silence here would be
# a remedy that cannot reach something the check names. It must be REPORTED and NOT written.
grep -q "NEEDS DECISION" <<<"$OUT" && grep -qF -- "940" <<<"$OUT" \
  && ok "a non-\`check\` entry hooking the manifest is REPORTED as a decision, not silently skipped" \
  || bad "the kind-mismatch entry was not reported — GM1 counts it and this tool would be unable to reach it"
grep -qF -- "augments-core" <<<"$OUT" && bad "OVER-FIRE: an extension augmenting a CORE-anchored check was reported" \
                                      || ok "OVER-FIRE CONTROL: an id core already anchors drops out by subtraction"

# Non-vacuity for the three controls above: the same reader must still SEE a positive.
grep -qF -- "numeric.md" <<<"$OUT" \
  && ok "CONTROL: the same reader sees a reported entry (the three over-fire oks are not silence)" \
  || bad "FIXTURE ERROR: the dry-run reported no entry at all — the over-fire controls proved nothing"

# --- 2. the enum is DERIVED from the manifest, not from a literal -------------------
grep -q "gate-type enum : universal planning story implementation sprint-review retro" <<<"$OUT" \
  && ok "the legal gate types are read out of the manifest's own first column" \
  || bad "the gate-type enum did not match the seeded GATE_MANIFEST table"

# --- 3. refusals: never a half-write ------------------------------------------------
aec cli-refuse "$R" --apply
[ $? -eq 2 ] && ok "--apply WITHOUT --gate-types is refused (2) — the slice is not inferable" \
             || bad "--apply without --gate-types was not refused; a default here is the inference this tool exists not to make"
twin cli-refuse 2 err "--apply requires --gate-types" "$R" --apply

aec badtype "$R" --apply --gate-types nosuchtype
[ $? -eq 2 ] && ok "--gate-types outside the derived enum is refused (2)" \
             || bad "an unrecognised gate type was accepted — it would just move the failure to GM2"

# Neither refusal may have written anything.
if grep -q 'CHECK_LOADED: 915' "$S/extensions/checks/numeric.md"; then
  bad "a REFUSED run still wrote an anchor — that is the half-write this tool must never produce"
else
  ok "a refused run wrote nothing"
fi


# --- a `team-roles/` hook must not be FATAL ------------------------------------------
# It resolves OUTSIDE the skill dir. The tool joined it under the skill dir and exited 2 on
# failure, so one role extension made it scan NOTHING -- and a GM1 tool that prints nothing
# reads exactly like a clean one. The dry-run above already exercised this seed; assert the
# code, because rc 2 and rc 1 are "died" and "found work".
world rn; RN="$W/rn"; SN="$RN/.claude/skills/ai-dlc"
aec role "$RN"
[ $? -ne 2 ] && ok "a team-roles/ hook does not kill the run (it resolves outside the skill dir)" \
             || bad "a team-roles/ hook still exits 2 — the tool scans nothing on any consumer with a role extension"

# --- the GLOBAL flag is REFUSED across several undeclared entries ---------------------
# `gate_types:` is entry frontmatter and the right answer differs per entry; the reference
# consumer needed four different values. One flag wrote one value into all four, silently,
# including entries the operator never considered.
aec global "$RN" --apply --gate-types planning
[ $? -eq 2 ] && ok "a GLOBAL --gate-types across >1 undeclared entry is REFUSED" \
             || bad "a global --gate-types wrote to several entries at once — the silent wrong-value write"
if grep -q 'CHECK_LOADED' "$SN/extensions/checks/numeric.md"; then
  bad "the REFUSED run still wrote — a refusal that writes is not a refusal"
else
  ok "the refused run wrote nothing"
fi

# --- per-entry answers, and they must DIFFER -----------------------------------------
aec cli-apply "$RN" --apply \
  --entry extensions/checks/numeric.md --gate-types planning \
  --entry extensions/checks/alpha.md   --gate-types "story, implementation"
a=$?
[ "$a" -eq 0 ] && ok "per-entry --entry/--gate-types applies" || bad "per-entry apply exited $a"
if grep -q '^gate_types: \[planning\]' "$SN/extensions/checks/numeric.md" && \
   grep -q '^gate_types: \[story, implementation\]' "$SN/extensions/checks/alpha.md"; then
  ok "each entry got its OWN value — the per-entry question its header documents is now expressible"
else
  bad "per-entry values did not land distinctly: $(grep -h '^gate_types:' "$SN/extensions/checks/numeric.md" "$SN/extensions/checks/alpha.md" | tr '\n' ' ')"
fi
world rp
twin cli-apply 0 out "adopt-extension-checks: adopted" "$W/rp" --apply \
  --entry extensions/checks/numeric.md --gate-types planning \
  --entry extensions/checks/alpha.md   --gate-types "story, implementation"
if diff -r "$RN" "$W/rp" > "$W/trees"; then ok "cli-apply: the program and its in-process pass wrote the same tree"
else bad "cli-apply: the program and its in-process pass wrote different trees"; sed 's/^/        /' "$W/trees"; fi

# --- 4. baseline: GM1 fires on the seeded tree --------------------------------------
MF="$S/steps/gate-validation.md"
GOUT="$(vgm "$MF" 2>&1)"; g=$?
ran "$g"
if [ "$g" -eq 1 ] && grep -q 'FAIL GM1' <<<"$GOUT"; then
  ok "BASELINE: validate-gate-manifest.sh fires GM1 on the seeded tree"
else
  bad "BASELINE: expected GM1 at exit 1, got exit $g"
fi
grep -q 'adopt-extension-checks.sh' <<<"$GOUT" \
  && ok "the GM1 message names the tool that remedies it (a prohibition with a mechanism behind it)" \
  || bad "GM1 names no remedy tool — the operator is told what is wrong and given nothing that does it"

# --- 5. apply: both halves, then GM1 is clear ---------------------------------------
aec apply "$R" --apply --entry extensions/checks/numeric.md --gate-types planning --entry extensions/checks/alpha.md --gate-types planning --entry extensions/checks/out-of-scope.md --gate-types planning
a=$?
[ "$a" -eq 0 ] && ok "--apply --gate-types planning exits 0" || bad "--apply exited $a, expected 0"

grep -q 'CHECK_LOADED: 915'  "$S/extensions/checks/numeric.md" && \
grep -q 'CHECK_LOADED: 919b' "$S/extensions/checks/numeric.md" && \
grep -q 'CHECK_LOADED: XVH'  "$S/extensions/checks/alpha.md" \
  && ok "APPLY wrote the anchors, alphabetic id included" \
  || bad "APPLY did not write every anchor"

grep -q '^gate_types: \[planning\]' "$S/extensions/checks/numeric.md" && \
grep -q '^gate_types: \[planning\]' "$S/extensions/checks/alpha.md" \
  && ok "APPLY wrote gate_types: into the entry frontmatter" \
  || bad "APPLY did not write gate_types:"

grep -q 'CHECK_LOADED: 940' "$S/extensions/checks/out-of-scope.md" \
  && bad "APPLY rewrote the out-of-scope entry" \
  || ok "APPLY left the out-of-scope entry untouched"

# GM1 cannot be clear yet: the kind-mismatch entry's heading is still UNLOADABLE and
# the tool REFUSED to write it. That refusal is correct, and asserting it here is what
# stops "GM1 clear" from being reachable by a tool that writes indiscriminately.
vgm "$MF" >/dev/null 2>&1
g=$?
ran "$g"
[ "$g" -ne 0 ] && ok "GM1 still fires while the NEEDS DECISION entry is unresolved (the refusal is not a silent skip)" \
             || bad "GM1 went clear with the kind-mismatch entry unresolved — something wrote into it"

decide "$R"
# The operator answered the decision, so the entry is now a `check` and needs its OWN
# gate types -- naming only the earlier two would leave it undeclared, which is the point.
aec decided "$R" --apply --entry extensions/checks/out-of-scope.md --gate-types planning
a=$?
vgm "$MF" >/dev/null 2>&1
g=$?
ran "$g"
[ "$a" -eq 0 ] && [ "$g" -eq 0 ] && ok "after the operator answers the decision and re-runs, GM1 is CLEAR" \
               || bad "the manifest still does not resolve after the full remedy path (apply exit $a, validator exit $g)"

# --- 6. idempotence ------------------------------------------------------------------
BEFORE="$(cat "$S/extensions/checks/numeric.md")"
aec again "$R" --apply --entry extensions/checks/numeric.md --gate-types planning --entry extensions/checks/alpha.md --gate-types planning --entry extensions/checks/out-of-scope.md --gate-types planning
a=$?
[ "$a" -eq 0 ] && [ "$(cat "$S/extensions/checks/numeric.md")" = "$BEFORE" ] \
  && ok "re-running --apply is a no-op (level-triggered on tree STATE, not on a diff)" \
  || bad "re-running --apply exited $a or changed the tree — a changed tree is edge-triggered and will double-write"

# --- 7. NON-VACUITY: the atomicity requirement is real ------------------------------
# Strip the gate_types: this run just wrote and keep the anchors. If that does NOT turn
# the tree red, then "the two writes must land together" is decoration and the whole
# reason this tool exists is unfounded.
perl -0pi -e 's/^gate_types: \[planning\]\n//m' "$S/extensions/checks/numeric.md"
MF="$S/steps/gate-validation.md"
GOUT="$(vgm "$MF" 2>&1)"; g=$?
ran "$g"
if [ "$g" -ne 0 ] && grep -q 'ORPHAN' <<<"$GOUT"; then
  ok "NON-VACUITY: anchors WITHOUT gate_types: make the tree ORPHAN — the two writes really are one edit"
else
  bad "NON-VACUITY: stripping gate_types: left the tree green (exit $g) — the atomicity claim is unfounded"
fi
fi # ASK

# --- 9. THE MAP->ROW DIRECTION OF THE GATE_MANIFEST JOIN ----------------------------
# Subject: the live GATE_MANIFEST region and the live enforcement-map.yaml, joined in the
# direction NOTHING ELSE WALKS.
#
# I3 (validate-enforcement-map.sh) walks ROW -> MAP: for every (gate type, check) pair the
# manifest row declares, the map entry for that check must name that gate type. It has no
# reverse loop, so a map entry declaring `gate_types: [planning, sprint-review]` against a
# sprint-review row that never names the id is GREEN at I3 by construction.
# validate-gate-manifest.sh does not close it either: its two arms join manifest ids to
# CHECK_LOADED anchors, and an id absent from every row is an anchor question, not a
# gate-type one. MEASURED on this tree, with the sprint-review row's `20` removed and the
# map left at `[planning, sprint-review]`: `--arms I3` exit 0, validate-gate-manifest.sh
# exit 0. Both controls fire in the same measurement — mutating the MAP instead (dropping
# sprint-review from id 20) takes I3 to exit 1, and seeding an id no check anchors takes
# validate-gate-manifest.sh to exit 1 — so the two zeros above are the gap and not a broken
# run.
#
# What a wrong answer here COSTS: the row is what the loader reads. A check the map
# declares for a gate type but whose row omits it is never loaded at that gate, and every
# instrument reports the check as live. That is a check that cannot fire, and it reads
# exactly like one that passed.
#
# This lives here rather than in enforcement-map-derivations because that fixture is
# .dist-only (its subject, validate-enforcement-map.sh, does not ship) and both files
# joined below DO ship — enforcement-map.yaml through install.sh's skill-root doc loop and
# steps/*.md through the steps copy — so a consumer's own manifest and map are joinable and
# this fixture is already the one resolving consumer-side skill paths in both layouts.
# The join is DERIVED over every entry in the map, never over a named id.

emroot=""
for cand in \
  "$DIR/../../skills/ai-dlc" \
  "$DIR/../../../.claude/skills/ai-dlc" \
  "$DIR/../../core/skills/ai-dlc"; do
  [ -f "$cand/enforcement-map.yaml" ] && [ -f "$cand/steps/gate-validation.md" ] && emroot="$cand" && break
done

if [ -z "$emroot" ]; then
  # Not an `ok`. A core fixture ships ahead of its subject, and a tree carrying neither
  # file has not been checked — saying so beats a green line that claims it was. That state is a
  # consumer's; in the distribution both files are always present, so there the skip is FIXTURE BROKEN.
  printf '  SKIP  map->row join: no tree carrying BOTH enforcement-map.yaml and steps/gate-validation.md\n'
  fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
else
  echo "HERMETIC-CONSUMED core/skills/ai-dlc/enforcement-map.yaml"
  echo "HERMETIC-CONSUMED core/skills/ai-dlc/steps/gate-validation.md"
  EM_MAP="$emroot/enforcement-map.yaml"
  EM_GV="$emroot/steps/gate-validation.md"

  # map side, as `<gate-type> <id>` lines: every type in every entry's `gate_types:`
  # list, over the whole `checks:` block. Derived, so an entry added tomorrow is joined
  # the day it lands.
  map_pairs() {
    awk '
      /^checks:/ {inck=1; next}
      /^non_catalog_units:/ {inck=0}
      inck && /^  - id:/ { id=$0; sub(/^  - id:[ ]*/,"",id); gsub(/"/,"",id); next }
      inck && /^    gate_types:/ {
        gt=$0; sub(/^    gate_types:[ ]*\[/,"",gt); sub(/\][ ]*$/,"",gt); gsub(/ /,"",gt)
        n=split(gt, a, ","); for (i=1;i<=n;i++) if (a[i] != "" && id != "") print a[i]" "id
      }' "$1"
  }
  # manifest side, same `<gate-type> <id>` shape, over the region the LOADER reads —
  # between the two markers, never the whole file.
  row_pairs() {
    awk '
      /<!-- GATE_MANIFEST v1 -->/{f=1;next} /<!-- GATE_MANIFEST_END -->/{f=0}
      f && /^\|/ {
        if ($0 ~ /Gate type/ || $0 ~ /-----/) next
        n=split($0, c, "|"); gt=c[2]; ids=c[3]; gsub(/ /,"",gt); gsub(/ /,"",ids)
        if (gt == "") next
        m=split(ids, a, ","); for (i=1;i<=m;i++) if (a[i] != "") print gt" "a[i]
      }' "$1"
  }
  # THE JOIN. Prints one line per map-declared pair the manifest row does not carry, and
  # RECORDS the map it was handed, to a file. The LIVE arm reads that recording rather
  # than naming the live path a second time: a guard that re-derives the path it wants to
  # check cannot see an arm repointed at another tree, because both halves move together.
  # What the join actually opened is the only thing that answers the question — and the
  # record is a file because every call site captures this function in `$( )`, where an
  # assignment is lost to the subshell.
  JOINED_REC="$(mktemp "${TMPDIR:-/tmp}/gate-manifest-joined.XXXXXX")"
  unbound() { # unbound <map> <gv>
    local mp rp
    printf '%s\n' "$1" > "$JOINED_REC"
    mp="$(map_pairs "$1")"; rp="$(row_pairs "$2")"
    while read -r pair; do
      [ -z "$pair" ] && continue
      grep -qxF -- "$pair" <<<"$rp" || printf 'UNBOUND %s\n' "$pair"
    done <<<"$mp"
  }

  # Row rewriters for the seeds. Derived from the row's OWN id list rather than spelled as
  # a literal, so a row whose ids or padding change still seeds; `cmp -s` reports a seed
  # that matched nothing as DID NOT APPLY rather than letting it score.
  row_edit() { # row_edit <file> <gate-type> <id> <drop|add>; `add` is idempotent
    awk -v want="$2" -v tid="$3" -v mode="$4" '
      /<!-- GATE_MANIFEST v1 -->/{f=1} /<!-- GATE_MANIFEST_END -->/{f=0}
      {
        if (f && /^\|/) {
          n=split($0, c, "|"); gt=c[2]; gsub(/ /,"",gt)
          if (gt == want) {
            ids=c[3]; gsub(/ /,"",ids); out=""; seen=0
            m=split(ids, a, ",")
            for (i=1;i<=m;i++) {
              if (a[i] == "") continue
              if (a[i] == tid) { seen=1; if (mode == "drop") continue }
              out = (out == "" ? a[i] : out ", " a[i])
            }
            if (mode == "add" && !seen) out = (out == "" ? tid : out ", " tid)
            print "|" c[2] "| " out " |"
            next
          }
        }
        print
      }' "$1"
  }

  # ---- the self-probe runs BEFORE the corpus, on a NORMALISED base ----------------
  # The probe copies the real producer's bytes (a hand-written seed would be a second
  # implementation of the manifest grammar) and then NORMALISES the one pair it seeds
  # from, so the probe's verdict is a statement about the JOIN and never about today's
  # corpus. Without that step the offender's own base carries the defect whenever the
  # corpus does, the near-miss inherits it, and one wrong row moves three cells — which
  # reads as entangled assertions rather than as the single live finding it is. The LIVE
  # arm below is the one that owns the corpus, alone.
  #
  # The probe base also carries a SENTINEL pair — a gate type and check id that exist in
  # neither shipped file — declared on BOTH sides so the base stays clean. It is what lets
  # the LIVE arm below prove it read the LIVE files: the two are byte-identical whenever
  # the corpus is clean, so an arm silently repointed at the probe base would otherwise be
  # green forever.
  PW="$(mktemp -d "${TMPDIR:-/tmp}/gate-manifest-join.XXXXXX")"
  SENT_GT="probe-only-gate"; SENT_ID="PROBE-SENTINEL"
  row_edit "$EM_GV" sprint-review 20 add > "$PW/gv-pre.md"
  awk -v gt="$SENT_GT" -v id="$SENT_ID" '
    {print}
    /<!-- GATE_MANIFEST v1 -->/{ print "| " gt " | " id " |" }' "$PW/gv-pre.md" > "$PW/gv.md"
  awk -v gt="$SENT_GT" -v id="$SENT_ID" '
    /^non_catalog_units:/ && !done {
      print "  - id: \"" id "\""
      print "    title: Probe sentinel"
      print "    gate_types: [" gt "]"
      print ""
      done=1
    } {print}' "$EM_MAP" > "$PW/map.yaml"

  # The seed's subject must EXIST in the map, or the offender below is asserting about a
  # world this tree does not have and its silence would read as a pass. This is the half
  # normalisation must NOT paper over: the map is what the join reads FROM.
  if grep -qxF -- "sprint-review 20" <<<"$(map_pairs "$PW/map.yaml")"; then
    ok "SEED PRECONDITION: the map declares check 20 for gate type sprint-review"
  else
    bad "SEED PRECONDITION: the map does not declare (sprint-review, 20) — the offender below cannot express the defect"
  fi

  # CONTROL, with a positive conjunct: a derivation that reads ZERO pairs is silent for a
  # reason that has nothing to do with the join, and rc=0-with-no-output is exactly what
  # that looks like. Demand the pair be THERE on both sides, and demand the NORMALISED
  # base be clean, before reading any silence below.
  np="$(grep -c . <<<"$(map_pairs "$PW/map.yaml")")" || np=0
  nr="$(grep -c . <<<"$(row_pairs "$PW/gv.md")")" || nr=0
  base="$(unbound "$PW/map.yaml" "$PW/gv.md")"
  if [ "$np" -gt 0 ] && [ "$nr" -gt 0 ] && [ -z "$base" ] \
     && grep -qxF -- "sprint-review 20" <<<"$(row_pairs "$PW/gv.md")"; then
    ok "CONTROL: both sides derive non-empty ($np map pairs, $nr row pairs), the normalised base is clean, and it carries (sprint-review, 20)"
  else
    bad "CONTROL: the probe base is not usable — $np map pairs / $nr row pairs, residue '$(tr '\n' ';' <<<"$base")' — every verdict below is unattributable"
  fi

  # OFFENDER — the exact shape both shipping validators pass. Drop 20 from the
  # sprint-review ROW; leave the map declaring it.
  row_edit "$PW/gv.md" sprint-review 20 drop > "$PW/gv-off.md"
  if cmp -s "$PW/gv.md" "$PW/gv-off.md"; then
    bad "SEED DID NOT APPLY: dropping 20 from the sprint-review row changed nothing — the arm below proves nothing"
  else
    off="$(unbound "$PW/map.yaml" "$PW/gv-off.md")"
    if grep -qxF -- "UNBOUND sprint-review 20" <<<"$off"; then
      ok "OFFENDER: a map type whose row omits the id is REPORTED, naming 20 and sprint-review (the direction I3 does not walk)"
    else
      bad "OFFENDER: dropping 20 from the sprint-review row was NOT reported — got: $(tr '\n' ';' <<<"$off")"
    fi
  fi

  # OFFENDER 2 — the same omission, with a DECOY pipe table carrying the pair OUTSIDE the
  # markers. The contract is "the region the loader reads", and a whole-file read answers
  # identically on today's corpus because no second table happens to spell a gate-type row
  # — a fact about this file today, not about the grammar. gate-validation.md is hand-
  # written prose whose check bodies already carry pipe tables, so the world is reachable
  # and is synthesised here rather than waited for. A region-blind reader goes quiet on
  # this input; the region-bounded one must not.
  awk '
    /<!-- GATE_MANIFEST v1 -->/{
      print "| Gate type      | Required checks |"
      print "|----------------|-----------------|"
      print "| sprint-review  | 20              |"
      print ""
    } {print}' "$PW/gv-off.md" > "$PW/gv-off2.md"
  if cmp -s "$PW/gv-off.md" "$PW/gv-off2.md"; then
    bad "DECOY SEED DID NOT APPLY: no table was inserted ahead of the manifest markers"
  else
    off2="$(unbound "$PW/map.yaml" "$PW/gv-off2.md")"
    if grep -qxF -- "UNBOUND sprint-review 20" <<<"$off2"; then
      ok "OFFENDER 2: a decoy table OUTSIDE the markers does not satisfy the join — the row is read from the region the loader reads"
    else
      bad "OFFENDER 2: a pipe table outside the GATE_MANIFEST markers silenced the join — the arm is reading the whole file, not the loader's region"
    fi
  fi

  # NEAR-MISS — 20 ADDED to the retro row, which Check 20's own Scope lists as a Skip.
  # The map does not name retro for 20, so the join must stay quiet: this arm is what
  # separates "keys on the MAP's declaration" from "counts how many rows name 20".
  # (I3 owns this direction and fires on it — measured: `map entry 20 omits gate_type
  # 'retro'`. Two arms, two directions, neither covering the other's subject.)
  row_edit "$PW/gv.md" retro 20 add > "$PW/gv-nm.md"
  if cmp -s "$PW/gv.md" "$PW/gv-nm.md"; then
    bad "NEAR-MISS DID NOT APPLY: adding 20 to the retro row changed nothing"
  else
    nm="$(unbound "$PW/map.yaml" "$PW/gv-nm.md")"
    if [ -z "$nm" ]; then
      ok "NEAR-MISS: an EXTRA row naming 20 is not this arm's business — it keys on what the MAP declares, not on how many rows name the id"
    else
      bad "NEAR-MISS: the arm fired on a row gaining an id the map never declared — it is counting rows, not reading the map: $(tr '\n' ';' <<<"$nm")"
    fi
  fi
  # ---- and only now the live corpus ----------------------------------------------
  # Read the live files, and PROVE it: the sentinel exists only in the probe base, so an
  # arm repointed at that base sees it and an arm reading the shipped tree cannot. A clean
  # join and a join over the wrong tree are otherwise the same empty output.
  live="$(unbound "$EM_MAP" "$EM_GV")"
  live_gts="$(map_pairs "$(cat "$JOINED_REC")")"
  if grep -qF -- "$SENT_ID" <<<"$live_gts"; then
    bad "LIVE: the sentinel pair appears in the joined map — this arm is reading the probe base, not the shipped tree, and its silence says nothing about the corpus"
  elif [ -z "$live" ]; then
    ok "LIVE: every check the map declares for a gate type is named by that type's manifest row (sentinel absent, so the shipped files are what was read)"
  else
    bad "LIVE: the map declares a gate type whose manifest row does not name the check, so the loader never loads it there — $(tr '\n' ';' <<<"$live")"
  fi
  rm -rf "$PW" "$JOINED_REC"
fi

echo
report_end extension-check-adoption
