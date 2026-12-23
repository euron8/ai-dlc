#!/usr/bin/env bash
#
# validate-enforcement-map.sh
#
# Distribution-only integrity check for core/skills/ai-dlc/enforcement-map.yaml
# — the derived machine index of the gate-validation check catalog and its
# enforcement bindings. Runs upstream (repo-root scripts/, alongside
# audit-machinery-efficacy.js); NOT shipped to consumers via install.sh.
#
# The enforcement-map has no independent authority: it is only ever a VALIDATED
# view of steps/gate-validation.md. This script is what keeps it honest. It
# asserts:
#
#   I1  catalog ⊆ map   — every real CHECK_LOADED anchor in gate-validation.md
#                         has an entry under `checks:` in the map.
#   I2  map ⊆ catalog   — every `checks:` entry corresponds to a real anchor
#                         (catches a stale entry left after a check is removed).
#   I3  gate-type sync  — for every (gate_type, check) pair in the GATE_MANIFEST
#                         block, the map entry's gate_types list contains that
#                         type (the id/gate_type columns cannot drift from the
#                         authoritative manifest).
#   I4  no dormant binding — every enforcer/ci_workflow path the map references
#                         exists on disk; every named fixture exists under
#                         core/fixtures/. (This is the check the v0.27.0
#                         machinery-efficacy audit found missing.)
#   I5  core_manifest sync — core-manifest.md and reconcile/setup-sites.md list
#                         the same logical core file set (prefix-normalized).
#                         Both files flag this hand-synced duplication as a
#                         hazard; this asserts they never silently diverge.
#   I6  heading ⇔ anchor — every check heading is `### <id>.` (never
#                         `### Check <id>.`) and its id set equals the anchor set.
#                         Nothing tied the two together, so v0.48.0's
#                         `### Check 24.` passed I1-I5 while going invisible to
#                         every anchor extractor in the distribution and in the
#                         consumer-shipped layer linter at once.
#   I7  fixture ⇔ manifest — check-manifest-bypass/seed.sh seeds exactly the
#                         universal core + PLANNING row and none of the ids only the
#                         IMPLEMENTATION row names (17 is in both rows, so the seed
#                         carries it). Its anchor list is hand-maintained and
#                         had already rotted (the manifest gained check 24, the
#                         fixture did not), so H1's self-test was seeding a slice
#                         that no longer existed.
#   I20 fixture ⇒ driver — every fixture under core/fixtures/ has a run.sh, or a
#                         README declaring why one is impossible. pre-push skips a
#                         driverless fixture silently, so it reads exactly like one
#                         that passed; two adversarial fixtures sat in that hole for
#                         their whole existence. Exemptions are derived from the
#                         READMEs, never hand-listed here.
#   I21 reconcile helpers single-homed — no reconcile/*.sh redefines a helper that
#                         reconcile/lib.sh already owns, and none calls one without
#                         sourcing lib.sh. `section_of()` shipped divergent twice
#                         (v0.52.0, v0.54.2); v0.90.0 collapsed the three copies but
#                         nothing stopped a fourth. The helper set is derived from
#                         lib.sh, never hand-listed.
#   I9  enforcer ⇒ call site — every entry whose effective class is script (`adjudication:
#                         script`, or a `script` value in `adjudication_by_gate`) declares
#                         `call_sites:` with a posture (W1), and no declared site
#                         is fictional — the file it names must at least know the
#                         enforcer exists (W2). W2 canNOT tell an invocation from a
#                         prose mention; see its inline note. The teeth are W1 plus
#                         the reviewable `posture:`. The map recorded WHO enforces each
#                         rule (38/38) and WHERE it runs (1/38), so "Enforced by
#                         validate-X.sh" was a claim nothing could falsify. That
#                         is how validate-steering-budget.sh came to sit on 11
#                         real starvation violations while invoked from zero
#                         gates, and why implementation.md could say it "fails
#                         the gate" when it ran at no gate at all.
#   I8  fixture packaging — core/fixtures/, install.sh's fixture loop, and
#                         uninstall.sh's fixture loop name the same set. All three
#                         are hardcoded and had drifted (9 on disk, 9 installed, 5
#                         uninstalled). A fixture missing from install.sh reaches no
#                         consumer at all — an adversarial self-test that silently
#                         does not exist, while the catalog claims coverage. Dist-only
#                         fixtures are DERIVED from a `.dist-only` marker beside the
#                         fixture, not a hand-maintained exemption string.
#   I11 convergence-cycle scope — the three sets that must be one set (steps that dispatch
#                         an adversarial REVIEW, steps that reference the REPAIR dispatch,
#                         and Check 24's Scope sentence) are DERIVED and asserted equal. A
#                         step in the first but not the third runs a convergence loop no
#                         gate reads — which reads exactly like a loop that converged. The
#                         list was hand-maintained and rotted twice (v0.58.0 caught two of
#                         three; carry-over-evaluation was the third).
#   I12 drift-scan coverage bound — reconcile/unregistered-drift.sh's hand-listed scan set is
#                         bound to a reviewed per-subtree policy: every core/skills/<skill>/ and
#                         core/<dir>/ is classified scan|exempt:<reason>, and the scan-marked set
#                         must EQUAL the tool's ls-tree. The list rotted twice (ai-dlc-setup/ in
#                         v0.63.0, schemas/ this release) — a new core dir escaping the scan reads
#                         exactly like a dir with no drift. Now a new subtree fails the build until
#                         it is classified.
#   I43 consumer machinery home is ONE string — the directory the core-guard tells an author
#                         to put their own pipeline tooling in was hand-written in five shipped
#                         surfaces and declared in none, joined by nothing. Both directions: no
#                         core file names a scripts/ai-dlc* path other than core's own home and
#                         the declared one, AND the guard's deny text still routes to the declared
#                         home. A home no affordance points at is one no author finds.
#   I44 core never writes the home — core-manifest.md and the guard both promise, in those
#                         words, that core "never reads, never writes and never overwrites" it.
#                         Nothing asserted it. Derived from install.sh/uninstall.sh's targets and
#                         the core_manifest globs, with a positive control so a broken extractor
#                         cannot report the same clean result as a correct one.
#   I45 core allocates BELOW the reserved consumer band — the other half of E15's partition.
#                         E15 tells a consumer its check and rule numbers live at BAND_FLOOR and
#                         above; that is worth nothing unless core is held to the complement,
#                         because the guarantee a consumer buys is "core will never allocate the
#                         number you just took". Derived from steps/gate-validation.md's check
#                         anchors and SKILL.md's rule headings using the SHIPPING grammars, never
#                         hand-listed, with a zero guard on each extraction: an empty catalog
#                         contains nothing above the floor and would pass this exactly like a
#                         conforming one. The floor is READ from validate-layer-entries.sh rather
#                         than restated, so the two halves of the partition cannot drift apart —
#                         a second spelling of 900 could declare a range safe that core is still
#                         allocating from.
#   I61 the prose home states the SAME SEVERITY the contract declares — I38 asks only that the
#                         home MENTIONS the clause id, which a bullet whose every other word has
#                         gone stale satisfies. Three had: LC-N5 said WARN one release after its
#                         promotion to ERROR rewrote 24 lines of that same bullet, and LC-E4 /
#                         LC-E14 said WARN against ADJUDICATED, which blocks `apply`. The
#                         severity vocabulary is derived from the contract's own level: values,
#                         and a clause bullet stating no severity is itself an error — otherwise
#                         the join empties one bullet at a time.
#   I62 prose that NAMES a contract code cites the clause that claims it. The shape I38 and I61
#                         both leave open: I38 is satisfied by one mention of an id anywhere in
#                         the file, I61 only inspects bullets that already carry one. Prose that
#                         states a duty, names its code and cites no clause was live in ELEVEN
#                         places. Keyed on the CODE, not on a MUST/NEVER keyword scan — that
#                         predicate's false-positive set never emptied at any of three grains,
#                         and one 100%-bound home names no code at all, so it cannot even detect
#                         binding. Scope is derived per file from I63's role. Vacuity is defended
#                         by a two-directional probe the invariant writes and runs each time,
#                         not by a count a corpus edit retires.
#   I63 the contract PINS the files it absorbed, and each still is what it says — home, pointer
#                         or none. `prose_home:` alone cannot close this: it is written per
#                         clause, so a file that stops carrying clauses stops appearing, and its
#                         silence is identical to a file never in scope. Two of the four sites
#                         the contract claims to have absorbed carried zero clauses for nineteen
#                         releases with nothing able to say so. Both directions, so the list
#                         cannot fall behind the contract.
#   I65 every clause names the FIXTURE that proves it, that fixture drives the clause's own
#                         declared enforcer, and it names the clause's code where a run can
#                         attribute it. I64 binds the code to an emission SITE; this binds the
#                         clause to the PROOF that the site fires. `fixture: none` is a declared,
#                         counted gap rather than an absence, and a reverse arm stops `none` from
#                         being written over a fixture that would satisfy the join.
#
# Tool dependencies: bash ≥3.2, grep, sed, awk, sort, comm. No hard dep on
# jq/yq/rg — the map is authored line-oriented so the portable subset parses it
# (same posture as validate-ci-gates.sh).
#
# Usage:
#   validate-enforcement-map.sh                 run every arm
#   validate-enforcement-map.sh --arms I8,I45   run only the units declaring those ids
#
# Exit codes:
#   0 — all invariants hold
#   1 — one or more invariants violated (drift / dormant binding)
#   2 — tool-availability, missing-input, or arm-selection failure

# THE IN-PROCESS ENTRY. Sourcing this file defines vem_entry and returns at the guard below it,
# before any global, the cd, the missing-input exit and the argument case: a source runs nothing.
# `( vem_entry [--arms I<n>[,I<n>...]] )` then runs what the CLI runs, in a subshell of its own,
# so `exit` is the verdict channel and the cd stays inside it: it evals this file text minus the
# guard line, with its OWN arguments flowing into the argument case, never the caller positional
# ones. It refuses a relative source path, because VEM_SELF is read from BASH_SOURCE[0] and the
# evaluated text changes directory. Shell state is reset to what a fresh `bash <this file>` has
# first, so a caller errexit, pipefail, xtrace, noglob or IFS cannot move a verdict, and a
# VEM_SELF or VEM_SELF_PID the caller holds is dropped: the VEM_SELF_PID test below honours only a pair
# this process set, and a function caller is never that. ARMS_SELECT_AWK skips the same guard line,
# so no `--arms` subprogram carries it.
#
# The caller NAMESPACE is reset too, because a started program never sees it: every function not
# exported (`declare -F` reads `-f`, not `-fx`) is unset except vem_entry, and every variable not
# exported (`compgen -e`) and not one a fresh bash defines itself is unset. Without this a slice
# that reads a global it never assigned ran green in-process while the CLI died `unbound
# variable` -- measured on TEMPLATE un-hoisted under `--arms I14`: CLI rc 1, in-process rc 0
# whenever the caller held its own unexported TEMPLATE. The fresh-bash set is the measured
# `env -i /bin/bash -c 'compgen -v'` of bash 3.2, plus BASH_* and the two it defines only in a
# function or after a pipeline (FUNCNAME, PIPESTATUS), held as a list rather than asked of a
# fresh bash: asking means an exec per call, which the counter's BASH_ENV rc logs as one more
# start of every in-process fixture, and is the cost this entry exists to remove. A name missing
# from the list is unset, which fails loud (`unbound variable`) rather than masking. A name is
# unset until it is gone, because a caller `local` hides a global of the same name and one unset
# removes only the local (measured: global plus local TEMPLATE still masked after one pass).
# Readonly names cannot be unset and their refusal is discarded. One `$( )` reads all three listings.
# KNOWN LIMIT: a caller `readonly` variable therefore still reaches the eval and can mask an
# un-hoisted read of that name in process; no in-process caller declares one.
vem_entry() (
  set +e +o pipefail +x +v +a +f +C +E +T
  trap - ERR DEBUG RETURN
  shopt -u nullglob failglob nocaseglob nocasematch dotglob extglob expand_aliases
  IFS=$' \t\n'
  set -u
  vem_ls="$(compgen -e; echo :v:; compgen -v; echo :f:; declare -F)"
  vem_x=' ' vem_m=e vem_p=
  for vem_n in $vem_ls; do
    case "$vem_m:$vem_n" in
      ?:\:v:) vem_m=v ;;
      ?:\:f:) vem_m=f ;;
      e:*) vem_x="$vem_x$vem_n " ;;
      v:vem_ls|v:vem_x|v:vem_m|v:vem_n|v:vem_p) : ;;
      v:BASH|v:BASH_*|v:COMP_WORDBREAKS|v:DIRSTACK|v:EUID|v:FUNCNAME|v:GROUPS|v:HISTCMD|v:HOSTNAME) : ;;
      v:HOSTTYPE|v:IFS|v:LINENO|v:MACHTYPE|v:OPTERR|v:OPTIND|v:OSTYPE|v:PATH|v:PIPESTATUS|v:PPID) : ;;
      v:PS4|v:PWD|v:RANDOM|v:SECONDS|v:SHELL|v:SHELLOPTS|v:SHLVL|v:TERM|v:UID|v:_) : ;;
      v:*) case "$vem_x" in *" $vem_n "*) : ;; *) while declare -p "$vem_n" > /dev/null 2>&1 && unset -v "$vem_n" 2>/dev/null; do :; done ;; esac ;;
      f:vem_entry) : ;;
      f:*) [ "$vem_p" != -f ] || unset -f "$vem_n" ;;
    esac
    vem_p="$vem_n"
  done
  unset vem_ls vem_x vem_m vem_n vem_p
  case "${BASH_SOURCE[0]}" in
    /*) : ;;
    *) echo "validate-enforcement-map: vem_entry needs this file sourced by an absolute path, not '${BASH_SOURCE[0]}'." >&2; exit 2 ;;
  esac
  vem_nl=$'\n'
  vem_cut="$vem_nl"'[ "${BASH_SOURCE[0]}" = "$0" ] || return 0'"$vem_nl"
  vem_text="$(<"${BASH_SOURCE[0]}")"
  # The SHORTEST-prefix strip, never `%%"$vem_cut"*`: that longest-suffix form is quadratic in
  # bash 3.2 and cost ~5s per call on this 1.1 MB text. `#*` is quadratic too when the cut is
  # ABSENT (it tries every prefix), so absence is decided first by a `case` match, which is not,
  # and an absent cut leaves vem_post equal to the text, which the check below refuses.
  vem_post="$vem_text" vem_pre=
  case "$vem_text" in
    *"$vem_cut"*) vem_post="${vem_text#*"$vem_cut"}"
      vem_pre="${vem_text:0:$((${#vem_text} - ${#vem_post} - ${#vem_cut}))}" ;;
  esac
  if [ "$vem_post" = "$vem_text" ] || [ "$vem_pre$vem_cut$vem_post" != "$vem_text" ]; then
    echo "validate-enforcement-map: vem_entry found no source guard line in '${BASH_SOURCE[0]}'." >&2; exit 2
  fi
  case "$vem_post" in
    *"$vem_cut"*) echo "validate-enforcement-map: vem_entry found a second source guard line in '${BASH_SOURCE[0]}'." >&2; exit 2 ;;
  esac
  vem_text="$vem_pre$vem_nl$vem_post"
  unset vem_pre vem_post vem_cut VEM_SELF VEM_SELF_PID
  eval "$vem_text"
)
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0

set -u

# Every arm reads the tree it validates, never the process cwd. I81, I91, I94 and I95 spelled
# their corpus relative to cwd, so a copy of this validator run from another directory answered
# about THAT directory: each exited 1 from a scratch cwd and 0 from the root, and the seeded
# tree in validator-arm-selection's arm 6, run from the repo root, read the LIVE tree and
# returned a false clean on a planted I91 offender. One cd below keeps every path
# repo-relative, so the exclusion filters those arms compare against stay byte-identical.
#
# The cd invalidates a RELATIVE $0, and `--arms` both re-reads this file by name and re-evals
# these lines inside the moved shell. So the self path is made absolute ONCE, before the cd,
# and the re-eval keeps it (it is already absolute) rather than re-joining $0 to the new cwd.
# Measured without this: from core/, `bash ../scripts/<this> --arms I91` exited 2 with REPO_ROOT
# resolved to "" and "required input not found: /core/...".
#
# VEM_SELF IS HONOURED ONLY WHEN THIS SHELL SET IT. An inherited value would redirect every arm
# to the tree it names -- measured: VEM_SELF pointing at the live validator, run against a
# seeded tree carrying an I91 offender, read rc 0 and named nothing. The `--arms` eval runs in
# this same shell, so `$$` matches there and the absolute path survives. A value inherited from
# the environment is discarded UNLESS it arrives with a VEM_SELF_PID equal to this shell's pid,
# which only a caller that exported both and then `exec`ed this file can arrange -- a deliberate
# override, not an accident, and not guarded against.
[ "${VEM_SELF_PID:-}" = "$$" ] || unset VEM_SELF
case "${VEM_SELF:-${BASH_SOURCE[0]}}" in /*) VEM_SELF="${VEM_SELF:-${BASH_SOURCE[0]}}" ;; *) VEM_SELF="$PWD/${BASH_SOURCE[0]}" ;; esac
VEM_SELF_PID=$$
REPO_ROOT="$(cd "$(dirname "$VEM_SELF")/.." && pwd)"
# `cd ""` returns 0 on bash 3.2, so an empty root is refused by name rather than by the cd.
[ -n "$REPO_ROOT" ] && cd "$REPO_ROOT" || { echo "tool-fail: cannot cd to '$REPO_ROOT'" >&2; exit 2; }
GV="$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md"
MAP="$REPO_ROOT/core/skills/ai-dlc/enforcement-map.yaml"
CORE_MANIFEST="$REPO_ROOT/core/skills/ai-dlc/core-manifest.md"
SETUP_SITES="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/setup-sites.md"
FIXTURE_MANIFEST="$REPO_ROOT/core/skills/ai-dlc-update/fixture-manifest.md"

for f in "$GV" "$MAP" "$CORE_MANIFEST" "$SETUP_SITES" "$FIXTURE_MANIFEST"; do
  if [ ! -f "$f" ]; then
    echo "tool-fail: required input not found: $f" >&2
    exit 2
  fi
done

fail=0
# A finding whose line could not be written is remembered here, and the verdict block refuses it with exit 2.
err_lost=0
err() { echo "FAIL: $*" >&2 || err_lost=1; fail=1; }

# --- The fork budget: this script's cost, stated as CODE rather than as prose --------------
#
# THIS SCRIPT'S COST IS PROCESS SPAWN, MEASURED RATHER THAN ASSUMED. Nothing here is compute:
# the files are small and the patterns are literals. The suite runs this script more than a
# hundred times per full push, so its fork count is a large fraction of everything the fixture
# suite computes, and an invariant added as a per-file loop is a change to the suite's wall
# clock whether or not its author looked.
#
# THE NUMBER IS EXECUTABLE BECAUSE THE PROSE VERSION DECAYED 4.1x AND NOTHING NOTICED. This
# paragraph used to state "1582 external commands, 643 of them grep" in a sentence. It was true
# when written and no program read it; re-measured with scripts/fork-profile.sh the same
# quantity is 6553, and the sentence still read exactly like a fresh measurement. `FORK_BUDGET`
# is that sentence with a reader: core/fixtures/validator-fork-budget/ profiles a real run and
# fails the push when the count crosses it, and fails it the other way when the budget has
# ratcheted so far above the truth that nothing could ever cross it.
#
# WHAT IS COUNTED, EXACTLY: external commands this script's own trace shows it invoking. It is
# not total process creations -- every `$( )` also forks a subshell that no trace line reports,
# so the real process count is higher by a constant shape. That bias cancels in a like-for-like
# comparison, which is all a budget ever asks; see fork-profile.sh's header.
#
# RAISING IT IS MEANT TO BE A ONE-LINE REVIEWABLE DIFF, and there is deliberately NO
# environment override. A budget a stray `AI_DLC_*` key could lift is an instruction that
# ships its own opt-out, and it would additionally put this file in I87's readable-key set for
# a tunable no consumer has any business setting.
#
# A WALL-CLOCK BUDGET WAS REJECTED, and the reason is not squeamishness about timing. This
# script is invoked from fixtures that run inside a 16-wide worker pool, nine of which open
# inner pools of their own; a wall reading taken there measures contention, not this file. And
# a threshold with enough headroom to survive a loaded box cannot resolve the size of
# regression that matters -- one invariant added as a nested loop moved this script 39% and
# the whole suite by minutes. Fork count is deterministic and load-independent: load does not
# change how many times a script calls execve.
# 7060 -> 7076 at v0.418.0, and the raise is a CORPUS raise rather than a code one. No arm here
# gained a loop; `core/fixtures/backlog-size-ceiling/` was added, and this script's per-fixture
# passes cost forks per DIRECTORY. Isolated by differential on one tree: 7050 with that directory
# present, 7044 with it removed -- 6 forks, which is what one fixture costs. The fixture is not
# optional (the ceiling arm it guards is new, and an arm with no fixture is the only evidence
# anyone has that it works), so the cost is real and intended.
#
# 7076 -> 7029 at v0.419.0, and this one is a RATCHET DOWN taken while ADDING an arm. I93 gained
# its reverse join (arm D) and the tree got cheaper, because building the arm exposed what the
# existing one was paying: `for f in dir/*.sh; do [ -f "$f" ] && arr[...]="$f"; done` costs one
# fork PER CANDIDATE, and arm C was running it over 48 files. Replacing both populations with a
# single glob expansion and one `esv_glob_matched` test is a net -47 by differential against
# HEAD on two extracted trees, asserted to differ before the comparison was read. The budget is
# ratcheted rather than left where it was because 73 forks of unearned headroom is a budget that
# cannot fire, which reads exactly like one that is being respected. Headroom is 6 over the
# measured 7023, the same margin 7076 carried over 7070 and 7060 over v0.416.0's 7054.
#
# 7029 -> 7061 at v0.426.0, and it is a CORPUS raise again: no arm here gained a loop.
# `core/fixtures/apply-restamp-worklist/` was added for the re-stamp withholding, and this
# script's per-fixture passes cost forks per DIRECTORY. Isolated by differential inside this
# repo, with the two sides asserted to differ before the reading was taken: 7054 with that
# directory present, 7040 with it moved aside -- 14 forks, which is what this one costs. The
# observed spread across runs is 7054-7055, so the headroom is the usual 6 over the TOP of the
# spread rather than over a single reading.
#
# 7061 -> 7073 at v0.428.0, and it is a CORPUS raise for the third time running: no arm here
# gained a loop. `core/fixtures/fanout-untracked-corpus/` and
# a since-retired gate-repair-record battery were added for the sprint-306 candidate set, and
# this script's per-fixture passes cost forks per DIRECTORY. Isolated by differential inside this
# repo, the two directories moved aside and restored, with the sides asserted to differ before
# the reading was taken: 7067 with them present, 7054 with them moved -- 13 forks for two
# directories, which is the per-directory cost the two raises above already measured. Neither
# fixture is optional: one guards a corpus change to `report-propagation-fanout.sh` and the other
# is the mutation battery for the `--series` resolution suffix, and an arm with no fixture is the
# only evidence anyone has that it works. Spread over three reps is 7066-7067, so the headroom is
# the usual 6 over the TOP of the spread.
#
# 7073 -> 7114 at v0.429.0, and this is the FIRST raise in four that is not purely a corpus
# raise: one arm was added. Both halves were measured separately, each by a differential inside
# this repo with the sides asserted to differ before the reading was taken.
#   THREE FIXTURE DIRECTORIES -- `context-provenance`, its since-retired mutation battery and
#   `wait-beat-liveness`, moved aside together and restored: 7108 present, 7091 moved --
#   17 forks for three directories, which is the per-directory cost the three raises above
#   already measured.
#   THE I98 ARM -- removed from this file, measured, and the file restored byte-identically:
#   7108 with it, 7101 without -- 7 forks. One awk pass over the hook fleet, one grep control,
#   four awk filters over a string already in memory. A per-hook loop was the obvious shape and
#   would have cost a fork per hook per filter.
# The two differentials do not sum to the whole rise from 7067, and the residual is diffuse tree
# growth rather than a hot loop -- the corpus this script walks grew this release. Saying so is
# more useful than inventing a third attribution. Spread across reps is 7108-7108, so the
# headroom is the usual 6 over the TOP of the spread.
#
# 7114 -> 7137: the I99 arm was added and it is NOT what raised this -- but it does not cost
# nothing either, and the first draft of this note said it did. Measured by the differential this
# comment block already prescribes -- the arm cut out of THIS file, profiled untargeted in a clean
# environment, and the file restored byte-identically (asserted with `cmp -s`, both runs EXIT 0):
# 7130 without it and 7130 with it, spread 7129-7131.
#   THAT DIFFERENTIAL CANNOT RESOLVE THE ARM'S COST, AND READING IT AS "ZERO" WAS WRONG. Its own
#   spread is +/-1, the same order as the effect. The by-line table answers directly: I99 makes
#   its OWN resolver call, `1 <line> bash` for `--conceal-id-re-prescribed` and another for
#   `--conceal-re-prescribed`, NOT shared with the token/slot pair above -- the four I82 `bash`
#   rows are the control that the instrument attributes this class of call at all. With the `$( )`
#   subshell this file's profiler names as its own known undercount, the arm costs roughly 2-4.
#   Ask what a differential can RESOLVE before reading a null result off it.
#   THE RISE IS CORPUS GROWTH, and it is this release's own. Against origin/main the reading
#   is 7088; against this tree, 7130. The script walks docs/ and core/, and this release adds
#   two backlog entries, their archive rows and a CHANGELOG section. Attributing that to the
#   new arm would be a false attribution that the next author would then try to optimise away.
#   PROFILE UNTARGETED AND UNDER `env -i`. `--target <copy>` answers 7218 with EXIT 1 -- a
#   different and FAILING run -- and an inherited environment answers 7218 too. Both read like
#   a real reading; only the untargeted clean-environment run reproduces the fixture's number.
#   RE-MEASURED after the adversarial pass added conjunct (c)'s second resolver call. The fixture
#   reads 7144; the removal differential reads 7142 without the arm against 7143 with it, spread
#   7140-7142 on one side -- so it STILL cannot resolve the arm, and the by-line table remains
#   the only instrument here that can. Corpus growth dominates again: this release's own
#   CHANGELOG, backlog and grammar edits all landed between the two readings.
# Spread top is 7144, so the headroom is again the usual 6 over it.
#   RE-MEASURED at v0.431.0, which adds ONE fixture directory
#   (`core/fixtures/artifact-section-heading-level/`) and changes no arm in this file. Three
#   reps of `validator-fork-budget` on the release branch: 7157, 7157, 7157 -- spread ZERO,
#   tighter than any reading this comment has recorded, and +7 over the 7150 ceiling. The
#   delta is CORPUS, not logic: a fixture directory costs this script roughly seven forks to
#   walk, which is the per-directory figure the two previous raises already measured (13 for
#   two). Nothing here was optimised and nothing needs to be; the arm did its job by refusing
#   the push. Spread top is 7157, so the headroom is again the usual 6 over it.
#   RE-MEASURED at v0.432.0, which adds one more fixture directory
#   (`core/fixtures/span-of-containment/`). Two reps: 7170, 7170 -- spread zero again, +13 over
#   the previous reading. **THE PER-DIRECTORY COST IS NOT A CONSTANT AND SHOULD NOT BE QUOTED AS
#   ONE.** The two additions in consecutive releases cost +7 and +13, both single-file
#   directories, so whatever drives the difference is not the file count. Do not budget a future
#   directory at either figure -- measure it. Spread top is 7170, headroom the usual 6 over it.
#   RE-MEASURED at v0.436.0, and this one is NOT a new directory -- the corpus still holds 179 of
#   them. `core/fixtures/self-update-gate/run.sh` grew by 276 lines of new arms and the reading
#   went 7192 -> 7195. ATTRIBUTED, not assumed: checking that ONE file back out to origin/main and
#   re-running the subject returned exactly 7192, so the +3 is that file's added content and
#   nothing else in the release. **A DIRECTORY IS NOT THE ONLY UNIT THAT COSTS FORKS HERE** -- the
#   three previous raises all read as per-directory because every one of them happened to add a
#   directory, and a reader budgeting the next change on that pattern would price a large arm
#   addition at zero. Spread top is 7195, and the headroom is deliberately NOT the usual 6: the
#   arm reported 7195 against a spread of 7194-7195, so 7195 is the top of a live spread rather
#   than a stable point, and a budget below the spread top fails on rep variance alone.
#
#   v0.442.0: 7195 -> 7196. ONE fork, and it is arm I101's, which must read two files to compare
#   two numbers and therefore cannot cost zero. ATTRIBUTED: the arm's first spelling
#   (`grep | sed | head` per side) measured 7201, one `awk` per side measured 7196, and a single
#   `awk` over both files measured 7196 against a spread of 7195-7196 -- so the arm's floor is
#   one fork and the remaining +1 is that floor, not slack left in the spelling. The raise is
#   taken only after the reduction, which is the order this budget exists to force. Spread top
#   is 7196.
#
#   v0.444.0: 7196 -> 8000, ON AN OPERATOR RULING, and the headroom is deliberate. The MEASURED
#   figure is 7223 against a spread of 7223-7223. ATTRIBUTED, both sides in the same corpus:
#   origin/main's validator run against THIS tree forks 7313, and this tree's validator forks
#   7223 -- so corpus growth (one new fixture directory and two new reconcile files, all of
#   which this validator's loops walk) added ~117, and I39's span fix gave back 90 by ending
#   step 3f's extraction at the next SUB-step instead of running on to step 4. The reduction
#   was taken before the raise, which is the order this budget exists to force; the operator
#   then set the ceiling above the reduced figure rather than at it.
#
#   THE HEADROOM IS THE COST. A budget at the spread top fails the next author's first extra
#   fork and makes them attribute it. A budget 777 above it will not, so the next several
#   raises will land unmeasured and this ledger will record nothing about them. That is the
#   trade the ruling accepts, and it is written down here so the next reader knows the gap
#   between 7223 and 8000 is slack nobody has accounted for rather than forks somebody measured.
#
#   v0.531.0: 8000 -> 8060. The slack the ruling above bought is spent: origin/main's corpus
#   already read 7960 against a spread of 7960-7960 with this validator byte-identical, and
#   ONE new fixture directory (`requirements-step`) took the same validator to 8009, spread
#   8009-8009. ATTRIBUTED both sides in one session, validator unchanged, so the +49 is corpus
#   growth and nothing else -- which matches the per-directory rate I87's by-arm figure
#   predicts (1792 forks over the fixture set, the largest single arm). NO REDUCTION WAS TAKEN
#   with this raise: the reduction target is I87's per-directory pipeline in `i87_exposed_in`,
#   and reshaping the pole's validator is a separate change timed on its own. Headroom is one
#   further directory, so the next author attributes theirs.
#
#   v0.532.0: budget UNCHANGED at 8060; corpus 8009 -> 8022 on the same validator bytes, the
#   +13 being the `architecture-fast-track` fixture directory and nothing else. Headroom is
#   now 38 forks, which is LESS than one further directory at this rate. The next fixture
#   directory raises the budget or takes the I87 reduction; there is no third option left.
#
#   0.557.0: 8060 -> 8090, the raise the line above says is owed. ATTRIBUTED in two REAL
#   CLONES of the branch point and the branch tip, checked out the same way and interleaved,
#   with the validator's own bytes asserted byte-identical on both sides in the same
#   invocation -- so the delta is corpus and cannot be this file. Branch point 8043 twice, tip
#   8075/8074, +32/+31. AN ARCHIVE EXTRACTION IS THE WRONG INSTRUMENT HERE and reading one
#   nearly bought a phantom reduction: `git archive | tar -x` carries no `.git`, arms of this
#   validator shell out to git, and the same tip read 8055 that way -- 20 under the number the
#   gate actually reads. Measure in a tree that has a repository.
#
#   TWO PATHS, BOTH MEASURED, AND THE FIXTURE DIRECTORY IS THE SMALLER ONE. Removing the new
#   fixture directory alone accounts for 9 and removing the new `core/scripts/` entry alone
#   accounts for 23: this validator walks `core/scripts/*` in several arms, so a SCRIPT costs
#   more here than a fixture does, which the per-directory rate the notes above quote does not
#   predict. NO REDUCTION TAKEN with this raise either; the target remains I87's per-directory
#   pipeline in `i87_exposed_in`. Headroom is 15, still under one further directory.
#
#   0.562.0: 8090 -> 8120. ATTRIBUTED in four detached worktrees of the same repository,
#   interleaved, two reps each, this validator byte-identical on every side: branch point
#   8088/8089 (so the headroom the line above quotes had already fallen to one or two forks on
#   corpus growth alone), tip 8103/8103. Removing the new fixture directory alone gives
#   8097/8097 and removing the new repo-root `scripts/` entry alone gives 8095/8094 -- so
#   again the SCRIPT costs more than the fixture, and the two together are the whole +14. NO
#   REDUCTION TAKEN; the target remains I87's per-directory pipeline. Headroom is 17.
#
#   0.570.0: 8120 -> 8135, and the whole of it is ONE ARM. Measured with this fixture's own
#   profiler in one worktree, before and after, the tree otherwise identical: 8112 (spread
#   8112-8112) against 8127 (spread 8126-8127), +15. `--section by-arm` attributes 16 to I112,
#   the one arm added, so the raise is the arm and nothing else; the difference of one between
#   the two instruments is the spread the second reading carries.
#   A REDUCTION WAS TAKEN FIRST, AND IT WAS WORTH A THIRD OF THE ARM. I112's first cut cost 21:
#   a `sort -u` per derived set (three of them), a second `grep -v` pipeline re-filtering the
#   span the span extractor had already read, and a `cat` feeding the schema walker its own
#   program. Folding the comment drop into the span `awk`, the ordering into the two awks that
#   produce the sets, and holding the walker's source in a variable took it to 16 with every
#   probe, every mutant and both corpus directions reading identically before and after.
#   Headroom is 8, which is where 0.562.0 left it.
#
#   0.574.0: 8135 -> 8155, and the whole of it is ONE CITED MODE. Measured with this fixture's
#   own profiler, `--section by-arm`, in two detached worktrees of the same repository, this
#   validator byte-identical on both sides: branch point 8133 (spread 8133-8133), tip 8146,
#   +13, of which `by-arm` attributes 11 to I60 and 1 to I59, with 126 of 128 arms unchanged.
#   I60 walks every (script, mode) pair the shipped corpus cites and the release added exactly
#   one pair -- `validate-gate-adjudication.sh --coverage`, named by the role file, the
#   dispatch procedure and the validator's own usage -- so the raise is one pair's cost in
#   I60's per-pair pipeline and nothing else. NO REDUCTION TAKEN; the target remains I87's
#   per-directory pipeline, and I60's per-pair cost is a second candidate now that one pair
#   is measured at 11. Headroom is 9.
#
#   0.576.0: 8155 -> 8174, and the whole of it is ONE NEW FIXTURE DIRECTORY. Measured with this
#   fixture's own profiler, `--section total`, on ONE tree with the directory moved to a literal
#   holdout path and moved back -- so both sides are the same checkout and the sides are asserted
#   to differ: without `core/fixtures/write-format-steering-multiformat/` 8145 (spread 8145-8145),
#   with it 8164 (spread 8164-8164), +19 over a directory count of 202 -> 203. `by-arm` puts 1826
#   of the total in I87, whose per-directory pipeline is the standing reduction target and is what
#   makes a directory cost this much; the raise is that pipeline's per-directory cost and nothing
#   else. NO REDUCTION TAKEN -- I87 remains the target. Headroom is 10.
#
#   0.580.0: 8174 -> 8197, and the whole of it is ONE NEW FIXTURE DIRECTORY again. Measured the
#   same way as the entry above -- `--section total --stable`, ONE tree, `core/fixtures/plan-rotate/`
#   moved to a literal holdout path and moved back, with the two sides asserted to DIFFER by
#   directory count before the comparison was read: without it 203 dirs at 8170 (spread
#   8168-8170), with it 204 dirs at 8187 (spread 8185-8187), +17. That is the same per-directory
#   rate the 0.576.0 entry measured at +19 and the 0.579.0 one predicted, so the raise is I87's
#   per-directory pipeline cost and nothing else. A base-vs-tip control in two worktrees agrees:
#   at 852641b2 the arm reads 8170 with 4 of headroom and PASSES, and the only diff between the
#   two trees is the new fixture directory. NO REDUCTION TAKEN -- I87 remains the target, and it
#   is now the third consecutive release to say so. Headroom is 10.
#
#   0.582.0: 8197 -> 8208, and the whole of it is ONE CITED (script, mode) PAIR -- the same
#   shape as the 0.574.0 entry above, not the per-directory shape of the two between them.
#   `emit-report.sh` gained a section driving `preclassify.sh ... --templates`, which is the
#   FIRST citation of that mode anywhere in the shipped corpus: measured over `core/`, 0
#   citations at 49e5356d against 3 at tip, with a control of 41 files citing `preclassify.sh`
#   at all. Measured ONE tree, that file swapped to its 49e5356d blob and back, sides asserted
#   to differ by line count before the comparison was read, interleaved 3 reps: base 8187 on
#   all three, tip 8198 on all three, +11 every rep. `--section by-arm` puts the entire delta
#   in I60 -- 1000 -> 1011, every other arm byte-identical -- which is I60's own per-pair rate,
#   measured at 11 for one pair by the 0.574.0 entry and unchanged since.
#
#   THE READING SPANS THREE VALUES ACROSS INVOCATIONS AND `--stable` DOES NOT COVER IT. Five
#   profiles of this one unchanged tree returned 8198, 8198, 8198, 8197, 8198. `--stable`
#   guarantees a value repeated WITHIN one invocation; it says nothing run-to-run, and a
#   dropped xtrace line can only subtract, so the HIGH reading is the true one. That matters
#   here because the fixture read 8197 against FORK_BUDGET=8197 and printed PASS with 0 of
#   headroom on a tree that is over budget on four readings in five -- a green that was one
#   dropped trace line wide. The budget is set from the high reading, never from a run that
#   happened to come back low.
#
#   NO REDUCTION TAKEN, and the citation is not available as one: it IS the fix. The section
#   exists so step 3b's rows land inside the region `--verify` byte-compares, and removing the
#   call to buy back 11 forks re-opens the omission. I87's per-directory pipeline remains the
#   standing target and I60's per-pair cost is still the second candidate, now twice measured
#   at 11. Headroom is 10.
#
#   0.583.0: 8208 -> 8218, and the whole of it is ONE NEW SHIPPED SCRIPT -- `scripts/validate-suite-pole.sh`
#   entering the shipped-`.sh` corpus that I83, I84, I87 and I93 each walk. That is a THIRD shape,
#   neither the per-directory one of 0.576.0/0.580.0 nor the per-(script, mode) pair of 0.574.0/0.582.0.
#   Isolated by a differential on ONE tree with the new script moved to a literal holdout path and
#   moved back, the sides asserted to differ by shipped-script COUNT before the comparison was read:
#   with it 23 scripts at 8212 (spread 8211-8212 both reps), without it 22 scripts at 8206 (spread
#   8205-8206), +6. A base-vs-tip control in two `file://` clones checked out at 83747ef4 and at the
#   branch tip, interleaved 3 reps, agrees exactly: base 8206 on all three, tip 8212 on all three.
#   `--section by-arm` attributes the delta to those four corpus scans and nothing else -- I84
#   523 -> 527, I87 1838 -> 1839, I83 133 -> 134, I93 55 -> 56 -- every other arm byte-identical.
#
#   BOTH SIDES MUST CARRY A `.git`. A `git archive` extraction of the same two revisions read 8186
#   and 8192, twenty lower and with a delta of +6 that happened to agree; the arms that shell out to
#   git answer differently in a tree with no repository, so the absolute number an archive produces
#   is not the number this budget is about. Clones, not archives.
#
#   NO REDUCTION TAKEN. I87's per-directory pipeline remains the standing target, now for the fourth
#   consecutive release, and the four arms above re-walking one shared corpus is a second candidate
#   the next reduction pass should read together. The budget is set from the HIGH reading for the
#   reason the paragraph above states. Headroom is 6.
#
#   0.583.0, SECOND RAISE IN THE SAME RELEASE: 8218 -> 8225, and this one IS the per-directory shape
#   of 0.576.0/0.580.0 -- `core/fixtures/suite-pole-guard/` entering the fixture-directory corpus.
#   Measured after the script raise above had landed, on ONE tree with the directory moved to a
#   literal holdout path and back, interleaved two reps: with it 8219, 8218; without it 8211, 8212.
#   +7, which is well under the +17..+19 a directory cost at 0.576.0/0.580.0 -- I20 `continue`s
#   before any fork for a directory that carries a run.sh, so the per-directory cost has fallen
#   since those two raises and a raise sized by extrapolation from them would have bought ten forks
#   of unearned headroom. Budget from the HIGH reading, 8219, plus the usual 6.
#
#   0.587.0, THE FIRST REDUCTION EVER TAKEN: 8225 -> 6425. Both I87 per-item loops replaced with
#   one batched awk pass apiece -- `i87_readable` reads its whole file LIST once instead of forking
#   a `grep` per file (430 files), and `i87_exposed_in`/`i87_exposed_batch` share one awk program
#   that walks every fixture's `.sh` file(s) directly from a manifest instead of forking ~9
#   externals per non-cleared directory. `--stable` on this tree: base (this file at the parent
#   commit, run from a sibling path so both copies coexist) 8317 fork(s), 2/2 reproduced, spread
#   8317-8317; fixed 6425, 2/2 reproduced, spread 6425-6425. `--section by-arm` attributes nearly
#   the whole delta to I87 alone -- 1843 -> 48, -1795 -- with every other arm within the +/-1
#   dropped-trace-line noise this file's own 0.583.0 entry above already characterises. The
#   remaining ~1795 forks I87 still costs are the batched awk's own process spawns (one `mktemp`,
#   one `find`, one `sort`, one `awk` per readable-key or per-directory call site) plus whatever
#   the two functions are still called from -- the probe and the corpus loop each call
#   `i87_readable`/`i87_exposed_in` once, and the corpus loop now calls `i87_exposed_batch` once
#   instead of once per fixture directory. Budget from the HIGH reading, 6425, plus the usual 6.
#   0.587.0's reduction was I87's; this is the second, and it is the two arms that were left at
#   the top of the by-arm table. `i59_undocumented_in` forked one `awk` per MODE (216 of them)
#   and `i59_modes_of` four externals per FILE (100); `i60_ghosts_in` forked a `find` and a
#   `head` per CITATION (97 each) and `i60_dispatches` eight externals per resolved citation
#   (84) over only 42 distinct target files. Both are now one awk pass over a list, the same
#   shape I87 took. `--stable` in CLEAN `git worktree` checkouts, both sides: base 6425
#   fork(s), 2/2 reproduced, spread 6425-6425; fixed 4767, 2/2 reproduced, spread 4767-4767.
#   `--section by-arm` attributes the whole delta to the two arms -- I60 1011 -> 46 and I59
#   713 -> 20, -1658 together -- with every OTHER arm's count byte-identical across the two
#   readings, so there is no residual drift to characterise this time. The forks those two
#   arms still cost are the batched awk's own spawns: one `mktemp` and one `find` per call
#   site, plus the `grep -r` that derives I60's citation corpus, which is unchanged.
#   Budget from the HIGH reading, 4767, plus the usual 6.
#
#   RAISED TO 4777 AT 0.590.0, AND THE CAUSE IS PROSE, NOT CODE. Nothing in that release
#   touched this file. `gate-validation.md` gained one documented path --
#   `_bmad-output/subagent-context.jsonl`, the probe file Check 22's published invocation now
#   passes -- and `_bmad-output` is a declared scan root, so I82's extractor picked the path up
#   into `i82_seen` and `i82_is_sprint_token` charged TWO `grep -qE` per component. Two
#   components, four forks: I82 653 -> 657, total 4769 -> 4774, one over the old ceiling.
#   Measured in clean worktrees both sides, `--stable` 2/2 each, spreads 4769-4769 and
#   4774-4774, every other arm byte-identical; base `validator-fork-budget` PASSes at 4769.
#   **A DOCUMENTED PATH IS A CORPUS ENTRY HERE. Adding one to any file under a scan root costs
#   2 forks per component**, so a step file gaining an example path moves this number with no
#   code change anywhere -- which is the gate working, not a false positive.
#   Budget from the HIGH reading, 4774, plus the usual 3 rather than 6: the arms that would
#   grow it are corpus-derived, and a wider band is headroom this file cannot account for.
#
#   LOWERED TO 3833 AT THIS RELEASE. I82 and I84, the two arms left at the top of the by-arm
#   table after 0.588.0 took I59 and I60. I82's `i82_is_sprint_token` forked two `grep -qE`
#   per COMPONENT across 316 components, and its per-path split forked a `printf | tr` per
#   path across 95 -- I82 657 -> 61. I84's two predicates each piped `grep -v` into `grep -q`
#   once per file across a 127-file corpus; folded into one `grep -qE` carrying the comment
#   narrowing as a prefix, I84 527 -> 271. Total 4774 -> 3827, `--stable` in a CLEAN
#   `git worktree` both sides, spreads 4774-4774 and 3826-3827.
#
#   I84 IS DELIBERATELY NOT FORK-FREE, AND THE MEASUREMENT IS WHY. The in-shell `read` loop
#   removes all 508 of its forks and is 3.7x SLOWER on the real corpus -- 127 files, 78011
#   lines, interleaved reps: shipped 439-480ms against in-shell 1698-2028ms, every form
#   agreeing on hits. A fork budget cannot see that, so a lower number here would have bought
#   a wall-clock regression on a validator the suite runs well over a hundred times per push.
#   The one-grep form keeps one fork per file per predicate and is slightly faster than both.
#   **A FORK COUNT IS A PROXY FOR COST AND NOT THE COST.** Whole-validator wall clock, from
#   inside the repo, 3 reps each: base 46.31/46.30/46.63s, tip 43.48/44.07/43.54s.
#
#   Budget from the HIGH reading, 3836, plus the usual 6. The admissible range at this
#   measurement is 3836..5480 -- A3 needs `b >= t`, A4 needs `b <= t/0.7`, A1 needs
#   `b < t/0.4` -- so 3842 sits near the bottom of a window that is open, which is what `m8`
#   asserts at the COMMITTED value.
#
#   A SHIPPED HOOK IS A CORPUS ENTRY, AND THE 22nd ONE COST 9 FORKS. The release that added
#   `core/hooks/ai-dlc-artifact-path-guard.sh` moved this 3827 -> 3836 without touching a line
#   of this file: I13 and I14 both loop once per `core/hooks/ai-dlc-*.sh`, so a new hook pays a
#   `basename` and a `grep` in one and a `basename`, `grep`, `git ls-files` and `awk` in the
#   other. Attributed by a base/tip differential, both sides `--stable` with spreads 3827-3827
#   and 3836-3836, base taken in a CLEAN worktree so the delta is the branch's: I14 90 -> 94,
#   I84 271 -> 273, I13 49 -> 51, I83 134 -> 135 -- +4, +2, +2, +1, which sums to the whole +9
#   with no unattributed remainder. Same class as the `0.590.0` entry where a prose-only commit
#   moved this number by one.
#
#   LOWERED TO 3209 AT THIS RELEASE. I33b, the top arm of the by-arm table at 645 of 3835.
#   Its per-file predicate forked a `sed` and a `sort -u` for EVERY member of the fixture
#   corpus -- 302 files, 608 forks -- to build a variable list that is EMPTY in 273 of them,
#   then a `grep` per declared variable. Batched into one `awk` pass over the whole corpus:
#   I33b 645 -> 14, total 3835 -> 3203, `--stable` in a CLEAN `git worktree` both sides,
#   spreads 3835-3835 and 3203-3203.
#
#   THE SHAPE IS I87/I60/I59's AND NOT I84's, WHICH IS WHY IT WON. The entry above records a
#   fork-free rewrite running 3.7x slower because it moved the scanning into bash. This one
#   moves it into `awk`, which scans in C: the arm alone, timed over the real corpus with 3
#   interleaved reps, goes 1.336/1.363/1.403s -> 0.225/0.218/0.226s.
#
#   Budget from the HIGH reading, 3203, plus the usual 6. The admissible range at this
#   measurement is 3203..4575 -- A3 needs `b >= t`, A4 needs `b <= t/0.7`, A1 needs
#   `b < t/0.4` -- so 3209 sits near the bottom of a window that is open, which is what `m8`
#   asserts at the COMMITTED value.
#
#   RAISED TO 3223 FOR THE FIXTURES THIS RELEASE ADDS, and the cause is the CORPUS rather than
#   the validator: the arms that walk the fixture set fork per directory, so three new fixture
#   bodies move the total without a line of this file changing. Measured at the release tip,
#   A2 reproducing 2x over 4 reps with spread 3216-3217: HIGH reading 3217, plus the usual 6.
#   The admissible range at that measurement is 3217..4595, so 3223 again sits near the bottom
#   of an OPEN window -- which is the property `m8` asserts at the committed value and the one
#   a raise can quietly destroy. A budget raised to the top of its window makes A4 unreachable
#   and the arm then reads exactly like one that passed.
#
#   RAISED TO 3275 FOR I79's CARRIER-STAMP BINDING. `--stable` in this release's worktree:
#   base 3258-3260, tip 3269-3269, so +9 -- one `mktemp`, four extractor calls over the probe
#   variants, one batched probe hash and one corpus hash. The probe was first written with a
#   `shasum` per case and measured 3273-3274; batching the six probe files into one hashing
#   process took it to 3269. HIGH reading 3269 plus the usual 6; the window 3269..4670 is open.
#
#   RAISED TO 3289 FOR ONE NEW SHIPPED RECONCILE SCRIPT AND ONE NEW `.dist-only` FIXTURE, NOT
#   FOR A NEW ARM. `--stable` in clean worktrees at the same path shape, validator byte-identical
#   on both sides: base 3275-3275, tip 3281-3283, so +8, each +1 at a per-file site. Seven are
#   `reconcile/derivation-differential.sh` joining the populations I21 (awk per reconcile
#   script), I105 (three sites over reconcile scripts) and I83/I84 (three sites over shipped core
#   `.sh`); one is the since-retired `derivation-differential` battery joining the `.dist-only` census. HIGH
#   reading 3283 plus the usual 6.
#
#   RAISED TO 3299 FOR CHECK 17's TWO NEW BULLETS AND FOUR NEW FIXTURE DIRECTORIES, AFTER A CUT.
#   `--stable` by arm in clean worktrees at the same path shape: base 3283-3283, first tip
#   3297-3297. Four of those fourteen were I7 re-reading the universal and planning manifest rows
#   it had just read; I7 now reads each row once and still fires on a seeded implementation-only
#   id. The reshaped tip reads 3293-3293, and the remaining +10 is per-arm: I32 +4 (two new
#   `--require-skill` arms, the implementation-gate bullet and the fold bullet), I8 +3 (three new
#   `.dist-only` mutant shards in the packaging census), I57 +2 (two new bullets naming the exit
#   code that decides them) and I9 +1 (the new `--fold-architect` invocation site). HIGH reading
#   3293 plus the usual 6; the window 3293..4704 is open.
#
#   LOWERED TO 3152 FOR THE SHARDING RELEASE, AFTER A CUT THAT OUTWEIGHS ITS GROWTH. `--stable`
#   by arm in ONE clean worktree at the same path, base `origin/main` 79546d70 then the release
#   tip: base 3298 (spread 3296-3298), tip 3320 (spread 3320-3320), so +22 and all of it per-file:
#   I75 +16 (`join-remediator-shards.sh` joins I75's root-consulting subject set, and I75 ran its
#   chain pipeline TWICE per subject), I84 +4 and I83 +2 (the two new shipped core `.sh`,
#   `merge-adversarial-shards.sh` and `join-remediator-shards.sh`, at 2 and 1 per file). The
#   remediation-guard hook change, the adjudication-validator modes and the prose moved no arm.
#   The cut: I75 hashed every subject's chain once for the modal count and then re-ran the same
#   `awk | grep | sed | shasum | cut` pipeline per subject in the drift loop. It now hashes once
#   into a `<hash> <file>` list that both readers consume, and a seeded drifting subject is still
#   named by both the drift and the fails-closed arms. I75 494 -> 321, tip 3320 -> 3146 (spread
#   3146-3146), every other arm within one. Whole-validator wall clock, interleaved, 3 reps:
#   before 37.46/26.78/28.97s, after 35.04/28.34/26.46s. HIGH reading 3146 plus the usual 6;
#   the window 3146..4494 is open.
#
#   RAISED TO 3174 FOR TWO NEW SUBJECTS, NEITHER A RE-READ. `--stable` by arm in ONE clean
#   worktree at the same path, base `origin/main` 7d5ad755 then the 0.667.0 tip: base 3149
#   (spread 3147-3149), tip 3168 (spread 3166-3168), so +19. I116 +10 is new: a shipping
#   fixture's sibling-fixture dependency, read from every fixture's `run.sh`/`seed.sh` in one awk
#   pass plus its self-probe. I75 +10 is one more subject: `validate-request-coverage.sh` now
#   carries the inline root block (BL-327), and I75 hashes each copy's chain once. Every other arm
#   within one. Whole-validator wall clock, interleaved, 3 reps: base 21/21/20s, tip 21/22/22s.
#   HIGH reading 3168 plus the usual 6; the window 3168..4525 is open.
#
#   RAISED TO 3194 FOR TWO NEW SUBJECTS, NEITHER A RE-READ. `fork-profile.sh --section by-arm`,
#   base `origin/main` 144c41b8 in a clean detached worktree against the 0.674.0 tip: base 3166,
#   tip 3187 (gate reading 3188), so +21. The new hook `ai-dlc-foreground-budget.sh` is one more
#   subject of every per-hook arm: I14 +4, I13 +2, I84 +2, I93 +2, I83 +1. I75 +10 is one more
#   inline root block, in `validate-steering-budget.sh` (BL-390), hashed once like every copy.
#   Every other arm unchanged. HIGH reading 3188 plus the usual 6.
#
#   RAISED TO 3202 FOR ONE NEW ARM. `fork-profile.sh --section by-arm --stable`, base
#   `origin/main` 297f7499 in a clean detached worktree against the BL-399 tip: base 3186
#   (spread 3186-3188), tip 3196 (spread 3195-3196), so +10. I117 +9 is new: the `--cite`
#   verdict set, one awk lift of its grammar out of the renderer, one awk over the owner, one
#   grep over core/, and its mktemp self-probe. I13 +1, I82 +1 and I116 -1 net to +1, inside
#   the instrument's own base spread of 2. Every other arm unchanged. HIGH reading 3196 plus
#   the usual 6.
#
#   RAISED TO 3214 FOR ONE NEW ARM. `fork-profile.sh --section by-arm --stable` under `env -i`,
#   base `origin/main` 54a45c25 then the BL-127 tip, in ONE clean detached worktree at the same
#   path: base 3202 (spread 3202-3202), tip 3208 (spread 3207-3208), so +6. I118 is 7 by
#   arm: one `mktemp`, one `mkdir`, one awk over the probe, one `rm`, one awk over the map and
#   every fixture `.sh`, one awk testing whether the map maps the control fixture. Its first draft
#   built the file list in a shell loop and read 329 (a profiler that then scored `+=` appends
#   as forks; see BL-417 below); one glob filtered inside awk replaced it.
#   HIGH reading 3208 plus the usual 6.
#
#   LOWERED TO 3144 BY A CLASSIFIER FIX, NOT BY ANY CHANGE HERE. `fork-profile.sh --section
#   by-arm --stable --dump`, base `origin/main` f6fdb3e5 then the BL-417 tip, in ONE worktree at
#   the same path: base 3210 (spread 3209-3210), tip 3138 (spread 3137-3138), so -72. Diffed by
#   row, exactly 26 base rows are absent at tip and none is new: 47 forks at the `i82_corpus+=`
#   append and 25 at the `esv_paths[${#esv_paths[@]}]=` append, both assignments the old
#   classifier scored as commands. Every arm keeps its real cost. HIGH reading 3138 plus the
#   usual 6.
#
#   RAISED TO 3155 FOR SIX NEW `.dist-only` MARKERS, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable`, base `origin/main` f0cf026b then the BL-429 tip, in ONE worktree
#   at the same path: base 3142 (spread 3142-3142), tip 3149 (spread 3149-3149), so +7. I8 +6 is
#   its per-marker `grep -qx` against uninstall's list, one per newly marked fixture; I82b 8 -> 9
#   is the only other arm that moved. HIGH reading 3149 plus the usual 6.
#
#   RAISED TO 3165 FOR ONE NEW LEDGER-STATUS KIND, NOT FOR A NEW ARM. `fork-profile.sh --section
#   by-arm --stable`, base `origin/main` 0414a98e then the BL-145 tip, in ONE worktree at the same
#   path: base 3154 (spread 3154-3154), tip 3159 (spread 3157-3159), so +5. The only arm that moved
#   is I39, 57 -> 62: `NAMED-UPSTREAM-OFF-SUBJECT` is one more member it joins across the emitter,
#   step 3f, step 8 and emit-report's heading. HIGH reading 3159 plus the usual 6.
#
#   RAISED TO 3172 FOR ONE NEW SHIPPED RECONCILE SCRIPT, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable`, base `origin/main` b4d1bbee then the BL-024 tip, in ONE worktree at
#   the same path: base 3159 (spread 3157-3159), tip 3166 (spread 3166-3166), so +7. Every arm that
#   moved is a per-file walk counting `reconcile/push-drain.sh` once more: I105 84 -> 87, I84
#   285 -> 287, I83 141 -> 142, I21 26 -> 27. HIGH reading 3166 plus the usual 6.
#
#   RAISED TO 3188 FOR TWO NEW SHIPPED CORE SCRIPTS, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable` under `env -i`, base `origin/main` 946fb8ce then the BL-437 tip, in
#   ONE worktree at the same path: base 3166 (spread 3166-3166), tip 3182 (spread 3181-3182), so
#   +16. Every arm that moved is a per-file walk counting `partition-review-diff.sh` and
#   `merge-review-shards.sh`: I75 341 -> 351, I84 287 -> 291, I83 142 -> 144. HIGH reading 3182
#   plus the usual 6.
#
#   RAISED TO 3196 FOR ONE NEW LEDGER-STATUS KIND, NOT FOR A NEW ARM. `fork-profile.sh --stable`
#   under `env -i`, base `origin/main` 3efb87d8 then the sibling-attribution tip, in ONE worktree at
#   the same path: base 3185 (spread 3185-3185), tip 3190 (spread 3190-3190), so +5. The only arm
#   that moved is I39, 62 -> 67: `NAMED-UPSTREAM-SIBLING-ATTRIBUTED` is one more member it joins
#   across the emitter, step 3f, step 8 and emit-report's heading. HIGH reading 3190 plus the usual 6.
#
#   RAISED TO 3204 FOR TWO NEW DISTRIBUTION SCRIPTS, NOT FOR A NEW ARM. `fork-profile.sh --section
#   all --stable`, base `origin/main` ff325996 then the stage-1 scorer tip 199fff03, interleaved, each
#   in its own clean detached worktree: base 3192 (spread 3190-3192), tip 3198 (spread 3196-3198), so
#   +6. Every arm that moved is a per-file walk over `scripts/*.sh` counting
#   `readset-stage1-run.sh` and `readset-stage1-verdict.sh`: I84 291 -> 295, I83 144 -> 146. HIGH
#   reading 3198 plus the usual 6.
#
#   RAISED TO 3231 FOR TWO NEW ARMS, I121 AND I122. `fork-profile.sh --stable` and `--section by-arm`,
#   base `origin/main` d6e25229 then the 0.732.0 tip 8e84106a, in ONE worktree at the same path: base
#   3193, tip 3225 (the gate's own validator-fork-budget run read 3225 twice), so +32. I121 0 -> 17 and
#   I122 0 -> 11 are the two role-contract paragraph arms; I79 108 -> 113 counts Rule 32. HIGH reading
#   3225 plus the usual 6.
#
#   RAISED TO 3245 FOR ONE NEW DISTRIBUTION SCRIPT, NOT FOR A NEW ARM. `fork-profile.sh --section
#   by-arm --stable`, base `origin/main` 199721b6 then the 0.735.0 tip f12ed160, in ONE worktree at
#   the same path: base 3226, tip 3239 (spread 3238-3239; the gate's own validator-fork-budget run
#   read 3239 twice), so +13. Every arm that moved is a per-file walk counting
#   `partition-subject.sh`: I75 351 -> 361, I84 295 -> 297, I83 146 -> 147. HIGH reading 3239 plus
#   the usual 6.
#
#   RAISED TO 3254 FOR ONE NEW SHIPPED HOOK, NOT FOR A NEW ARM. `fork-profile.sh --section by-arm
#   --stable`, base `origin/main` 1794fa83 in a clean detached worktree, then the BL-459 tip with the
#   hook COMMITTED (I14 skips an untracked hook, so an uncommitted reading is 1 low): base 3239
#   (STABLE 2), tip 3248 (STABLE 3), so +9. Every arm that moved is a per-hook or per-file walk
#   counting `ai-dlc-advisor-gate.sh`: I14 94 -> 98, I13 51 -> 53, I84 297 -> 299, I83 147 -> 148.
#   HIGH reading 3248 plus the usual 6.
#
#   RAISED TO 3263 FOR SEVEN NEW FIXTURE DIRECTORIES, NOT FOR A NEW ARM. `fork-profile.sh --section
#   by-arm --stable`, base `origin/main` 65e4d8fe in a clean detached worktree, then the 0.738.0
#   release tree with every file committed: base 3242 (STABLE 2), tip 3257 (STABLE 2; the gate's own
#   validator-fork-budget run read 3257), so +15. I8 73 -> 80 is the per-directory fixture-packaging
#   walk over seven new `.dist-only` directories (59 -> 66: the five advisor-gate-deny shards and the
#   remediator-shard-join and adversarial-shard-merge batteries); I14 94 -> 98, I13 51 -> 53,
#   I84 297 -> 299, I83 147 -> 148 count the new hook and scripts; I93 32 -> 31. The 3254 above was
#   measured on the BL-459 branch alone, before the other branches' directories were merged in.
#   HIGH reading 3257 plus the usual 6.
#
#   RAISED TO 3272 FOR ONE NEW SHIPPED RECONCILE SCRIPT, NOT FOR A NEW ARM. `fork-profile.sh --section
#   by-arm --stable`, base `origin/main` 6f73066d and the 0.742.0 release tree 1b425b13, each in a clean
#   detached worktree with every file committed: base 3259 (STABLE 2), tip 3266 (STABLE 3, spread
#   3265-3266), so +7. Every arm that moved walks `reconcile/self-update-push.sh`: I84 299 -> 301,
#   I105 87 -> 90, I83 148 -> 149, I21 27 -> 28. HIGH reading 3266 plus the usual 6.
#
#   RAISED TO 3287 FOR ONE NEW SHIPPED ROOT-CONSULTING SCRIPT, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable`, base `github/main` 1dc97eeb and the 0.746.0 release tree, each in a
#   clean detached worktree with every file committed: base 3268 (STABLE 2), tip 3281 (STABLE 3), so
#   +13. Every arm that moved walks the new `core/scripts/hermetic-run.sh`: I75 361 -> 371 (it hashes
#   one more AI_DLC_ROOT chain), I84 301 -> 303, I83 149 -> 150. HIGH reading 3281 plus the usual 6.
#
#   RAISED TO 3310 FOR TWO NEW ARMS, I123 AND I124. `fork-profile.sh --stable --section by-arm`,
#   base `origin/main` dd7ee999 then the b206-rc-arm tip, interleaved base/tip/base/tip in ONE
#   worktree at the same path, taken BOTH ways. Under `env -i`: base 3276 (STABLE 2) and 3275
#   (STABLE 3), tip 3298 (STABLE 2) and 3298 (STABLE 3). With the caller's environment inherited,
#   which is how `validator-fork-budget` invokes the profiler: base 3281 (STABLE 2) and 3280
#   (STABLE 3), tip 3304 (STABLE 2) and 3303 (STABLE 2). So +23 either way. I123 0 -> 8 is the
#   chunked-write paragraph arm; I124 0 -> 15 (16 with the environment inherited) is the party-seat
#   section arm, its half-B control included. THE TWO METHODS DIFFER BY 5 ON ONE TREE -- I120 0 -> 4
#   and I124 15 -> 16 with the environment inherited -- so a budget set from an `env -i` reading
#   (3298 + 6 = 3304) sits at ZERO headroom under the gate, which read exactly 3304 on its first solo
#   run. The budget is set from the gate's own method. HIGH reading 3304 plus the usual 6.
#
#   RAISED TO 3320 FOR FIVE NEW SHIPPING FIXTURE DIRECTORIES, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable`, base `github/main` f9f4fe70 and the 0.757.0 release tree, one
#   detached worktree at the same path, every file committed, caller environment inherited: base
#   3309 (STABLE 2, spread 3309-3309), tip 3313 (STABLE 2, spread 3312-3314), so +4. The arm that
#   moved is I8, fixture packaging, 85 -> 89: it walks `core/fixtures/*/` against the install and
#   uninstall loops, and 0.757.0 adds `readset-skip-{b,c,d}` and `reconcile-emit-report-{b,c}` as
#   shipping directories (the six `.dist-only` shards cost it nothing). I82 14 -> 15 and I93
#   32 -> 31 are the instrument's usual one-fork jitter. The gate itself read 3314 against 3310.
#   HIGH reading 3314 plus the usual 6.
#
#   RAISED TO 3324 FOR FIVE MORE SHIPPING FIXTURE DIRECTORIES, NOT FOR A NEW ARM. `fork-profile.sh
#   --section by-arm --stable`, base `github/main` 42d7ae1a (0.759.0) and the 0.760.0 release tree,
#   one clone at the same path, every file committed: base 3312-3314 (STABLE 2), tip 3318 (STABLE 2,
#   spread 3318-3318), so +4 to +6. 0.760.0 adds `check-24-adversarial-convergence-{b,c,d}` and
#   `apply-restamp-worklist-{b,c}` as shipping directories; the four `.dist-only` procsub shards cost
#   nothing. HIGH reading 3318 plus the usual 6.
#
#   RAISED TO 3335 FOR ONE NEW DISTRIBUTION SCRIPT AND ONE NEW `.dist-only` FIXTURE DIRECTORY, NOT
#   FOR A NEW ARM. `fork-profile.sh --section by-arm --stable`, base `origin/main` 2db3f4c0 and then
#   the tip carrying `scripts/validate-hermetic-consumption.sh` and `core/fixtures/hermetic-consumption/`,
#   twice each in ONE worktree at the same path, every file committed: base 3322 and 3323 (STABLE 2
#   both), tip 3329 and 3328 (STABLE 2 both), so +5 to +7. I8 96 -> 97 walks the new fixture
#   directory; I84 303 -> 305 and I83 150 -> 151 walk the new script; I106 41 -> 43 reads the two
#   new files that walk up for the VERSION marker; I93 31 <-> 32 is the instrument's usual one-fork
#   jitter. Re-measured twice after the sentinel-grammar fold at 786a4be4: 3328 and 3329 (STABLE 2
#   both), the same four arms moving by the same amounts. HIGH reading 3329 plus the usual 6.
#
#   RAISED TO 3339 FOR ONE NEW DISTRIBUTION SCRIPT AND ONE NEW `.dist-only` FIXTURE DIRECTORY, NOT
#   FOR A NEW ARM. `fork-profile.sh --section by-arm --stable`, base fc957e40 (0.770.0, whose
#   tree the readings were taken on) and then the tip carrying one new distribution script (since
#   removed) and one new `.dist-only` fixture directory (since removed), twice each in ONE worktree at the same path, every file committed:
#   base 3329 and 3329 (STABLE 2 both), tip 3333 and 3332 (STABLE 2 and 3), so +3 to +4. I8 97 -> 98
#   walks the new fixture directory; I84 305 -> 307 and I83 151 -> 152 walk the new script; I106
#   43 -> 43 does not move, because the new script resolves no VERSION marker; I93 32 <-> 31 is the
#   instrument's usual one-fork jitter. HIGH reading 3333 plus the usual 6.
#
#   RAISED TO 3346 FOR ONE NEW CORE SCRIPT, NOT FOR A NEW ARM. `fork-profile.sh --section by-arm
#   --stable`, base 6fe903b6 (0.782.0) and tip f621fd36 (0.783.0, which adds
#   `core/scripts/validate-handoff-evidence.sh`), twice each in ONE worktree at the same path, every
#   file committed: base 3336 and 3335 (STABLE 2 both), tip 3340 and 3339 (STABLE 2 both), so +4.
#   I84 309 -> 311 and I83 153 -> 154 walk the new script; I82 14 <-> 15 is the instrument's usual
#   one-fork jitter. 0.783.0's own gate read 3339 at the old budget and passed by that jitter; the
#   next push read 3340 and failed. HIGH reading 3340 plus the usual 6.
#
#   RAISED TO 3355 FOR ONE NEW ARM, I125. `fork-profile.sh --stable --section by-arm`, base 893a3551
#   (b230-bl515-512) and then the tip carrying I125, in ONE worktree at the same path, caller
#   environment inherited: base 3340 (STABLE 2), tip 3349 (STABLE 2), so +9. I125 0 -> 11 is the
#   shardable-role binding: one `mktemp`, four `i125_check` calls at one grep per file each (three
#   over the probe, one over the real pair), one `rm`; the probe's seed writes are builtins and fork
#   nothing. The remaining -2 against the arm's 11 is the instrument's usual jitter. HIGH reading
#   3349 plus the usual 6.
#
#   RAISED TO 3363 FOR RULE 11's GROWTH UNDER I79, NOT FOR A NEW ARM. `fork-profile.sh --stable
#   --section by-arm`, base 0f7e0e0c (0.785.0) and tip cc5dbcb8 (0.786.0, BL-524's Rule 11(a) effects
#   clause and unbadged list), in ONE detached worktree at the same path: base 3353 (STABLE 2, spread
#   3351-3353), tip 3357 (STABLE 2, spread 3356-3357), so +4. I79 113 -> 118 counts the rules below
#   the re-attach cut, which Rule 11's +729 bytes moved; I93 32 <-> 31 is the instrument's usual
#   one-fork jitter. The gate read 3358 at the old budget. HIGH reading 3357 plus the usual 6.
#
#   RAISED TO 3370 FOR ONE NEW ARM, I126, AND FOR HEADROOM MAIN HAD ALREADY SPENT. `fork-profile.sh
#   --section by-arm --stable`, base e3073787 (0.796.0) and tip fa7656b5 (0.797.0), interleaved
#   base/tip/base/tip in ONE detached worktree at the same path, caller environment inherited: base
#   3362 and 3363 (STABLE 2, spread 3360-3362), tip 3362 and 3364. By arm, 127 arms base against 128
#   tip, the ONLY arm that moved is I126 0 -> 1, its single awk over the probe and the bound hooks; the
#   sum of arm deltas is +1. So 0.797.0 costs ONE fork. The other +6 is headroom: BASE already read
#   3363 = the old budget, because 0.792.0..0.796.0 spent the "+6" set at 3363 without moving it, and
#   a release adding even one fork then gated at about a 1-in-4 red (this release's first gate read
#   3384 before I126 was reduced from ~22 forks to 1). HIGH reading 3364 plus the usual 6.
#
#   RAISED TO 3374 FOR ONE NEW ARM, I127, AND ONE NEW FILE UNDER scripts/. `fork-profile.sh --section
#   total --stable`, base efcd5373 (0.799.0) and tip afd4268d (BL-585), each in a clean detached worktree
#   at the same path: base 3363, tip 3370 (STABLE 2), so +7. I127 is a `git grep` plus its index scope
#   check (`rev-parse`, `ls-files`; its probe classifies path lists and forks nothing; the repo-backed
#   probe it replaced read 3376); the other ~4 are scripts/pregate-self-check.sh joining the per-file
#   walks over scripts/ (I83, I84, I115). HIGH reading 3370 plus 4, kept at 3374.
#
#   RAISED TO 3395 FOR TWO NEW SCRIPTS AND TWO NEW FIXTURE DIRECTORIES, which the per-file arms
#   walk. `fork-profile.sh --section all`, base d19a4d9f (0.800.0) and tip a2af5816, in ONE clean
#   detached worktree at one path, interleaved B T B T B T: base 3370 3369 3370, tip 3390 3389 3391,
#   so spread 1 and 2 against a delta of +20..+21. By arm, 129 arms: I75 +10, I84 +4, I105 +3,
#   I83 +2, I21 +1, I9 +1 (sum +21); I82b and I93 wobble by one on both sides. The new files are
#   core/scripts/validate-trunk-audit-gate.sh, reconcile/post-write-gates.sh and the trunk-audit-gate
#   and post-write-gates fixtures. HIGH tip reading 3391 plus the same 4, so 3374 + 21.
#
#   RAISED TO 3412 FOR FOUR NEW FIXTURE DIRECTORIES, which I8's `.dist-only` walk over
#   core/fixtures/*/ tests one each. `fork-profile.sh --stable --section by-arm`, base c07dc9d1
#   (0.805.0) and tip d38817a8 (0.806.0), in ONE clean detached worktree at one path, interleaved
#   B T B T B T: base 3404 3404 3404, tip 3408 3408 3408, spread 0 against a delta of +4. By arm,
#   128 arms: I8 104 -> 108 and no other arm moved, in all three pairs. The new directories are
#   the since-retired story-evidence-scaffold battery and its three shards, each `.dist-only`. HIGH tip
#   reading 3408 plus the same 4.
#
#   RAISED TO 3424 FOR ONE NEW SCRIPT AND ONE NEW .dist-only FIXTURE DIRECTORY. `fork-profile.sh
#   --section all`, base 9f8e7691 (0.807.0) and tip b24e1b46 (0.808.0), in ONE clean detached worktree
#   at one path, interleaved B T B T B T: base 3405 3405 3405, tip 3420 3420 3420, spread 0 against a
#   delta of +15. By arm, 129 arms on both sides, identical in all three pairs: I75 +10 (one more
#   root-consulting subject, the same +10 per script 0.800.0 measured), I84 +2, I83 +1, I9 +1 (the
#   per-file walks), I8 +1 (the since-retired owed-derivations battery was `.dist-only`); no other arm moved. The new
#   script is core/scripts/check-owed-derivations.sh. HIGH tip reading 3420 plus the same 4.
#
#   RAISED TO 3433 FOR FIVE NEW .dist-only FIXTURE DIRECTORIES. `fork-profile.sh --section by-arm`,
#   ONE base reading at 33361d56 (0.812.0) and ONE tip reading at 7cfe66ad (BL-536 and BL-540), in ONE
#   clean detached worktree at one path: base 3424, tip 3429, so +5. By arm, 129 arms on both sides:
#   I8 113 -> 118 and no other arm moved. The new directories are five shards of the since-retired adversarial-shard-merge
#   battery, each `.dist-only`. Tip reading 3429 plus the same 4.
#
#   RAISED TO 3446 FOR ONE NEW SCRIPT AND ONE NEW SHIPPING FIXTURE DIRECTORY. `fork-profile.sh
#   --stable --section by-arm`, base b9f9fe06 (0.814.0) and tip 35569940 ((a)+(b)), in ONE clean
#   detached worktree at one path, interleaved B T B T B T: base 3429 3429 3429, tip 3442 3442 3442,
#   spread 0 against a delta of +13. By arm, 128 arms on both sides, identical in all three pairs:
#   I75 +10 (one more root-consulting subject, core/scripts/serial-remediation-worklist.sh), I84 +2,
#   I83 +1; no other arm moved. The new directory is serial-remediation-worklist, which ships.
#   HIGH tip reading 3442 plus the same 4.
#
#   LOWERED, NOT RAISED, WHEN I83 AND I84 STOPPED GREPPING ONCE PER CORPUS FILE: each predicate is now
#   one `grep -l` over the whole list, so a new shipped script no longer moves either arm; the
#   measurement is in fork-budget.txt.
# The assignment moved to fork-budget.txt at the repo root; this script never read it. New raises are recorded there.

# --- Fork-free membership, and the reason it is worth a helper ------------------
#
# The single worst shape is an exact-line membership test against a string ALREADY IN MEMORY,
# written as `grep -qxF -- "$x" <<<"$list"`. That forks a process and builds a here-string to
# answer a question bash can answer with a glob. Measured, 2000 iterations of each:
#
#     grep -qxF -- b <<<"$L"    3.717s        case "$L" in ... 0.007s      ~530x
#
# `in_lines` is that glob. It wraps both sides in newlines so the match is a WHOLE LINE and
# never a substring of one — `E1` must not satisfy a list containing only `E10`, which is the
# same two-digit hazard I36 reverse already carries a comment about.
#
# A NEEDLE MUST NOT BE EMPTY. An empty needle becomes "\n\n", which matches any list holding a
# blank line, so every caller either guards for emptiness first or is reading from a generator
# that cannot emit one. Stated because the failure would be a silent PASS, which is this
# repository's whole subject.
in_lines() {
  case "
$2
" in
    *"
$1
"*) return 0 ;;
  esac
  return 1
}

# `in_body <needle> <file-contents>` — the substring form, replacing `grep -qF -- x FILE`
# once the file has been read into a variable. Callers read with `$(<file)`, which measured
# 0.83ms against 2.04ms for `$(cat file)`; where a loop revisits one file they hold the body
# in a last-file memo, so a run of clauses sharing an enforcer reads it once. The memo is a
# plain string pair rather than an associative array because this must run under bash 3.2,
# which macOS still ships and which has no `declare -A`. The same string-memo idiom is already
# in this file at w2_cache.
in_body() {
  case "$2" in *"$1"*) return 0 ;; esac
  return 1
}

# The memo pairs, declared here because this script runs under `set -u` and a memo is by
# definition read before it is first written. Empty is the correct initial value: no path
# equals "", so the first clause of every loop takes the read branch.
_i36_body_of=""; _i36_body=""
_i38_body_of=""; _i38_body=""

# --- ARM SELECTION: `--arms I<n>[,I<n>...]` runs one arm's UNIT, not the whole file --------
#
# WHY THIS EXISTS. The three mutation batteries invoke this script once per assertion, and
# each assertion tests exactly one invariant. Measured: 137 invocations per full suite run at
# ~15.7s each, about 49% of everything the fixture suite computes, to exercise one arm at a
# time. The cost attributable to every line ABOVE the first arm header -- which includes
# executing every helper defined there -- is 0.1s of 13.8s, 0.7%. So selection pays
# essentially no fixed tax, and a selected run costs the prologue plus its own unit.
#
# THE SUBPROGRAM IS GENERATED FROM THE SHIPPED EXTRACTOR, NEVER FROM A FRESH GREP.
# `render-invariant-index.sh --arm-lines` serves the one arm-header grammar this repo has,
# and the reason it is served rather than copied is recorded in that file: a column-0 pattern
# finds 83 of the header-shaped lines here and a blanks-tolerant one finds 96, and the
# thirteen it drops are silently merged into the preceding arm's bucket. A misplaced boundary
# here means a selected arm's body is attributed to its neighbour and DOES NOT RUN, which
# reads exactly like an arm that passed. A second region-finder would be a second set of bugs.
#
# WHY THE SELECTABLE UNIT IS THE COLUMN-0 ARM AND NOT EVERY ARM. Ten arm headers are
# INDENTED, because they sit inside an enclosing block -- nine inside the layer contract's
# `if [ -f "$lc_file" ]`, one inside I31's. Their line ranges are not balanced shell, so a
# subprogram sliced at one of them does not parse. A UNIT is therefore a column-0 arm header
# through the line before the next one, and an indented arm is reached by selecting the unit
# that contains it. All 81 units were checked to parse standalone; if a future edit breaks
# that, `eval` below returns instead of reaching the verdict and this exits 2 rather than
# falling through -- a syntax error must never be reported as exit 1, which a battery would
# read as the mutant it seeded being killed.
#
# WHY IT IS A FLAG AND NOT AN ENVIRONMENT KEY. Arm H8 of scripts/validate-fixture-hygiene.sh
# requires a fixture to scrub every ambient `AI_DLC_*` name and `enforcement-map-sites/run.sh` does exactly that, so an
# `AI_DLC_ARMS` would be unset before it was read and every caller would silently fall back
# to running everything -- a mechanism that cannot fire, reading exactly like one that fired.
#
# NO PER-ID "CAN THIS ARM EMIT" GUARD IS NEEDED, AND THAT IS A PARTITION RATHER THAN AN
# OMISSION. `--arm-lines` runs the renderer's self-probe and every totality assertion BEFORE
# it prints a line: zero orphan emitters, zero SILENT arms, zero ID collisions, non-zero arm
# count. By the time a range reaches this code, an id whose region contains no emitter is
# unconstructible; the failure surfaces as the renderer's non-zero exit, handled here as 2.
#
# `# requires-arms: I<n> ...` IS THE ESCAPE HATCH FOR A VALUE THAT CANNOT BE HOISTED. Most
# cross-unit reads were fixed by moving the value above the first arm header (see the hoist
# block below). Three are another arm's DERIVED OUTPUT rather than a constant, and hoisting
# them would make every selected run pay for a derivation it does not use; those units carry
# a marker naming what they need and selection takes the transitive closure. The marker is
# checked for naming declared ids on every `--arms` run whether or not its unit is selected,
# because a typo in a declaration nothing reads is a declaration that stops working silently.
ARMS_SEL=""
case "${1:-}" in
  "")     : ;;
  --arms) ARMS_SEL="${2-}"
          if [ "$#" -ne 2 ] || [ -z "$ARMS_SEL" ]; then
            echo "usage: ${VEM_SELF##*/} [--arms I<n>[,I<n>...]]" >&2; exit 2
          fi ;;
  *)      echo "usage: ${VEM_SELF##*/} [--arms I<n>[,I<n>...]]" >&2; exit 2 ;;
esac

# The selector, as one awk program over (the served arm map, this file). It emits the
# subprogram on stdout, or a reason on stderr and a non-zero exit. Everything is validated in
# END before a single line is printed, so a partial program can never be handed to `eval`.
ARMS_SELECT_AWK='
BEGIN { FS = "\t" }
{ if ($1 ~ /^[0-9]+$/) { hdr[$1 + 0] = $2; nhdr++ } }
END {
  if (nhdr == 0) { print "the arm map is empty" > "/dev/stderr"; exit 2 }
  bad = ""
  ln = 0; nu = 0; verdict = 0; nverd = 0
  while ((getline l < src) > 0) {
    ln++
    if (ln in hdr) {
      if (l ~ /^#/) { nu++; ustart[nu] = ln; uids[nu] = hdr[ln] }
      else if (nu == 0) { bad = bad "  an indented arm header at line " ln " precedes every column-0 one\n" }
      else { uids[nu] = uids[nu] " / " hdr[ln] }
    }
    if (l ~ /^# --- Verdict/) { verdict = ln; nverd++ }
    if (match(l, /^[[:blank:]]*#[[:blank:]]*requires-arms:[[:blank:]]*/)) {
      r = substr(l, RSTART + RLENGTH)
      gsub(/[^A-Za-z0-9]+/, " ", r)
      if (nu == 0) bad = bad "  a requires-arms: marker at line " ln " sits outside every arm\n"
      else { req[nu] = req[nu] " " r; reqline[nu] = ln }
    }
  }
  close(src)
  if (nu == 0) bad = bad "  no column-0 arm header was found in " src "\n"
  if (nverd != 1) bad = bad "  expected exactly one epilogue anchor line matching /^# --- Verdict/, found " nverd "\n"
  if (nu > 0 && verdict <= ustart[nu]) bad = bad "  the epilogue anchor at line " verdict " is not below the last arm header\n"
  if (bad != "") { printf "%s", bad > "/dev/stderr"; exit 2 }

  for (i = 1; i < nu; i++) uend[i] = ustart[i + 1] - 1
  uend[nu] = verdict - 1

  for (i = 1; i <= nu; i++) {
    s = uids[i]
    while (match(s, /I[0-9]+[a-c]?/)) {
      id = substr(s, RSTART, RLENGTH)
      # An OVERVIEW header and the sub-arm implementing it both name the id -- `I36/I37/I38`
      # above `I37`s own indented arm -- and both fall in the same unit, which is the whole
      # point of merging indented arms upward. Only a repeat across two DIFFERENT units is a
      # collision, and the renderer already fails the push on the solo form of that.
      if ((id in unitof) && unitof[id] != i) bad = bad "  id " id " is declared by two units\n"
      unitof[id] = i
      s = substr(s, RSTART + RLENGTH)
    }
  }

  for (i = 1; i <= nu; i++) {
    if (!(i in req)) continue
    m = split(req[i], rr, /[[:blank:]]+/)
    for (k = 1; k <= m; k++) {
      id = rr[k]
      if (id == "") continue
      if (!(id in unitof)) { bad = bad "  the requires-arms: marker at line " reqline[i] " names " id ", which no arm declares\n"; continue }
      if (unitof[id] == i) bad = bad "  the requires-arms: marker at line " reqline[i] " names " id ", an id its own unit declares\n"
    }
  }
  if (bad != "") { printf "%s", bad > "/dev/stderr"; exit 2 }

  nsel = 0; nbadid = 0
  m = split(want, w, /[,[:blank:]]+/)
  for (k = 1; k <= m; k++) {
    id = w[k]
    if (id == "") continue
    if (!(id in unitof)) { print "no arm declares " id > "/dev/stderr"; nbadid++; continue }
    if (!sel[unitof[id]]) { sel[unitof[id]] = 1; nsel++ }
  }
  if (nbadid > 0) exit 2
  if (nsel == 0) { print "--arms selected nothing" > "/dev/stderr"; exit 2 }

  changed = 1
  while (changed) {
    changed = 0
    for (i = 1; i <= nu; i++) {
      if (!sel[i] || !(i in req)) continue
      m = split(req[i], rr, /[[:blank:]]+/)
      for (k = 1; k <= m; k++) {
        id = rr[k]
        if (id == "") continue
        j = unitof[id]
        if (!sel[j]) { sel[j] = 1; changed = 1 }
      }
    }
  }

  # SAY WHAT ACTUALLY RUNS WHEN IT IS MORE THAN WAS ASKED FOR. An indented arm merges into its
  # column-0 unit and `requires-arms:` pulls in whole units, so `--arms I41` executes the
  # twelve-arm layer-contract unit, and a timing of it is a timing of all twelve. Nothing in
  # stdout, stderr or the exit said so, and two scopings were built on per-arm seconds taken
  # that way. One stderr line per run, emitted ONLY when the selection runs an id not requested,
  # so a request naming every id stays byte-identical to a plain run. The prefix is fixed
  # because validator-arm-selection filters exactly this prefix out of its subset check.
  # RE-SPLIT, never reuse `m`: the requires-arms closure above reassigns it, and reading the
  # stale count scored every requested id past the first as unrequested.
  nw = split(want, w, /[,[:blank:]]+/)
  for (k = 1; k <= nw; k++) if (w[k] != "") asked[w[k]] = 1
  extra = ""; units = ""
  for (i = 1; i <= nu; i++) {
    if (!sel[i]) continue
    units = units (units == "" ? "" : "; ") "line " ustart[i] " [" uids[i] "]"
    s = uids[i]
    while (match(s, /I[0-9]+[a-c]?/)) {
      id = substr(s, RSTART, RLENGTH)
      if (!(id in asked) && !(id in seenx)) { seenx[id] = 1; extra = extra " " id }
      s = substr(s, RSTART + RLENGTH)
    }
  }
  if (extra != "")
    printf "validate-enforcement-map: --arms NOTE: %s selected unit(s) %s; this run also runs%s, so a timing of it is a timing of every arm listed\n", want, units, extra > "/dev/stderr"

  for (i = 1; i <= nu; i++) if (sel[i]) for (x = ustart[i]; x <= uend[i]; x++) keep[x] = 1
  # The source guard line is never emitted: evaluated inside vem_entry it would return early.
  guard = "[ \"${BASH_SOURCE[0]}\" = \"$0\" ] || return 0"
  ln = 0
  while ((getline l < src) > 0) {
    ln++
    if (l == guard) continue
    if (ln < ustart[1] || ln >= verdict || (ln in keep)) print l
  }
  close(src)
}
'

if [ -n "$ARMS_SEL" ]; then
  arms_renderer="$REPO_ROOT/scripts/render-invariant-index.sh"
  if [ ! -f "$arms_renderer" ] || [ ! -r "$VEM_SELF" ]; then
    echo "validate-enforcement-map: --arms needs $arms_renderer and a readable \$0 ('$VEM_SELF'); one is missing." >&2
    exit 2
  fi
  # THE SOURCE IS PASSED EXPLICITLY, and that is load-bearing rather than tidy. The renderer
  # locates its own root by walking up for a VERSION marker, and the seeded trees the mutation
  # batteries build carry core/, scripts/, .githooks/ and templates/ but no VERSION -- so an
  # argument-less call walks to / and exits 2 inside every sandbox this mode exists to serve.
  # Measured before this line was written: `--arms I45` inside enforcement-map-sites' own seed
  # failed exactly that way.
  arms_map="$(bash "$arms_renderer" --arm-lines "$VEM_SELF" 2>&1)"
  if [ "$?" -ne 0 ] || [ -z "$arms_map" ]; then
    echo "validate-enforcement-map: --arms cannot resolve arm boundaries — render-invariant-index.sh --arm-lines failed:" >&2
    printf '%s\n' "$arms_map" >&2
    exit 2
  fi
  arms_prog="$(awk -v want="$ARMS_SEL" -v src="$VEM_SELF" "$ARMS_SELECT_AWK" <<<"$arms_map")"
  if [ "$?" -ne 0 ] || [ -z "$arms_prog" ]; then
    echo "validate-enforcement-map: EXAMINED NOTHING — --arms '$ARMS_SEL' selected no runnable subprogram. Nothing was checked." >&2
    exit 2
  fi
  set --
  eval "$arms_prog"
  echo "validate-enforcement-map: the --arms subprogram returned without reaching the verdict block. That is a generated-program failure, not an invariant violation, so this exits 2 rather than 1." >&2
  exit 2
fi

# --- Values and helpers HOISTED above the first arm header --------------------------------
#
# Each of these was assigned inside one arm's region and read from another's. That coupling
# is invisible while the file always runs top to bottom, and it is a defect the moment one
# unit runs alone: under `set -u` a missing name is a loud crash in the MAIN shell, but the
# same read inside a `$( )` kills only the subshell -- measured, `i54_files` read that way
# exits 0 with the arm silently evaluating an empty subject. The hoist is what makes the
# reads unconditional; it changes no behaviour in a full run, which the all-ids byte-identity
# assertion in core/fixtures/validator-arm-selection/ checks on every push.
TEMPLATE="$REPO_ROOT/templates/settings.json.template"      # set at I13, read by I14
SETTINGS_TMPL="$REPO_ROOT/templates/settings.json.template" # set at I22, read by I22b
PP_DIST="$REPO_ROOT/.githooks/pre-push"                     # set at I30, read by I66
PP_CONS="$REPO_ROOT/core/git-hooks/pre-push"                # set at I30, read by I66
LC_YAML="$REPO_ROOT/core/skills/ai-dlc/layer-contract.yaml" # set at I67, read by I70 and I73

# Set at I35, read by I52. Derived from this file's own text, so it does not depend on any
# arm having run -- which is what makes hoisting it a move rather than a reordering.
em_marker="$(sed -n "s/^EXEMPT_MARKER='\(.*\)'$/\1/p" "$REPO_ROOT/scripts/validate-enforcement-map.sh" | head -1)"

# Function-body extraction, defined here rather than at I103 because I120 reads the same
# bodies and `--arms I120` runs without I103's unit -- measured: `i103_bodies: command not
# found`, and the arm then reported the shipping helpers missing. ONE awk per file for every
# name: a body starts at a column-0 `<name>() {` and runs through the next column-0 `}`, and
# each defined name comes back as one line, `<name>` \002 `<body lines joined by \001>`.
# Those are control bytes no shell source here carries, so the join is injective and byte-
# equality of two joined bodies is byte-equality of the bodies. `index(..) == 1` and not a
# regex, so no name character needs escaping through awk's dynamic-regex layer; the trailing
# `() {` keeps `cite_tsx() {` out of `cite_ts`, and I103's probe holds that near-miss.
# `fn_pick` reads one name's body back with parameter expansion and no fork.
FN_SEP=$'\002'
fn_bodies() { # <newline-separated names> <file> -> one line per name the file defines
  FN_NAMES="$1" LC_ALL=C awk '
    BEGIN { n = split(ENVIRON["FN_NAMES"], nm, "\n") }
    cur != "" { b[cur] = b[cur] "\001" $0; if (substr($0, 1, 1) == "}") cur = ""; next }
    { for (i = 1; i <= n; i++) if (nm[i] != "" && index($0, nm[i] "() {") == 1) {
        cur = nm[i]; b[cur] = (cur in b) ? b[cur] "\001" $0 : $0; break } }
    END { for (i = 1; i <= n; i++) if (nm[i] in b) printf "%s\002%s\n", nm[i], b[nm[i]] }' "$2" 2>/dev/null
}
fn_pick() { # <fn_bodies output> <name> -> sets fn_picked, empty when the name is undefined
  fn_picked=''
  while IFS= read -r fn_pl; do
    [ "${fn_pl%%"$FN_SEP"*}" = "$2" ] || continue
    fn_picked="${fn_pl#*"$FN_SEP"}"; return 0
  done <<EOF
$1
EOF
}

# Defined here rather than at I5 because I8, I26 and I28 need it too, and I5's own use is
# further down the file. Pure function; its only inputs are its file arguments, whose
# `core_manifest:` blocks it unions (I5 passes setup-sites.md and fixture-manifest.md together).
norm_core_manifest() {
  awk '
    /^core_manifest:/ {f=1; next}
    f && /^  - / {v=$0; sub(/^  - /,"",v); print v; next}
    f {f=0}
  ' "$@" | sed -E 's#^core/skills/ai-dlc/##; s#^core/##' | sort -u
}

# --- Catalog anchor set -------------------------------------------------------
# Real anchors sit at column 0 directly under a check heading. Inline format
# EXAMPLES in the manifest/H1 prose are mid-line (backtick-prefixed) and carry
# the literal placeholder "<id>" — both are excluded.
anchors="$(grep -oE '^<!-- CHECK_LOADED: [^ ]+ -->' "$GV" \
           | sed -E 's/^<!-- CHECK_LOADED: (.+) -->$/\1/' \
           | grep -vF '<id>' | sort -u)"

# --- Map check-id set (under `checks:` only, not `non_catalog_units:`) ---------
map_ids="$(awk '
  /^checks:/ {inck=1; next}
  /^non_catalog_units:/ {inck=0}
  inck && /^  - id:/ { v=$0; sub(/^  - id:[ ]*/,"",v); gsub(/"/,"",v); print v }
' "$MAP" | sort -u)"

# --- I1 / I2: set equality between the catalog anchor set and the map's check ids ---
# The arm header is the DECLARATION render-invariant-index.sh derives from, and this arm
# carried a plain `#` comment instead, so both invariants were live and absent from every
# enumeration of them. The two emitters below were the only two in the file sitting outside
# any declared arm.
missing_in_map="$(comm -23 <(printf '%s\n' "$anchors") <(printf '%s\n' "$map_ids"))"
stale_in_map="$(comm -13 <(printf '%s\n' "$anchors") <(printf '%s\n' "$map_ids"))"
[ -n "$missing_in_map" ] && err "catalog check(s) with no enforcement-map entry: $(echo $missing_in_map)"
[ -n "$stale_in_map" ]   && err "enforcement-map entr(y/ies) with no CHECK_LOADED anchor: $(echo $stale_in_map)"

# --- I6: heading form <-> anchor set ------------------------------------------
# NOTHING tied a check's HEADING to its CHECK_LOADED anchor, so the heading could
# drift from the catalog with CI green. Not hypothetical: v0.48.0 shipped
# `### Check 24.` while every other check is `### 24.`, with a correct
# `<!-- CHECK_LOADED: 24 -->` under it. I1-I5 all passed. But every anchor
# extractor — here, in reconcile/layer-drift.sh, in the consumer-shipped
# validate-layer-entries.sh, and in audit-machinery-efficacy.js — keys on
# `^### <n>.`, so check 24 went invisible to all of them at once. That included
# the one check that would have caught the number collision v0.48.0 itself created,
# and the efficacy auditor, which silently folded check 24's token cost into 23.
# A one-character heading deviation disabled four tools. This is the invariant that
# was missing.
#
# Two word-titled checks (Core-layer immutability, the gate-failure protocol) carry
# anchors but are prose-headed by design. They are NAMED, not pattern-matched, so a
# third one has to be added here deliberately rather than slipping in.
WORD_ANCHORS='core-layer-immutability|failure'

bad_form="$(grep -nE '^#{2,4}[[:space:]]+Check[[:space:]]+[0-9]' "$GV")"
[ -n "$bad_form" ] && err "check heading(s) written '### Check <n>.' — the catalog form is '### <n>.'. Every anchor extractor keys on the latter, so this form hides the check from all of them: $(echo $bad_form)"

head_ids="$(grep -oE '^### ([0-9]+[a-z]?|H[0-9]+)\.' "$GV" | sed -E 's/^### //; s/\.$//' | sort -u)"
anchor_ids="$(printf '%s\n' "$anchors" | grep -vE "^($WORD_ANCHORS)$" | sort -u)"
no_anchor="$(comm -23 <(printf '%s\n' "$head_ids") <(printf '%s\n' "$anchor_ids"))"
no_head="$(comm -13 <(printf '%s\n' "$head_ids") <(printf '%s\n' "$anchor_ids"))"
[ -n "$no_anchor" ] && err "check heading(s) with no CHECK_LOADED anchor: $(echo $no_anchor)"
[ -n "$no_head" ]   && err "CHECK_LOADED anchor(s) with no '### <id>.' heading: $(echo $no_head)"

# --- I3: GATE_MANIFEST (gate_type, check) pairs vs map gate_types -------------
# Per-id gate_types csv from the map.
gt_lookup="$(awk '
  /^checks:/ {inck=1; next}
  /^non_catalog_units:/ {inck=0}
  inck && /^  - id:/ {
    if (id != "") print id"\t"gt;
    id=$0; sub(/^  - id:[ ]*/,"",id); gsub(/"/,"",id); gt=""
  }
  inck && /^    gate_types:/ {
    gt=$0; sub(/^    gate_types:[ ]*\[/,"",gt); sub(/\][ ]*$/,"",gt); gsub(/ /,"",gt)
  }
  END { if (id != "") print id"\t"gt }
' "$MAP")"
# Leading newline so the first entry is reachable by the same `\n<id><TAB>` probe as the rest.
gt_nl="
$gt_lookup"

# Each manifest row: | <type> | <id, id, ...> |. Skip header + separator rows.
while IFS= read -r row; do
  case "$row" in
    *"Gate type"*|*"---"*) continue ;;
  esac
  # Field split and lookup done in the shell: the row is `| <type> | <ids> | ...` and
  # gt_lookup is `<id><TAB><csv>` lines, so awk/tr/grep/cut per row and per id bought
  # nothing but forks. Same fields, same comma split, same whitespace stripping.
  gtype="${row#*|}"; gtype="${gtype%%|*}"; gtype="${gtype// /}"
  ids="${row#*|}"; ids="${ids#*|}"; ids="${ids%%|*}"
  [ -z "$gtype" ] && continue
  # split ids on comma
  oldIFS="$IFS"; IFS=','
  for cid in $ids; do
    cid="${cid// /}"
    [ -z "$cid" ] && continue
    entry=""
    case "$gt_nl" in
      *"
$cid	"*) entry="${gt_nl#*"
$cid	"}"; entry="${entry%%
*}"; entry="$cid	$entry" ;;
    esac
    if [ -z "$entry" ]; then
      err "GATE_MANIFEST names check $cid ($gtype) but the map has no such entry"
    else
      csv="${entry#*	}"
      case ",$csv," in
        *",$gtype,"*) : ;;
        *) err "map entry $cid omits gate_type '$gtype' that GATE_MANIFEST requires (has: $csv)" ;;
      esac
    fi
  done
  IFS="$oldIFS"
done <<EOF
$(awk '/<!-- GATE_MANIFEST v1 -->/{f=1;next} /<!-- GATE_MANIFEST_END -->/{f=0} f && /^\|/{print}' "$GV")
EOF

# --- I7: check-manifest-bypass fixture vs the manifest it exists to test -------
# The fixture seeds "universal core + the PLANNING row" and then declares gate type
# `implementation`, so H1 must fail on the implementation row's absent anchors.
# Both halves of that sentence are a hand-maintained anchor list inside seed.sh, and
# the planning half had already rotted: the manifest gained check 24 and the fixture
# did not, so the seed no longer seeded what its own prose claimed. A fixture that
# has drifted from the manifest is not a self-test, it is a decoration. Assert both
# directions against the live manifest instead of trusting the copy.
SEED="$REPO_ROOT/core/fixtures/check-manifest-bypass/seed.sh"
if [ -f "$SEED" ]; then
  manifest_row() { # manifest_row <gate-type> -> ids, one per line
    awk -v want="$1" '
      /<!-- GATE_MANIFEST v1 -->/{f=1;next} /<!-- GATE_MANIFEST_END -->/{f=0}
      f && /^\|/ {
        gt=$0; sub(/^\|[ ]*/,"",gt); sub(/[ ]*\|.*$/,"",gt)
        if (gt != want) next
        n=split($0, c, "|"); ids=c[3]; gsub(/ /,"",ids)
        n=split(ids, a, ","); for (i=1;i<=n;i++) if (a[i] != "") print a[i]
      }' "$GV"
  }
  # Read once, then match in-shell: this is called once per check id and $SEED does not
  # change underneath the loop.
  _seed_body="$(<"$SEED")"
  seed_has() { in_body "<!-- CHECK_LOADED: $1 -->" "$_seed_body"; }

  # The universal half of that sentence was a hand-maintained copy too, and it had
  # rotted the same way every other copy of this set rotted: the seed carried the
  # 14 ids the old gate-validation.md PROSE listed and never gained 2a or 25. The
  # universal core is a manifest row as of v0.73.0, so derive it here like any other.
  # Each row is read ONCE: the ABSENT half below needs the universal and planning rows again,
  # and re-reading them cost four forks per run of a validator the suite runs well over a
  # hundred times per push.
  i7_universal="$(manifest_row universal)"
  i7_planning="$(manifest_row planning)"
  for cid in $i7_universal; do
    seed_has "$cid" || err "check-manifest-bypass/seed.sh seeds the UNIVERSAL core but omits check $cid, which the GATE_MANIFEST universal row requires — the fixture claims to seed 'universal core + the planning row' and does not, so H1's self-test runs against a slice no gate ever loads"
  done
  for cid in $i7_planning; do
    seed_has "$cid" || err "check-manifest-bypass/seed.sh seeds the PLANNING slice but omits check $cid, which the GATE_MANIFEST planning row requires — the fixture no longer seeds what it claims, and H1's self-test is testing a slice that does not exist"
  done
  # The ABSENT half is the implementation row MINUS what the seeded slice legitimately loads.
  # A check both rows name (17: the folded bug-fix arms run at implementation gates too) is in
  # the seed because the PLANNING row requires it, and the two loops above demand exactly
  # that — so testing the raw row made this arm and the planning arm demand opposite things
  # of one anchor. The vacuity it guards is an implementation-ONLY id leaking into the seed.
  i7_loaded=" "
  for cid in $i7_universal $i7_planning; do i7_loaded="$i7_loaded$cid "; done
  i7_only=0
  for cid in $(manifest_row implementation); do
    case "$i7_loaded" in *" $cid "*) continue ;; esac
    i7_only=$((i7_only + 1))
    seed_has "$cid" && err "check-manifest-bypass/seed.sh contains check $cid from the IMPLEMENTATION row — the fixture's whole purpose is that those anchors are ABSENT so H1 fails; including one makes the self-test vacuous"
  done
  [ "$i7_only" -gt 0 ] || err "I7: the IMPLEMENTATION row names no check outside the universal and planning rows, so check-manifest-bypass has no anchor it can omit and H1's self-test cannot fail."
fi

# --- I8: fixture packaging (core/fixtures == install loop == uninstall loop ==
# --- core_manifest's fixtures/ entries) ---------------------------------------
# The fixture dirs are shipped by a HARDCODED, enumerated loop in install.sh and
# removed by a second hardcoded loop in uninstall.sh. Nothing kept the three in sync,
# and they had already drifted: nine fixtures on disk, nine in install, FIVE in
# uninstall. A fixture missing from install never reaches a consumer at all — it is an
# adversarial self-test that silently does not exist, which is strictly worse than no
# fixture, because the catalog claims it is covered. Glob the truth and compare.
#
# INSTALL.SH NO LONGER HOLDS A LIST -- it derives the ship set from `core/fixtures/*/`
# minus `.dist-only`, which is the same derivation `shippable` is below. So the arms that
# used to join install.sh against disk are GONE rather than kept as tautologies: comparing
# a derivation to itself passes for a reason unrelated to anything being right, and a
# tautology reads exactly like a check that holds. What replaces them is I74(b), which
# asserts the derivation is still THERE and still excludes the marker. uninstall.sh keeps
# its list -- it runs on a consumer where core/fixtures/ does not exist, and it bounds a
# DESTRUCTIVE loop that must not glob the consumer's own tests/fixtures/ -- so it is the
# side this block now joins.
fixture_list() { # fixture_list <script> -> dir names, one per line
  awk '/^for fixture_dir in /{ sub(/^for fixture_dir in /,""); sub(/; do.*$/,""); print }' "$1" \
    | tr ' ' '\n' | grep -E '.' | sort -u
}
on_disk="$( { for _d in "$REPO_ROOT"/core/fixtures/*/; do _d="${_d%/}"; [ -d "$_d" ] || continue; printf '%s\n' "${_d##*/}"; done; } 2>/dev/null | sort -u)"
in_uninstall="$(fixture_list "$REPO_ROOT/scripts/uninstall.sh")"
if [ "$(grep -c . <<<"$in_uninstall" || true)" -lt 10 ]; then
  err "I8's uninstall.sh fixture extractor read fewer than ten names. It stopped matching, and an empty set agrees with every other set -- this fails closed rather than reporting an agreement it did not compute."
fi

# DIST-ONLY fixtures. A fixture is shipped so it can RUN on the consumer. One whose
# subject is not shipped cannot run there, and shipping it anyway plants a fixture that
# is permanently dormant on every consumer — the same "the catalog claims it is covered
# and it is not" failure this block exists to prevent, just pointed the other way. Such a
# fixture is NOT expected in install.sh's loop.
#
# The exemption is not self-certifying: a dist-only fixture must ALSO be absent from
# install.sh's loop (a stale exemption for a now-shipped fixture would silently excuse it
# from the sync check above).
# DERIVED, not listed. A fixture is dist-only iff it carries a `.dist-only` marker file.
# It was a hand-maintained string here, and three readers had to agree about it: install.sh
# (which omitted it, correctly), map_consumer() (which shipped every core/fixtures/* on every
# pull, and therefore shipped it anyway), and this check. They did not agree, and the
# reference consumer ended up with tests/fixtures/enforcement-map-sites/ and no subject script
# beside it. A list two writers must remember to update is the bug. The marker sits next to
# the fixture it exempts, and every reader derives the same answer from the same file.
DIST_ONLY="$(cd "$REPO_ROOT/core/fixtures" 2>/dev/null && for d in */; do
  [ -f "${d}.dist-only" ] && printf '%s\n' "${d%/}"
done | sort -u)"
# ONE comm join for "uninstall.sh names a marked fixture": a grep per fixture cost one fork per
# .dist-only fixture, so the fork total grew with every marker added. The stale-marker test stays a
# builtin `[ -d ]` in a loop with no fork inside it.
dist_only_findings() { # dist_only_findings <marked list> <uninstall list> <fixtures root> -> "named <f>" / "stale <f>" lines
  local _n _f
  _n="$(LC_ALL=C comm -12 <(LC_ALL=C sort -u <<<"$1") <(LC_ALL=C sort -u <<<"$2"))"
  while IFS= read -r _f; do [ -n "$_f" ] && echo "named $_f"; done <<<"$_n"
  while IFS= read -r _f; do
    [ -n "$_f" ] || continue
    [ -d "$3/$_f" ] || echo "stale $_f"
  done <<<"$1"
}
while IFS=' ' read -r do_kind f; do
  case "$do_kind" in
    named) err "fixture '$f' carries a .dist-only marker but uninstall.sh names it. install.sh never copies a marked fixture, so this is a removal loop reaching for a path no consumer was ever given." ;;
    stale) err "fixture '$f' carries a .dist-only marker but does not exist in core/fixtures/ — stale marker." ;;
  esac
done <<<"$(dist_only_findings "$DIST_ONLY" "$in_uninstall" "$REPO_ROOT/core/fixtures")"

shippable="$(comm -23 <(printf '%s\n' "$on_disk") <(printf '%s\n' "$DIST_ONLY"))"
miss_uninstall="$(comm -23 <(printf '%s\n' "$shippable") <(printf '%s\n' "$in_uninstall"))"
[ -n "$miss_uninstall" ] && err "fixture(s) install.sh ships that uninstall.sh never names, so an uninstall orphans them in the consumer's tests/fixtures/ forever: $(echo $miss_uninstall)"
ghost_uninstall="$(comm -13 <(printf '%s\n' "$on_disk") <(printf '%s\n' "$in_uninstall"))"
[ -n "$ghost_uninstall" ] && err "uninstall.sh names fixture(s) that do not exist in core/fixtures/: $(echo $ghost_uninstall). Its loop guards on \`[ -d ]\`, so a renamed or deleted fixture is a silent no-op rather than a failure."

# The manifest CLAIMS these fixtures for the core layer, and the claim must equal the
# set a consumer actually RECEIVES -- which is $shippable above, already computed and
# already bound to uninstall's loop. One derivation, four readers: a .dist-only marker moves
# all of them together, so the manifest's fixture entries cannot become a fifth hand-list.
# Both directions:
#
#   a shipped fixture with NO entry -> ai-dlc-core-guard.sh permits an in-place edit to
#     upstream test data, and Check 16 audits it as consumer-authored -- a marker in a
#     core fixture becomes a gate FAIL whose only remediation VACATES the fixture,
#     because those markers are the payload its own assertions read.
#   an entry with no shippable fixture -> the guard denies edits to a path no consumer
#     has, and a deny that protects nothing reads as protection.
#
# core-manifest.md alone is sufficient: I5 binds the second copy to it.
cm_fixtures="$(norm_core_manifest "$CORE_MANIFEST" | sed -n 's#^fixtures/\(.*\)/\*\*$#\1#p' | sort -u)"
miss_entry="$(comm -23 <(printf '%s\n' "$shippable") <(printf '%s\n' "$cm_fixtures"))"
[ -n "$miss_entry" ] && err "fixture(s) install.sh ships to every consumer with NO core_manifest entry, so the core guard permits an in-place edit to upstream test data and Check 16 audits it as consumer-authored: $(echo $miss_entry). Add 'fixtures/<name>/**' to core-manifest.md and 'core/fixtures/<name>/**' to core/skills/ai-dlc-update/fixture-manifest.md (never to reconcile/setup-sites.md)."
ghost_entry="$(comm -13 <(printf '%s\n' "$shippable") <(printf '%s\n' "$cm_fixtures"))"
[ -n "$ghost_entry" ] && err "core_manifest claims fixture(s) that are not shippable — dist-only, or absent from core/fixtures/: $(echo $ghost_entry). The guard would deny edits to a path no consumer has, and a deny that protects nothing reads as protection."

# --- I13: every shipped hook is REGISTERED. install.sh copies core/hooks/*.sh by GLOB, so a
# new hook always reaches the consumer's .claude/hooks/ — but it only ever RUNS if
# templates/settings.json.template names it in a matcher block (settings-merge.sh strips and
# re-appends by the ai-dlc-*.sh pattern on pull, so the template is the single registration
# site). Nothing asserted the two agree. A hook that is copied but never registered installs
# to every consumer, is present on disk, passes its own fixture, and silently never fires:
# a check that cannot fire, in the most literal form this repo has — the file is RIGHT THERE.
# The glob is what makes it invisible; the fixture is what makes it feel covered.
#
# A SOURCED LIBRARY IS NOT A HOOK, AND THE EXEMPTION IS DERIVED RATHER THAN LISTED.
# core/hooks/ holds one file that no event invokes — ai-dlc-context-provenance.sh, which the
# emitting hooks `.`-source as a sibling. Registering it would wire every consumer's settings to
# a command that reads no stdin and decides nothing. A hand-written skip list would have been the
# obvious fix and it is the wrong one: it exempts a file by NAME, so deleting the last `source`
# of a library leaves the exemption behind and the arm then permits a genuinely unregistered
# hook. The predicate is instead the OTHER side of the join — a file is a library exactly while
# some sibling sources it — so a library nothing sources is scored as an unregistered hook again,
# automatically, on the commit that orphans it.
#
# ONE PASS FOR THE WHOLE SET. Per-hook greps would cost a fork each and this validator's fork
# count is the suite's wall clock.
# KEYED ON `BASH_SOURCE` PLUS A SIBLING BASENAME, not on one spelling of the expansion. The
# first cut matched `${BASH_SOURCE[0]%/*}/<name>` literally; the call sites then moved to
# `$(dirname "${BASH_SOURCE[0]}")/<name>` -- because the `%/*` form leaves a BARE filename
# unchanged, so a hook invoked as `bash ai-dlc-pause.sh` silently lost its marker -- and this
# grep matched nothing, which reported the library as an unregistered hook. A grammar that can
# spell only the spelling in front of it fails on the next correct edit.
i13_sourced="$(grep -h 'BASH_SOURCE' "$REPO_ROOT"/core/hooks/*.sh 2>/dev/null \
                 | grep -oE '/[a-z0-9.-]+\.sh' | sed -E 's|^/||' | sort -u)"
if [ -r "$TEMPLATE" ]; then
  # A sourced name that names no file is a hook sourcing a sibling that does not exist. Under the
  # fail-open guard at every call site that is SILENT: the fallback no-op is defined and the hook
  # emits unmarked context forever.
  while IFS= read -r sb; do
    [ -n "$sb" ] || continue
    [ -f "$REPO_ROOT/core/hooks/$sb" ] \
      || err "a hook sources core/hooks/$sb as a sibling and no such file exists. Every call site guards the source and falls back to a no-op, so this does not fail anywhere — it silently disables whatever the library provided, in this repo and on every consumer."
  done <<<"$i13_sourced"
  for h in "$REPO_ROOT"/core/hooks/ai-dlc-*.sh; do
    [ -f "$h" ] || continue
    hb="$(basename "$h")"
    case "$i13_sourced" in
      "$hb"|"$hb"$'\n'*|*$'\n'"$hb"|*$'\n'"$hb"$'\n'*) continue ;;
    esac
    grep -q "$hb" "$TEMPLATE" \
      || err "hook '$hb' exists in core/hooks/ but is never named in templates/settings.json.template. install.sh copies it by glob, so it WILL land in every consumer's .claude/hooks/ and WILL never run — no matcher block invokes it. Register it in the template (settings-merge.sh upserts it on pull), or delete the hook."
  done
  # And the inverse: a template entry naming a hook that no longer exists wires a consumer's
  # settings.json to a missing command on the next pull.
  while IFS= read -r hb; do
    [ -f "$REPO_ROOT/core/hooks/$hb" ] \
      || err "templates/settings.json.template registers '$hb', which does not exist in core/hooks/. Every consumer's settings.json would get a hook command pointing at a missing file."
  done < <(grep -oE 'ai-dlc-[a-z0-9-]+\.sh' "$TEMPLATE" | sort -u)
fi

# --- I14: a registered hook must be COMMITTED EXECUTABLE. Registration (I13) proves a hook is
# WIRED; it does not prove it can RUN. settings.json invokes a hook as a bare path, so a hook
# committed 0644 installs byte-perfect and inert — the harness cannot exec it, nothing errors
# loudly, and every content-diffing verification in the reconcile still reports green.
#
# This is I13's own blind spot, and it had already bitten twice before anyone looked:
# ai-dlc-driver-signal.sh (a Stop hook) and the session driver were both committed 0644. Fresh
# installs hid it because install.sh chmods the whole glob after copying; only a PULLING consumer
# ever saw the real mode. Assert the source mode, so the fix in reconcile/apply.sh (which now
# derives the bit from git's tree) has a correct bit to derive FROM.
#
# ONE index read for the whole unit (BL-981): both loops below only COLLECT the paths, then a single
# `git ls-files -s -z -- <paths>` answers every mode, never one git start per hook. No paths, no call:
# `ls-files -s --` with no path lists the whole index. Each path's modes are matched on the WHOLE
# path field (never a substring: ai-dlc-gate.sh is a suffix of ai-dlc-advisor-gate.sh), every
# matching line kept in index order and newline-joined, so a conflicted path's stage modes read as
# the old per-path `| awk '{print $1}'` printed them. The errs then fire in collection order.
i14_nc=0 i14_rn=0 i14_tab=$'\t' i14_nl=$'\n'
for h in "$REPO_ROOT"/core/hooks/ai-dlc-*.sh; do
  [ -f "$h" ] || continue
  hb="$(basename "$h")"
  grep -q "$hb" "$TEMPLATE" 2>/dev/null || continue          # unregistered -> I13 already errs
  i14_kind[i14_nc]=h i14_rel[i14_nc]="core/hooks/$hb" i14_nc=$((i14_nc + 1))
done

# Same rule for anything else a consumer executes as a bare path. The session driver and the
# pre-push git hook are both invoked directly, never via `bash <path>`. (Fixtures are exempt by
# construction: core/git-hooks/pre-push runs them as `bash "$d/run.sh"`, so their mode is inert.)
for rel in session-driver/ai-dlc-session-driver.sh git-hooks/pre-push; do
  [ -e "$REPO_ROOT/core/$rel" ] || continue
  i14_kind[i14_nc]=b i14_rel[i14_nc]="core/$rel" i14_nc=$((i14_nc + 1))
done
if [ "$i14_nc" -gt 0 ]; then
  while IFS= read -r -d '' i14_rec; do
    i14_rm[i14_rn]="${i14_rec%% *}" i14_rp[i14_rn]="${i14_rec#*"$i14_tab"}" i14_rn=$((i14_rn + 1))
  done < <(git -C "$REPO_ROOT" ls-files -s -z -- "${i14_rel[@]}" 2>/dev/null)
fi
i14_k=0
while [ "$i14_k" -lt "$i14_nc" ]; do
  i14_p="${i14_rel[i14_k]}" m="" i14_j=0
  while [ "$i14_j" -lt "$i14_rn" ]; do
    if [ "${i14_rp[i14_j]}" = "$i14_p" ]; then m="${m:+$m$i14_nl}${i14_rm[i14_j]}"; fi
    i14_j=$((i14_j + 1))
  done
  i14_k=$((i14_k + 1))
  [ -n "$m" ] || continue                                     # untracked -> not shippable yet
  [ "$m" = "100755" ] && continue
  if [ "${i14_kind[i14_k - 1]}" = h ]; then
    err "hook '${i14_p#core/hooks/}' is registered in templates/settings.json.template but is COMMITTED $m, not 100755. settings.json invokes it as a bare path, so every consumer that PULLS it gets it non-executable and INERT — its enforcement silently absent while every content check reports green. Fix with: git update-index --chmod=+x $i14_p"
  else
    err "$i14_p is executed as a bare path by consumers but is COMMITTED $m, not 100755. A pulling consumer gets it non-executable. Fix with: git update-index --chmod=+x $i14_p"
  fi
done

# --- I15: ONE anchor grammar. layer-drift.sh REPORTS a heading-number collision and
# relabel-extension-checks.sh FIXES it. They are two programs reading one thing, so a
# grammar that drifts between them means the operator is told to relabel a collision with
# a tool that cannot see the heading. relabel shipped the narrower copy for ~20 versions:
# it required `[0-9]+` first, so core's real `### H1.` / `### H2.` yielded no anchor and an
# extension colliding on H1 was unrelabellable.
#
# The two are now byte-identical by assertion rather than by hope. A sourced helper would
# be the textbook fix, but it must then be installed and resolved in both fixture layouts —
# the v0.55.2 dead-path failure mode — for a single shared line. Assert equality instead.
#
# NOT joined to validate-enforcement-map's own head_ids (line 149): that one is deliberately
# narrower and its sibling at line 146 BANS the `Check ` prefix ANCHOR_RE tolerates. It
# polices core's catalog form; these two read arbitrary consumer layer files. Different job.
ag_drift="$(sed -n 's/^ANCHOR_RE=//p' "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/layer-drift.sh" | head -1)"
ag_relabel="$(sed -n 's/^ANCHOR_RE=//p' "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/relabel-extension-checks.sh" | head -1)"
if [ -z "$ag_drift" ] || [ -z "$ag_relabel" ]; then
  err "I15 cannot find an ANCHOR_RE definition in layer-drift.sh and/or relabel-extension-checks.sh. The check that binds the two anchor grammars just went vacuous — it must locate both or fail loudly, never pass by finding nothing."
elif [ "$ag_drift" != "$ag_relabel" ]; then
  err "the anchor grammar has forked: layer-drift.sh defines ANCHOR_RE=$ag_drift but relabel-extension-checks.sh defines ANCHOR_RE=$ag_relabel. layer-drift REPORTS collisions and relabel FIXES them; a narrower grammar in either means a reported collision no tool can resolve. Make them byte-identical."
fi

# --- I18: ONE bold-anchor rule. The SAME split as I15, one function down. layer-drift.sh
# classifies a pull; validate-layer-entries.sh lints at authoring time and runs in CI. Both
# must agree on what a bold `**7a-post. …**` anchor is versus a `**1. Narrative drift.** …`
# prose list item, because whichever the operator did not run is the one that is wrong.
#
# The narrower question — does the opening `**N.` alone make an anchor? — shipped as YES in
# both copies and read a consumer's three-item triage list as sections 1/2/3, colliding them
# with core's retro steps 1/2/3 forever, with a prescribed remedy ("label the heading") that
# cannot be applied to a sentence.
#
# Byte-identical by assertion, not by hope — same reasoning as I15: a sourced helper must then
# be installed and resolved in both fixture layouts (the v0.55.2 dead-path mode) for one shared
# function. The layer-catalog-collision fixture binds the two BEHAVIOURALLY on a real input;
# this binds them TEXTUALLY, and unlike the fixture it also runs when nobody seeds a consumer.
ba_fn() { awk '/^bold_anchors_of_file\(\) \{/,/^\}/' "$1" 2>/dev/null; }
ba_drift="$(ba_fn "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/layer-drift.sh")"
ba_lint="$(ba_fn "$REPO_ROOT/core/scripts/validate-layer-entries.sh")"
if [ -z "$ba_drift" ] || [ -z "$ba_lint" ]; then
  err "I18 cannot find a bold_anchors_of_file() definition in layer-drift.sh and/or validate-layer-entries.sh. The check that binds the two bold-anchor rules just went vacuous — it must locate both or fail loudly, never pass by finding nothing."
elif [ "$ba_drift" != "$ba_lint" ]; then
  err "the bold-anchor rule has forked between layer-drift.sh and validate-layer-entries.sh. One classifies the pull and the other lints authoring and gates CI; a rule that differs between them means the two disagree about what a section IS, and the operator believes whichever they happened to run. Make bold_anchors_of_file() byte-identical."
fi

# --- I36/I37/I38: the layer contract is joined to its enforcers, both ways -----
# THE STATE THESE MAKE UNREPRESENTABLE. Measured at v0.180.0: the consumer layer contract was
# 41 clauses across four files, of which SEVENTEEN had no enforcer — three saying so in their
# own prose. Both reporters returned 0 errors / 0 warnings on a tree carrying real violations.
# A contract nothing can fail is this repo's named defect class one level up from a check.
#
# The join is on a token the enforcer ALREADY emits (`E1`..`W4`, or a literal pull-time status),
# so nothing had to be sprinkled into a script to make it work and there is no second vocabulary
# to hand-sync. That is what lets I36 run in BOTH directions.
# PATH IS OVERRIDABLE so a fixture can mutate the CONTRACT without writing into the repo it is
# validating. It cannot be used to weaken the gate: I36's reverse direction requires every code
# the real enforcers emit to be claimed, so a stripped-down substitute fails louder than the
# original, not quieter. The enforcers and prose homes are always resolved against $REPO_ROOT.
lc_file="${AI_DLC_LAYER_CONTRACT:-$REPO_ROOT/core/skills/ai-dlc/layer-contract.yaml}"
if [ ! -f "$lc_file" ]; then
  err "I36 cannot find the layer contract at $lc_file. A scan over nothing reads exactly like agreement — the file is core_manifest machinery and must exist."
else
  # Parse the clause table. Three fields per clause; a clause missing any of them is I37's
  # subject, not a parse error to swallow.
  lc_ids="$(awk '/^  - id:/{print $3}' "$lc_file")"
  lc_n="$(printf '%s\n' "$lc_ids" | grep -c . )"
  if [ "$lc_n" -eq 0 ]; then
    err "I36 read ZERO clauses out of layer-contract.yaml. The contract cannot be empty and a zero here would make I36/I37/I38 all pass vacuously — the exact shape they exist to forbid."
  fi

  # --- I41: a clause id is unique. ------------------------------------------------------
  # HOW THIS SHIPPED. v0.187.0 added LC-O12 and v0.192.0 added a SECOND one, and the build
  # stayed green through both. Every existing invariant keys on something else: I36 joins on
  # `code:` (unique), I37 on the presence of three fields, I38 greps the prose home for the id
  # as a SUBSTRING — so two clauses sharing an id satisfy I38 on one line of prose. The id was
  # the one field nothing checked, which is why it was the one field that collided.
  #
  # It is not cosmetic. The id is the only handle a report, a CHANGELOG or an operator has for
  # naming which clause fired, and `overrides/README.md` had carried both under one label since
  # v0.192.0 — the reader-facing side of the contract had two different rules with one name. It
  # is also the key row 11's disposition register is specified to use, per (entry, clause, digest).
  #
  # The collision hid because the file is NOT in numeric order: LC-O12 sat ABOVE LC-O10 and
  # LC-O11, so an author appending after LC-O11 counted forward and landed on a taken number
  # without it ever appearing adjacent. Ordering is not the fix; a mechanism is.
  lc_dupes="$(printf '%s\n' "$lc_ids" | grep . | sort | uniq -d | tr '\n' ' ')"
  if [ -n "$lc_dupes" ]; then
    err "I41: layer-contract.yaml declares the same clause id more than once — ${lc_dupes% }. The id is the only name a report, a README or an operator has for a clause, so two clauses under one id make every citation of it ambiguous and let one clause satisfy I38 on the other's prose. Renumber the collision; the id space is append-only, so take the next free number rather than reordering the file."
  fi

  # --- I42: no clause is introduced at a contract_version the contract has not reached. --
  # `since:` dates a clause, and `validate-layer-entries.sh` subtracts it from each entry's
  # `conforms_to` receipt to name that entry's migration worklist. A clause whose `since` is
  # ABOVE `contract_version` can never appear on any worklist, because no entry may declare a
  # receipt above the version. It is a clause that cannot fire wearing a version number, which
  # is this repo's named defect class at contract grain.
  #
  # MEASURED WHEN THIS WAS ADDED: contract_version was 2 while THREE clauses declared `since: 3`
  # (both LC-O12s and LC-O13). v0.183.0 set the 2; v0.187.0 and v0.192.0 each wrote a 3 past it.
  # Nothing read either field, so nothing objected. That gap closed at contract_version 9, which
  # gave both fields their first reader — and closed it in the opposite semantics to the one this
  # comment used to state. `conforms_to` does NOT hold an entry to a subset of the clauses: every
  # clause fires whatever it declares, and what the receipt buys is scope. Do not restate that
  # rule here; `layer-contract.yaml`'s header owns it.
  #
  # A missing `since:` or an unparseable `contract_version` is an ERROR, not a skip: either one
  # would let this scan pass by finding nothing.
  lc_cv="$(awk '/^contract_version:/{print $2; exit}' "$lc_file")"
  case "$lc_cv" in
    ''|*[!0-9]*)
      err "I42 cannot read a numeric contract_version out of layer-contract.yaml (got '${lc_cv:-<none>}'). Every clause's since: is compared against it, so an unreadable value would retire this check silently rather than failing it." ;;
    *)
      lc_i42="$(awk -v cv="$lc_cv" '
        /^  - id:/    { if (id != "") check(); id=$3; since=""; next }
        /^    since:/ { since=$2; next }
        END           { if (id != "") check() }
        function check() {
          if (since == "")                      printf "%s has no since:; ", id
          else if (since ~ /[^0-9]/)            printf "%s since %s is not a number; ", id, since
          else if (since + 0 > cv + 0)          printf "%s since %s > contract_version %s; ", id, since, cv
        }
      ' "$lc_file")"
      if [ -n "$lc_i42" ]; then
        err "I42: layer-contract.yaml carries a clause the contract's own version has not reached — $lc_i42 No entry may declare a conforms_to receipt above contract_version, so a clause introduced above it can never reach any entry's migration worklist. Bump contract_version in the same release that introduces the clause."
      fi ;;
  esac

  # --- I37: no prose-only clause. A clause must name a level, an enforcer and a code. ---
  # This is the invariant that keeps the seventeen-unenforced state out. `enforcement: pending`
  # is not a permitted value anywhere, deliberately: a placeholder is the same
  # declaration-without-a-mechanism defect wearing a new file's clothes.
  lc_i37="$(awk '
    /^  - id:/          { if (id != "") check(); id=$3; lvl=""; enf=""; code=""; next }
    /^    level:/       { lvl=$2; next }
    /^    enforcer:/    { enf=$2; next }
    /^    code:/        { code=$2; next }
    END                 { if (id != "") check() }
    function check() {
      if (lvl == "")  printf "%s has no level:; ", id
      if (enf == "")  printf "%s has no enforcer:; ", id
      if (code == "") printf "%s has no code:; ", id
      if (lvl != "" && lvl != "ERROR" && lvl != "WARN" && lvl != "ADJUDICATED")
        printf "%s level %s is not ERROR, WARN or ADJUDICATED; ", id, lvl
    }
  ' "$lc_file")"
  if [ -n "$lc_i37" ]; then
    err "I37: layer-contract.yaml carries a clause with no mechanism — $lc_i37 Every clause states level + enforcer + code, or it is prose pretending to be a rule, which is the state this contract was created to end. Ship the clause WITH its enforcer, or leave it in the CHANGELOG backlog until you have one."
  fi

  # --- I36 forward: every clause names a code its declared enforcer actually emits. ---
  while IFS='|' read -r cid cenf ccode; do
    [ -n "$cid" ] || continue
    if [ ! -f "$REPO_ROOT/$cenf" ]; then
      err "I36 $cid: declared enforcer '$cenf' does not exist. A clause bound to a missing script is unenforced with a citation, which reads better than nothing and is worth less."
    else
    # LAST-FILE MEMO, not a sort. Grouping the clauses by enforcer would read each file once,
    # but it would also reorder the findings, and the order errors come out in is the only
    # thing a reader has to walk back to the clause. Clauses already arrive grouped in
    # practice, so this reads each enforcer once; when they interleave it degrades to one
    # `$(<file)` per clause, which is still cheaper than the grep it replaces and never worse.
    if [ "$cenf" != "$_i36_body_of" ]; then _i36_body_of="$cenf"; _i36_body="$(<"$REPO_ROOT/$cenf")"; fi
    if ! in_body "$ccode" "$_i36_body"; then
      err "I36 $cid: '$cenf' never emits the code '$ccode' this clause claims. The clause cannot fire, and a clause that cannot fire reads exactly like one that passed. Fix the code, or point the clause at the script that does emit it."
    fi
    fi
  done <<EOF
$(awk '
  /^  - id:/       { if (id != "") emit(); id=$3; enf=""; code="" ; next }
  /^    enforcer:/ { enf=$2; next }
  /^    code:/     { code=$2; next }
  END              { if (id != "") emit() }
  function emit() { if (enf != "" && code != "") printf "%s|%s|%s\n", id, enf, code }
' "$lc_file")
EOF

  # --- I36 reverse: every code an enforcer emits is claimed by exactly one clause. ---
  # THE DIRECTION THAT ACTUALLY CATCHES DRIFT. Forward-only, a new status could ship with no
  # clause and the contract would still build green — which is how a status reaches an operator
  # with no stated rule behind it, and how the seventeen-clause gap grew in the first place.
  #
  # The `*-OK` statuses are excluded by a DERIVED suffix rule, not a hand-list: an `-OK` row is
  # a clean state, not a finding, so it has no clause to state. A hand-list of exceptions here
  # would be the restated-enumeration defect I26 exists for.
  lc_claimed="$(awk '/^    code:/{print $2}' "$lc_file" | sort -u)"
  lc_declared_enf="$(awk '/^    enforcer:/{print $2}' "$lc_file" | sort -u)"
  for enf in $lc_declared_enf; do
    [ -f "$REPO_ROOT/$enf" ] || continue
    case "$enf" in
      # TWO DIGITS, and the second one is not cosmetic. `E[1-9]` cannot match `E10`:
      # the trailing `\b` needs a non-word character and the `0` is a word character,
      # so the code is skipped in silence. E1..E9 were ALL allocated by v0.195.0, so
      # the very next error code this file gained would have been invisible to the
      # reverse join — the clause claiming it would satisfy the FORWARD direction,
      # the build would stay green, and the one direction that actually catches an
      # unclaimed code would simply not cover it. Widening is a no-op on the tree that
      # shipped it (verified: identical extraction before and after), which is exactly
      # why it had to be done before the codes existed rather than after.
      *validate-layer-entries.sh) emitted="$(grep -oE '\b(E[1-9][0-9]?|W[1-9][0-9]?)\b' "$REPO_ROOT/$enf" | sort -u)" ;;
      *layer-drift.sh)            emitted="$(grep -oE '\b(HARD-[A-Z0-9-]+|OVERRIDE-[A-Z0-9-]+|EXTENSION-[A-Z0-9-]+)\b' "$REPO_ROOT/$enf" | sort -u | grep -v -- '-OK$')" ;;
      # TWO DIGITS from the first release that allocates one, not after the ninth —
      # the `E[1-9]` lesson one vocabulary over, applied before it can cost anything.
      *validate-gate-manifest.sh) emitted="$(grep -oE '\bGM[1-9][0-9]?\b' "$REPO_ROOT/$enf" | sort -u)" ;;
      *)                          emitted="" ;;
    esac
    if [ -z "$emitted" ]; then
      err "I36 reverse: found NO codes in declared enforcer '$enf'. Either the extraction pattern no longer matches that script's vocabulary or the script changed shape; a zero here silently retires this whole direction of the join."
    fi
    for code in $emitted; do
      if ! in_lines "$code" "$lc_claimed"; then
        err "I36 reverse: '$enf' emits '$code' but NO clause in layer-contract.yaml claims it. An operator can be handed that verdict with no stated rule behind it. Add the clause, or stop emitting the code."
      fi
    done
  done

  # --- I38 forward: every clause id appears in the prose home it declares. ---
  # ONLY the forward direction ships, and the reason is measured. (It was written when the
  # contract was at version 1 and said so; the number was never updated across two bumps, which
  # is a small instance of exactly what I42 now guards — do not restate a version in prose.) The
  # reverse direction — every normative sentence carries a clause id — has no sound predicate
  # yet: a keyword scan (MUST|NEVER|never|cannot|only) over the two layer READMEs matches 26
  # lines against 10 real clauses, and the structural form is worse, because the two files do
  # not share one: all 10 bold-led clause bullets are in extensions/README.md and
  # overrides/README.md has ZERO, stating its clauses as prose paragraphs and section headings.
  # A structural predicate would therefore be unable to fire on half its subject. Normalising
  # that prose is a separate change; until then the reverse direction would be a lint with an
  # unmeasured false-positive set, which is the one this repo forbids shipping.
  while IFS='|' read -r cid chome; do
    [ -n "$cid" ] || continue
    if [ ! -f "$REPO_ROOT/$chome" ]; then
      err "I38 $cid: declared prose_home '$chome' does not exist."
    else
    if [ "$chome" != "$_i38_body_of" ]; then _i38_body_of="$chome"; _i38_body="$(<"$REPO_ROOT/$chome")"; fi
    if ! in_body "$cid" "$_i38_body"; then
      err "I38 $cid: '$chome' never mentions '$cid'. The contract points a reader at prose that does not carry the clause, so the human-readable side and the enforced side have already diverged."
    fi
    fi
  done <<EOF
$(awk '
  /^  - id:/         { if (id != "") emit(); id=$3; home="" ; next }
  /^    prose_home:/ { home=$2; next }
  END                { if (id != "") emit() }
  function emit() { if (home != "") printf "%s|%s\n", id, home }
' "$lc_file")
EOF

  # --- I61: the prose home states the SAME SEVERITY the contract declares. ---
  #
  # I38 forward asks only that the home MENTIONS the id. That is satisfied by a bullet whose
  # every other word has gone stale, and three of them had — measured on the tree that shipped
  # this invariant, with the join below and a control of 39 bullets parsed:
  #
  #   LC-N5   contract ERROR        extensions/README.md said WARN
  #   LC-E4   contract ADJUDICATED  extensions/README.md said WARN
  #   LC-E14  contract ADJUDICATED  extensions/README.md said WARN
  #
  # None of the three is cosmetic. LC-N5 was promoted W5 -> E15 one release earlier and its
  # bullet BODY was rewritten in that same release to describe the total partition — the author
  # rewrote 24 lines of the bullet and left the severity word at its head untouched. So the
  # consumer-facing contract told an author the total naming partition was a non-blocking WARN
  # while their own pre-push was refusing on it. LC-E4 and LC-E14 understated ADJUDICATED, whose
  # whole point is that it BLOCKS `apply` until a verdict is recorded.
  #
  # This is the restatement-drift class the contract exists to end, arriving in the contract's
  # own reader-facing half: a mechanism restated in prose drifts TIGHTER or LOOSER, invisibly,
  # because nothing joins the restatement to the thing restated. The severity is the one field
  # where the drift changes what an author will do about it.
  #
  # THE VOCABULARY IS DERIVED, never hand-listed — it is the set of `level:` values the contract
  # itself uses, so adding a fourth level tomorrow needs no edit here. And the bullet grammar is
  # required to CARRY a severity: a clause bullet stating none would otherwise be an escape hatch
  # that empties this join one bullet at a time. Measured false-positive set: 0 of 39 bullets
  # across the two declared READMEs lack one.
  lc_homes="$(awk '/^    prose_home:/{print $2}' "$lc_file" | sort -u)"
  lc_levels="$(awk '/^  - id:/{id=$3} /^    level:/{ if (id != "") { print id, $2; id="" } }' "$lc_file")"
  lc_vocab="$(awk '{print $2}' <<<"$lc_levels" | sort -u)"
  lc_bullets_n=0
  if [ -z "$lc_vocab" ]; then
    err "I61 read ZERO level: values out of layer-contract.yaml, so the severity vocabulary it joins against is empty and every bullet below would fail or pass for the wrong reason."
  else
    for lc_home in $lc_homes; do
      [ -f "$REPO_ROOT/$lc_home" ] || continue
      while IFS= read -r lc_line; do
        [ -n "$lc_line" ] || continue
        lc_bullets_n=$((lc_bullets_n+1))
        lc_bid="$(sed -E 's/^- \*\*\[(LC-[A-Za-z0-9]+)\]\*\*.*/\1/' <<<"$lc_line")"
        lc_btok="$(sed -E 's/^- \*\*\[LC-[A-Za-z0-9]+\]\*\*[[:space:]]*//' <<<"$lc_line" | grep -oE '^[A-Z]+')"
        lc_bdecl="$(awk -v w="$lc_bid" '$1==w{print $2; exit}' <<<"$lc_levels")"
        if [ -z "$lc_bdecl" ]; then
          err "I61: '$lc_home' carries a clause bullet for '$lc_bid' that layer-contract.yaml does not declare. A reader is being handed a rule with no enforcer behind it — the exact state the contract was created to end, arriving from the prose side."
        elif [ -z "$lc_btok" ] || ! in_lines "$lc_btok" "$lc_vocab"; then
          err "I61: '$lc_home' states clause $lc_bid with no severity from the contract's own vocabulary [$(printf '%s' "$lc_vocab" | tr '\n' ' ')]. Every clause bullet leads with its severity; one that does not is a bullet this join cannot check, and an unchecked bullet is how the three live mismatches this invariant shipped for got there."
        elif [ "$lc_btok" != "$lc_bdecl" ]; then
          err "I61: '$lc_home' states clause $lc_bid as $lc_btok but layer-contract.yaml declares it $lc_bdecl. The enforced side and the reader-facing side disagree about whether this blocks, so an author reads a severity their own pre-push does not apply. The contract is the source of truth; fix the prose."
        fi
      done < <(grep -E '^- \*\*\[LC-[A-Za-z0-9]+\]\*\*' "$REPO_ROOT/$lc_home")
    done
    if [ "$lc_bullets_n" -eq 0 ]; then
      err "I61 found ZERO clause bullets across the $(printf '%s' "$lc_homes" | grep -c .) declared prose home(s). Either the bullet grammar moved or the homes did; a zero here retires the whole severity join in silence, which is indistinguishable from every bullet agreeing."
    fi
  fi

  # --- I63: the contract PINS the files it absorbed, and each one still is what it says. ---
  #
  # WHAT THIS CLOSES. The contract's own header names the four files it was created to absorb.
  # Nothing joined that claim to anything, so "the four prose homes are reduced to pointers" was
  # a sentence rather than a state, and a home could contribute zero clauses invisibly — which
  # two of the four did for nineteen releases. `prose_home:` alone cannot close it: it is written
  # per clause, so a file that stops carrying clauses simply stops appearing, and its silence is
  # identical to a file that was never in scope.
  #
  # THE ROLES ARE THE POINT. `home` means the file states clauses and is a declared prose_home.
  # `pointer` means it states none and only refers to clauses homed elsewhere — Rule 27's state,
  # and the charter's stated goal for all four. `none` means it carries no contract prose at all;
  # core-manifest.md is pinned that way on measurement, not on the charter's say-so, which listed
  # it as a scatter site: it names zero contract codes and carries zero clause bullets, so the
  # charter's four-site list was wrong about it and this records that rather than papering it.
  #
  # BOTH DIRECTIONS, or the pin rots the way every hand-maintained list in this repo has. Forward:
  # a pinned file must match its declared role. Reverse: a file that becomes a prose_home without
  # being pinned fails the build, so the list cannot silently fall behind the contract.
  lc_pins="$(awk '
    /^absorbed_from:/  { inblk=1; next }
    inblk && /^[a-z_]/ { inblk=0 }
    inblk && /^  - path:/ { p=$3; next }
    inblk && /^    role:/ { if (p != "") { printf "%s|%s\n", p, $2; p="" } }
  ' "$lc_file")"
  lc_pin_n="$(printf '%s' "$lc_pins" | grep -c . || true)"
  if [ "$lc_pin_n" -eq 0 ]; then
    err "I63 read ZERO entries out of layer-contract.yaml's absorbed_from: list. The contract states which files it absorbed and this is the only thing holding that claim to the tree; an empty read passes every arm below by having no subject, which reads exactly like a contract whose homes are all correct."
  else
    while IFS='|' read -r lc_pin_path lc_pin_role; do
      [ -n "$lc_pin_path" ] || continue
      if [ ! -f "$REPO_ROOT/$lc_pin_path" ]; then
        err "I63: absorbed_from pins '$lc_pin_path', which does not exist. A pin at a path the tree does not carry silently drops that file from every arm below."
        continue
      fi
      lc_pin_clauses="$(awk -v h="$lc_pin_path" '/^    prose_home:/ && $2==h' "$lc_file" | grep -c . || true)"
      # ONE PASS over the file rather than a grep per code: 43 codes x 5 pinned files is 215
      # invocations, and a per-code `grep -q` fed a shell variable is the construct I54 forbids.
      lc_pin_codes="$(awk '
        NR==FNR { code[$1]=1; next }
        { for (c in code) { if ($0 ~ ("(^|[^A-Za-z0-9_-])" c "([^A-Za-z0-9_-]|$)")) { seen[c]=1 } } }
        END { n=0; for (c in seen) { n++ }; print n }
      ' <(awk '/^    code:/{print $2}' "$lc_file" | sort -u) "$REPO_ROOT/$lc_pin_path")"
      case "$lc_pin_role" in
        home)
          [ "$lc_pin_clauses" -gt 0 ] || err "I63: '$lc_pin_path' is pinned role: home but is the declared prose_home of NO clause. A home contributing zero clauses is the invisible gap this pin exists to make loud — either it still states clauses and one of them should declare it, or its role is pointer or none." ;;
        pointer)
          # NOT ALSO "pointer homes no clause": for a file in this list that is the same
          # condition the reverse arm below tests, and shipping both would mean neither could
          # be mutated in isolation. Reverse covers it, and covers unlisted files too.
          [ "$lc_pin_codes" -gt 0 ] || err "I63: '$lc_pin_path' is pinned role: pointer but names NO contract code at all. It points at nothing, so the pin asserts a relationship the file does not have — pin it role: none, or restore the reference it lost." ;;
        none)
          [ "$lc_pin_codes" -eq 0 ] || err "I63: '$lc_pin_path' is pinned role: none but names $lc_pin_codes contract code(s). It has grown contract prose since it was pinned, and role: none is what keeps it outside I62's citation join — so every duty it now states is unbound and unmeasured." ;;
        *)
          err "I63: '$lc_pin_path' is pinned with role '${lc_pin_role:-<none>}', which is not one of home, pointer or none. An unrecognised role matches no arm below, so the file is pinned and checked by nothing." ;;
      esac
    done <<EOF
$lc_pins
EOF
    # REVERSE: every declared prose_home is pinned. Without this the list falls behind the
    # contract silently, which is the failure mode of every hand-maintained list this repo has
    # retired — and the forward arms above would all still pass.
    # The loop must run in this shell for err to count, so it is never a pipeline stage.
    lc_homes="$(awk '/^    prose_home:/{print $2}' "$lc_file" | sort -u)"
    while IFS= read -r lc_h; do
      [ -n "$lc_h" ] || continue
      if ! grep -qxF -- "$lc_h|home" <<<"$lc_pins"; then
        err "I63 reverse: '$lc_h' is a declared prose_home but is not pinned role: home in absorbed_from. The contract states which files it absorbed; a home outside that list is checked by no role arm and reduced to a pointer by nothing."
      fi
    done <<EOF
$lc_homes
EOF
  fi

  TMPDIR_I62="$(mktemp -d "${TMPDIR:-/tmp}/i62-XXXXXX")"

  # --- I62: prose that NAMES a contract code cites the clause that claims it. ---
  #
  # THE HALF I38 AND I61 BOTH LEAVE OPEN. I38 iterates CLAUSES and asks that each id appear
  # somewhere in its declared home — file grain, satisfied by one mention anywhere. I61 iterates
  # BULLETS THAT ALREADY CARRY AN ID and checks their severity. Neither can see the opposite
  # shape: prose that states a duty, names the code that enforces it, and carries no clause id
  # at all. That is the seventeen-unenforced state arriving from the prose side, and it was live
  # in ELEVEN places on the tree this shipped against — eight in declared homes, three in Rule 27.
  #
  # THE PREDICATE, AND WHY IT IS NOT THE ONE THE PLAN SPECIFIED. The specified reverse arm was
  # "every normative sentence carries a clause id", keyed on a MUST/NEVER keyword scan. Measured
  # at three grains — line, bullet, paragraph — its false-positive set never emptied: on
  # extensions/README.md, a file whose 27 clauses are 100% bound at bullet grain, six units still
  # read as unbound because they explain a mechanism rather than state a rule. The distinction is
  # semantic, so no grain reaches it. Worse, overrides/README.md — also 100% bound — names ZERO
  # codes, so a code-shaped predicate cannot even detect that it is bound. Keying on the CODE
  # instead of on a keyword is what makes the subject set decidable: a code is a token this
  # contract already joins on in both directions (I36), so "names a code" is machine-answerable
  # where "states a rule" is not.
  #
  # THE SCOPE IS DERIVED, NOT LISTED. For a declared `prose_home`, the subject is the codes that
  # file is the home FOR — a file must bind the duties it is the stated home of, while naming
  # another home's code is a cross-reference, not a restatement. That derivation is what drops
  # ai-dlc-update/SKILL.md from 21 candidate units to 2 without a single hand-written exclusion:
  # the other 19 narrate report rows whose clauses live elsewhere. For a file pinned `pointer`
  # (I63), the subject is EVERY code it names, because a pointer's whole job is to point at the
  # clause and it homes none of its own.
  lc_units_flagged() {
    # $1 file to scan   $2 file of "CODE LC-ID" pairs in scope   $3 label used in the report
    awk -v home="$3" '
      NR==FNR { want[$1]=$2; next }
      function flush(   c, miss) {
        if (buf == "") { return }
        miss = ""
        for (c in want) {
          if (buf ~ ("(^|[^A-Za-z0-9_-])" c "([^A-Za-z0-9_-]|$)") &&
              buf !~ ("(^|[^A-Za-z0-9_-])" want[c] "([^A-Za-z0-9_-]|$)")) {
            miss = miss " " c " [" want[c] "]"
          }
        }
        if (miss != "") { printf "%s:%d names%s\n", home, start, miss }
        buf = ""
      }
      {
        if ($0 ~ /^```/) { fence = !fence }
        # Interval expressions are not portable to every awk this repo runs on, so the
        # list-item indents are spelled out rather than written as a {0,3} bound.
        isitem = (!fence && ($0 ~ /^([-*]|[0-9]+\.)[ \t]/ || $0 ~ /^ ([-*]|[0-9]+\.)[ \t]/ || \
                             $0 ~ /^  ([-*]|[0-9]+\.)[ \t]/ || $0 ~ /^   ([-*]|[0-9]+\.)[ \t]/))
        if ((!fence && $0 ~ /^[ \t]*$/) || isitem) { flush(); start = FNR }
        buf = buf "\n" $0
      }
      END { flush() }
    ' "$2" "$1"
  }

  lc_pairs_all="$TMPDIR_I62/all.pairs"
  # `prose_home:` precedes `code:` inside a clause, so the triple is completed at the code line,
  # not at the home line. Emitting on the wrong one reads zero triples and passes every file for
  # want of a vocabulary — which is what the first cut of this did.
  awk '
    /^  - id:/         { id=$3; home=""; next }
    /^    prose_home:/ { home=$2; next }
    /^    code:/       { if (id != "" && home != "") { print $2, id, home }; id=""; home=""; next }
  ' "$lc_file" > "$lc_pairs_all"
  if [ ! -s "$lc_pairs_all" ]; then
    err "I62 read ZERO (code, clause, prose_home) triples out of layer-contract.yaml, so every file below would be scanned against an empty vocabulary and report clean for the reason a conforming tree does."
  else
    while IFS='|' read -r lc_pin_path lc_pin_role; do
      [ -n "$lc_pin_path" ] || continue
      [ -f "$REPO_ROOT/$lc_pin_path" ] || continue
      case "$lc_pin_role" in
        home)    awk -v h="$lc_pin_path" '$3==h {print $1, $2}' "$lc_pairs_all" > "$TMPDIR_I62/scope" ;;
        pointer) awk '{print $1, $2}' "$lc_pairs_all" > "$TMPDIR_I62/scope" ;;
        *)       : > "$TMPDIR_I62/scope" ;;
      esac
      [ -s "$TMPDIR_I62/scope" ] || continue
      while IFS= read -r lc_hit; do
        [ -n "$lc_hit" ] || continue
        err "I62: $lc_hit but cites no clause id. The prose states a duty and names the code that enforces it while the clause that owns it goes unnamed, so the reader-facing side and the enforced side are joined by nothing — which is how three severities drifted apart one field over before I61 caught them. Cite the clause id in the same bullet or paragraph."
      done <<EOF
$(lc_units_flagged "$REPO_ROOT/$lc_pin_path" "$TMPDIR_I62/scope" "$lc_pin_path")
EOF
    done <<EOF
$lc_pins
EOF
  fi
  rm -rf "$TMPDIR_I62"

  # --- I64: every clause's code reaches an ATTRIBUTABLE EMISSION SITE in its enforcer. ---
  #
  # THE HOLE THIS CLOSES, AND IT SAT UNDER THE CONTRACT'S CENTRAL CLAIM. layer-contract.yaml's
  # header states "THE BINDING IS ON A TOKEN THE ENFORCER ALREADY EMITS". I36 forward tests that
  # with `grep -qF` over the WHOLE enforcer file — comments included. Measured on the tree this
  # shipped against: of the 22 codes clauses bind to validate-layer-entries.sh, EIGHTEEN occurred
  # nowhere in it but comments, and two of the remaining four occurred only inside a NEIGHBOURING
  # code's message prose. Both GM codes were comment-only too. So twenty of forty-three clauses
  # satisfied the contract's central join on text that no run can ever print.
  #
  # It is not a cosmetic gap. A finding that does not name its code cannot be joined back to the
  # rule it came from by the operator reading it, by a gate log, or by the per-code census the
  # enforcer now emits — and a clause whose code no code path emits is a clause that CANNOT FIRE
  # while reading, to I36, exactly like one that passed. That is this repo's named defect class
  # sitting inside the mechanism built to end it.
  #
  # THE PREDICATE IS PER-ENFORCER, deliberately, and mirrors I36 reverse's `case` rather than
  # inventing a second shape. "Non-comment line" was measured and REJECTED as the uniform
  # predicate: E6 appears on two non-comment lines of validate-layer-entries.sh, both inside
  # E15's message text explaining why E6 is silent, so a line-grain predicate scores E6 bound on
  # a cross-reference. For the emitter-based script the site is the CODE ARGUMENT itself, which
  # cannot be satisfied by prose about another clause. The two classifier scripts print their
  # codes as row tokens, so non-comment is exact there.
  #
  # FORWARD ONLY, and that is a decision taken against a measurement rather than an oversight.
  # A reverse arm here — every attributably-emitted code is claimed — would be strictly stronger
  # than I36 reverse, which harvests the whole file and so cannot see a typo'd code at a CALL
  # SITE whenever the correct token also sits in a nearby comment. It is not shipped because
  # that unique subject cannot be constructed by mutating the contract, which is the only thing
  # this invariant's fixture can mutate: every contract-side mutation that orphans a code trips
  # I36 reverse on the same finding. An arm whose own unique case cannot be demonstrated red is
  # an arm that reads exactly like one that passed, so it stays out until it has a fixture that
  # can mutate an ENFORCER. Recorded rather than silently omitted.
  lc_i64_sites() { # lc_i64_sites <enforcer-relpath> -> one emitted code per line
    case "$1" in
      *validate-layer-entries.sh)
        grep -oE '\b(err|warn)[[:space:]]+(E[1-9][0-9]?|W[1-9][0-9]?)\b' "$REPO_ROOT/$1" \
          | awk '{print $2}' | sort -u ;;
      *layer-drift.sh)
        grep -vE '^[[:space:]]*#' "$REPO_ROOT/$1" \
          | grep -oE '\b(HARD-[A-Z0-9-]+|OVERRIDE-[A-Z0-9-]+|EXTENSION-[A-Z0-9-]+)\b' \
          | sort -u | grep -v -- '-OK$' ;;
      *validate-gate-manifest.sh)
        grep -vE '^[[:space:]]*#' "$REPO_ROOT/$1" | grep -oE '\bGM[1-9][0-9]?\b' | sort -u ;;
      *) : ;;
    esac
  }

  # Forward: a clause's code is emitted somewhere its enforcer can attribute it.
  _i64_sites_of=""; _i64_sites=""
  while IFS='|' read -r cid cenf ccode; do
    [ -n "$cid" ] || continue
    [ -f "$REPO_ROOT/$cenf" ] || continue          # I36 forward already errs on a missing enforcer
    # LAST-FILE MEMO, assigned here and not inside the `$( )`, where an assignment is lost.
    # The sites are a property of the enforcer, so every clause bound to it reuses one read.
    if [ "$cenf" != "$_i64_sites_of" ]; then _i64_sites_of="$cenf"; _i64_sites="$(lc_i64_sites "$cenf")"; fi
    lc_i64_emitted="$_i64_sites"
    if [ -z "$lc_i64_emitted" ]; then
      err "I64: found NO attributable emission sites in declared enforcer '$cenf'. Either that script changed shape or the extraction above no longer matches its vocabulary; a zero here silently retires this invariant for every clause bound to it, which is the state it exists to report."
      continue
    fi
    in_lines "$ccode" "$lc_i64_emitted" \
      || err "I64 $cid: '$cenf' never emits '$ccode' at a site a run can attribute — the token appears only in prose there, if at all. I36 forward passes on that, because it greps the whole file including comments. A finding that cannot name its clause cannot be joined back to this contract by the operator who receives it, and a code no code path prints is a clause that cannot fire while reading exactly like one that passed. Pass the code to err/warn at the site that reports it, or print it in the row."
  done <<EOF
$(awk '
  /^  - id:/       { if (id != "") emit(); id=$3; enf=""; code="" ; next }
  /^    enforcer:/ { enf=$2; next }
  /^    code:/     { code=$2; next }
  END              { if (id != "") emit() }
  function emit() { if (enf != "" && code != "") printf "%s|%s|%s\n", id, enf, code }
' "$lc_file")
EOF

  # --- I65: every clause names the FIXTURE that proves it, and that fixture can prove it. ---
  #
  # WHAT THIS ADDS TO I64, AND WHY ONE DOES NOT IMPLY THE OTHER. I64 asks that the clause's
  # code reach a site its enforcer can attribute — that the mechanism can SPEAK. It says
  # nothing about whether anything ever makes it speak. A clause can pass I36, I37 and I64
  # with an enforcer arm no fixture has ever driven, which is this repo's named class one
  # level up: an unexercised arm reads exactly like an exercised one that passed.
  #
  # THE JOIN VERIFIES A DECLARED PAIR AND MUST NEVER DERIVE ONE. Measured before this was
  # built: a derived join ("which fixture names this code") has a non-empty false-positive
  # set at every grain tried. At word grain `E4` matches `LC-E4`. At token grain `W2` and
  # `W3` match core/fixtures/release-version-triple/, where they are SHELL VARIABLE NAMES
  # (`W2="$WORK/cumulative"`, `W3="$WORK/branchbase"`) — and that particular false positive
  # is not merely noise: it scored LC-R1 as covered when W3 is exercised by no fixture at
  # all, so the reason to reject the derived join was also hiding a real gap.
  #
  # SO THE PREDICATE HAS THREE PARTS, and each was added because the two before it passed
  # something that could not be proof:
  #
  #   (1) the declared directory exists under core/fixtures/ AND carries a run.sh. A
  #       directory with no driver is skipped by the pre-push loop in silence — that is
  #       I20's finding, and a clause citing such a directory cites a fixture that never runs.
  #   (2) it names the clause's OWN declared enforcer. Without this, `enforcement-map-derivations`
  #       satisfies LC-E8 and LC-N2, because validate-enforcement-map.sh has its own W1 and W2
  #       and the two vocabularies collide on the token. A fixture that never drives the script
  #       the clause binds cannot be evidence about that clause whatever it names.
  #   (3) it names the code on a line that is neither a COMMENT nor a contract `code:`
  #       declaration. The comment half is I64's hole arriving one file over — a fixture whose
  #       only mention of a code is a header sentence saying which checks it covers proves
  #       nothing, and six fixtures were in exactly that state. The `code:` half is the other
  #       direction: fixtures that SEED a contract copy (layer-adjudication-tier,
  #       layer-contract-conformance) name every code they seed, and a mutation harness that
  #       rewrites `code: W2` into `code: W4` would otherwise satisfy this join for both.
  #
  # `fixture: none` IS DATA, NOT AN EXEMPTION, and this is the field's whole point. The
  # charter asked for a row per clause carrying its proof; a clause with no fixture is then a
  # counted gap that the build reports, rather than an absence nobody can see. Measured when
  # this shipped: 29 clauses declare a fixture, 14 declare none. The reverse arm is what stops
  # `none` decaying into the exemption it looks like — a clause may not declare `none` while a
  # fixture exists that would satisfy (1)-(3), so writing a fixture and forgetting the clause
  # fails the build instead of leaving the gap on the books forever.
  # READ EACH CORPUS ONCE. THE FIRST CUT OF THIS INVARIANT FORKED ~5,000 GREPS AND NEARLY
  # DOUBLED THE VALIDATOR — 5.59s to 10.36s, at 6.21s SYSTEM against 3.73s USER. That ratio is
  # the diagnosis, not the total: it is process creation, not work, and it is the exact shape
  # v0.205.0 removed from six other invariants here. The naive form asked its three questions
  # per (clause, fixture-dir) pair, and the `none` reverse arm alone is 14 clauses x 92
  # directories x 4 forks.
  #
  # So the corpus is indexed ONCE, into a set of (dir, enforcer, code) triples that satisfy the
  # whole predicate, and every arm below is a lookup in that one file. One grep over
  # core/fixtures/ for the code vocabulary, one per enforcer basename, and a fork-free glob for
  # run.sh. Measured after: the validator is back under the pre-I65 figure.
  lc_i65_index() { # lc_i65_index <fixtures-root> <out-triples-file>
    local root="$1" out="$2" d b
    : > "$out"
    [ -d "$root" ] || return 0

    # (a) drivable directories — a glob, no forks.
    : > "$TMPDIR_I65/drv"
    for d in "$root"/*/; do
      [ -f "${d}run.sh" ] || continue
      _db="${d%/}"; printf '%s\n' "${_db##*/}" >> "$TMPDIR_I65/drv"
    done
    [ -s "$TMPDIR_I65/drv" ] || return 0

    # (b) which directories name each enforcer basename. The basenames join the code
    # vocabulary in ONE fixed-string sweep of the corpus, so (b) and (c) read it once; the
    # enforcer join keeps comment lines, as the per-basename listing it replaces did.
    cat "$TMPDIR_I65/codes" "$TMPDIR_I65/enfnames" > "$TMPDIR_I65/pats"
    grep -rnF -f "$TMPDIR_I65/pats" "$root" \
      > "$TMPDIR_I65/craw" 2>/dev/null || true
    awk -v r="$root/" '
      NR==FNR { enames[++ne]=$0; next }
      {
        path=$0; text=$0
        sub("^[^:]*:[0-9]*:", "", text)
        sub("^" r, "", path); sub("/.*", "", path)
        for (i=1; i<=ne; i++) if (index(text, enames[i])) print path "\t" enames[i]
      }' "$TMPDIR_I65/enfnames" "$TMPDIR_I65/craw" | sort -u > "$TMPDIR_I65/enf"

    # (c) which directories name each code AT AN ATTRIBUTABLE SITE — ONE grep for the whole
    # vocabulary, then the comment and `code:` exclusions applied in awk over only the lines
    # that matched. grep -n keeps the filename so the directory is recoverable.
    #
    # THE PREFILTER IS FIXED-STRING AND DELIBERATELY OVER-MATCHES. An ERE alternation of the
    # whole code vocabulary wrapped in two boundary groups is the single most expensive
    # operation in this invariant's unit -- MEASURED on core/fixtures at 53 codes: 2.23-2.26s
    # for the bounded ERE against 0.79-0.83s for `grep -F -f`, three reps each, which is ~50%
    # of the entire layer-contract unit's wall clock.
    #
    # IT IS SAFE BECAUSE THIS GREP IS NOT THE PREDICATE. The awk below re-applies the exact
    # boundary test per line -- the `(^|[^A-Za-z0-9_-])` / `([^A-Za-z0-9_-]|$)` pair is spelled
    # there and is what decides a hit -- so this line's only job is to narrow the corpus the
    # awk reads. A prefilter may therefore return a SUPERSET; it must never return a subset.
    # VERIFIED IN THAT DIRECTION rather than assumed: 863 bounded-ERE lines against 1138
    # fixed-string lines, with `comm -23` scoring ZERO lines present under the ERE and absent
    # under `-F`, and 275 in the safe direction the awk then discards. A bare `cmp` says only
    # that the two differ, which is the reading that would have rejected this change.
    awk -v r="$root/" -F: '
      NR==FNR { codes[++nc]=$0; next }
      {
        path=$1; text=$0
        sub("^[^:]*:[0-9]*:", "", text)
        if (text ~ /^[[:space:]]*#/) next          # a comment is prose about the proof
        sub("^" r, "", path); sub("/.*", "", path)
        for (i=1; i<=nc; i++) {
          c=codes[i]
          if (text ~ ("code:[[:space:]]*" c "([^A-Za-z0-9_-]|$)")) continue   # a seeded contract row
          if (text ~ ("(^|[^A-Za-z0-9_-])" c "([^A-Za-z0-9_-]|$)")) print path "\t" c
        }
      }' "$TMPDIR_I65/codes" "$TMPDIR_I65/craw" | sort -u > "$TMPDIR_I65/code"

    # (d) the join: a triple survives only if the directory is drivable, names the enforcer and
    # names the code. Three sorted sets, one awk, no per-pair forks.
    awk -F'\t' '
      FILENAME==d  { drv[$0]=1; next }
      FILENAME==e  { enf[$1 SUBSEP $2]=1; ed[$1]=ed[$1] " " $2; next }
      { if (!($1 in drv)) next
        n=split(ed[$1], es, " ")
        for (i=1; i<=n; i++) if (es[i] != "") print $1 "|" es[i] "|" $2 }
    ' d="$TMPDIR_I65/drv" e="$TMPDIR_I65/enf" \
      "$TMPDIR_I65/drv" "$TMPDIR_I65/enf" "$TMPDIR_I65/code" | sort -u > "$out"
  }

  TMPDIR_I65="$(mktemp -d "${TMPDIR:-/tmp}/i65-XXXXXX")"

  lc_i65_pairs="$TMPDIR_I65/pairs"
  awk '
    /^  - id:/       { if (id != "") emit(); id=$3; enf=""; code=""; fx="" ; next }
    /^    enforcer:/ { enf=$2; next }
    /^    code:/     { code=$2; next }
    /^    fixture:/  { fx=$2; next }
    END              { if (id != "") emit() }
    function emit() { if (enf != "" && code != "") printf "%s|%s|%s|%s\n", id, enf, code, fx }
  ' "$lc_file" > "$lc_i65_pairs"

  if [ ! -s "$lc_i65_pairs" ]; then
    err "I65 read ZERO (clause, enforcer, code, fixture) rows out of layer-contract.yaml. Every arm below iterates that set, so an empty read passes the whole invariant by having no subject — which reads exactly like a contract whose every clause is proven."
  fi

  # The vocabularies the index is built over, derived from the contract rather than listed.
  awk -F'|' '{print $3}' "$lc_i65_pairs" | sort -u > "$TMPDIR_I65/codes"
  awk -F'|' '{n=split($2,p,"/"); print p[n]}' "$lc_i65_pairs" | sort -u > "$TMPDIR_I65/enfnames"
  LC_I65_ALT="$(awk 'NR>1{printf "|"} {printf "%s", $0}' "$TMPDIR_I65/codes")"

  # THE REAL INDEX, built once. Every arm below is a lookup in this file.
  lc_i65_index "$REPO_ROOT/core/fixtures" "$TMPDIR_I65/triples"
  if [ ! -s "$TMPDIR_I65/triples" ]; then
    err "I65 indexed core/fixtures/ and found ZERO (directory, enforcer, code) triples. An empty result here means the fixture corpus moved out from under the indexer, or the indexer stopped reading it — and an empty index makes every declared fixture fail and every 'none' pass, which is loud in one direction and silent in the other."
  fi
  # HELD IN MEMORY, and read HERE rather than earlier: `lc_i65_index` above rewrites both of
  # these files. Two reads replace two greps per clause.
  _i65_enf="$(<"$TMPDIR_I65/enf")"
  _i65_triples="$(<"$TMPDIR_I65/triples")"
  while IFS='|' read -r fid fenf fcode ffx; do
    [ -n "$fid" ] || continue
    if [ -z "$ffx" ]; then
      err "I65 $fid: no 'fixture:' declared. Every clause names the fixture that proves its code fires, or the literal 'none' to record that nothing does. An undeclared field is neither, and it is the only one of the three states this invariant cannot report."
      continue
    fi
    fenf_base="${fenf##*/}"
    if [ "$ffx" = none ]; then
      # REVERSE: 'none' may not be written over a fixture that would satisfy the join. One
      # awk over the index, not a walk of 92 directories per clause.
      lc_i65_witness="$(awk -F'|' -v e="$fenf_base" -v c="$fcode" '$2==e && $3==c {print $1; exit}' "$TMPDIR_I65/triples")"
      [ -z "$lc_i65_witness" ] \
        || err "I65 $fid: declares 'fixture: none' but core/fixtures/$lc_i65_witness/ drives '$fenf_base' and names '$fcode' at an attributable site — so the proof exists and the clause says it does not. 'none' is a counted gap, not a default; a fixture written without updating the clause it proves leaves the gap on the books forever."
      continue
    fi
    case "$ffx" in
      */*|.*) err "I65 $fid: fixture '$ffx' is not a bare directory name under core/fixtures/. The value is joined to that one root so a clause cannot cite a proof living outside the suite the pre-push drives."; continue ;;
    esac
    fdir="$REPO_ROOT/core/fixtures/$ffx"
    if [ ! -d "$fdir" ]; then
      err "I65 $fid: declares fixture '$ffx', which is not a directory under core/fixtures/. A clause citing a fixture that does not exist states a proof nothing can run."
      continue
    fi
    if [ ! -f "$fdir/run.sh" ]; then
      err "I65 $fid: fixture '$ffx' has no run.sh. The pre-push loop skips a driverless directory in silence (I20's finding), so this clause cites a proof that never executes and reads exactly like one that passes every push."
      continue
    fi
    if ! in_lines "$ffx	$fenf_base" "$_i65_enf"; then
      err "I65 $fid: fixture '$ffx' never names '$fenf_base', the enforcer this clause declares. A fixture that does not drive the script the clause binds cannot be evidence about that clause — the two W1/W2 vocabularies in this repo collide on the token, so naming the code alone is satisfied by a fixture for a different enforcer entirely."
      continue
    fi
    in_lines "$ffx|$fenf_base|$fcode" "$_i65_triples" \
      || err "I65 $fid: fixture '$ffx' drives '$fenf_base' but names '$fcode' nowhere a run can attribute — only in comments, or only on a seeded contract 'code:' line. A fixture header sentence listing the checks it covers is prose about the proof, not the proof; when this shipped, six fixtures were in exactly that state for codes they do exercise. Name the code in the assertion that proves it, so the fixture's own output says which clause it closed."
  done < "$lc_i65_pairs"
  rm -rf "$TMPDIR_I65"

  # --- I58: the ADJUDICATED level is one token across the contract and the enforcer that acts
  # on it, PROVEN BY RUNNING THE ENFORCER rather than by grepping it. ---
  # vocabulary: ADJUDICATED clause codes
  # vocabulary-invariant: I58
  # vocabulary-owner: core/skills/ai-dlc/layer-contract.yaml
  # vocabulary-extract: adjudicated-codes
  # vocabulary-readers: core/skills/ai-dlc-update/reconcile/layer-drift.sh
  #
  # `level:` was declared for six contract versions with NO behavioural reader anywhere in the
  # tree: I37 checked it was present and nothing checked what it did. v0.213.0 gave it one —
  # `reconcile/layer-drift.sh` derives its adjudicable code set from this file — and that is
  # exactly the shape that goes inert without a sound. Rename the token on either side, break
  # the reader's awk, point it at the wrong path, and every ADJUDICATED clause quietly degrades
  # to a WARN with extra prose: the classifier still runs, still emits every row it emitted
  # before, and the blocking half simply never appears. Nothing else in the build would notice,
  # because there is no row whose ABSENCE any other check asserts.
  #
  # So this joins the two sides by running the reader's own `--adjudicated-codes` mode against
  # the same ref the declaration is read from. A restated extraction here would agree with
  # itself while the shipped one had stopped resolving — the defect it exists to catch.
  #
  # BOTH REFS ARE HEAD, deliberately. Reading the declaration from the worktree and the reader's
  # answer from a ref makes every uncommitted contract edit a false positive, which is the shape
  # an operator turns off. The join is about grammar agreement, not about staged content, and
  # pre-push runs it against the commits actually being pushed.
  lc_rel="core/skills/ai-dlc/layer-contract.yaml"
  lc_drift="core/skills/ai-dlc-update/reconcile/layer-drift.sh"
  if [ "$lc_file" = "$REPO_ROOT/$lc_rel" ] && git -C "$REPO_ROOT" cat-file -e "HEAD:$lc_rel" 2>/dev/null; then
    # HEAD's contract is read ONCE into the probe dir and every reader below takes that copy: the
    # declaration's awk, the negative probe's sed mutation, and the cmp proving the mutation hit.
    # All three asked git for the same blob at the same ref, so one read is the same bytes.
    lc_probe_tmp="$(mktemp -d)"
    git -C "$REPO_ROOT" show "HEAD:$lc_rel" > "$lc_probe_tmp/head.yaml"
    lc_adj_declared="$(awk '
      /^  - id:/    { lvl=""; next }
      /^    level:/ { lvl=$2; next }
      /^    code:/  { if (lvl == "ADJUDICATED") print $2; next }
    ' "$lc_probe_tmp/head.yaml" | sort)"
    lc_adj_read="$(bash "$REPO_ROOT/$lc_drift" --adjudicated-codes "$REPO_ROOT" HEAD 2>/dev/null | sort)"

    if [ "$lc_adj_declared" != "$lc_adj_read" ]; then
      err "I58: layer-contract.yaml declares $(printf '%s' "$lc_adj_declared" | grep -c .) clause code(s) at level ADJUDICATED [$(printf '%s' "$lc_adj_declared" | tr '\n' ' ')] but layer-drift.sh's own --adjudicated-codes reader answers with [$(printf '%s' "$lc_adj_read" | tr '\n' ' ')]. The level is declared and not acted on, so every clause at it degrades to a WARN with extra prose and no blocking row ever appears."
    elif [ -z "$lc_adj_declared" ]; then
      echo "  note: I58 — 0 clauses at level ADJUDICATED, so the reader has no subject. This is an affirmative zero, not a pass: the negative probe below still runs." >&2
    fi

    # THE NEGATIVE PROBE. Everything above is satisfied by a reader that returns the right set
    # for the wrong reason — including one that hard-codes it. Mutate the LEVEL TOKEN in a copy
    # of the contract, publish that copy as a throwaway commit (a dangling object; nothing is
    # written to any ref), and re-ask. A reader keying on the token answers empty. A reader that
    # answers the same thing is not reading the level at all.
    sed 's/^\(    level:\) ADJUDICATED$/\1 ADJUDICATEDX/' "$lc_probe_tmp/head.yaml" > "$lc_probe_tmp/c.yaml"
    if cmp -s "$lc_probe_tmp/head.yaml" "$lc_probe_tmp/c.yaml"; then
      err "I58 negative probe: the level-token mutation matched nothing in layer-contract.yaml, so the probe never mutated anything and its silence proves nothing about the reader."
    else
      lc_probe_blob="$(git -C "$REPO_ROOT" hash-object -w "$lc_probe_tmp/c.yaml")"
      lc_probe_idx="$lc_probe_tmp/index"
      GIT_INDEX_FILE="$lc_probe_idx" git -C "$REPO_ROOT" read-tree HEAD 2>/dev/null
      GIT_INDEX_FILE="$lc_probe_idx" git -C "$REPO_ROOT" update-index --cacheinfo "100644,$lc_probe_blob,$lc_rel" 2>/dev/null
      lc_probe_tree="$(GIT_INDEX_FILE="$lc_probe_idx" git -C "$REPO_ROOT" write-tree 2>/dev/null)"
      lc_probe_commit="$(git -C "$REPO_ROOT" commit-tree "$lc_probe_tree" -m "I58 probe" </dev/null 2>/dev/null)"
      if [ -z "$lc_probe_commit" ]; then
        err "I58 negative probe: could not build the probe commit, so the reader's dependence on the level token is UNPROVEN. Do not read the clean result above as coverage."
      else
        lc_probe_read="$(bash "$REPO_ROOT/$lc_drift" --adjudicated-codes "$REPO_ROOT" "$lc_probe_commit" 2>/dev/null)"
        if [ -n "$lc_probe_read" ]; then
          err "I58 negative probe: the level token was mutated to ADJUDICATEDX and layer-drift.sh still reports [$(printf '%s' "$lc_probe_read" | tr '\n' ' ')] as adjudicable. Its set is not derived from the contract's level field, so moving a clause between levels there changes nothing about what blocks."
        fi
      fi
    fi
    rm -rf "$lc_probe_tmp"
  fi
fi

# --- I59: every mode a shipped script DISPATCHES is named in that script's own prose --
# THE STATE THIS MAKES UNREPRESENTABLE. A `case` arm no line of prose names is a mode that
# exists and cannot be found. Nothing breaks; the mode is invisible, and the operator who
# reads the usage block concludes it is not there.
#
# THE DEFECT THIS WAS DERIVED FROM, v0.213.1. `readopt-override.sh --merge` has been a
# dispatched three-way re-adoption merge since before the reference consumer's base sha, and
# the script's `# Usage:` header and its exit-2 usage string both listed only
# dossier / --check / --stamp. A consumer mid-pull read that block, concluded the flag did
# not exist, and filed the pull brief's own instruction — which names it correctly — as a
# defect. The report was wrong and the documentation was the reason.
#
# I49 already holds both halves for ONE script (core-paths.sh), keyed on a sentinel that
# script carries. This is the same predicate with the CORPUS derived instead of named: every
# shipped `.sh` under core/, arms parsed from the case statements themselves, so a script
# that ships tomorrow is in scope without an edit here.
#
# MEASURED BEFORE SHIPPING, which is this repo's bar for a new lint. 111 mode arms across the
# shipped corpus. The false-positive set is EMPTY with ONE enumerated exemption, `--help`:
# six scripts dispatch `-h|--help` to print their own header, and requiring the header to
# name it is asking a file to cite itself. Every other arm was already documented except the
# two real findings this was derived from — `--merge` above and
# `validate-adversarial-convergence.sh --transcript`, both fixed in the same release.
#
# THE REVERSE DIRECTION IS DELIBERATELY NOT CHECKED, and this is a measurement, not an
# oversight: a flag cited in a usage line is dispatched by a `case` arm in only some scripts
# — others use `if [ "$1" = ... ]` — so the same join run backwards reports 7 of 35 cited
# flags as undispatched, all 7 false. A lint with a fifth of its output wrong is one the
# operator turns off.
#
# core/fixtures/ is out of corpus for the reason I49 and I50 state: fixtures deliberately
# carry ghost text, and a lint that reads them reports their mutants as findings.
#
# ONE AWK PASS OVER A FILE LIST, replacing a fork-per-FILE and a fork-per-MODE shape.
# `i59_modes_of` forked 4 externals per file across the 100 shipped scripts under core/,
# and `i59_undocumented_in` forked one `awk` per MODE across the 216 modes those files
# dispatch. The arm cost 713 forks, second largest in this file. It is the same
# transformation `I87` took at 0.587.0.
#
# THE THREE PREDICATES ARE THE SHELL PIPELINE'S, NOT A REINTERPRETATION OF IT, and each is
# named here because a regex moved into awk is a regex two people must agree about:
#   * the mode grammar is `^[[:space:]]*(--?[a-z][a-z0-9-]*\|)*--?[a-z][a-z0-9-]*\)` --
#     `grep -oE` returns the LEFTMOST-LONGEST match on a line and at most one, which
#     `match()` reproduces exactly; `tr -d ' )'` then `tr '|' '\n'` splits the alternation.
#   * the long-option filter keeps only `--`-prefixed arms, so a lone `-h)` is dropped --
#     retained below as the `substr(tok,1,2) == "--"` test, NOT as an anchored regex,
#     because a token is a fixed string here and a regex over it would be a second grammar.
#   * the documentation test is `index($0,m) && (comment || index($0,"usage"))`, a
#     SUBSTRING test on both halves. It is preserved verbatim, deliberately: it means
#     `--foo` is satisfied by a line documenting `--foobar`, which is a property of the
#     shipped invariant and not this change's to fix.
# `--help` keeps its exemption on the line marked I59_HELP_EXEMPTION, which is where the
# battery's ARM 3 mutation strips it from.
I59_UNDOC_AWK='
  BEGIN {
    while ((getline fn < FLIST) > 0) {
      nm = 0
      nread = 0
      delete modes
      delete documented
      # A FILE THAT COULD NOT BE OPENED IS COUNTED, NOT SKIPPED. `getline < fn` returns -1
      # on an unreadable or absent file and 0 on an empty one, and awk raises nothing for
      # either -- so a corpus the caller LISTED but this loop never READ would report the
      # same clean line as a fully-scanned one, while the floor guard below counts the LIST.
      # The shell form this replaced could not have this bug: `grep` wrote to stderr. Any
      # count reaching the caller must be about what was SCANNED.
      while ((getline line < fn) > 0) {
        nread++
        if (match(line, /^[[:space:]]*(--?[a-z][a-z0-9-]*\|)*--?[a-z][a-z0-9-]*\)/)) {
          seg = substr(line, RSTART, RLENGTH)
          gsub(/[ \t)]/, "", seg)
          n = split(seg, parts, "|")
          for (i = 1; i <= n; i++) {
            if (substr(parts[i], 1, 2) == "--") {
              if (parts[i] == "--help") continue   # I59_HELP_EXEMPTION
              if (!(parts[i] in modes)) { modes[parts[i]] = 1; order[++nm] = parts[i] }
            }
          }
        }
      }
      close(fn)
      # THE DOCUMENTATION PASS RE-READS THE FILE rather than replaying a buffer of it, so the
      # memory this program holds is one line and the mode set, not the largest corpus file.
      # The mode set must be complete before any line can be judged, hence two passes; the
      # file is in page cache from the first. Skipped when the file dispatches no mode.
      if (nm > 0) {
        while ((getline line < fn) > 0) {
          if (line ~ /^[[:space:]]*#/ || index(line, "usage")) {
            for (m in modes) if (index(line, m)) documented[m] = 1
          }
        }
        close(fn)
      }
      # SORTED, because the shell form ended in `sort -u` and a caller comparing two
      # runs must not see an order that depends on awk hash iteration.
      for (i = 1; i <= nm; i++) for (j = i + 1; j <= nm; j++)
        if (order[j] < order[i]) { t = order[i]; order[i] = order[j]; order[j] = t }
      for (i = 1; i <= nm; i++) if (!(order[i] in documented)) printf "%s\t%s\n", fn, order[i]
      if (nread > 0) scanned++
      delete order
    }
    close(FLIST)
    # The SCANNED count, to its OWN FILE rather than to stdout or stderr: stdout is the
    # finding set and stderr belongs to the validator itself, so a count on either is a value
    # some other reader has to learn to ignore. An empty file legitimately reads 0 lines, so
    # this counts files that yielded at least one line.
    #
    # NO APOSTROPHE ANYWHERE IN THIS PROGRAM. It is a single-quoted shell literal, so one
    # apostrophe in a comment closes it and the rest of the program executes as shell. The
    # first draft of this block did exactly that, in a possessive form of the word validator,
    # and the second draft did it again while WARNING about it by quoting the offending word.
    if (SCANFILE != "") printf "%d\n", scanned + 0 > SCANFILE
  }
'
i59_undocumented_batch() { # <file list> [scan-count file] -> "<path>\t<undocumented mode>" per line
  awk -v FLIST="$1" -v SCANFILE="${2:-}" "$I59_UNDOC_AWK" < /dev/null
}
# `i59_modes_of` IS GONE RATHER THAN KEPT BESIDE THE AWK, and the deletion is required, not
# tidiness. Left in place it is a function nothing calls, and this fixture's ARM 2 mutation
# anchors on its long-option filter — so the battery would go on editing a line the run never
# executes and score a kill it did not earn, which is precisely the defect `0.587.0` shipped
# when a memo relocated two call sites out from under their `sed` anchors. Measured here
# before deleting it: with the function still present, ARM 2's mutation applied cleanly and
# `--arms I59` exited 0 and printed the OK line. The mutation is re-anchored on the awk's own
# mode grammar, which the corpus scan executes.

# CORPUS BY `find`, NOT `git ls-files`. The fixture that tests this invariant seeds a
# COPY of the tree with no `.git` in it, where `ls-files` answers nothing — so a
# git-derived corpus would make the scan vacuous inside the very fixture that exists to
# prove it fires, and read as a clean tree in both places. The count is guarded below for
# the same reason.
i59_undoc=""
i59_n=0
i59_files=0
i59_flist="$(mktemp)"
i59_scanned_f="$(mktemp)"
find "$REPO_ROOT/core" -type f -name '*.sh' -not -path "$REPO_ROOT/core/fixtures/*" | sort > "$i59_flist"
# COUNTED FROM THE LIST, not from the loop below, because the loop now iterates
# FINDINGS rather than files and a corpus of 100 clean scripts emits no rows. Counting
# the scanned set inside a loop over the reported set is how a floor guard silently
# becomes unreachable: it would read 0 on a healthy tree and fire every run.
i59_files="$(grep -c . "$i59_flist")" || i59_files=0
while IFS= read -r i59_row; do
  [ -n "$i59_row" ] || continue
  i59_f="${i59_row%%	*}"
  i59_m="${i59_row#*	}"
  [ -n "$i59_m" ] || continue
  i59_undoc="${i59_undoc}
${i59_f#"$REPO_ROOT/"} $i59_m"
  i59_n=$((i59_n + 1))
done < <(i59_undocumented_batch "$i59_flist" "$i59_scanned_f")
i59_scanned="$(cat "$i59_scanned_f" 2>/dev/null)"
case "$i59_scanned" in ''|*[!0-9]*) i59_scanned=-1 ;; esac
rm -f "$i59_flist" "$i59_scanned_f"
if [ "$i59_files" -lt 20 ]; then
  err "I59 found only $i59_files shipped script(s) under core/ to scan. The corpus is derived by find; a count this low means the tree is not the one this runs against, and an empty corpus reports the same clean line as a documented one."
elif [ "$i59_scanned" -ne "$i59_files" ]; then
  # THE FLOOR ABOVE COUNTS THE LIST; THIS COUNTS WHAT WAS READ, AND THEY ARE TWO CLAIMS.
  # `getline < fn` returns -1 on an unreadable or absent file and raises nothing, so a
  # corpus that was listed and never opened reports the same clean line as a scanned one --
  # measured, 3 files listed and 2 scanned at awk exit 0 with an empty stderr. The shell
  # form this replaced could not hide it because `grep` wrote to stderr.
  err "I59 listed $i59_files shipped script(s) under core/ but SCANNED only $i59_scanned. The difference is files the extraction could not open — unreadable, deleted between the find and the read, or empty — and every mode in them went unchecked while the finding set below reported clean."
elif [ "$i59_n" -ne 0 ]; then
  err "I59 found $i59_n dispatched mode(s) documented nowhere in their own file:$i59_undoc
  Each is a mode that exists and cannot be discovered. Name it in the script's usage block — an operator who reads that block and concludes the mode is absent files a correct instruction as a defect, which is the v0.213.1 case this invariant was derived from."
fi

# --- I60: every MODE one shipped file names on another shipped script is dispatched there --
#
# THE STATE THIS MAKES UNREPRESENTABLE. A file — prose or code — tells a caller to run
# `<script>.sh --mode`, and the script does not accept `--mode`. The call exits 2 on an
# unknown argument. Whether that 2 reaches anyone depends entirely on the call site, and the
# two sites already hand-listed show both endings: I49's caller reads 2 as "cannot determine
# what core is", so a typo and an unreadable manifest arrive as the same answer; I53's reads
# any non-zero as "no operator citation" and turns a clean tree into a FAIL.
#
# WHY THIS EXISTS RATHER THAN A THIRD HAND-LISTING. I49 binds core-paths.sh's modes; I53
# binds validate-escalation-resolution.sh's. v0.210.0 opened a third instance
# (`validate-mandatory-rules.sh` → `validate-audit-anchors.sh --prior-sprint-sha`) and it was
# never given an invariant. CLAUDE.md says to derive both sides of a join rather than
# hand-list either. Both sides are derived here: the citation side by grep over the shipped
# corpus, the dispatch side out of each target's own argument parsing, so a script that ships
# tomorrow and a caller written tomorrow are both in scope without an edit here.
#
# I59 IS NOT THIS INVARIANT, and the difference is the whole reason this one is owed. I59
# generalised the OTHER half of the same join — every dispatched mode is named in its own
# file's prose. This is the half no general invariant holds: every CITED mode is dispatched.
# I59 also does not subsume I49/I53's documentation arms, which is a measurement rather than a
# reading: drop `--list` from core-paths.sh's usage() echo and I49 reports it while I59 stays
# silent, because I59 accepts a mode named in ANY comment and I49 requires it in the usage
# line. I49 and I53 therefore keep both of their arms. The redundancy with the ghost arm here
# is deliberate and has a precedent in this file: v0.214.0 shipped I59 alongside I49's
# documentation arm for the same reason — the per-target invariants carry the per-target harm
# in their message text, and a derived corpus cannot.
#
# MEASURED BEFORE SHIPPING, which is this repo's bar for a new lint. 44 (script, mode) pairs
# across 25 targets; false-positive set EMPTY. The predecessor's §9 recorded this
# generalisation as measured-and-rejected at 31 pairs across 15 targets with 8 misses, and the
# re-derivation found the misses were the extraction's, in two enumerated classes:
#   - FIVE of the eight are produced by THIS FILE, which quotes `<script>.sh --mode` inside
#     error prose, inside its own grep flags (`--exclude=core-paths.sh --exclude=…` reads as
#     a citation of `--exclude`). I49 and I53 already exclude
#     this file by name for exactly that reason; the exclusion is inherited, not invented.
#   - THREE are dispatch forms the `case`-arm grammar cannot see. Six shipped scripts parse
#     their mode with `[ "$1" = "--x" ]` or `[[ "$1" == "--x" ]]` rather than a case arm, and
#     `audit-rule-files.sh` dispatches `--fail-on=any|deterministic` as VALUED arms while the
#     citation names `--fail-on`. Both sides are normalised at `=` and both dispatch forms are
#     read below. This is the same class I59's header names as its reason for declining the
#     reverse direction within a single file.
# So the recorded "not empty" was the derivation's own grammar, exactly as §9 suspected, and
# the count was of the wrong set as well as the wrong size.
#
# UNRESOLVED TARGETS ARE SKIPPED, not reported. "Does core ship a script by this name" is I50's
# join, over a different citation grammar (`scripts/ai-dlc/<x>`), and reporting it here would
# fire on every consumer-owned script a template legitimately names. Measured: 0 citations in
# the shipped corpus resolve to nothing, so the skip discards no live subject today.
#
# core/fixtures/ is out of corpus for the reason I49, I50 and I59 all state: fixtures write
# wrong spellings on purpose, and a lint that reads them reports their mutants as findings.
#
i60_citations() {   # <root> -> "<basename.sh> <--mode>" per line
  grep -rhoE '[A-Za-z0-9_.-]+\.sh"?[[:space:]]+--[a-z][a-z0-9-]*' \
    "$1/core" "$1/scripts" "$1/templates" 2>/dev/null \
    --exclude-dir=fixtures --exclude="${VEM_SELF##*/}" \
    | tr -d '"' | sed -E 's/[[:space:]]+/ /g' | sort -u
}
# ONE AWK PASS OVER THE CITATION LIST, replacing a fork-per-CITATION shape three deep.
# `i60_ghosts_in` forked a `find` and a `head` per citation to resolve a basename (97 of
# each), then `i60_dispatches` at 8 externals per resolved citation (84 of them) over only
# 42 distinct target files. The arm cost 1011 forks, the largest in this file. It is the
# same transformation `I87` took at 0.587.0.
#
# THE RESOLUTION SEMANTICS ARE `find … -name "$t" | head -1`, WHICH IS FIRST-IN-FIND-ORDER.
# Reproduced by walking the tree ONCE in find's own order and keeping the FIRST path seen
# for each basename. Measured on this tree: no basename under core/ outside fixtures occurs
# twice (control: `uniq -d` over the same list is empty), so the tiebreak discriminates
# nothing today — it is preserved because a second copy appearing tomorrow must not silently
# change which file the join reads.
#
# THE TWO DISPATCH GRAMMARS ARE THE SHELL PIPELINE'S, restated here because a regex moved
# into awk is a regex two people must agree about:
#   * the `case`-arm form, leftmost-longest per line via `match()`, then all spaces and
#     parens deleted and the alternation split on `|` — `tr -d ' )'` before `tr '|'`, in
#     that order, because the shell form does it in that order;
#   * the NON-CASE form `[ "$1" = "--x" ]`, which `grep -o` matches MORE THAN ONCE PER LINE,
#     so the awk walks each line with `match()` in a loop rather than testing it once. This
#     is the form whose loss is the measured false-positive set this invariant was blocked
#     on for two programs, and `i60_nc_form()` below is where it lives.
#   * `=`-valued arms are normalised by truncating at the first `=`, and only `--` tokens
#     survive — the same two steps the `sed -E 's/=.*//'` and long-option filter performed.
#
# `i60_nc_form` IS A FUNCTION RATHER THAN AN INLINE REGEX so the battery has one executable
# site to mutate. Inlining it would leave the fixture's ARM 2 anchoring on a literal that
# also appears in this comment, and a `sed` cannot tell a program from prose about it.
# `[[:space:]]`, NOT `[ \t]`: `awk -v` strips one level of escaping, so a `\t` written here
# reaches the program as a literal `t` under some awks and as a tab under others, and the two
# read identically in the source. The POSIX class carries no backslash and is what the shell
# form used. Verified against a positive control (a line the form must match) and a negative
# one (a line it must not) in the same invocation before this was written.
i60_nc_form() { printf '%s' '==?[[:space:]]+"--[a-z][a-z0-9-]*"'; }
I60_GHOST_AWK='
  function dispatched_in(path,   line, seg, n, parts, i, tok, l2, m) {
    if (path in loaded) return
    loaded[path] = 1
    while ((getline line < path) > 0) {
      if (match(line, /^[[:space:]]*(--[a-z][a-z0-9-]*(=[a-zA-Z0-9|-]*)?\|)*--[a-z][a-z0-9-]*(=[a-zA-Z0-9-]*)?\)/)) {
        seg = substr(line, RSTART, RLENGTH)
        gsub(/[ \t)]/, "", seg)
        n = split(seg, parts, "|")
        for (i = 1; i <= n; i++) {
          tok = parts[i]
          sub(/=.*/, "", tok)
          if (substr(tok, 1, 2) == "--") disp[path SUBSEP tok] = 1
        }
      }
      l2 = line
      while (match(l2, NCFORM)) {
        m = substr(l2, RSTART, RLENGTH)
        l2 = substr(l2, RSTART + RLENGTH)
        if (match(m, /--[a-z][a-z0-9-]*/)) {
          tok = substr(m, RSTART, RLENGTH)
          sub(/=.*/, "", tok)
          if (substr(tok, 1, 2) == "--") disp[path SUBSEP tok] = 1
        }
      }
    }
    close(path)
  }
  BEGIN {
    # FIRST-WINS over find order, reproducing `find … -name "$t" | head -1`.
    while ((getline p < PATHS) > 0) {
      b = p
      sub(/^.*\//, "", b)
      if (!(b in where)) where[b] = p
    }
    close(PATHS)
    while ((getline line < CITES) > 0) {
      if (split(line, f, " ") < 2) continue
      t = f[1]; m = f[2]
      if (t == "" || m == "") continue
      if (!(t in where)) continue          # unresolved targets are SKIPPED, not reported
      dispatched_in(where[t])
      if (!((where[t] SUBSEP m) in disp)) print t " " m
    }
    close(CITES)
  }
'
i60_ghosts_batch() { # <root> <citation file> -> "<target.sh> <--mode>" per undispatched citation
  local root="$1" cites="$2" _pl _out
  _pl="$(mktemp)"
  find "$root/core" -type f -name '*.sh' -not -path '*/core/fixtures/*' 2>/dev/null > "$_pl"
  _out="$(awk -v PATHS="$_pl" -v CITES="$cites" -v NCFORM="$(i60_nc_form)" "$I60_GHOST_AWK" < /dev/null)"
  rm -f "$_pl"
  [ -n "$_out" ] || return 0
  printf '%s\n' "$_out"
}
i60_ghosts_in() {   # <root> -> "<target.sh> <--mode>" per undispatched citation
  local _cf _out
  _cf="$(mktemp)"
  i60_citations "$1" > "$_cf"
  _out="$(i60_ghosts_batch "$1" "$_cf")"
  rm -f "$_cf"
  [ -n "$_out" ] || return 0
  printf '%s\n' "$_out"
}

i60_pairs="$(i60_citations "$REPO_ROOT" | grep -c .)"
i60_targets="$(i60_citations "$REPO_ROOT" | awk '{print $1}' | sort -u | grep -c .)"
if [ "$i60_pairs" -lt 20 ] || [ "$i60_targets" -lt 10 ]; then
  err "I60 derived only $i60_pairs cited (script, mode) pair(s) across $i60_targets target(s). The corpus is derived by grep over core/, scripts/ and templates/; counts this low mean the citation grammar stopped matching the tree, and an empty corpus reports the same clean line as a tree with no ghost citation in it."
else
  i60_ghost="$(i60_ghosts_in "$REPO_ROOT")"
  if [ -n "$i60_ghost" ]; then
    err "I60 found shipped file(s) naming a mode the target script does not dispatch:
  $(printf '%s' "$i60_ghost" | tr '\n' '~' | sed 's/~/\n  /g')
  Each is an instruction that exits 2 on an unknown argument. Whether that 2 is read as a refusal or as a malformed invocation is the call site's business, and the two sites hand-listed by I49 and I53 read it both ways — so a mode named here and absent there is a wrong instruction reaching a gate as an authoritative answer."
  fi
fi

# --- I39: the ledger status vocabulary is one set across emitter and rulebook --
# vocabulary: push-candidate ledger statuses
# vocabulary-invariant: I39
# vocabulary-owner: core/skills/ai-dlc-update/reconcile/ledger-reverify.sh
# vocabulary-extract: ledger-statuses
# vocabulary-readers: core/skills/ai-dlc-update/SKILL.md, core/skills/ai-dlc-update/reconcile/ledger-statuses.md, core/skills/ai-dlc-update/reconcile/ledger-close.md, core/skills/ai-dlc-update/reconcile/emit-report.sh
# THE STATE THIS MAKES UNREPRESENTABLE. `ledger-reverify.sh`'s statuses are a contract with
# three readers that do not check each other: the operator following SKILL.md step 3f, the
# report heading in emit-report.sh, and any consumer script grepping the TSV. Nothing joined
# them. Renaming a status in the emitter alone left step 3f documenting a token no run can
# produce and — the silent half — a status reaching an operator with no entry in the step that
# tells them what to do with it. Both halves read exactly like a complete rename.
#
# MEASURED at v0.186.0, renaming the `NAMED-*` status: five statuses emitted, five documented,
# the two sets equal, and the false-positive set of this predicate EMPTY. The bound matters —
# the same bullet grammar over the WHOLE of SKILL.md matches 20 tokens, 15 of them other
# detectors' statuses, so the reverse direction is scoped to step 3f's own span. Widening it
# would need those detectors joined too, and their emission styles are not uniform (layer-drift
# emits through variables), which is a zero waiting to happen in the extraction rather than a
# finding. One script, one uniform `emit <LITERAL>` style, both directions.
lr_file="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/ledger-reverify.sh"
lr_skill="$REPO_ROOT/core/skills/ai-dlc-update/SKILL.md"
# Step 3f's rarer status bullets live in reconcile/ledger-statuses.md, and its CLOSE-CANDIDATE
# bullet plus step 8's close bullet live in reconcile/ledger-close.md. Each span below reads
# SKILL.md's own step plus those files in ONE awk, so the population is the step as it was before
# the split, and the awk's last line counts what it scanned: awk reads an unopenable or empty file
# as nothing at all, so a missing file is caught by that count.
lr_status="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/ledger-statuses.md"
lr_close="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/ledger-close.md"
lr_nl='
'
if [ ! -f "$lr_file" ] || [ ! -f "$lr_skill" ]; then
  err "I39 cannot find ledger-reverify.sh or its ai-dlc-update/SKILL.md. A scan over a missing file reads exactly like agreement; both are core_manifest machinery and must exist."
else
  lr_emitted="$(grep -oE '^[[:space:]]*emit [A-Z][A-Z0-9-]+' "$lr_file" | awk '{print $2}' | sort -u)"
  # THE SPAN ENDS AT THE NEXT SUB-STEP, NOT ONLY THE NEXT TOP-LEVEL STEP. The terminator was
  # `^[0-9]+\. \*\*`, which no `3g.`-shaped heading matches -- so a sub-step added after 3f fell
  # INSIDE 3f's span and its statuses were read as ledger-reverify.sh's contract. Measured when
  # step 3g (the predicate differential) landed: three PREDICATE-* tokens were reported as
  # documented-but-never-emitted against an emitter that has nothing to do with them. The arm was
  # right that the tokens had no emitter in ITS subject; it was wrong about whose step they were.
  lr_doc_raw="$(awk -v sf="$lr_status" -v cf="$lr_close" '
    FNR == 1 { nf++ }
    FILENAME == sf || FILENAME == cf { print; next }
    /^3f\. \*\*/ { on = 1; h = 1 }
    on && /^[0-9]+[a-z]?\. \*\*/ && !/^3f\. \*\*/ { on = 0 }
    on { print }
    END { print "#I39-SCANNED " nf + 0 " " h + 0 }' "$lr_skill" "$lr_status" "$lr_close" 2>/dev/null)"
  lr_documented="$(grep -oE '^[[:space:]]*- `[A-Z][A-Z0-9-]+` →' <<<"$lr_doc_raw" | grep -oE '[A-Z][A-Z0-9-]+' | sort -u)"
  # Either side coming back empty is the failure this check exists to prevent, not a pass:
  # an extraction that has stopped matching reports agreement between two empty sets.
  if [ -z "$lr_emitted" ]; then
    err "I39 found NO statuses in ledger-reverify.sh. Either the emitter no longer uses 'emit <STATUS>' or the script changed shape; a zero here silently retires the whole check."
  elif [ "${lr_doc_raw##*$lr_nl}" != "#I39-SCANNED 3 1" ]; then
    err "I39 found NO documented statuses in ai-dlc-update/SKILL.md step 3f: the scan of SKILL.md, reconcile/ledger-statuses.md and reconcile/ledger-close.md read '${lr_doc_raw##*$lr_nl}' (want 3 files and the 3f heading). A missing, unreadable or empty file, or a renumbered step, silently retires the whole check."
  elif [ -z "$lr_documented" ]; then
    err "I39 found NO documented statuses in ai-dlc-update/SKILL.md step 3f, reconcile/ledger-statuses.md or reconcile/ledger-close.md. Either the step was renumbered or its bullet grammar changed; a zero here silently retires the whole check."
  else
    for st in $lr_emitted; do
      grep -qxF -- "$st" <<<"$lr_documented" || \
        err "I39: ledger-reverify.sh emits '$st' but SKILL.md step 3f never documents it. The operator is handed a verdict the step that governs the ledger does not explain, which is how a status reaches a pull with no stated handling."
    done
    for st in $lr_documented; do
      grep -qxF -- "$st" <<<"$lr_emitted" || \
        err "I39: SKILL.md step 3f documents '$st' but ledger-reverify.sh never emits it. The step describes a row no run can produce — an operator waiting on a signal that cannot arrive reads it as 'nothing to do'."
    done
    # The heading emit-report.sh renders is the third reader, and it names a SUBSET by design
    # (the rows the operator acts on). A subset is checkable without hand-listing it: every
    # status the heading names must be one the emitter still produces.
    er_file="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/emit-report.sh"
    if [ -f "$er_file" ]; then
      er_sts="$(grep -oE 'Push-candidate ledger — [A-Z][A-Z0-9 /-]+' "$er_file" \
                | grep -oE '\b[A-Z][A-Z0-9-]*-[A-Z][A-Z0-9-]*\b' | sort -u)"
      for st in $er_sts; do
        grep -qxF -- "$st" <<<"$lr_emitted" || \
          err "I39: emit-report.sh's push-candidate heading names '$st', which ledger-reverify.sh does not emit. The report promises the operator a section that can never have rows in it."
      done
      # THE FOURTH READER IS THE ONE THAT ACTS, and it was the one nothing checked. The heading
      # above announces the rows to the operator; step 8 is where the operator does something
      # about them. A status the report puts in front of a reader and step 8 gives no
      # disposition to is a DUTY WITH NO ACTOR -- and it fails silently in the closing
      # direction, because a reader executing step 8 literally leaves such a row unannotated
      # and the entry then re-reports forever on a receipt step 3f has already called
      # structurally incapable of deciding it.
      #
      # THE THREE ARMS ABOVE CANNOT SEE IT AND WIDENING THEM IS NOT THE FIX. Their SKILL-side
      # population is step 3f's span alone, bounded for the reason in this arm's header: the
      # same bullet grammar over the whole file matches other detectors' statuses. 3f is the
      # DESCRIPTION and was correct throughout; the disagreement lived in the ACTION.
      #
      # BACKTICK-DELIMITED, AND THAT IS THE WHOLE OF THE FALSE-POSITIVE NARROWING. An unbounded
      # `grep -F NAMED-UPSTREAM` is satisfied by `NAMED-UPSTREAM-AMBIGUOUS` -- a different
      # status carrying a different duty, deliberately NOT attributed -- so the bare-substring
      # form passes on a disposition written for the wrong row. SKILL.md writes every status in
      # backticks, so the delimiters are a boundary this corpus already supplies rather than one
      # imposed on it. Measured over the acting region with the delimiters: the eight statuses
      # that owe an action all resolve, and `STILL-LIVE` -- filtered from the report and owed no
      # action -- resolves 0, so the predicate discriminates rather than flagging everything.
      # The region is step 8 of SKILL.md plus step 8's part of reconcile/ledger-close.md: its bold-led
      # bullets, from the first one on. The file opens with step 3f's CLOSE-CANDIDATE bullet, which
      # names that status without disposing of it, so it is left out. The scan count keys on
      # SKILL.md's own heading, which the file never carries.
      s8="$(awk -v cf="$lr_close" '
        FNR == 1 { nf++ }
        FILENAME == cf && /^   - \*\*/ { s8f = 1 }
        FILENAME == cf { if (s8f) print; next }
        /^8\. \*\*Deliver/ { on = 1; h = 1 }
        on && /^9\. \*\*Safety/ { on = 0 }
        on { print }
        END { print "#I39-SCANNED " nf + 0 " " h + 0 }' "$lr_skill" "$lr_close" 2>/dev/null)"
      if [ -z "$er_sts" ]; then
        err "I39: emit-report.sh's push-candidate heading yielded NO statuses. The two arms above just went vacuous over an empty set, which reads exactly like agreement."
      elif [ "${s8##*$lr_nl}" != "#I39-SCANNED 2 1" ]; then
        err "I39 could not locate SKILL.md's step 8 acting region: the scan of SKILL.md and reconcile/ledger-close.md read '${s8##*$lr_nl}' (want 2 files and the step 8 heading). Either the step was renumbered or its heading grammar changed; a zero here retires the acting-reader check while the arms above still pass."
      else
        # SCOPED TO THE HEADING STATUSES THE EMITTER ACTUALLY PRODUCES, and that intersection is
        # the difference between one finding per defect and two. A heading naming a PHANTOM status
        # is already reported by the subset arm above; adding a second message for it says nothing
        # new, because a row that can never exist owes the operator no disposition. Entangled arms
        # are the shape where one of the two is vacuous and nobody can tell which -- measured here
        # as a mutation battery whose phantom-heading mutant produced two failures for one defect.
        for st in $er_sts; do
          grep -qxF -- "$st" <<<"$lr_emitted" || continue
          grep -qF -- "\`$st\`" <<<"$s8" || \
            err "I39: emit-report.sh's push-candidate heading puts '$st' in front of the operator, but SKILL.md step 8 -- the step that ACTS on those rows -- never names it. The operator is handed a row with no stated disposition, which is read as nothing to do."
        done
      fi
    fi
  fi
fi

# --- I35: H1's fixture criterion states I20's contract, not a stricter one ----
# H1 is LLM-read at every gate and had RESTATED this contract instead of stating the
# property: it required a `README.md` and a `seed.sh` of every bound fixture, and
# attributed that to "the validate-enforcement-map.sh I20 contract". I20 requires
# neither. It requires a DRIVER, falling back to a README that declares why one is
# impossible. The restatement was strictly tighter than the mechanism it cited, and
# core itself violates it: 44 of 73 fixtures ship no README and 26 no seed.sh, all of
# them correct, all of them a gate FAIL under the old prose. A consumer hit it on two
# core-owned fixtures it cannot edit, behind a P0 fix.
#
# The marker is the joinable part: H1 tells the reader which string declares the
# exemption, and if I20's marker moves, H1 sends them looking for a string no README
# carries and compliant fixtures start failing. Bind the two, same shape as I15/I18/I34.
# The rest of the criterion is prose an LLM reads; this pins the one literal in it.
gv_file="$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md"
if [ -z "$em_marker" ]; then
  err "I35 cannot read EXEMPT_MARKER out of validate-enforcement-map.sh. The check binding H1's stated exemption marker to I20's just went vacuous — it must locate the marker or fail loudly, never pass by finding nothing."
elif [ ! -f "$gv_file" ]; then
  err "I35 cannot find gate-validation.md at $gv_file. A scan over nothing reads exactly like agreement."
elif ! grep -qF -- "$em_marker" "$gv_file"; then
  err "I35: H1 in gate-validation.md does not quote I20's exemption marker '$em_marker'. H1 is read by an LLM at every gate and tells it which declaration makes a driverless fixture legitimate; if that string does not match the one I20 enforces, H1 sends the reader looking for text no README carries and FAILs compliant fixtures. Quote the marker verbatim in H1's fixture criterion, or change both together."
fi

# --- I52: the drivability exemption marker is ONE string, and the second reader
#          of it runs on every consumer over a tree containing CORE's fixtures ---
# I35 binds H1's quoted marker to I20's because a diverged marker sends an LLM looking
# for text no README carries. I52 binds the SHIPPED validator's copy for a harder
# reason: `validate-fixture-drivability.sh` is installed and wired into the consumer's
# pre-push, and it judges `tests/fixtures/` — which is where install.sh puts CORE's
# fixtures. Two of those (check-h1-recursion, check-manifest-bypass) are legitimately
# driverless and pass only by carrying this marker in their READMEs. If the two strings
# diverge, every consumer's next push FAILS on core files they did not write, cannot
# fix, and did not change. Same blast radius as I48's region slug, same remedy: derive
# the marker from one home and compare, never restate it in prose.
#
# The guards are separate on purpose. An unreadable marker on either side must ERROR,
# not skip: a comparison of two empty strings succeeds, and this join's whole value is
# that it cannot pass by finding nothing.
fd_script="$REPO_ROOT/core/scripts/validate-fixture-drivability.sh"
if [ ! -f "$fd_script" ]; then
  err "I52 cannot find validate-fixture-drivability.sh at $fd_script. The shipped reader of I20's exemption marker is gone or renamed, so the binding that keeps core's own driverless fixtures passing on every consumer's push is now vacuous. Restore the path, or retire I52 in the same change."
else
  fd_marker="$(sed -n "s/^EXEMPT_MARKER='\(.*\)'$/\1/p" "$fd_script" | head -1)"
  if [ -z "$em_marker" ]; then
    err "I52 cannot read EXEMPT_MARKER out of validate-enforcement-map.sh (I20's home). It must locate the marker or fail loudly, never pass by comparing two empty strings."
  elif [ -z "$fd_marker" ]; then
    err "I52 cannot read EXEMPT_MARKER out of validate-fixture-drivability.sh. It must locate the marker or fail loudly, never pass by comparing two empty strings."
  elif [ "$em_marker" != "$fd_marker" ]; then
    err "I52: the drivability exemption marker differs between I20 ('$em_marker') and the shipped validate-fixture-drivability.sh ('$fd_marker'). That script runs in every consumer's pre-push over tests/fixtures/, where install.sh puts core's own fixtures; core ships two that are driverless and legitimate, and they pass ONLY by carrying I20's marker. A diverged marker fails every consumer's next push on core files they did not write. Change both together."
  fi
fi

# --- I34: ONE rule grammar. The SAME split as I15, in the RULE namespace. -----
# `validate-layer-entries.sh` (W4) REPORTS an extension rule number colliding with core's;
# `relabel-extension-checks.sh` FIXES it by writing the `[ext:<id>]` label. Two programs,
# one grammar. If the reporter's is wider, it names a collision the fixer cannot rewrite and
# the operator is handed a remedy that does not run — which is how the CHECK label went
# unadopted for three releases and is exactly the failure I15 was added for.
#
# Separate from I15 on purpose. ANCHOR_RE matches `### 24.` and terminates on `(\.|—)`; a rule
# heading is `### Rule 29 -- Steering budget` and has no terminator, so ANCHOR_RE matches
# 0 of core's 30 rules. Folding the word `Rule` into ANCHOR_RE would merge `Rule 29` and
# check `29` into one id and start joining two unrelated catalogs by integer.
rg_lint="$(sed -n 's/^RULE_RE=//p' "$REPO_ROOT/core/scripts/validate-layer-entries.sh" | head -1)"
rg_relabel="$(sed -n 's/^RULE_RE=//p' "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/relabel-extension-checks.sh" | head -1)"
if [ -z "$rg_lint" ] || [ -z "$rg_relabel" ]; then
  err "I34 cannot find a RULE_RE definition in validate-layer-entries.sh and/or relabel-extension-checks.sh. The check that binds the two rule grammars just went vacuous — it must locate both or fail loudly, never pass by finding nothing."
elif [ "$rg_lint" != "$rg_relabel" ]; then
  err "the rule grammar has forked: validate-layer-entries.sh defines RULE_RE=$rg_lint but relabel-extension-checks.sh defines RULE_RE=$rg_relabel. The linter REPORTS rule-number collisions and relabel FIXES them; a narrower grammar in either means a reported collision no tool can resolve. Make them byte-identical."
fi

# --- I25: the core-path derivation is ONE rule, in two places, byte-identical --
# `hooks/ai-dlc-core-guard.sh` decides at EDIT time whether a path is core (and
# denies the write). `scripts/core-paths.sh` answers the same question for callers
# that are not a hook -- Check 16's stub audit asks it whether a marker sits in an
# upstream-owned file, because a core file can satisfy none of the four elements
# (no consumer backlog item can be added to a file the guard forbids editing).
#
# Same shape as I18, and the same reason it is a COPY rather than a source: the
# guard must stay self-contained. A guard that sources a helper stops denying core
# writes entirely when that helper is missing from a partial install -- it fails
# open, silently, and a disabled write guard is far worse than a duplicated
# 25-line parser. The duplication is only safe because this assertion exists: two
# copies bound byte-for-byte cannot drift, one copy with a fragile load path can
# vanish. If these two ever disagree, the edit-time guard and the gate-time check
# classify the same file differently -- the gate exempts what the guard protects,
# or the guard denies what the gate audits.
cp_fn() { awk "/^$2\(\) \{/,/^\}/" "$1" 2>/dev/null; }
CP_GUARD="$REPO_ROOT/core/hooks/ai-dlc-core-guard.sh"
CP_LIB="$REPO_ROOT/core/scripts/core-paths.sh"
for cp_f in parse_manifest to_consumer_glob; do
  cp_a="$(cp_fn "$CP_GUARD" "$cp_f")"
  cp_b="$(cp_fn "$CP_LIB" "$cp_f")"
  if [ -z "$cp_a" ] || [ -z "$cp_b" ]; then
    err "I25 cannot find a ${cp_f}() definition in ai-dlc-core-guard.sh and/or core-paths.sh. The check binding the edit-time and gate-time core-path rules just went vacuous — it must locate both or fail loudly, never pass by finding nothing."
  elif [ "$cp_a" != "$cp_b" ]; then
    err "the core-path derivation has forked between ai-dlc-core-guard.sh and core-paths.sh at ${cp_f}(). One denies edits to core, the other tells Check 16 which files are core; a rule that differs between them means a file the guard protects can be audited as consumer-authored, or a file the gate exempts can still be edited. Make ${cp_f}() byte-identical."
  fi
done

# --- I40: ONE reading of an anchor, across the linter and the pull classifier ---
# `core/scripts/validate-layer-entries.sh` ERRORs at authoring time on an anchor that resolves
# only by the reverse containment arm; `reconcile/layer-drift.sh` reports the same shape at pull
# time. They must agree about three things, and each disagreement has already shipped:
#
#   nrm_awk        is this the SAME heading? Three spellings existed — two awk copies in the
#                  linter and one inline in lib.sh's span_of — of the normalizer that every
#                  anchor join in the repo rests on.
#   shadow_parts   WHAT does this entry shadow? The linter read only the first comma-part
#                  (nineteen anchor instances unvalidated), then read every part but computed
#                  the file per part (the file-inheriting spelling skipped entirely, 1 of 4
#                  anchors checked); the classifier read ONE file for the whole entry and
#                  checked every anchor against it.
#   anchor_arm     WHICH DIRECTION resolved it? A narrower copy in either tool reports a loose
#                  anchor the other calls fine, and the operator believes whichever they ran.
#   unquote        is `'#X'` the anchor `#X` or the anchor `X'`? `extends:` must be quoted to be
#                  valid YAML (a bare `#` opens a comment), so every reader of it strips quotes
#                  or resolves against a span that does not exist.
#
# COPIES rather than a source, for I25's reason and I29's: core/scripts must not depend on the
# update skill, and I29 confines ai-dlc-update to reconcile/, so neither may source the other's
# file. The duplication is only safe because this assertion exists.
la_fn() { awk "/^$2\(\) \{/,/^\}/" "$1" 2>/dev/null; }
LA_LINT="$REPO_ROOT/core/scripts/validate-layer-entries.sh"
LA_LIB="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/lib.sh"
for la_f in nrm_awk anchor_arm shadow_parts unquote; do
  la_a="$(la_fn "$LA_LINT" "$la_f")"
  la_b="$(la_fn "$LA_LIB" "$la_f")"
  if [ -z "$la_a" ] || [ -z "$la_b" ]; then
    err "I40 cannot find a ${la_f}() definition in validate-layer-entries.sh and/or reconcile/lib.sh. The check binding the authoring linter's anchor reading to the pull classifier's just went vacuous — it must locate both or fail loudly, never pass by finding nothing."
  elif [ "$la_a" != "$la_b" ]; then
    err "the anchor reading has forked between validate-layer-entries.sh and reconcile/lib.sh at ${la_f}(). The linter ERRORs at authoring time and the classifier reports at pull time; a copy that differs means the two disagree about what an entry shadows or about which heading an anchor names, and the operator believes whichever they happened to run. Make ${la_f}() byte-identical."
  fi
done

# --- I29: ai-dlc-update names no helper that is not in reconcile/ ---------------
# The skill's HARD CONSTRAINT is that it reads only its own reconcile/ files, which is why
# setup-sites.md carries a duplicate manifest at all. A step that tells the reader to use a
# helper living outside reconcile/ is not a wrong path -- it is an instruction to violate the
# constraint, and the reader's fallback is to hand-write what the helper would have done.
# Shipped once: step 2 said "Both helpers are in reconcile/" of map_consumer() (true) and
# to_consumer_glob() (in core/scripts/core-paths.sh and core/hooks/ai-dlc-core-guard.sh).
# Bind the claim to the directory rather than trusting prose.
# The scanned prose is SKILL.md plus every reconcile/*.md: a section moved out of SKILL.md into
# reconcile/ carries its citations with it, and the reader is told to follow that file too.
UPD_SKILL="$REPO_ROOT/core/skills/ai-dlc-update/SKILL.md"
UPD_RECON="$REPO_ROOT/core/skills/ai-dlc-update/reconcile"
upd_md_n=0
for _f in "$UPD_RECON"/*.md; do [ -f "$_f" ] && upd_md_n=$((upd_md_n + 1)); done
if [ ! -r "$UPD_SKILL" ] || [ ! -d "$UPD_RECON" ]; then
  err "I29 cannot read core/skills/ai-dlc-update/SKILL.md and/or its reconcile/ dir. A check that cannot locate either side scans nothing and reports clean."
elif [ "$upd_md_n" -eq 0 ]; then
  err "I29 finds no core/skills/ai-dlc-update/reconcile/*.md. A check that cannot locate the prose it scans reports clean."
else
  # Every `name()` the skill cites in backticks, that reconcile/ does not define.
  #
  # CARVE-OUT, deliberately narrow: a paragraph opening `Do NOT reach for` is a PROHIBITION,
  # not a citation -- it exists to stop the next author re-adding the bad instruction, and
  # naming the helper is the whole point of it. Citations there are skipped, and only there:
  # the exemption is one opening phrase and ends at the next blank line, so it cannot be
  # stretched to excuse a real citation.
  upd_missing=""
  while IFS= read -r fn; do
    [ -n "$fn" ] || continue
    grep -rqE "^[[:space:]]*(function[[:space:]]+)?${fn}\(\)" "$UPD_RECON" 2>/dev/null || upd_missing="$upd_missing $fn"
  done <<EOF
$(awk 'FNR==1{skip=0} /Do NOT reach for/{skip=1} skip&&/^[[:space:]]*$/{skip=0} !skip' "$UPD_SKILL" "$UPD_RECON"/*.md \
   | grep -oE '`[a-z_][a-z0-9_]*\(\)`' | tr -d '`()' | sort -u)
EOF
  if [ -n "$upd_missing" ]; then
    err "I29 ai-dlc-update/SKILL.md or reconcile/*.md cites helper(s) that reconcile/ does not define:${upd_missing}. This skill's HARD CONSTRAINT is that it reads only its own reconcile/ files, so naming a helper from elsewhere instructs the reader to violate it — and the fallback is hand-writing the mapping the helper existed to make derivable. Either move the logic into reconcile/, or state the rule inline and say explicitly that the outside helper must NOT be read."
  fi
fi

# --- I28: layer grain is DECLARED and PARTITIONS the manifest -------------------
# `machinery` (no overrides/ or extensions/ grain) vs `rulebook` (consumer-layerable prose)
# decided three things and was written down in none of them: the core-guard's routing advice,
# and -- the one that bit -- which paths ai-dlc-update's self-update cycle may pull
# autonomously. That cycle pulled `skills/ai-dlc-update/**` plus the fixtures covering it,
# and those fixtures depend on machinery OUTSIDE that slice (core-paths.sh, core-manifest.md),
# so a red derived fixture HARD-STOPPED the self-update on a pull that broke nothing. The
# slice is now the machinery set, which needs the set to exist as data.
#
# PARTITION, not two lists that happen to agree: every non-fixtures/ entry must be in exactly
# one. In neither means a new entry is silently treated as rulebook and never reaches the
# self-update slice -- the same wedge again, one release later. In both means the two readers
# can disagree about the same path. fixtures/ is excluded: test data has no layer grain and
# its enumeration is already derived from core/fixtures/ minus .dist-only (I8).
norm_key() { # <file> <key> -> entries under that key, prefix-normalized like I5
  awk -v k="$2" '
    $0 == k ":" {f=1; next}
    f && /^  - / {v=$0; sub(/^  - /,"",v); print v; next}
    f && /^[^ \t]/ {f=0}
  ' "$1" | sed -E 's#^core/skills/ai-dlc/##; s#^core/##' | sort -u
}
cm_all="$(norm_core_manifest "$CORE_MANIFEST" | grep -v '^fixtures/' | sort -u)"
for lg_k in machinery rulebook; do
  a="$(norm_key "$CORE_MANIFEST" "$lg_k")"
  b="$(norm_key "$SETUP_SITES" "$lg_k")"
  if [ -z "$a" ] || [ -z "$b" ]; then
    err "I28 the '${lg_k}:' list is missing or unparseable in core-manifest.md and/or reconcile/setup-sites.md (found $(printf '%s' "$a" | grep -c . ) and $(printf '%s' "$b" | grep -c . ) entries). Layer grain decides the core-guard's routing and which paths the self-update may pull autonomously; an absent list makes both fall back to a default silently."
  elif [ "$a" != "$b" ]; then
    err "I28 the '${lg_k}:' lists diverge between core-manifest.md and reconcile/setup-sites.md:"
    diff <(printf '%s\n' "$a") <(printf '%s\n' "$b") >&2 || true
  fi
done
mach="$(norm_key "$CORE_MANIFEST" machinery)"
rule="$(norm_key "$CORE_MANIFEST" rulebook)"
lg_both="$(comm -12 <(printf '%s\n' "$mach") <(printf '%s\n' "$rule"))"
[ -n "$lg_both" ] && err "I28 entr(y/ies) declared BOTH machinery and rulebook: $(echo $lg_both). Layer grain is one answer per path; two readers would route the same file differently."
lg_neither="$(comm -23 <(printf '%s\n' "$cm_all") <(printf '%s\n' "$mach" "$rule" | sort -u))"
[ -n "$lg_neither" ] && err "I28 core_manifest entr(y/ies) with NO layer grain declared: $(echo $lg_neither). Add each to machinery: (no overrides/extensions grain — hooks, validators, schemas, templates, the setup/update engines) or rulebook: (consumer-layerable prose). Unclassified defaults to rulebook at every reader, which is how a machinery path silently stops reaching ai-dlc-update's self-update slice."
lg_ghost="$(comm -13 <(printf '%s\n' "$cm_all") <(printf '%s\n' "$mach" "$rule" | sort -u))"
[ -n "$lg_ghost" ] && err "I28 layer grain declared for path(s) that are not core_manifest entries: $(echo $lg_ghost). A grain for a path the manifest does not claim protects nothing and reads as coverage."

# --- I27: the in-flight marker is ONE path, written by apply.sh and read by pre-push --
# A pull writes core one file at a time, so mid-apply the tree is a mixture of two releases
# and its own fixture suite fails in BOTH directions -- a fixture newer than its subject
# asserts behaviour that is not installed, an older one breaks against a newer subject.
# apply.sh marks that state and pre-push refuses the suite while the mark is there.
#
# TWO FILES, ONE STRING. If they name different paths the marker is written and nothing
# reads it: the guard is silently absent and looks exactly like a guard that passed. That
# is the shape v0.55.2's map_consumer() and v0.63.0's drift-scan list both failed in, so
# bind the two ends rather than trusting them to agree.
MK_APPLY="$(sed -nE 's@^APPLYING="\$CONSUMER/(.+)"$@\1@p' \
  "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh" | head -1)"
MK_PP="$(sed -nE 's@^if \[ -f (\.[^ ]+) \]; then$@\1@p' \
  "$REPO_ROOT/core/git-hooks/pre-push" | awk '/applying/ && !n++')"
if [ -z "$MK_APPLY" ] || [ -z "$MK_PP" ]; then
  err "I27 could not locate the in-flight marker path in apply.sh (\`APPLYING=\`) and/or core/git-hooks/pre-push (\`if [ -f ... ]\`). One end missing means the marker is written with nothing refusing on it, or refused on with nothing writing it — and either way this check just went vacuous. Found apply='${MK_APPLY:-<none>}' pre-push='${MK_PP:-<none>}'."
elif [ "$MK_APPLY" != "$MK_PP" ]; then
  err "I27 the in-flight marker path has forked: apply.sh writes '\$CONSUMER/${MK_APPLY}' but core/git-hooks/pre-push refuses on '${MK_PP}'. The writer and the reader must name the SAME path, or a mid-pull tree runs its own fixture suite and reports failures that are neither a regression nor the consumer's fault."
fi

# --- I26: core-layer-immutability keeps the core set DERIVED, never restated ---
# The check body used to tell the adjudicator to read core-manifest.md "for the
# authoritative path list" and then spell that list out inline. It named 6 of the
# manifest's 12 non-fixture entries, omitting templates/, session-driver/, schemas/,
# both ai-dlc-setup/ and ai-dlc-update/ subtrees, and scripts/ai-dlc/ -- so the retro
# backstop stopped firing on six core subtrees, and the omission read exactly like a
# clean pass. Same failure I24 records for H1's fixture set, in the one check whose
# entire job is a core-manifest intersection.
#
# A COUNT of manifest entries in the span is the wrong detector: the body legitimately
# cites rule-authoring.md for guidance and names hooks/ai-dlc-*.sh for a real
# behavioural carve-out (a changed core hook can have no overrides/ shadow, so it always
# FAILs). What distinguishes a restated LIST is punctuation adjacency -- a list puts the
# entries on one line, a reference stands alone. Measured against the pre-fix text: two
# lines carried three entries each; the fixed text carries at most one per line.
CLI_SPAN="$(awk '/<!-- CHECK_LOADED: core-layer-immutability -->/{on=1} on{print} on && /^### /&&!/core-layer-immutability/{exit}' \
  "$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md" 2>/dev/null)"
if [ -z "$CLI_SPAN" ]; then
  err "I26 could not isolate the core-layer-immutability span in gate-validation.md. A span that does not resolve scans nothing and reports clean."
elif ! grep -q 'core-paths.sh --is-core' <<<"$CLI_SPAN"; then
  err "I26 the core-layer-immutability check body does not invoke \`core-paths.sh --is-core\`. It must DERIVE the core set from the same resolver the edit-time guard reads, not decide for itself which paths are core — a body that answers that question on its own is the restated list this invariant exists to prevent."
else
  # Entries derived from the manifest, never hand-listed here. Fixtures are excluded:
  # 66 of them would swamp the per-line test and none is a plausible restatement.
  cli_entries="$(norm_core_manifest "$CORE_MANIFEST" | grep -v '^fixtures/')"
  cli_bad=""
  while IFS= read -r cli_line; do
    cli_n=0
    while IFS= read -r cli_e; do
      [ -n "$cli_e" ] || continue
      # A LITERAL SUBSTRING TEST, NOT A FORK. `grep -qF` is the same predicate as a case glob on a
      # quoted variable, and this loop runs (span lines x manifest entries) -- about 2,300 greps per
      # validator run, and this validator runs 20 times inside core/fixtures/enforcement-map-sites/.
      # Measured: 7.18s -> 4.11s per run, output byte-identical, on the largest fixture in the suite.
      case "$cli_line" in *"$cli_e"*) cli_n=$((cli_n+1)) ;; esac
    done <<EOF
$cli_entries
EOF
    [ "$cli_n" -ge 2 ] && cli_bad="${cli_bad}
      ${cli_n} entries on: $(printf '%s' "$cli_line" | cut -c1-80)"
  done <<EOF
$(printf '%s\n' "$CLI_SPAN")
EOF
  if [ -n "$cli_bad" ]; then
    err "I26 the core-layer-immutability check body restates the core path set:${cli_bad}
      A line naming two or more manifest entries is a list, not a cross-reference. The set is DERIVED from core-paths.sh --is-core; a list here rots against the manifest in the one direction that matters, because every entry it omits is a core subtree this check silently stops firing on. It had already omitted six."
  fi
fi

# --- I19: the SKILL.md Rule 8 stub's intensity table owns the validation-cycle minimums; rule-bodies/rule-8.md carries a copy bound by I131 ---
# This scan reads steps/ and rule-bodies/ with two alternatives: the prose grammar never matches rule-8.md's table (`[^|]*` stops at its cell pipes), and the table-row grammar is excluded for rule-8.md's own `|` lines because I131 binds that file's single table. Check 20 kept its own copy of them and the copy dropped a row:
# Rule 8 defines four intensities, Check 20 listed three, and `carry-over-single` appeared
# ZERO times in gate-validation.md. A gate declaring it reached the one check that enforces
# intensity and found no minimum to test against — indistinguishable from a gate that met it.
#
# Third instance in two releases of one class: a set declared twice, one copy drifts (the
# universal core across three sources; check-manifest-bypass's fourth copy of it; now this).
# Where the duplicate MUST exist the copies are bound (I15, I18). Here it must not exist at
# all, so assert it does not come back rather than binding a copy into permanence.
#
# The signal is an intensity name and an evaluation name on one line — how a minimum is
# written. Naming an intensity is fine and common (route.md declares one, discovery.md
# branches on one); RESTATING what it requires is the defect.
# FALSE-POSITIVE SET over rule-bodies/*.md, measured before widening: 0 hits of the prose grammar, 7 lines naming an
# intensity with no evaluation (silent). The prose grammar's `[^|]*` stops at a cell pipe, so a pasted TABLE row never
# matched it; the second alternative (`^| \`<intensity>\` |`) is the row shape. Over steps/ and rule-bodies/ that shape
# occurs only in rule-bodies/rule-8.md:15-18 (4 hits, I131's bound copy); the `grep -v` below excludes exactly those
# lines, leaving an empty set.
r8_dupes="$(grep -rnE -e '`(full|standard|lightweight|carry-over-single)`[^|]*(Party Mode|Advanced Elicitation|Adversarial Review)' -e '^\| `(full|standard|carry-over-single|lightweight)` \|' \
             "$REPO_ROOT/core/skills/ai-dlc/steps/" "$REPO_ROOT/core/skills/ai-dlc/rule-bodies/" 2>/dev/null | grep -vE '^[^:]*:[0-9]*:.*Rule 8|rule-bodies/rule-8\.md:[0-9]+:\|' || true)"
if [ -n "$r8_dupes" ]; then
  err "the validation-intensity minimums are enumerated outside SKILL.md Rule 8's table — that table is the single source and a second copy is what dropped carry-over-single from Check 20. Cite the table's 'Minimum cycle per planning artifact' column instead of restating it:
$r8_dupes"
fi

# --- I96: the adversarial cycle's stopping rule is a VERDICT, never a pass count -----
# Rule 8's intensity table names EVALUATIONS. The cycle ends when a pass stamps
# EXIT_CONDITION_MET and at no other moment, so a minimum, maximum or expected number of
# adversarial passes stated anywhere in shipped prose is a SECOND stopping rule that can
# only disagree with the first.
#
# WHY I19 CANNOT COVER THIS. I19 keys on a backticked intensity name AND an evaluation
# name on one line, which is how a table ROW is written. The count drifted three times
# into prose that names no intensity -- `_gate-procedures.md` ("2+ passes (a floor, not a
# target)"), `gate-validation.md` Check 1 ("completed (2+ passes, only nitpicks remain)?")
# and two copies in `templates/QUICKSTART.md.template`, which no invariant reached at all.
# All three sat under I19 for their whole lifetime and it never saw one of them.
#
# THE GRAMMAR IS TWO TOKENS ON ONE LINE, and it is two rather than one because measurement
# said so. A pass COUNT alone flags five lines that use the word in its other sense --
# `artifact-consolidation.md` "Only Steps 3-4 pass:", `_gate-procedures.md` "preconditions
# 3-7 pass, fire", `gate-validation.md` "seed H1 passes means", `remediator.md` "Measured:
# 13 passes, ~12 hours", and SKILL.md's STALL sentence as it then read, "a nonzero MAJOR
# held at zero CRITICAL across 2+ passes", whose 2 was arm E's STALL_THRESHOLD and a
# different number entirely. Requiring the line to ALSO name the adversarial cycle drops all five.
#
# FALSE-POSITIVE SET: measured at 10 hits before the count was retired, every one of them
# a site that had to change; 0 after. SKILL.md's STALL sentence was the near-miss control
# until it was reworded to the validator's predicate -- "a blocking MAJOR count above
# `MAJOR_EXIT_CEILING`, at no more than `CRITICAL_EXIT_CEILING` CRITICAL, not reduced across
# more than `STALL_THRESHOLD` consecutive passes" -- which names the threshold and carries no
# digit, so it no longer reaches `i96_cnt` at all. Of the other four quoted above, two are
# still in the tree, `gate-validation.md`'s "seed H1 passes means" and `remediator.md`'s
# "Measured: 13 passes"; they, and any near-miss of that shape, must stay silent -- if one
# ever fires, the grammar has been widened to a single token.
#
# WHAT IT DOES NOT CATCH, stated because an unstated limit is read as coverage: a bare
# count in running prose that names no adversarial token on its own line. Widening to one
# token buys that case and the five false positives above with it, so the narrow form
# ships. This arm catches the RESTATEMENT shape, which is the one that actually drifted.
i96_cnt='[0-9]+\+?[[:space:]]+pass(es)?([^a-zA-Z]|$)'
i96_adv='Adversarial Review|adversarial convergence|convergence cycle|Rule 8|adversarial pass'
i96_hits="$(grep -rniE "$i96_cnt" \
             "$REPO_ROOT/core/skills/" "$REPO_ROOT/core/team-roles/" "$REPO_ROOT/templates/" \
             2>/dev/null | grep -iE "$i96_adv" || true)"
if [ -n "$i96_hits" ]; then
  err "a pass COUNT is stated beside the adversarial cycle. Rule 8's intensity table names evaluations, and the cycle ends when a pass stamps EXIT_CONDITION_MET -- a count is a second stopping rule that can only disagree with the first. Cite the verdict, not a number:
$i96_hits"
fi

# --- I97: only validate-locked-anchor.sh may MATCH a LOCKED_REQUIREMENTS marker ---------
# The block sentinel has SIX measured spellings across opener and closer -- the census is in
# validate-locked-anchor.sh's own header -- an unrecognised closer extracts as NOTHING, and a
# non-greedy span lets one block SWALLOW dozens of real ones. That grammar cost a release to
# get right, which is why `--emit-blocks` exists there and why every other reader calls it.
#
# THIS ARM EXISTS BECAUSE THE VIOLATION SHIPPED INTO A WORKING TREE. Adding the declared LR
# population to validate-spec-join.sh, a hand-rolled opener/closer pair went in and read 2 of
# the 6 spellings; on the reference consumer it left s299 unterminated, whose closer is
# `<!-- END S299 LOCKED_REQUIREMENTS -->`. Nothing caught it. Three readers now exist
# (validate-request-coverage.sh, validate-spec-join.sh, and the owner) and a fourth will be
# written the same way unless the affordance is removed rather than the violation policed.
#
# THE GRAMMAR IS TWO TOKENS ON ONE NON-COMMENT LINE: the HTML comment opener and the
# sentinel word. One token alone is useless -- the sentinel appears in DISARM message strings
# in validate-spec-join.sh and in three hooks' prose, five files in all, none of them matching
# anything. Requiring `<!--` on the same line drops every one of them.
#
# FALSE-POSITIVE SET: measured over core/scripts/*.sh, scripts/*.sh, core/hooks/*.sh,
# core/git-hooks/* and .githooks/* -- FOUR hits, all four inside the owner, ZERO elsewhere.
# Two of the owner's four are its real regexes and two are the remediation sentence it prints;
# both stay, because the owner is the file allowed to carry them. The positive control is that
# the owner MUST be in the set: an arm that finds the owner clean is scanning nothing.
# THE OPENER LITERAL IS ASSEMBLED, NOT WRITTEN. Spelled out, this arm's own grep line
# carries both tokens and the arm convicts itself -- measured, it did. Building the literal
# from two halves keeps the source line below the arm's own grammar without weakening it.
i97_open="$(printf '<!%s' '--')"
i97_owner="core/scripts/validate-locked-anchor.sh"
i97_files=""
for _d in "$REPO_ROOT"/core/scripts/*.sh "$REPO_ROOT"/scripts/*.sh "$REPO_ROOT"/core/hooks/*.sh \
          "$REPO_ROOT"/core/git-hooks/* "$REPO_ROOT"/.githooks/*; do
  [ -f "$_d" ] || continue
  i97_files="$i97_files $_d"
done
if [ -z "$i97_files" ]; then
  err "I97 found no shipped scripts to scan. A scan over nothing reports clean, which is the shape this check exists to end."
else
  # ONE FORK FOR THE WHOLE SCAN. This validator's fork count IS the suite's wall clock --
  # `validator-fork-budget` is a fixture, not a guideline -- and this arm was measured three
  # ways before it landed: a per-file loop of four commands over ~60 files cost 240 forks and
  # put the budget 344 OVER; one grep pass plus two filters and a sed cost 4 and left it 1
  # over; this awk costs 1. EVERY hit line carries its own path, because grep -n emits one
  # line per hit and labelling the BLOCK rather than the line is how the owner's own four
  # lines first read as four violations. Path stripping is index/substr rather than a
  # dynamic regex, so a root containing a regex metacharacter cannot silently mis-strip.
  i97_all="$(awk -v root="$REPO_ROOT/" -v open="$i97_open" '
    index($0, "LOCKED_REQUIREMENTS") == 0 { next }
    index($0, open) == 0 { next }
    { s = $0; sub(/^[ \t]+/, "", s); if (substr(s, 1, 1) == "#") next
      p = FILENAME; if (index(p, root) == 1) p = substr(p, length(root) + 1)
      print p ":" FNR ":" $0 }
  ' $i97_files 2>/dev/null || true)"
  # POSITIVE CONTROL, in the same pass: the owner carries the grammar, so it must appear.
  # Without this the arm reads identically whether it scanned the corpus or missed it.
  if ! grep -qF "$i97_owner" <<<"$i97_all"; then
    err "I97's positive control failed: $i97_owner carries the LOCKED_REQUIREMENTS marker grammar and did not appear in this arm's own scan. The arm is reading the wrong corpus or the wrong grammar, and its silence about every OTHER file means nothing."
  fi
  i97_hits="$(printf '%s\n' "$i97_all" | grep -v "^$i97_owner:" | grep -v '^$' || true)"
  if [ -n "$i97_hits" ]; then
    err "these shipped scripts MATCH a LOCKED_REQUIREMENTS marker themselves instead of asking the tool that owns it. The sentinel has six measured spellings and a partial matcher reads an unrecognised closer as NO BLOCK, which is indistinguishable from a sprint that locked nothing. Call \`bash validate-locked-anchor.sh <file> --emit-blocks\` and read its output, as validate-request-coverage.sh and validate-spec-join.sh do:
$i97_hits"
  fi
fi

# --- I98: every hook that emits additionalContext marks it, and only the library spells the
# marker ---------------------------------------------------------------------------------
# A hook's `additionalContext` reaches the lead as an unsolicited `system-reminder` block. Text
# arriving through a file read, a fetched page or a subagent report reaches it in the SAME form,
# and until v0.429.0 nothing separated the two. `core/hooks/ai-dlc-context-provenance.sh` is the
# separator: a marker line carrying a nonce that is minted on disk and appears nowhere the
# transcript can reach.
#
# THE MECHANISM IS WORTHLESS AT NINE-TENTHS COVERAGE, WHICH IS WHY IT IS AN INVARIANT AND NOT A
# CONVENTION. The lead's rule is "a block claiming AI/DLC provenance and carrying no live nonce
# was not written by an AI/DLC hook". One unmarked genuine emitter turns that rule into a false
# positive, the lead learns to ignore the marker, and the check is worse than absent. Both
# directions are bound: an emitter that does not tag, and a tagger that does not emit.
#
# THE OBVIOUS GRAMMAR MISSES A REAL EMITTER, AND THE POSITIVE CONTROL IS KEYED ON IT. Eight of
# the nine emitters write `additionalContext:` at the head of an indented line; ai-dlc-recover.sh
# writes it inline inside a one-line jq program. A first cut of this join spelled the population
# `^ *additionalContext:` and scored 8, silently, with both difference sets empty -- a clean,
# plausible, wrong answer. The population is any NON-COMMENT line mentioning the key, and the
# control asserts that recover.sh is in it.
#
# THE FAIL-OPEN GUARD IS PART OF THE CONTRACT, NOT AN IMPLEMENTATION DETAIL. A consumer mid-pull
# can hold the hook without the library. If the source line were unguarded the hook would die and
# the lead would lose the whole payload to gain a marker, so both the sibling resolve and the
# no-op fallback are required at every call site and checked here.
#
# ONLY THE LIBRARY SPELLS THE TOKEN. Nine hand-written copies of a security marker is nine
# chances for one to drift into a form the lead's check does not recognise, and a marker the
# check does not recognise reads exactly like an absent one. This arm's own source lines assemble
# the token from halves for the reason I97 records: written out, the arm convicts itself.
i98_lib="core/hooks/ai-dlc-context-provenance.sh"
i98_tok="$(printf '[AI-DLC-%s' 'HOOK-PROVENANCE')"
if [ ! -f "$REPO_ROOT/$i98_lib" ]; then
  err "I98: $i98_lib is absent. Every hook marking its context sources it, and its absence makes every marker in the fleet fall back to the silent no-op -- which reads to the lead exactly like a forged block."
elif ! grep -q '^ai_dlc_provenance_tag()' "$REPO_ROOT/$i98_lib"; then
  err "I98: $i98_lib does not define ai_dlc_provenance_tag at column 0. Every call site's fail-open fallback would then define a no-op instead, and the whole fleet would emit unmarked context while this arm's file-existence check stayed green."
else
  # ONE AWK PASS FOR THE WHOLE FLEET. This validator's fork count is the suite's wall clock.
  i98_files=""
  for _f in "$REPO_ROOT"/core/hooks/*.sh; do
    [ -f "$_f" ] || continue
    case "$_f" in *"/${i98_lib##*/}") continue ;; esac
    i98_files="$i98_files $_f"
  done
  if [ -z "$i98_files" ]; then
    err "I98 found no hooks under core/hooks/ to scan. A scan over nothing reports clean, which is the shape this check exists to end."
  else
    i98_all="$(awk -v root="$REPO_ROOT/" -v tok="$i98_tok" '
      function rel(p) { return (index(p, root) == 1) ? substr(p, length(root) + 1) : p }
      FNR == 1 { if (f != "") flush(); f = FILENAME; e = 0; t = 0; r = 0; b = 0; k = 0; d = 0 }
      { s = $0; sub(/^[ \t]+/, "", s); if (substr(s, 1, 1) == "#") next }
      index($0, "additionalContext") > 0 { e = 1 }
      index($0, "ai_dlc_provenance_wrap ") > 0 { t = 1 }
      index($0, "ai-dlc-context-provenance.sh") > 0 && index($0, "BASH_SOURCE") > 0 { r = 1 }
      index($0, "ai_dlc_provenance_wrap() { printf") > 0 { b = 1 }
      index($0, tok) > 0 { k = 1 }
      index($0, "ai_dlc_provenance_tag ") > 0 { d = 1 }
      END { if (f != "") flush() }
      function flush() { printf "%s\t%d%d%d%d%d%d\n", rel(f), e, t, r, b, k, d }
    ' $i98_files 2>/dev/null || true)"
    # POSITIVE CONTROL: the inline-jq emitter must be in the population. Without it this arm
    # reads identically whether its grammar can spell every emitter or only the tidy eight.
    if ! grep -q '^core/hooks/ai-dlc-recover\.sh	1' <<<"$i98_all"; then
      err "I98's positive control failed: core/hooks/ai-dlc-recover.sh emits additionalContext from an INLINE jq program and this arm did not score it as an emitter. The grammar has narrowed to the indented-key form, so every difference set below is a statement about eight files, not nine."
    fi
    i98_untagged="$(awk -F'\t' '$2 ~ /^10/ {print "    " $1}' <<<"$i98_all")"
    i98_unemit="$(awk -F'\t' '$2 ~ /^01/ {print "    " $1}' <<<"$i98_all")"
    i98_unguarded="$(awk -F'\t' '$2 ~ /^.1/ && substr($2,3,2) != "11" {print "    " $1}' <<<"$i98_all")"
    i98_spells="$(awk -F'\t' 'substr($2,5,1) == "1" {print "    " $1}' <<<"$i98_all")"
    i98_direct="$(awk -F'\t' '$2 ~ /1$/ {print "    " $1}' <<<"$i98_all")"
    [ -n "$i98_untagged" ] && err "I98: these hooks emit additionalContext WITHOUT routing it through ai_dlc_provenance_tag. The lead's rule is that an AI/DLC block carries a live nonce, so an unmarked genuine emitter is a false positive against that rule -- and a provenance check the lead learns to distrust is worse than none:
$i98_untagged"
    [ -n "$i98_unemit" ] && err "I98: these hooks call ai_dlc_provenance_tag and emit no additionalContext. Either the emission was removed and the marker left behind, or the marker is being written somewhere it cannot reach the lead. Both leave a rotation of the nonce with no reader:
$i98_unemit"
    [ -n "$i98_unguarded" ] && err "I98: these hooks call ai_dlc_provenance_tag without BOTH halves of the fail-open guard -- the sibling BASH_SOURCE resolve and the \`ai_dlc_provenance_tag() { :; }\` fallback. A consumer mid-pull can hold the hook without the library, and an unguarded call site then kills the hook: the lead loses the entire payload in exchange for a marker:
$i98_unguarded"
    [ -n "$i98_spells" ] && err "I98: these hooks spell the provenance marker token themselves instead of calling the library. Nine hand-written copies of a security marker is nine chances for one to drift into a form the lead's check does not recognise, and an unrecognised marker reads exactly like an absent one. Call ai_dlc_provenance_wrap:
$i98_spells"
    [ -n "$i98_direct" ] && err "I98: these hooks call ai_dlc_provenance_tag DIRECTLY instead of ai_dlc_provenance_wrap. Command substitution strips trailing newlines, so \`\$(ai_dlc_provenance_tag ...)\$body\` glues the body onto the marker's own line -- measured, a line-anchored marker match scored 0 on a real PreToolUse emission and 1 on the library's own output. The contract the lead reads says the block OPENS WITH THE MARKER LINE, so that spelling makes the check the contract describes fail on correct output. The wrap owns the newline; this arm exists because the affordance to get it wrong is what got it wrong:
$i98_direct"
  fi
fi

# --- I16: runtime-pipeline prose must cite CONSUMER paths, never `core/`-prefixed ones.
# install.sh maps core/<x> -> .claude/<x>, but that governs where files LAND, not path
# references in the prose INSIDE them. So installed core kept citing the distribution's own
# layout, which resolves nowhere at any consumer: Check 19 sent the reviewer to
# `core/team-roles/code-reviewer.md` for the Self-Discrimination Map, a dead path.
#
# Not cosmetic. That one unsubstituted ref is the only legitimate reason a consumer's Check-19
# extension forked from core at all — it localized the path, and in forking silently dropped
# core's ~28-line core-path wiring-citation clause. One dead link cost a live gate rule.
#
# DERIVE the directory list from core/*/ on disk. The hand-listed five-directory set this bug
# was first reported with already omitted four live subtrees (schemas, fixtures, ci-templates,
# git-hooks) — the same rot I8 exists to catch.
#
# Scope is the RUNTIME pipeline only. `core/skills/ai-dlc-update/**` reasons about the
# distribution layout by design (comparing core/ to .claude/), fixtures build real core/ trees
# on disk, and enforcement-map.yaml's `core/scripts/...` values are DATA this very script greps
# in that exact shape at I9. Markdown-only + the core-manifest exclusion keeps all of them out.
core_dirs="$( { for _d in "$REPO_ROOT"/core/*/; do _d="${_d%/}"; [ -d "$_d" ] || continue; printf '%s\n' "${_d##*/}"; done; } | sort | paste -sd'|' -)"
if [ -z "$core_dirs" ]; then
  err "I16 derived an EMPTY core/ directory list — the prose-path check just went vacuous and would pass over any dead citation. Expected core/*/ subtrees to exist."
else
  while IFS= read -r hit; do
    [ -n "$hit" ] || continue
    err "runtime-pipeline prose cites a distribution path that does not exist at any consumer: ${hit}. install.sh maps core/<x> -> .claude/<x>, so an installed file citing 'core/...' is a dead link for every reader. Cite the consumer path (e.g. '.claude/team-roles/qa.md' — core's own convention, ~29 uses) or a bare filename."
  done < <(find "$REPO_ROOT/core/skills/ai-dlc" "$REPO_ROOT/core/team-roles" -name '*.md' -type f \
             ! -name 'core-manifest.md' 2>/dev/null \
           | sort \
           | xargs grep -InE "core/(${core_dirs})/" 2>/dev/null \
           | sed "s|^$REPO_ROOT/||" | cut -c1-160)
fi

# --- Fixture root-resolution depth: a seed that hand-resolves the repo root must use the
# SAME `$HERE/../../..` depth for BOTH layouts. A fixture lives at `core/fixtures/<name>/`
# upstream and `tests/fixtures/<name>/` in a consumer (install.sh's map) — BOTH exactly three
# dirs below root. A seed that resolves its consumer branch with `$HERE/../..` (two dirs) lands
# at `tests/` in a consumer, never finds its script/schema, and every seed dies with "not found
# in either layout" → the consumer's pre-push fixture suite FAILS against tooling that is
# correct in the distribution. This bit eight fixtures at once (the distribution takes the
# other branch, so it never exercised the buggy one — the distribution is not a consumer).
# Assert both cd-depths are three, so the next copy-paste cannot re-introduce it.
# ONE grep over every seed, not a grep+sed pair per fixture. `-H` keeps the filename so the
# error can still name its fixture, and grep walks its arguments in glob order and each file
# in line order -- the same traversal the per-file loop made, so the findings and their order
# are unchanged.
while IFS= read -r hit; do
  [ -n "$hit" ] || continue
  s="${hit%%:*}"; depth="${hit#*\$HERE/}"
  [ "$depth" = "../../.." ] || { d="${s%/seed.sh}"; err "fixture '${d##*/}' seed resolves a repo-root var with depth '\$HERE/$depth' — must be '\$HERE/../../..' (three dirs below root, matching BOTH core/fixtures/<name>/ and tests/fixtures/<name>/). A shallower depth passes in the distribution and fails in every consumer's pre-push."; }
done < <(grep -oHE '[DC]_ROOT="\$\(cd "\$HERE/(\.\./)*\.\.' "$REPO_ROOT"/core/fixtures/*/seed.sh 2>/dev/null)

# --- Audit-anchors template is BOUND to its canonical schema. The housekeeping schema used to
# live in two places (this template + each project's live header) with nothing comparing them;
# they drifted (the template went stale, missing `audit_window`). Now the schema is canonical in
# core/schemas/audit-anchors.json, the template's header is RENDERED from it, and the entry
# validator loads it. Assert the shipped template still passes its own validator, so the template
# cannot silently re-stale from the schema.
AA_VALIDATOR="$REPO_ROOT/core/scripts/validate-audit-anchors.sh"
AA_TEMPLATE="$REPO_ROOT/templates/audit-anchors.md.template"
if [ -f "$AA_VALIDATOR" ] && [ -f "$AA_TEMPLATE" ]; then
  bash "$AA_VALIDATOR" "$AA_TEMPLATE" >/dev/null 2>&1 \
    || err "templates/audit-anchors.md.template no longer matches core/schemas/audit-anchors.json (header drift or a malformed bootstrap entry). Re-render its header with 'core/scripts/validate-audit-anchors.sh --render' and fix the entry — the template must never drift from the canonical schema again."
fi

# --- I11: the convergence-cycle scope list is DERIVED, not remembered ---------
# THREE SETS MUST BE ONE SET:
#   (a) steps whose file dispatches an adversarial REVIEW  (they run a convergence cycle)
#   (b) steps whose file references the adversarial REPAIR dispatch (a remediator repairs;
#       the LEAD must not — it is the most context-saturated agent in the pipeline, which is
#       the whole reason the remediator role exists)
#   (c) steps named in Check 24's Scope sentence            (a gate reads the verdict)
#
# A step in (a) but not (c) runs an unbounded convergence loop that NO GATE ADJUDICATES —
# and a loop nobody adjudicates reads exactly like a loop that converged. A step in (a) but
# not (b) has its own author repairing its own artifact, which is the failure the remediator
# was created to end.
#
# This list was hand-maintained and it rotted TWICE. v0.58.0 caught doc-repair-backfill and
# sprint-review-next running unadjudicated cycles and added them to Check 24's scope. The
# same sweep walked straight past carry-over-evaluation, which was running one too — Rule 8
# binds it ("per planning artifact"), its step file never said so, and the reference consumer
# ran a 2-pass cycle there with the lead repairing and no gate reading the verdict. The sweep
# missed it for exactly the reason I8's site table missed core/git-hooks/: the list was
# hand-maintained, so the check had no row for it, and a check that cannot fire reads exactly
# like a check that passed. Derive the list. Never hand-maintain it.
STEPS_DIR="$REPO_ROOT/core/skills/ai-dlc/steps"
if [ -d "$STEPS_DIR" ]; then
  # The python goes to a temp FILE, not a heredoc inside $( ). On bash 3.2 (macOS, the
  # floor this repo targets) a heredoc nested in a command substitution has its body
  # scanned for shell quotes BEFORE the heredoc is processed -- so a lone apostrophe in a
  # python comment ("Check 24's scope") is read as an opening quote and the whole script
  # fails to parse. Top-level heredocs are fine; nested ones are not.
  I11_PY="$(mktemp)"
  cat > "$I11_PY" <<'I11EOF'
import os, re, sys
steps_dir, gv = sys.argv[1], sys.argv[2]

def collapse(p):
    # The procedure names WRAP across lines in the step files (Adversarial review /
    # dispatch). A line-oriented grep misses them, and a check that cannot see the thing
    # it checks reads exactly like a check that passed. Collapse whitespace first.
    return re.sub(r"\s+", " ", open(p, encoding="utf-8").read())

steps = {}
for fn in sorted(os.listdir(steps_dir)):
    if not fn.endswith(".md") or fn.startswith("_"):
        continue
    steps[fn[:-3]] = collapse(os.path.join(steps_dir, fn))

review = set(n for n, t in steps.items() if "Adversarial review dispatch" in t)
repair = set(n for n, t in steps.items() if "Adversarial repair dispatch" in t)

# Check 24 Scope sentence. Only names that are REAL step files count -- the sentence also
# backticks `lightweight`, which is an intensity, not a step.
gvt = open(gv, encoding="utf-8").read()
m = re.search(r"^### 24\.(.*?)^### ", gvt, re.S | re.M)
scope = set()
if m:
    sm = re.search(r"Those steps are:(.*?)\n\n", m.group(1), re.S)
    if sm:
        scope = set(t for t in re.findall(r"`([a-z-]+)`", sm.group(1)) if t in steps)

def emit(names, msg):
    if names:
        sys.stdout.write("ERR\t" + " ".join(sorted(names)) + "\t" + msg + "\n")

emit(review - scope,
     "step(s) run an adversarial convergence cycle but are ABSENT from Check 24 scope -- the loop is adjudicated by nobody, which reads exactly like a loop that converged")
emit(scope - review,
     "Check 24 scope names step(s) that dispatch no adversarial review -- a stale scope entry makes the check self-skip on a gate it claims to cover")
emit(review - repair,
     "step(s) dispatch an adversarial REVIEW but never reference the adversarial REPAIR dispatch -- the lead will repair its own artifact, which is the failure the remediator role exists to end")
I11EOF
  I11_OUT="$(python3 "$I11_PY" "$STEPS_DIR" "$GV")"
  rm -f "$I11_PY"
  while IFS="$(printf '\t')" read -r tag names msg; do
    [ "$tag" = "ERR" ] || continue
    err "$msg: $names"
  done <<EOF
$I11_OUT
EOF
fi

# --- I17: apply.sh's runtime composition writes where install.sh writes ---------
# The THIRD writer. install.sh is not the only thing that puts core/ files into a
# consumer — `reconcile/preclassify.sh`'s map_consumer() does too, on every pull, and
# the two must agree on the destination or the consumer gets two copies at two paths
# and the live one goes stale. They HAD diverged: map_consumer had no `core/fixtures/`
# case, so the `core/*` catch-all filed fixtures under `.claude/fixtures/` while
# install.sh writes `tests/fixtures/` — the only path gate-validation and H1 reference.
# Evaluate the real function rather than trusting a grep of it.
PRECLASS="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/preclassify.sh"
if [ -f "$PRECLASS" ]; then
  APPLY_SH="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"
  # <core dir>|<the destination install.sh writes>. Every core/ subtree the installer
  # ALSO places must be listed, or the catch-all silently invents a second home for it.
  # Three entries here were live bugs: fixtures landed in .claude/fixtures/ (dead, while
  # H1 reads tests/fixtures/), ci-templates in .claude/ci-templates/ (dead, while
  # workflows run from .github/workflows/ — which is why a real consumer's CI gates sat
  # dormant and never once fired), and git-hooks in .claude/git-hooks/ (dead, while
  # install.sh writes .githooks/ — so v0.53.0's pre-push gate, the CI replacement, reached
  # the reference consumer at a path no runner, no git config, and no script reads).
  #
  # THE TABLE IS NOW BOUND AT BOTH ENDS, AND THAT IS THE POINT. Listing sites by hand is
  # what let git-hooks through: the check passed because the row was simply absent, and a
  # check that cannot fire reads exactly like a check that passed. So:
  #   (a) COMPLETENESS — every core/<dir>/ on disk must have a row here. A new subtree with
  #       no row is an ERROR, not a silent fall-through to the `core/*` catch-all.
  #   (b) AGREEMENT    — map_consumer() must send each subtree to its stated destination.
  #   (c) INSTALLER    — the stated destination must actually appear in install.sh, so a
  #       row cannot be satisfied by writing a destination the installer never uses.
  SITES_TABLE="$(cat <<'SITES'
ci-templates|.github/workflows
fixtures|tests/fixtures
git-hooks|.githooks
schemas|.claude/schemas
rules|.claude/rules
hooks|.claude/hooks
scripts|scripts/ai-dlc
session-driver|.claude/session-driver
skills|.claude/skills
team-roles|.claude/team-roles
SITES
)"
  # EVERY ROW'S ANSWER COMES FROM ONE `bash -c`, AND EACH ROW STILL GETS A CLEAN NAMESPACE.
  # The two functions are extracted ONCE, as the shipped text, and handed to that bash as
  # arguments; nothing from this script's own scope is defined in it. Each row is evaluated
  # in its own `$( )` subshell that evals the text afresh, so a function that wrote state
  # could not carry it into the next row, and a maps row never sees apply.sh's text — a
  # broken apply.sh cannot manufacture agreement findings against map_consumer(). The bash
  # prints one record per row, `<tagged argument><TAB><answer>`, newlines in an answer
  # flattened to a literal `\n` so a multi-line answer cannot pass on its first line. A row
  # with no record reads as an empty answer and is reported against ITSELF by the loop
  # below, and a batch that returned fewer records than it was given is its own finding:
  # a bash that died partway must never read as the rows after it passing.
  I17_NL='
'
  I17_TAB='	'
  I17_MC_TEXT="$(awk '/^map_consumer\(\) \{/,/^\}/' "$PRECLASS")"
  I17_CP_TEXT=""
  [ -f "$APPLY_SH" ] && I17_CP_TEXT="$(awk '/^consumer_path\(\) \{/,/^\}/' "$APPLY_SH")"
  # I17's probe. Compose the two functions exactly as apply.sh does at runtime — map_consumer
  # from preclassify, consumer_path from apply — and evaluate the result. Composing rather
  # than grepping means this stays honest whether apply.sh delegates (as it must) or someone
  # reintroduces a private case list: either way we measure where a real path LANDS.
  # The probe's argument is also the team-roles row's argument in the loop below, so that row
  # reads the probe's answer rather than evaluating the identical call a second time: same
  # text, same environment, a function of its argument and two files neither call writes.
  APPLIES_TO_PROBE_ARG='team-roles/PROBE'
  # The probe first, then every map_consumer row, then every consumer_path row: the LAST record
  # the bash prints is the last table row's consumer_path answer, so a bash that dies there loses
  # exactly one row, and the shortfall finding is the only thing beside that row's own report.
  I17_ARGS=()
  I17_AROWS=()
  [ -f "$APPLY_SH" ] && I17_ARGS+=("A $APPLIES_TO_PROBE_ARG")
  while IFS='|' read -r cdir dest; do
    [ -n "$cdir" ] || continue
    [ -d "$REPO_ROOT/core/$cdir" ] || continue
    I17_ARGS+=("M core/$cdir/PROBE")
    [ -f "$APPLY_SH" ] && [ "$cdir/PROBE" != "$APPLIES_TO_PROBE_ARG" ] && I17_AROWS+=("A $cdir/PROBE")
  done <<< "$SITES_TABLE"
  I17_ARGS+=(${I17_AROWS[@]+"${I17_AROWS[@]}"})
  I17_WANT=${#I17_ARGS[@]}
  I17_OUT=""
  if [ "$I17_WANT" -gt 0 ]; then
    I17_OUT="$(bash -c '
__i17_mc=$1; __i17_cp=$2; shift 2
__i17_nl="
"
for __i17_q in "$@"; do
  case $__i17_q in
    "M "*) __i17_v=$(CONS=/nonexistent; eval "$__i17_mc"; map_consumer "${__i17_q#M }") ;;
    "A "*) __i17_v=$(CONSUMER=/nonexistent-consumer; eval "$__i17_mc"; eval "$__i17_cp"; consumer_path "${__i17_q#A }") ;;
    *) continue ;;
  esac
  printf "%s\t%s\n" "$__i17_q" "${__i17_v//"$__i17_nl"/\\n}"
done' i17-sites "$I17_MC_TEXT" "$I17_CP_TEXT" "${I17_ARGS[@]}" </dev/null 2>/dev/null)"
  fi
  # i17_answer <tagged argument> — that row's answer into I17_GOT, by key; 1 when the batch
  # printed no record for it. Parameter expansion only, so a lookup starts nothing.
  i17_answer() {
    local s="$I17_NL$I17_OUT$I17_NL"
    case "$s" in
      *"$I17_NL$1$I17_TAB"*) ;;
      *) I17_GOT=""; return 1 ;;
    esac
    s="${s#*"$I17_NL$1$I17_TAB"}"
    I17_GOT="${s%%"$I17_NL"*}"
  }
  I17_HAVE=0
  for I17_Q in ${I17_ARGS[@]+"${I17_ARGS[@]}"}; do
    i17_answer "$I17_Q" && I17_HAVE=$((I17_HAVE + 1))
  done
  APPLIES_TO_OK=""
  if [ -f "$APPLY_SH" ]; then
    i17_answer "A $APPLIES_TO_PROBE_ARG"
    APPLIES_TO_PROBE_GOT="$I17_GOT"
    if [ -n "$APPLIES_TO_PROBE_GOT" ]; then
      APPLIES_TO_OK=yes
    else
      err "I17 could not evaluate apply.sh's consumer_path() — the check that binds the pull's WRITER to install.sh just went vacuous, and a vacuous check reads exactly like a passing one. Expected 'consumer_path() {' in $APPLY_SH and 'map_consumer() {' in $PRECLASS, each with its closing brace in column 0."
    fi
  fi
  # (a) Completeness: every core/<dir>/ on disk is accounted for.
  for d in "$REPO_ROOT"/core/*/; do
    [ -d "$d" ] || continue
    cdir="${d%/}"; cdir="${cdir##*/}"
    grep -q "^${cdir}|" <<<"$SITES_TABLE" || err "core/${cdir}/ has no destination row in I8's site table. map_consumer()'s \`core/*\` catch-all will file it under '.claude/${cdir}/' — add a row stating where install.sh actually writes it (or '.claude/${cdir}' if the catch-all is right). This is the check core/git-hooks/ slipped past by being absent."
  done
  # (b) Agreement + (c) installer binding.
  while IFS='|' read -r cdir dest; do
    [ -n "$cdir" ] || continue
    [ -d "$REPO_ROOT/core/$cdir" ] || continue
    i17_answer "M core/$cdir/PROBE"; got="$I17_GOT"
    [ "$got" = "$dest/PROBE" ] || err "the pull and the installer disagree on where core/$cdir/ goes: map_consumer() sends it to '$got', install.sh writes '$dest/'. The consumer gets two copies at two paths, and the one the pull keeps fresh is not the one anything reads."
    # Anchored at a path boundary, deliberately. A bare substring match is satisfied by
    # any destination that merely STARTS with this one (`.githooks-REMOVED` contains
    # `.githooks`), so the row would stay green against an installer that no longer
    # writes it — the check would be as hand-wavy as the list it replaced.
    dest_re="$(printf '%s' "$dest" | sed 's/[][\.^$*+?(){}|]/\\&/g')"
    grep -qE '\$PROJECT_ROOT/'"$dest_re"'([/"]|$)' "$REPO_ROOT/scripts/install.sh" || err "I8's site table says core/$cdir/ goes to '$dest/', but install.sh never writes \$PROJECT_ROOT/$dest. Either the row is wrong or the installer stopped shipping it."
    # (d) I17 — THE WRITER. map_consumer() only CLASSIFIES; on a pull, reconcile/apply.sh is
    # the thing that actually places files, and it was bound to nothing. It carried its own
    # hand-listed copy of this table and omitted core/session-driver/, core/ci-templates/ and
    # core/git-hooks/ — which therefore never applied, while the same run re-stamped
    # .ai-dlc-version anyway. A consumer's stamp claimed a version its tree did not have.
    # session-driver hid for releases because its only delta was ever a mode bit install.sh
    # had already set. Evaluate the real composed function; a grep would not have caught it.
    if [ -n "$APPLIES_TO_OK" ]; then
      if [ "$cdir/PROBE" = "$APPLIES_TO_PROBE_ARG" ]; then
        got_a="$APPLIES_TO_PROBE_GOT"
      else
        i17_answer "A $cdir/PROBE"; got_a="$I17_GOT"
      fi
      [ "$got_a" = "/nonexistent-consumer/$dest/PROBE" ] || err "I17: reconcile/apply.sh — the thing that WRITES on a pull — sends core/$cdir/ to '${got_a:-<nothing>}', but I8's table and install.sh say '$dest/'. A subtree apply.sh cannot place is silently skipped while the run still re-stamps, leaving a consumer whose .ai-dlc-version claims a version its tree lacks. apply.sh must derive every path from preclassify.sh's map_consumer(), never from a private table."
    fi
  done <<< "$SITES_TABLE"
  # D7's scanned-against-listed guard; A72 in enforcement-map-derivations holds its exact finding count.
  [ "$I17_HAVE" -eq "$I17_WANT" ] || err "I17: the one bash that evaluates map_consumer() and consumer_path() for every site row answered $I17_HAVE of the $I17_WANT rows it was given — it died partway, and every row it never answered is reported above as its own finding. A short batch must never read as the rows after it passing."
fi

# --- I4: no dormant binding ---------------------------------------------------
# enforcer + ci_workflow file paths (distribution layout). Restricted to actual
# value lines (enforcer list items and ci_workflow: values) so prose/comment
# mentions of a path never register as a binding.
paths="$( {
  grep -oE '^      - core/(scripts|ci-templates)/[A-Za-z0-9._/-]+\.(sh|yml)' "$MAP" | sed -E 's/^      - //'
  grep -oE '^    ci_workflow: core/[A-Za-z0-9._/-]+\.yml' "$MAP" | sed -E 's/^    ci_workflow: //'
} | sort -u)"
for p in $paths; do
  [ -f "$REPO_ROOT/$p" ] || err "dormant binding: '$p' referenced in map but not on disk"
done
# fixtures: map uses consumer-runtime paths (tests/fixtures/<name>); upstream
# they live under core/fixtures/<name>. Resolve by basename.
fixtures="$(grep -oE 'tests/fixtures/[A-Za-z0-9._-]+' "$MAP" | sed -E 's#tests/fixtures/##' | sort -u)"
for d in $fixtures; do
  [ -d "$REPO_ROOT/core/fixtures/$d" ] || err "fixture '$d' named in map but missing under core/fixtures/"
done

# --- I9: every script class, top-level or per gate, declares WHERE it is invoked ---
# The map recorded `enforcer:` (WHO enforces a rule) on every entry and
# `call_sites:` (WHERE the enforcer is actually invoked) on ONE of them. So
# "Enforced by validate-X.sh" was a CLAIM, and nothing could tell a claim from a
# wiring. Measured on the reference consumer at v0.51.0:
#
#   validate-steering-budget.sh   11 real starvation violations, worst 10.0 min
#                                 -- invoked from NO gate. implementation.md:152
#                                 says "fails the gate on it"; that sentence was
#                                 false at every gate, in every phase.
#
# That is the mechanism behind three consecutive half-wired releases. A rule whose
# enforcer is called from nowhere is indistinguishable, in this file, from one
# called everywhere. I9 makes the difference representable and then required.
#
# Scope: the EFFECTIVE class: `adjudication: script`, or any `adjudication_by_gate` value of
# `script` (tag G below), so a per-gate script class nothing runs is a W1 finding too. An `llm`
# check is adjudicated by the lead
# READING gate-validation.md, so that file is inherently its call site; demanding
# a call_sites list there would be ceremony.
# ONE pass over the map, emitting a tagged stream, instead of re-awking the whole file
# once per check id and then forking sites_of()/enforcers_of() on each block. The three
# extractions below are the same three grammars the per-block helpers used, transcribed
# unchanged; what changes is that the map is read once rather than 41 times.
#
#   A<TAB>id<TAB>adjudication       first `    adjudication:` in the block
#   S<TAB>id<TAB>site               each `      - site:` inside `    call_sites:`
#   E<TAB>id<TAB>enforcer           each `      - core/(scripts|hooks)/...` line
#
# Emission order is the map's own order, so the ids, their enforcers and their sites are
# still visited in the sequence the old nested loops visited them and the errors below
# come out in the same order.
map_stream="$(awk '
  /^checks:/ { inck = 1 }
  inck && /^  - id:/ {
    id = $0; sub(/^  - id:[ ]*/, "", id); gsub(/"/, "", id); adj = ""; cs = 0; next
  }
  !inck { next }
  /^    call_sites:/ { cs = 1; next }
  cs && /^    [a-z_]+:/ { cs = 0 }
  cs && /^      - site:/ { v = $0; sub(/^      - site:[ ]*/, "", v); print "S\t" id "\t" v }
  /^    adjudication: [a-z]/ {
    if (adj == "") { a = $0; sub(/^    adjudication: /, "", a); sub(/[^a-z].*$/, "", a); adj = a; print "A\t" id "\t" adj }
  }
  /^    adjudication_by_gate:.*:[ ]*script[ ,}]/ { print "G\t" id "\tscript" }
  match($0, /^      - core\/(scripts|hooks)\/[A-Za-z0-9._-]+/) {
    e = substr($0, RSTART, RLENGTH); sub(/^      - /, "", e); print "E\t" id "\t" e
  }
' "$MAP")"

# Resolve a site's leading file token to a real path under the skill.
resolve_site_file() {
  case "$1" in
    SKILL.md*)            echo "$REPO_ROOT/core/skills/ai-dlc/SKILL.md" ;;
    enforcement-map.yaml*) echo "" ;;
    rule-bodies/*.md*)    echo "$REPO_ROOT/core/skills/ai-dlc/${1%%[ ]*}" ;;
    *.md*)                echo "$REPO_ROOT/core/skills/ai-dlc/steps/${1%%[ ]*}" ;;
    *)                    echo "" ;;
  esac
}

w2_cache=""
i9_entry() { # i9_entry <id> <adjudication> ; reads $sites and $enfs
  local blk_id="$1" adj="$2"
  [ -n "$blk_id" ] || return 0
  [ "$adj" = "script" ] || return 0

  # W1 -- a script enforcer with no declared call site.
  if [ -z "$sites" ]; then
    err "enforcement-map entry '$blk_id' is adjudication:script but declares NO call_sites (its class is script top-level or in adjudication_by_gate). Its enforcer may be invoked from nowhere and nothing would notice — this is exactly how validate-steering-budget.sh came to guard 11 live violations from zero gates. Declare where it runs, with a posture."
    return 0
  fi

  # W2 -- a declared call site must at least NAME the enforcer in the file it
  # points at. This catches a fictional site: an entry claiming to run at a step
  # whose file has never heard of the script.
  #
  # What W2 deliberately does NOT do, stated so nobody reads it as covered: it
  # cannot distinguish an INVOCATION from a PROSE MENTION. `retro.md:882` is a real
  # indented command; `implementation.md:152` ("validate-steering-budget.sh fails
  # the gate") is a sentence that was false for every gate that ever ran -- and a
  # basename grep passes both. Telling them apart means parsing English, and a
  # heuristic that fails closed on a legitimate new phrasing is an unpassable gate,
  # which gets turned off.
  #
  # The teeth are therefore in W1 + the `posture:` field, not here: an author must
  # WRITE DOWN where the enforcer runs and what happens when it fails, and that
  # declaration is reviewable. W2 only stops the declaration from naming a file
  # that does not know the script exists.
  #
  # Accept the bare form (`scripts/validate-X.sh`) and the verdict.sh wrapper
  # (`verdict.sh validate-X`), which is how gate-validation.md legitimately invokes
  # artifact-budget -- a basename-only grep misses the wrapped call entirely.
  local enf base stem site f hit
  for enf in $enfs; do
    base="${enf##*/}"
    stem="${base%.sh}"
    case "$enf" in core/hooks/*) continue ;; esac   # hooks are wired in settings, not step files
    while IFS= read -r site; do
      [ -n "$site" ] || continue
      f="$(resolve_site_file "$site")"
      [ -n "$f" ] || continue
      if [ ! -f "$f" ]; then
        err "entry '$blk_id' names call site '$site', but $f does not exist"
        continue
      fi
      # The same (file, enforcer) pair recurs across entries -- gate-validation.md is the
      # site for most of the catalog -- so the answer is remembered rather than re-grepped.
      # The predicate is unchanged; only the number of times it is evaluated is. The cache
      # is keyed on both halves, so it cannot answer for a pair it was not asked about.
      case "$w2_cache" in
        *"|$f|$base|y|"*) hit=y ;;
        *"|$f|$base|n|"*) hit=n ;;
        *) if grep -qE "(${base}|verdict\.sh ${stem}\b)" "$f"; then hit=y; else hit=n; fi
           w2_cache="$w2_cache|$f|$base|$hit|" ;;
      esac
      if [ "$hit" = n ]; then
        err "entry '$blk_id' declares call site '$site', but ${f##*/} never mentions ${base} (nor 'verdict.sh ${stem}'). The site is fictional: the file it names has never heard of the enforcer."
      fi
    done <<SITES
$sites
SITES
  done
}

# Walk the tagged stream once, flushing each id's accumulated block when the id changes.
cur=""; cur_adj=""; cur_byg=""; sites=""; enfs=""
while IFS="$(printf '\t')" read -r i9_tag i9_id i9_val; do
  [ -n "$i9_tag" ] || continue
  if [ "$i9_id" != "$cur" ]; then
    [ -n "$cur" ] && i9_entry "$cur" "${cur_byg:-$cur_adj}"
    cur="$i9_id"; cur_adj=""; cur_byg=""; sites=""; enfs=""
  fi
  case "$i9_tag" in
    A) cur_adj="$i9_val" ;;
    G) cur_byg="$i9_val" ;;
    S) sites="${sites:+$sites
}$i9_val" ;;
    E) enfs="${enfs:+$enfs
}$i9_val" ;;
  esac
done <<STREAM
$map_stream
STREAM
[ -n "$cur" ] && i9_entry "$cur" "${cur_byg:-$cur_adj}"

# --- I5: core_manifest copies in sync (prefix-normalized) --------------------
# norm_core_manifest() is defined above I8, which needs it too. One definition.
# The ai-dlc-update copy is TWO blocks: reconcile/setup-sites.md holds every non-fixture entry
# and the skill-root fixture-manifest.md every `core/fixtures/<name>/**` one, so a new shipping
# fixture's append changes no reconcile-engine file. The union is compared, and the PARTITION is
# held too -- without it a fixture line re-added to setup-sites.md (and dropped from the other
# file) keeps the union equal and passes, re-creating exactly the cost the split removed. Builtin
# reads only: no fork per line.
cm="$(norm_core_manifest "$CORE_MANIFEST")"
ss="$(norm_core_manifest "$SETUP_SITES" "$FIXTURE_MANIFEST")"
if [ "$cm" != "$ss" ]; then
  err "core_manifest copies diverge (core-manifest.md vs reconcile/setup-sites.md + fixture-manifest.md):"
  diff <(printf '%s\n' "$cm") <(printf '%s\n' "$ss") >&2 || true
fi
# i5_part_scan <sites|fixman> <label>  < a file's text -- appends " <label>:<entry>" to $i5_part
# for every entry of its `core_manifest:` block that is in the wrong file. Reads stdin; the
# corpus feeds it the two files.
# Builtins only: `local`, `read`, `case`, `[`; a here-doc is staged by the shell itself, as at
# the `done <<EOF` loops above, so the corpus call does not fork.
i5_part_scan() {
  local i5_in=0 i5_l
  while IFS= read -r i5_l || [ -n "$i5_l" ]; do
    case "$i5_l" in
      core_manifest:*) i5_in=1; continue ;;
    esac
    [ "$i5_in" = 1 ] || continue
    case "$i5_l" in
      '  - '*) : ;;
      *) i5_in=0; continue ;;
    esac
    case "$1:${i5_l#  - }" in
      sites:core/fixtures/*) i5_part="${i5_part} $2:${i5_l#  - }" ;;
      fixman:core/fixtures/*) : ;;
      fixman:*) i5_part="${i5_part} $2:${i5_l#  - }" ;;
    esac
  done
}
i5_part=""
i5_part_scan sites setup-sites.md < "$SETUP_SITES"
i5_part_scan fixman fixture-manifest.md < "$FIXTURE_MANIFEST"
[ -n "$i5_part" ] && err "I5 the ai-dlc-update manifest partition is broken:${i5_part}. Fixture entries ('core/fixtures/<name>/**') belong in core/skills/ai-dlc-update/fixture-manifest.md and nothing else does; one in reconcile/setup-sites.md makes every new shipping fixture change a reconcile-engine file, which re-runs every fixture declaring that directory on a consumer pull."

# --- I43: the consumer machinery home is ONE string across every surface -------
# requires-arms: I5
# THE DEFECT. `scripts/ai-dlc-local/` was advertised in FIVE independent hand-written
# spellings and declared in none: the core-guard's deny text routes an author there,
# `reconcile/warn-shadowed-local-validators.sh` defaults `LOCAL_DIR` to it, two fixtures
# write into it, and core-manifest.md said it in prose. Nothing compared them. This is
# the affordance-is-the-defect shape -- the guard PROMISES a home, and the promise was
# the only thing holding the value. A rename in any one surface leaves the guard routing
# authors to a directory the reader never walks, and both halves stay green because each
# is internally consistent.
#
# BOTH DIRECTIONS, and the reverse one is the one that matters:
#   forward  no core file names a `scripts/ai-dlc*` path other than core's own
#            `scripts/ai-dlc` and the declared home. Catches a rename or a second home.
#   reverse  the declared home is actually named by the core-guard's deny text. A home
#            no affordance routes to is one no author finds, so the declaration would be
#            live, self-consistent, and reachable by nobody.
#
# The grammar is `scripts/ai-dlc[A-Za-z0-9_-]*` and its false-positive set over the whole
# distribution is EMPTY: exactly two tokens exist, `scripts/ai-dlc` (458 occurrences) and
# `scripts/ai-dlc-local` (14). Measured before this check was written, per CLAUDE.md.
cmh_decl() { # <file> -> the declared home, trailing slash stripped
  sed -n 's/^consumer_machinery_home:[[:space:]]*//p' "$1" | head -1 | sed 's#/*$##'
}
CMH="$(cmh_decl "$CORE_MANIFEST")"
CMH_SS="$(cmh_decl "$SETUP_SITES")"
CORE_SCRIPTS_HOME="$(printf '%s\n' "$cm" | grep -E '^scripts/[A-Za-z0-9_-]+/\*$' | sed 's#/\*$##' | head -1)"

if [ -z "$CMH" ] || [ -z "$CMH_SS" ]; then
  err "I43 could not read 'consumer_machinery_home:' from core-manifest.md and/or reconcile/setup-sites.md (got '${CMH:-<none>}' and '${CMH_SS:-<none>}'). Both copies are required: the core-guard routes authors to this path and reconcile/ cannot read core-manifest.md at runtime, so an absent declaration leaves the two ends bound by nothing while this check reports the same line as agreement."
elif [ "$CMH" != "$CMH_SS" ]; then
  err "I43 the consumer machinery home differs between its two declarations — core-manifest.md says '$CMH', reconcile/setup-sites.md says '$CMH_SS'. ai-dlc-update reads its own copy, everything else reads the manifest's, so the guard would route an author to one directory while the reader walks another."
elif [ -z "$CORE_SCRIPTS_HOME" ]; then
  err "I43 could not derive core's own scripts home from the core_manifest entries (expected one 'scripts/<dir>/*' glob). Without it the token scan below cannot tell core's directory from the consumer's, so every occurrence would read as a violation or none would."
else
  # Forward: every scripts/ai-dlc* token in a shipped core file is one of the two homes.
  cmh_bad="$(grep -rhoE 'scripts/ai-dlc[A-Za-z0-9_-]*' \
               "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" "$REPO_ROOT/.githooks" 2>/dev/null \
             | sort -u | grep -vxF "$CORE_SCRIPTS_HOME" | grep -vxF "$CMH" || true)"
  if [ -n "$cmh_bad" ]; then
    err "I43 shipped core file(s) name a scripts/ai-dlc* path that is neither core's own '$CORE_SCRIPTS_HOME' nor the declared consumer machinery home '$CMH': $(echo $cmh_bad). Either the home was renamed in one surface and not the declaration, or a second home was invented. Both leave the core-guard routing authors somewhere no reader walks. Offending file(s):"
    grep -rlE "$(printf '%s' "$cmh_bad" | paste -sd'|' -)" "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" "$REPO_ROOT/.githooks" 2>/dev/null >&2 || true
  fi
  # Zero guard on the forward scan: the grammar must still match core's own home
  # somewhere, or an extraction that stopped matching would report a clean scan.
  if ! grep -rqoE 'scripts/ai-dlc[A-Za-z0-9_-]*' "$REPO_ROOT/core" 2>/dev/null; then
    err "I43's token scan matched NOTHING under core/, not even core's own '$CORE_SCRIPTS_HOME'. The grammar or the search root has moved, and an empty scan passes the forward arm exactly like a clean tree."
  fi
  # Reverse: the guard's deny text must route an author to the declared home.
  CMH_GUARD="$REPO_ROOT/core/hooks/ai-dlc-core-guard.sh"
  if [ ! -f "$CMH_GUARD" ]; then
    err "I43 could not read the core-guard at $CMH_GUARD, so the reverse arm compared nothing. A missing guard is not a passing one."
  elif ! grep -qF "$CMH" "$CMH_GUARD"; then
    err "I43 the declared consumer machinery home '$CMH' appears nowhere in core/hooks/ai-dlc-core-guard.sh. The guard's deny text is the ONLY thing that routes an author to this directory when it refuses a write under core's own scripts home; a declared home nothing points at is an affordance no author ever finds, and it fails silently because the declaration itself stays internally consistent."
  fi
fi

# --- I43b: the TEMPLATES local home is one string across its three surfaces ----
# requires-arms: I43
# THE SAME DEFECT ONE DIRECTORY OVER, and it is here because `templates/` is the second
# shared directory and was the one with no escape hatch. `templates/*.md` claims every
# `.md` a consumer puts beside core's, so a consumer-authored template is `[core]`-owned
# by a GLOB against a file upstream has never held. Measured on the reference consumer:
# `templates/pvc-presentation-template.md`, authored there at 37b3d15c3, absent from every
# upstream commit (control: the sibling `templates/crosswalk.md` resolves 1). For such a
# file `retro.md` Step 4's disposition -- a [core] finding's remedy is a push candidate --
# names nothing that can be filed, while the consumer's pre-push blocks on the tier-1
# finding. The hatch is what makes that state unreachable rather than merely reported.
#
# THE BINDING IS OWED FOR I43'S OWN REASON. The guard restates the path as a LITERAL in
# its deny text; the manifest and reconcile/setup-sites.md declare it. Measured while
# building this: deleting `templates_local_home:` from the manifest left the guard still
# naming the directory, so the two ends were bound by nothing and each stayed internally
# consistent. Same three surfaces, same two directions as I43.
tlh_decl() { # <file> -> the declared templates home, trailing slash stripped
  sed -n 's/^templates_local_home:[[:space:]]*//p' "$1" | head -1 | sed 's#/*$##'
}
TLH="$(tlh_decl "$CORE_MANIFEST")"
TLH_SS="$(tlh_decl "$SETUP_SITES")"

if [ -z "$TLH" ] || [ -z "$TLH_SS" ]; then
  err "I43b could not read 'templates_local_home:' from core-manifest.md and/or reconcile/setup-sites.md (got '${TLH:-<none>}' and '${TLH_SS:-<none>}'). Both copies are required for the reason I43 states: the core-guard routes authors to this path and ai-dlc-update cannot read core-manifest.md at runtime. Without the declaration a consumer-authored template stays [core]-owned by the templates glob with no sanctioned destination, which is the unfixable-finding state the hatch exists to prevent."
elif [ "$TLH" != "$TLH_SS" ]; then
  err "I43b the templates local home differs between its two declarations — core-manifest.md says '$TLH', reconcile/setup-sites.md says '$TLH_SS'. ai-dlc-update reads its own copy and everything else reads the manifest's, so the guard would route a template author to one directory while the reader walks another."
else
  TLH_GUARD="$REPO_ROOT/core/hooks/ai-dlc-core-guard.sh"
  if [ ! -f "$TLH_GUARD" ]; then
    err "I43b could not read the core-guard at $TLH_GUARD, so the reverse arm compared nothing. A missing guard is not a passing one."
  elif ! grep -qF "$TLH" "$TLH_GUARD"; then
    err "I43b the declared templates local home '$TLH' appears nowhere in core/hooks/ai-dlc-core-guard.sh. That deny text is the ONLY thing that routes an author out of the core-owned templates directory; a declared home nothing points at is an affordance no author finds, and it fails silently because the declaration stays internally consistent on its own."
  fi
  # The forward direction: no shipped core file may invent a SECOND templates home.
  # The grammar is deliberately the same shape as I43's and its false-positive set is
  # measured below rather than assumed -- core's own `templates` and the declared home
  # are the only two tokens, and the zero guard proves the scan can still see core's.
  TLH_BASE="${TLH##*/}"
  tlh_bad="$(grep -rhoE 'skills/ai-dlc/templates[A-Za-z0-9_-]*' \
               "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" "$REPO_ROOT/.githooks" 2>/dev/null \
             | sort -u | grep -vxF 'skills/ai-dlc/templates' | grep -vxF "skills/ai-dlc/$TLH_BASE" || true)"
  if [ -n "$tlh_bad" ]; then
    err "I43b shipped core file(s) name a skills/ai-dlc/templates* path that is neither core's own 'skills/ai-dlc/templates' nor the declared local home '$TLH': $(echo $tlh_bad). Either the home was renamed in one surface and not the declaration, or a second home was invented; both leave the guard routing template authors somewhere no reader walks."
  fi
  if ! grep -rqoE 'skills/ai-dlc/templates[A-Za-z0-9_-]*' "$REPO_ROOT/core" 2>/dev/null; then
    err "I43b's token scan matched NOTHING under core/, not even core's own templates directory. The grammar or the search root has moved, and an empty scan passes the forward arm exactly like a clean tree."
  fi
fi

# --- I44: core never reads, never writes and never overwrites the home ---------
# requires-arms: I43
# core-manifest.md and the guard's deny text BOTH make this promise in those words.
# Nothing asserted it. A manifest entry or an install.sh target landing under the home
# would make the promise false while every reader of the prose still believes it -- and
# the consumer finds out when a pull clobbers a script it authored.
#
# Derived, not hand-listed: every literal `$PROJECT_ROOT/`-rooted path install.sh and
# uninstall.sh name, plus every core_manifest entry mapped to consumer form.
cmh_targets="$(grep -ohE '\$PROJECT_ROOT/[A-Za-z0-9_./$-]*' "$REPO_ROOT/scripts/install.sh" "$REPO_ROOT/scripts/uninstall.sh" 2>/dev/null \
               | sed 's|^\$PROJECT_ROOT/||' | sort -u)"
cmh_claims="$(printf '%s\n' "$cm" | sed -E '
  s@^team-roles/@.claude/team-roles/@;
  s@^hooks/@.claude/hooks/@;
  s@^session-driver/@.claude/session-driver/@;
  s@^schemas/@.claude/schemas/@;
  s@^skills/@.claude/skills/@;
  s@^fixtures/@tests/fixtures/@;
  s@^git-hooks/@.githooks/@' | sort -u)"
if [ -n "$CMH" ]; then
  if [ -z "$cmh_targets" ]; then
    err "I44 extracted ZERO \$PROJECT_ROOT-rooted targets from install.sh/uninstall.sh. An empty target set contains nothing under the home, so this invariant would pass on a tree that installs straight into it."
  elif ! grep -q "^${CORE_SCRIPTS_HOME:-scripts/ai-dlc}" <<<"$cmh_targets"; then
    err "I44's target extraction no longer sees core's own scripts home among install.sh's targets — the \$PROJECT_ROOT grammar has moved. Without that positive control a broken extractor reports the same clean result as a correct one."
  else
    cmh_hits="$(printf '%s\n%s\n' "$cmh_targets" "$cmh_claims" | sort -u | grep -E "^${CMH}(/|$)" || true)"
    [ -n "$cmh_hits" ] && err "I44 core writes or claims path(s) under the consumer machinery home '$CMH': $(echo $cmh_hits). core-manifest.md and the core-guard's deny text both promise core 'never reads, never writes and never overwrites' this directory, and a consumer that believed the promise has its own script clobbered by the next pull. Move the path out of the home, or retract the promise in both places."
  fi
fi

# --- I45: core allocates below the reserved consumer band ----------------------
# The complement of E15. A consumer that renumbers its catalog into the band has bought
# exactly one guarantee — that core will never allocate the number it just took — and
# that guarantee is this check. Without it the band is a declaration with no mechanism,
# and the failure mode is the worst kind: it is invisible until core ships the
# allocation, at which point the collision it was supposed to prevent appears
# retroactively across every gate log the consumer has ever written.
#
# EVERYTHING HERE IS DERIVED, and the catalogs are read by RUNNING the shipping
# extractors rather than by copying their regexes. `defined_anchors` and
# `defined_rules` are lifted out of validate-layer-entries.sh and executed against
# core's own catalogs, so this invariant cannot answer a question the checker would
# answer differently — which is the failure a copied grammar produces and the one
# I26 exists for. The floor is read from the same file's BAND_FLOOR assignment. A
# partition whose halves disagree is worse than none: it publishes a range as
# reserved while core is still allocating from it.
vle="$REPO_ROOT/core/scripts/validate-layer-entries.sh"
if [ ! -f "$vle" ]; then
  err "I45 cannot find validate-layer-entries.sh at $vle. The band floor and both catalog extractors are read from it, so its absence would retire this invariant while reporting nothing."
else
  band_floor="$(sed -n 's/^BAND_FLOOR=\([0-9][0-9]*\)$/\1/p' "$vle" | head -1)"
  band_alpha="$(sed -n 's/^BAND_ALPHA_PREFIX=\([A-Za-z]\)$/\1/p' "$vle" | head -1)"
  band_gv="$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md"
  band_sk="$REPO_ROOT/core/skills/ai-dlc/SKILL.md"
  # awk, not sed: BSD sed mis-parses the `{` in a `/^fn\(\) \{/` address. Same
  # extraction the layer-catalog-collision fixture uses on this file's functions.
  band_fn() { awk -v fn="$1" '$0 ~ "^" fn "\\(\\) \\{" {p=1} p {print} p && /^\}/ {exit}' "$vle"; }

  if [ -z "$band_floor" ]; then
    err "I45 could not read BAND_FLOOR out of core/scripts/validate-layer-entries.sh. The floor is the only thing that says which numbers are core's, so an unreadable one makes every core number conforming and this check vacuous."
  elif [ -z "$band_alpha" ]; then
    err "I45 could not read BAND_ALPHA_PREFIX out of core/scripts/validate-layer-entries.sh. It is the ALPHABETIC half of the same partition — the half that keeps core off 'XAP' after a consumer renames 'AP' into it — and an unreadable value makes every core alphabetic id conforming, which is this arm's PASS."
  elif [ ! -f "$band_gv" ] || [ ! -f "$band_sk" ]; then
    err "I45 cannot find core's catalogs (steps/gate-validation.md and/or SKILL.md). A scan over a missing file reports the same clean result as a scan over a conforming one."
  else
    # The CHECK_HEAD_RE assignment travels with the function, exactly as RULE_RE does
    # below: the grammar was hoisted out of defined_anchors so validate-gate-manifest.sh
    # could carry the same string (I47), and a lifted function whose pattern variable is
    # unset greps for the empty string and harvests NOTHING — which is this invariant's
    # PASS. The zero guard caught precisely that when the hoist landed.
    band_checks="$(bash -c "$(sed -n "/^CHECK_HEAD_RE='/p" "$vle")
$(band_fn bold_anchors_of_file)
$(band_fn defined_anchors)
defined_anchors \"\$1\"" _ "$band_gv" 2>/dev/null)"
    band_rules="$(bash -c "$(sed -n "/^RULE_RE='/p" "$vle")
$(band_fn defined_rules)
defined_rules \"\$1\"" _ "$band_sk" 2>/dev/null)"
    # THE ZERO GUARD, one per catalog, and it is the reason this check is worth
    # shipping rather than the scan below. Both grammars have drifted before —
    # ANCHOR_RE was widened for `### H1.` in v0.49.0's era and RULE_RE matched 0 of
    # 30 rules with the check grammar — and either extraction going empty produces
    # "no core number is in the band", which is precisely this invariant's PASS.
    if [ -z "$band_checks" ]; then
      err "I45 extracted ZERO check anchors from steps/gate-validation.md. The grammar or the file has moved; an empty catalog has nothing above the band floor, so this reads exactly like a conforming core."
    elif [ -z "$band_rules" ]; then
      err "I45 extracted ZERO rule headings from SKILL.md. Same shape as the check arm above — an empty rulebook passes the band assertion by containing nothing."
    else
      # BOTH HALVES OF THE PARTITION, and the numeric one is no longer `^[0-9]+$`.
      # That anchor meant a core id like `901a` — numeric-leading, suffixed, inside
      # the consumer band — was not a subject, so core could allocate into the range
      # it publishes as reserved and this invariant would report clean. The consumer
      # side governs the leading integer of ANY numeric-leading id (`19b` -> `919b`),
      # so this side has to read the same thing or the halves disagree.
      band_num='{ n=$0; sub(/[^0-9].*$/,"",n); if (n != "" && n+0 >= f+0) print $0 }'
      band_bad_c="$(printf '%s\n' "$band_checks" | awk -v f="$band_floor" "$band_num" | tr '\n' ' ')"
      band_bad_r="$(printf '%s\n' "$band_rules"  | awk -v f="$band_floor" "$band_num" | tr '\n' ' ')"
      # The alphabetic half. Rules carry no alphabetic ids today, so this arm reads the
      # check catalog only — and it is NOT scoped that way by preference: `defined_rules`
      # harvests `[0-9]+[a-z]*`, which cannot produce a leading letter at all, so an
      # alphabetic arm over it would be a check that cannot fire.
      band_bad_x="$(printf '%s\n' "$band_checks" | grep -E "^${band_alpha}" | tr '\n' ' ')"
      [ -n "$band_bad_x" ] && err "I45 core allocates alphabetic check id(s) beginning with the reserved consumer prefix '${band_alpha}': ${band_bad_x% }. A band is numeric and alphabetic ids have no place in one, so the partition's alphabetic half is a PREFIX: a consumer renames 'AP' to '${band_alpha}AP' and E15 tells it to. Core allocating '${band_alpha}…' recreates the collision that rename was performed to end, for every consumer at once. Allocate an alphabetic id that does not begin with '${band_alpha}'."
      [ -n "$band_bad_c" ] && err "I45 core allocates check number(s) at or above the reserved consumer band floor ${band_floor}: ${band_bad_c% }. steps/gate-validation.md is core's catalog and everything from ${band_floor} up belongs to the consumer — E15 tells authors to renumber into that range, so a core allocation there recreates, upstream and for every consumer at once, the exact collision the band exists to make unrepresentable. Allocate below ${band_floor}."
      [ -n "$band_bad_r" ] && err "I45 core allocates rule number(s) at or above the reserved consumer band floor ${band_floor}: ${band_bad_r% }. SKILL.md's rulebook is core's catalog and the band above ${band_floor} is the consumer's; a core rule there collides with every consumer that followed E15's advice, and it collides retroactively across rulebook citations already written. Allocate below ${band_floor}."
    fi
  fi
fi

# --- I46: the extension kind vocabulary is one set --------------------------------
# vocabulary: layer extension kinds
# vocabulary-invariant: I46
# vocabulary-owner: core/scripts/validate-layer-entries.sh
# vocabulary-extract: extension-kinds
# vocabulary-readers: core/skills/ai-dlc/extensions/README.md
#
# `LAYER_KINDS` in validate-layer-entries.sh is what E10 REJECTS against; the entry
# contract in extensions/README.md is what an author READS. Two copies of a closed
# vocabulary, and the failure is asymmetric in the worst direction: add a kind to the
# enum and forget the prose, and the grain exists with nothing telling anyone to use
# it; document a kind the enum does not carry, and the README instructs authors to
# write an entry the linter ERRORs on. Neither shows up in a test run of either file.
#
# This is I39's shape one vocabulary over, and the same reason: a hand-synced list is
# not a single source. Both sides are DERIVED — the enum from its shell assignment, the
# prose from the fenced `kind:` line in the entry contract — so neither can be
# satisfied by restating the other somewhere convenient.
lk_lint="$REPO_ROOT/core/scripts/validate-layer-entries.sh"
lk_doc="$REPO_ROOT/core/skills/ai-dlc/extensions/README.md"
if [ ! -f "$lk_lint" ] || [ ! -f "$lk_doc" ]; then
  err "I46 cannot find validate-layer-entries.sh and/or extensions/README.md. It joins the kind vocabulary across the two; a missing side would make the join pass by comparing nothing."
else
  # The enum, as the script defines it.
  lk_enum="$(sed -n "s/^LAYER_KINDS='\([^']*\)'.*/\1/p" "$lk_lint" | tr ' ' '\n' | grep -v '^$' | sort -u)"
  # The prose, from the `kind: a | b | c` line inside the entry contract's fence.
  lk_prose="$(sed -n 's/^kind:[[:space:]]*\(.*[|].*\)$/\1/p' "$lk_doc" | head -1 | tr '|' '\n' | sed 's/^[[:space:]]*//; s/[[:space:]]*$//' | grep -v '^$' | sort -u)"
  if [ -z "$lk_enum" ]; then
    err "I46 could not read LAYER_KINDS out of core/scripts/validate-layer-entries.sh. That assignment is the set E10 rejects against, so an unreadable one makes this join vacuous while E10 keeps running."
  elif [ -z "$lk_prose" ]; then
    err "I46 could not read a 'kind: a | b | c' line out of extensions/README.md's entry contract. The prose side of the vocabulary is what authors read; extracting nothing from it compares the enum against an empty set, which is this invariant's PASS."
  else
    lk_only_enum="$(comm -23 <(printf '%s\n' "$lk_enum") <(printf '%s\n' "$lk_prose") | tr '\n' ' ')"
    lk_only_prose="$(comm -13 <(printf '%s\n' "$lk_enum") <(printf '%s\n' "$lk_prose") | tr '\n' ' ')"
    [ -n "$lk_only_enum" ]  && err "I46: validate-layer-entries.sh accepts kind(s) extensions/README.md never documents — ${lk_only_enum% }. A grain the linter allows and the entry contract omits is one no author is told exists, so it ships as dead vocabulary. Document it in the entry contract, or drop it from LAYER_KINDS."
    [ -n "$lk_only_prose" ] && err "I46: extensions/README.md documents kind(s) validate-layer-entries.sh rejects — ${lk_only_prose% }. The entry contract is instructing authors to write an entry E10 fails the build on. Add it to LAYER_KINDS, or stop documenting it."
  fi
fi

# --- I47: ONE check-heading grammar, across the linter and the manifest resolver ---
#
# `CHECK_HEAD_RE` decides what counts as a check DEFINITION. Two tools need it and they
# reach opposite verdicts if it forks: validate-layer-entries.sh harvests the ids a layer
# entry allocates (E6/W1/E15), and validate-gate-manifest.sh reports a definition that
# never became loadable (GM1). A narrower copy in the resolver silently shrinks GM1's
# subject set — and GM1's whole subject is checks nothing else reports, so the shrinkage
# would restore the exact silence it was written to end, with the build green.
#
# I40's reason for byte-identical COPIES rather than a shared source applies unchanged:
# the resolver is bash+python and python's `re` has no `[[:space:]]`, so the grammar
# lives in the bash half of both files precisely so it CAN be the same string.
# THE PAIR-OF-PAIRS EDGE, added because the pairs themselves forked and neither pair-check
# could see it. I15 held layer-drift.sh and relabel-extension-checks.sh identical while they
# widened to `[A-Z]{1,3}[0-9]*` and the `—` terminator; the two-file check above held the
# lint/resolver pair identical while they did not. Both invariants were green for four
# releases, and the reference consumer's `Check AP` and `Check VH` were live, unloadable and
# unreportable the whole time — a heading the REWRITER could relabel that the DETECTOR could
# not see. Two internally-consistent halves of one grammar is the same defect as one forked
# copy, and it is strictly harder to spot. So the join is three-way: the relabeller's
# ANCHOR_RE is compared here too, and I15 carries the fourth definition transitively.
ch_lint="$REPO_ROOT/core/scripts/validate-layer-entries.sh"
ch_man="$REPO_ROOT/core/scripts/validate-gate-manifest.sh"
ch_rel="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/relabel-extension-checks.sh"
if [ ! -f "$ch_lint" ] || [ ! -f "$ch_man" ] || [ ! -f "$ch_rel" ]; then
  err "I47 cannot find validate-layer-entries.sh, validate-gate-manifest.sh and/or reconcile/relabel-extension-checks.sh. It binds the check-heading grammar across the three; a missing side would make the join pass by comparing nothing."
else
  ch_a="$(grep -n '^CHECK_HEAD_RE=' "$ch_lint")"
  ch_b="$(grep -n '^CHECK_HEAD_RE=' "$ch_man")"
  ch_c="$(sed -n 's/^ANCHOR_RE=//p' "$ch_rel" | head -1)"
  if [ -z "$ch_a" ] || [ -z "$ch_b" ]; then
    err "I47 could not find a CHECK_HEAD_RE= assignment in validate-layer-entries.sh and/or validate-gate-manifest.sh. That assignment is what both tools call a check definition; failing to locate one makes this join vacuous while both keep running against whatever they do use."
  elif [ -z "$ch_c" ]; then
    err "I47 could not find an ANCHOR_RE= assignment in reconcile/relabel-extension-checks.sh. That assignment is what the rewriter calls a check heading; failing to locate it makes the detector-vs-rewriter half of this join vacuous while both keep running against whatever they do use."
  elif [ "${ch_a#*:}" != "${ch_b#*:}" ]; then
    err "I47: the check-heading grammar has forked between validate-layer-entries.sh and validate-gate-manifest.sh. One decides which check ids a layer entry allocates, the other which defined check never became loadable — a copy that differs means a heading one tool treats as a check definition the other cannot see, and GM1's subject set shrinks in silence. Make the CHECK_HEAD_RE= line byte-identical."
  elif [ "${ch_a#*:CHECK_HEAD_RE=}" != "$ch_c" ]; then
    err "I47: the DETECTORS' check-heading grammar and the REWRITER's have forked. validate-layer-entries.sh and validate-gate-manifest.sh define CHECK_HEAD_RE=${ch_a#*:CHECK_HEAD_RE=} while reconcile/relabel-extension-checks.sh defines ANCHOR_RE=$ch_c. Wider in the rewriter means a heading it will relabel that no detector reports — the state that hid two live unloadable checks for four releases. Wider in the detectors means a reported heading the operator is told to relabel with a tool that cannot see it. Widen all of them or none, in one release."
  fi
fi

# --- I48: the generated-region name is READ by both its writer and its reader ---
#
# `sync-taught-schema.sh` WRITES `<!-- BEGIN GENERATED: <slug>/<profile> … -->` regions; the
# `--strays` scan in `validate-provenance-block.sh` CUTS those same regions out before deciding
# whether a party-mode block is a relocated forgery. The one legitimately-rendered party-mode
# example in the whole distribution sits inside one, so the two agreeing about the slug is what
# separates "the taught example" from "a forgery".
#
# I25 and I47 bind two copies byte-identically because their subject cannot be a shared source.
# This one can: the slug is a schema key. So the assertion is not that two strings match — it is
# that neither side reintroduces a literal, which is the only way they could disagree again. The
# drift's failure mode is the reason it earns a check rather than a comment: the carve-out stops
# matching, core's own retro.md reports as a forgery, and an operator turns off a scan that is
# working perfectly.
rs_schema="$REPO_ROOT/core/schemas/provenance-block.json"
rs_writer="$REPO_ROOT/core/scripts/sync-taught-schema.sh"
rs_reader="$REPO_ROOT/core/scripts/validate-provenance-block.sh"
if [ ! -f "$rs_schema" ] || [ ! -f "$rs_writer" ] || [ ! -f "$rs_reader" ]; then
  err "I48 cannot find provenance-block.json, sync-taught-schema.sh and/or validate-provenance-block.sh. It binds the generated-region name across the schema that declares it and the two scripts that build it; a missing side would make the join pass by comparing nothing."
else
  rs_slug="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["region_slug"])' "$rs_schema" 2>/dev/null)"
  if [ -z "$rs_slug" ]; then
    err "I48: core/schemas/provenance-block.json declares no region_slug. Both the renderer and the stray scan build the generated-region markers from that key; with it gone each falls back to whatever it hard-codes, and the two can diverge without either failing."
  else
    for rs_f in "$rs_writer" "$rs_reader"; do
      # The SUBSCRIPT, not the name. A bare `region_slug` is satisfied by the sentence in this
      # file's own comment explaining why the key exists — measured, not hypothesised: the first
      # mutant here reverted the renderer to a literal and passed, because the comment left
      # behind still said the word. An arm a comment can satisfy is not an arm.
      if ! grep -qF '["region_slug"]' "$rs_f"; then
        err "I48: $(basename "$rs_f") no longer reads the schema's region_slug (no [\"region_slug\"] subscript). It builds a generated-region marker from a literal instead, and the renderer and the --strays carve-out can now name different regions. When they do, the one taught party-mode example in core reports as a forgery and the scan gets turned off. Read region_slug from the schema."
      fi
      # And the literal must not come back beside it. A file that reads the key AND hard-codes
      # the old name is the half-done change that reads exactly like a finished one.
      if grep -n "GENERATED: ${rs_slug}" "$rs_f" | awk '!/^[0-9]*:[[:space:]]*#/ { f = 1 } END { exit !f }'; then
        err "I48: $(basename "$rs_f") hard-codes the region name 'GENERATED: ${rs_slug}' outside a comment. That is the second spelling this key exists to prevent — build the marker from region_slug."
      fi
    done
  fi
fi

# --- I49: every core-paths.sh MODE a rule file tells someone to run actually exists ---
#
# `core-paths.sh` is the one resolver three different enforcement surfaces agree through, and
# every one of them reaches it by a STRING typed into prose: the gate check body, SKILL.md
# Rule 27, the protected-path-editor role. Those callers are agents following a paragraph, not
# code a linter type-checks. A mode named in prose that the dispatch does not accept prints
# `usage:` and exits 2 — and 2 is this script's "cannot determine", so the instruction being
# WRONG and the manifest being UNREADABLE arrive at the caller as the same answer.
#
# The reverse direction is deliberately NOT "every mode has a caller": `--list` has none today
# and is a shipped interface, so that arm would fail on a fact this invariant has no business
# resolving. It is "every mode the dispatch accepts is in usage()" instead — a hidden mode is
# one no operator can find and no rename can reach.
cpm_f="$REPO_ROOT/core/scripts/core-paths.sh"
if [ ! -f "$cpm_f" ]; then
  err "I49 cannot find core/scripts/core-paths.sh. It binds the modes that script dispatches to the modes core's rule files tell an agent to run; with the script gone the join compares nothing and passes."
else
  # The dispatch arm, bounded by its own sentinels so the extraction cannot drift onto some
  # other `case` in the file.
  cpm_modes="$(awk '/# MODE_DISPATCH_BEGIN/{on=1} on{print} /# MODE_DISPATCH_END/{exit}' "$cpm_f" \
    | sed -nE 's@^[[:space:]]*(--[a-z-]+([|]--[a-z-]+)*)\).*@\1@p' | tr '|' '\n' | sort -u)"
  # Every mode spelling cited anywhere in core/ or scripts/, minus three subjects that are
  # not CALLERS. Each exclusion was measured, not anticipated — the first two turned the
  # pristine tree red while this invariant was being written, which is the same shape
  # v0.194.0 recorded for the machinery-home scan firing on its own fixture:
  #   - `core/fixtures/`  — its job is to write the wrong spelling down on purpose;
  #   - this file         — it quotes mode names inside error prose and inside the grep
  #                         flags below, and it never calls the resolver;
  #   - `core-paths.sh`   — a script documenting itself is not a caller, and counting it
  #                         would make the forward arm vacuous by construction.
  cpm_skip="--exclude-dir=fixtures"
  cpm_cited="$(grep -rhoE 'core-paths\.sh --[a-z-]+' "$REPO_ROOT/core" "$REPO_ROOT/scripts" 2>/dev/null \
    $cpm_skip --exclude=core-paths.sh --exclude="${VEM_SELF##*/}" \
    | sed -E 's@^core-paths\.sh @@' | sort -u)"
  cpm_usage="$(sed -nE 's@^[[:space:]]*echo "(usage: )?[[:space:]]*core-paths\.sh (--[a-z-]+).*@\2@p' "$cpm_f" | sort -u)"
  if [ -z "$cpm_modes" ] || [ -z "$cpm_cited" ] || [ -z "$cpm_usage" ]; then
    err "I49 parsed ZERO modes out of core-paths.sh's dispatch ($(printf '%s' "$cpm_modes" | grep -c . ) found), out of the rule files that cite it ($(printf '%s' "$cpm_cited" | grep -c . ) found), and/or out of its usage() text ($(printf '%s' "$cpm_usage" | grep -c . ) found). An empty set is a subset of everything, so this fails closed rather than reporting agreement it never computed."
  else
    cpm_ghost="$(comm -23 <(printf '%s\n' "$cpm_cited") <(printf '%s\n' "$cpm_modes") | tr '\n' ' ')"
    [ -n "$cpm_ghost" ] && err "I49 core rule files tell a caller to run core-paths.sh mode(s) the script does not dispatch: ${cpm_ghost}. That call prints usage and exits 2 — which this resolver defines as 'cannot determine what core is', so a wrong instruction and an unreadable manifest reach the gate as the same answer, and the one that is a typo reads as the one that is a real refusal."
    cpm_undoc="$(comm -23 <(printf '%s\n' "$cpm_modes") <(printf '%s\n' "$cpm_usage") | tr '\n' ' ')"
    [ -n "$cpm_undoc" ] && err "I49 core-paths.sh dispatches mode(s) its own usage() never names: ${cpm_undoc}. A mode no usage line mentions is one an operator cannot discover and a rename cannot reach — the callers are prose, and prose is updated by whoever read the usage text."
  fi
fi

# --- I53: the escalation-citation modes one core script asks another for actually exist ------
#
# I49 binds core-paths.sh's modes to the PROSE that names them. This is the same join where the
# caller is CODE: `core-paths.sh --audit-diff` decides whether the operator authorized an
# in-place core edit by shelling out to `validate-escalation-resolution.sh --any-authorized`,
# because that script owns the escalations.md citation grammar and the arm used to restate a
# looser one. A delegation is only better than a restatement while the mode on the other side
# is real — rename or drop it and the call exits 2 on an unknown argument, which the caller
# reads as "no citation" and turns into a FAIL on every consumer whose tree is clean.
#
# Both arms are the ones I49 settled on, for the same measured reasons: forward, every mode a
# caller names is dispatched; reverse, every dispatched mode appears in the USAGE block, because
# a hidden mode is one no operator finds and no rename reaches. "Every mode has a caller" is
# again NOT asserted — `--transcript` is a modifier of the gate mode, not a caller's entry point.
i53_f="$REPO_ROOT/core/scripts/validate-escalation-resolution.sh"
if [ ! -f "$i53_f" ]; then
  err "I53 cannot find core/scripts/validate-escalation-resolution.sh. It binds the modes that script dispatches to the modes core's other scripts invoke on it; with the script gone the join compares nothing and passes, while core-paths.sh's citation arm calls a file that is not there."
else
  i53_modes="$(awk '/# MODE_DISPATCH_BEGIN/{on=1;next} /# MODE_DISPATCH_END/{exit} on{print}' "$i53_f" \
    | sed -nE 's@^[[:space:]]*(--[a-z-]+([|]--[a-z-]+)*)\).*@\1@p' | tr '|' '\n' | sort -u)"
  # Callers, minus the three subjects I49 measured as non-callers, for the same reasons:
  # core/fixtures/ writes wrong spellings on purpose, this file quotes them in prose and in its
  # own grep flags, and a script documenting itself is not a caller.
  # Callers name the delegate in full, so the mode is a literal beside the script name in both
  # the code that calls it (`"$ESC_DIR/validate-escalation-resolution.sh" --mode`) and the prose
  # that describes the call. The optional closing quote is what lets one pattern see both.
  i53_cited="$(grep -rhoE 'validate-escalation-resolution\.sh"? --[a-z-]+' "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" 2>/dev/null \
    --exclude-dir=fixtures --exclude=validate-escalation-resolution.sh --exclude="${VEM_SELF##*/}" \
    | sed -E 's@^validate-escalation-resolution\.sh"? @@' | sort -u)"
  # USAGE is a comment block here rather than an echo, and the EXIT block below it discusses
  # the same mode names in prose. Read the usage LINES — the ones spelling out an invocation —
  # not the block, or the reverse arm is satisfied by the paragraph explaining the exit codes.
  i53_usage="$(sed -nE 's@^#[[:space:]]+validate-escalation-resolution\.sh (.*)$@\1@p' "$i53_f" \
    | grep -oE '\-\-[a-z-]+' | sort -u)"
  if [ -z "$i53_modes" ] || [ -z "$i53_cited" ] || [ -z "$i53_usage" ]; then
    err "I53 parsed ZERO modes out of validate-escalation-resolution.sh's dispatch ($(printf '%s' "$i53_modes" | grep -c . ) found), out of the core scripts that invoke it ($(printf '%s' "$i53_cited" | grep -c . ) found), and/or out of its USAGE block ($(printf '%s' "$i53_usage" | grep -c . ) found). An empty set is a subset of everything, so this fails closed rather than reporting agreement it never computed."
  else
    i53_ghost="$(comm -23 <(printf '%s\n' "$i53_cited") <(printf '%s\n' "$i53_modes") | tr '\n' ' ')"
    [ -n "$i53_ghost" ] && err "I53 core scripts invoke validate-escalation-resolution.sh mode(s) it does not dispatch: ${i53_ghost}. That call exits 2 on an unknown argument, and core-paths.sh's citation arm reads any non-zero as 'no operator citation' — so a renamed mode turns the core-layer-immutability backstop into a FAIL on trees that are clean, which is how a working check gets switched off."
    i53_undoc="$(comm -23 <(printf '%s\n' "$i53_modes") <(printf '%s\n' "$i53_usage") | tr '\n' ' ')"
    [ -n "$i53_undoc" ] && err "I53 validate-escalation-resolution.sh dispatches mode(s) its own USAGE block never names: ${i53_undoc}. A mode no usage line mentions is one an operator cannot discover and a rename cannot reach."
  fi
fi

# --- I107: the in-force query Check 26's validator asks its sibling for is a mode that sibling dispatches ---
#
# I53's join, one script over. `validate-gate-adjudication.sh` decides whether a per-check
# FAIL is covered by an in-force SUPPRESSED entry by shelling out to
# `validate-suppression-lifetime.sh --in-force`, because that script owns the escalations.md
# suppression grammar and the lifetime predicate and the gate must not restate either. The
# delegation is only better than a restatement while the mode on the other side is real: rename
# or drop it and the call exits 2, which the caller reads as "no carve-out" — every gate holding
# an in-force suppression on an escalated check blocks again, with the reason printed and the
# repair reachable only by whoever reads it. Same two arms as I53, for the same measured
# reasons: forward, every mode a caller names beside the basename is dispatched; reverse, every
# dispatched mode appears in the USAGE lines. "Every mode has a caller" is again NOT asserted —
# `--baseline` and `--gate-metrics` are modifiers, and the gate names the sibling only through
# the modes it needs.
i107_f="$REPO_ROOT/core/scripts/validate-suppression-lifetime.sh"
if [ ! -f "$i107_f" ]; then
  err "I107 cannot find core/scripts/validate-suppression-lifetime.sh. It binds the modes that script dispatches to the modes validate-gate-adjudication.sh invokes on it; with the script gone the join compares nothing and passes, while Check 26's carve-out calls a file that is not there."
else
  i107_modes="$(awk '/# MODE_DISPATCH_BEGIN/{on=1;next} /# MODE_DISPATCH_END/{exit} on{print}' "$i107_f" \
    | sed -nE 's@^[[:space:]]*(--[a-z-]+([|]--[a-z-]+)*)\).*@\1@p' | tr '|' '\n' | sort -u)"
  # Callers, minus the non-callers I49 measured: core/fixtures/ writes wrong spellings on
  # purpose, this file quotes them in prose and in its own grep flags, and a script documenting
  # itself is not a caller. The optional closing quote is what lets one pattern see both the
  # code form (`"$DIR/validate-suppression-lifetime.sh" --in-force`) and the prose form.
  # THIRD ARM, BL-966: NO SHIPPED CALLER PASSES `--now`. That flag sets the clock the validator
  # judges a future-dated authorization against; it exists for fixtures (BL-868), and a caller
  # passing it pins every gate to one instant. Read in the SAME grep as the forward arm, so it
  # costs no fork: `-A3` carries each invocation's continuation lines, and the awk emits each mode
  # as before plus `NOW:<mode>` for an invocation whose own line after the basename, or a line it
  # continues onto with a trailing backslash, carries a bare `--now` token. Prose writing `--now`
  # in backticks is not an invocation and does not match, which is the narrowing that keeps
  # escalations.md and gate-validation.md out of the false-positive set (measured 0 on the tree
  # that shipped this).
  # THE `.sh` IS OPTIONAL, BL-966: the gate's own caller is `gate-transition.sh`'s
  # `arm 2 verdict.sh validate-suppression-lifetime --escalations ...`, and gate-validation.md
  # documents the same verdict.sh form. verdict.sh takes the BARE name and forwards "$@", so a
  # `--now` there pins the gate exactly as a direct call would; a `\.sh`-only grammar scored that
  # seed rc 0.
  i107_raw="$(grep -rhE -A3 'validate-suppression-lifetime(\.sh)?"? --[a-z-]+' "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" 2>/dev/null \
    --exclude-dir=fixtures --exclude=validate-suppression-lifetime.sh --exclude="${VEM_SELF##*/}" \
    | awk '
      $0 == "--" { cont = 0; next }
      /validate-suppression-lifetime(\.sh)?"? --[a-z-]+/ {
        s = $0
        while (match(s, /validate-suppression-lifetime(\.sh)?"? --[a-z-]+/)) {
          m = substr(s, RSTART, RLENGTH); sub(/^.* /, "", m); print m; last = m; s = substr(s, RSTART + RLENGTH)
        }
        r = $0; sub(/^.*validate-suppression-lifetime(\.sh)?"?/, "", r)
        if (r ~ /(^|[[:space:]])--now([[:space:]=]|$)/) print "NOW:" last
        cont = ($0 ~ /\\[[:space:]]*$/); next
      }
      cont { if ($0 ~ /(^|[[:space:]])--now([[:space:]=]|$)/) print "NOW:" last; cont = ($0 ~ /\\[[:space:]]*$/); next }
    ' | sort -u)"
  i107_cited=""; i107_now=""
  while IFS= read -r i107_l; do
    case "$i107_l" in
      NOW:*) i107_now="$i107_now ${i107_l#NOW:}" ;;
      '') ;;
      *) i107_cited="$i107_cited$i107_l"$'\n' ;;
    esac
  done <<<"$i107_raw"
  i107_cited="${i107_cited%$'\n'}"
  if [ -n "$i107_now" ]; then
    err "I107 a shipped caller passes --now to validate-suppression-lifetime.sh (mode(s):${i107_now}). --now pins the clock that refuses a future-dated SUPPRESSED authorization; it is for fixtures only (BL-868), and a caller passing it freezes every gate at one instant. Drop the flag; the validator reads the system clock."
  fi
  i107_usage="$(sed -nE 's@^#[[:space:]]+(validate-suppression-lifetime\.sh |\[)(.*)$@\2@p' "$i107_f" \
    | grep -oE '\-\-[a-z-]+' | sort -u)"
  if [ -z "$i107_modes" ] || [ -z "$i107_cited" ] || [ -z "$i107_usage" ]; then
    err "I107 parsed ZERO modes out of validate-suppression-lifetime.sh's dispatch ($(printf '%s' "$i107_modes" | grep -c . ) found), out of the core scripts that invoke it ($(printf '%s' "$i107_cited" | grep -c . ) found), and/or out of its USAGE block ($(printf '%s' "$i107_usage" | grep -c . ) found). An empty set is a subset of everything, so this fails closed rather than reporting agreement it never computed."
  else
    i107_ghost="$(comm -23 <(printf '%s\n' "$i107_cited") <(printf '%s\n' "$i107_modes") | tr '\n' ' ')"
    [ -n "$i107_ghost" ] && err "I107 core scripts invoke validate-suppression-lifetime.sh mode(s) it does not dispatch: ${i107_ghost}. That call exits 2 on an unknown argument, and validate-gate-adjudication.sh reads any non-zero as 'no carve-out' — so a renamed mode re-blocks every gate whose escalated FAIL an operator has suppressed in force, which is the defect the carve-out closed."
    i107_undoc="$(comm -23 <(printf '%s\n' "$i107_modes") <(printf '%s\n' "$i107_usage") | tr '\n' ' ')"
    [ -n "$i107_undoc" ] && err "I107 validate-suppression-lifetime.sh dispatches mode(s) its own USAGE block never names: ${i107_undoc}. A mode no usage line mentions is one an operator cannot discover and a rename cannot reach."
  fi
fi

# --- I109: every citation query passes the citation's own timestamp ---
# WHAT IT BINDS. `validate-steering-budget.sh --cite` answers "did the operator say these
# words"; `--authorized-at` is what turns that into "did the operator say these words WHEN this
# record claims". Four programs ask the question -- the escalation gate, the adjudication gate's
# SUPPRESSED carve-out, the convergence gate, and the remediation guard, which asks twice -- and
# a caller that drops the bound gets a scan of the project's ENTIRE session history back, with
# the same exit codes and the same silence. There is no second piece of evidence: the answer is
# rc 0 or rc 2 either way, and on the guard the permissive direction LIFTS a gate deny.
#
# KEYED ON THE EMISSION SITE, WHICH IS WHY THE FLAG IS PASSED UNCONDITIONALLY. A whole-file
# grep for `--authorized-at` is satisfied by a comment, and a conditional expansion
# (`${at:+"$at" "$at_arg"}`) puts the literal on an assignment somewhere above the call, out of
# reach of any grammar that reads the invocation. So every reader passes the flag on every call
# with an EMPTY value meaning "no bound", the owner already treats empty as absent, and this arm
# reads the command itself. I103 binds `cite_ts()`'s BODY across the same four files; it says
# nothing about whether anybody CALLS it, which is the half this arm owns.
#
# CONTINUATIONS ARE JOINED FIRST. The convergence gate spells its call across two physical lines
# with a trailing backslash and `--cite` and `--authorized-at` land on different ones, so a
# line-oriented scan would report that site as unbound on a conforming tree -- a false finding on
# the one caller that also passes `--since`.
#
# core/fixtures/ is excluded by DIRECTORY, for I92's and I103's reason: the batteries seed calls
# with the bound deliberately removed, and a per-file exemption list goes stale the release
# somebody adds a battery.
i109_join() { # <file> -> the file with backslash-continuations folded onto one line
  LC_ALL=C awk '{ if (buf != "") { sub(/^[[:space:]]+/, "", $0); line = buf $0 } else line = $0
                  if (line ~ /\\$/) { sub(/\\$/, " ", line); buf = line; next }
                  buf = ""; print line }' "$1" 2>/dev/null
}
# A CALL, not a mention: `bash <something>` on the line, and `--cite` on it. The owner's own
# USAGE block writes `--cite "SUBSTR"` in a comment, so the `bash` conjunct is what separates
# a command from a description of one.
i109_re='bash .*--cite'
# THE BATCH FORM CARRIES THE BOUND IN ITS ROWS, NOT ON ITS COMMAND LINE. `--cite-batch "$V"` asks
# the --cite question once per row of V, each row `<index><TAB><authorized-at><TAB><quote>`, and
# refuses a run-wide --authorized-at -- so for a call line carrying `--cite-batch` the emission
# site is the line that WRITES each row. The batch call is bound when every assignment to V in
# its file is either the empty initialiser `V=""` or the row writer
#     V="$V$(printf '%s\t%s\t%s' "<index>" "$(cite_ts "$X")" "$(cite_quote "$X")")..."
# with ONE variable X in both, and at least one writer exists. A writer that passes `""` or any
# other value for the bound, a quote taken from a different field than its timestamp, or a
# second way of filling V, is unbound. A line carrying a plain `--cite` beside `--cite-batch`
# still faces the `--authorized-at` test above.
i109_batch_ok() { # <call line> <joined file text> -> 0 when the call's rows are written as above
  local v l n=0 init wre fre nlre nls="" used="" u
  [[ "$1" =~ --cite-batch[[:space:]]+\"\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?\" ]] || return 1
  v="${BASH_REMATCH[1]}"
  init='(^|[;[:space:]])'"$v"'=""([;[:space:]]|$)'
  # The writer line ends at the closing quote of the assignment, after ONE newline variable, so a second
  # row (`")$CB_EXTRA"`) or a command tail (`")"#x`) cannot ride on it; that variable must be a
  # newline initialiser (`NAME='` opening a quote that spans a line) in the same file text.
  wre='^[[:space:]]*'"$v"'="\$'"$v"'\$\(printf '"'"'%s\\t%s\\t%s'"'"' "[^"]*" "\$\(cite_ts "\$([A-Za-z_][A-Za-z0-9_]*)"\)" "\$\(cite_quote "\$([A-Za-z_][A-Za-z0-9_]*)"\)"\)(\$([A-Za-z_][A-Za-z0-9_]*)|\$\{([A-Za-z_][A-Za-z0-9_]*)\})"([[:space:]]+#.*)?[[:space:]]*$'
  nlre="^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*)='\$"
  # EVERY WAY OF FILLING V: `V=`, `V+=`, `printf -v V`, `printf -vV`, `printf -v "V"`, `printf -v 'V'`.
  fre='(^|[;[:space:]])'"$v"'\+?=|printf[[:space:]]+-v[[:space:]]*["'"'"']?'"$v"'([^A-Za-z0-9_]|$)'
  while IFS= read -r l; do
    if [[ "$l" =~ $nlre ]]; then nls="$nls ${BASH_REMATCH[1]} "; fi
    [[ "$l" =~ $fre ]] || continue
    case "${l#"${l%%[![:space:]]*}"}" in '#'*) continue ;; esac
    if [[ "$l" =~ $wre ]]; then
      [ "${BASH_REMATCH[1]}" = "${BASH_REMATCH[2]}" ] || return 1
      used="$used ${BASH_REMATCH[4]}${BASH_REMATCH[5]}"
      n=$((n + 1)); continue
    fi
    [[ "$l" =~ $init ]] || return 1
    # The initialiser line must not ALSO fill V another way.
    [ "$(printf '%s\n' "$l" | grep -oE "$fre" | wc -l)" -eq 1 ] || return 1
  done <<EOF
$2
EOF
  for u in $used; do
    case "$nls" in *" $u "*) ;; *) return 1 ;; esac
  done
  [ "$n" -ge 1 ]
}

# THE CORPUS. A POSITIVE CONTROL FIRST: an arm that found no call sites at all reports no
# unbound ones, and that silence is what a renamed flag or a moved caller looks like.
i109_sites=''
i109_unbound=''
i109_unrowed=''
# NO `--` BEFORE THE PATTERN. It terminates option parsing, so the `--exclude-dir` that
# follows the path is read as a FILE to search and the fixtures come back in the corpus --
# measured, on this arm's own first run: fifteen deliberately-unbound calls inside the
# batteries, reported as offenders.
for i109_f in $(grep -rlE "$i109_re" "$REPO_ROOT/core" 2>/dev/null --exclude-dir=fixtures); do
  i109_txt="$(i109_join "$i109_f")"
  while IFS= read -r i109_line; do
    case "$i109_line" in *--cite*) : ;; *) continue ;; esac
    case "$i109_line" in *bash*) : ;; *) continue ;; esac
    i109_rel="${i109_f#"$REPO_ROOT"/}"
    i109_sites="$i109_sites $i109_rel"
    i109_one="${i109_line//--cite-batch/}"
    if [ "$i109_one" != "$i109_line" ]; then
      i109_batch_ok "$i109_line" "$i109_txt" || i109_unrowed="$i109_unrowed $i109_rel"
    fi
    case "$i109_one" in *--cite*) : ;; *) continue ;; esac
    case "$i109_line" in
      *--authorized-at*) : ;;
      *) i109_unbound="$i109_unbound $i109_rel" ;;
    esac
  done <<EOF
$i109_txt
EOF
done
if [ -z "${i109_sites// /}" ]; then
  err "I109 found ZERO \`--cite\` call sites under core/. Four programs ask that question and the arm located none of them, so its clean line is about a corpus it never read -- the flag was renamed, the callers moved, or this grammar stopped spelling a call."
fi
[ -z "${i109_unbound// /}" ] || err "I109 call site(s) ask \`validate-steering-budget.sh --cite\` without passing \`--authorized-at\`:${i109_unbound}. An unbounded citation query scans the project's ENTIRE session history, so any twelve-character phrase the operator ever typed verifies a record filed at any moment -- with the same exit codes, the same output and no second piece of evidence anywhere. Pass the flag on every call, with an empty value where the record carries no parseable timestamp; \`cite_ts()\` beside \`cite_quote()\` is what derives it."
[ -z "${i109_unrowed// /}" ] || err "I109 call site(s) ask \`validate-steering-budget.sh --cite-batch \"\$V\"\` where V is not filled only by the row writer \`V=\"\$V\$(printf '%s\\t%s\\t%s' \"<index>\" \"\$(cite_ts \"\$X\")\" \"\$(cite_quote \"\$X\")\")...\"\` (and the empty initialiser \`V=\"\"\`):${i109_unrowed}. The batch form carries each citation's bound in its row, so a row written with an empty or foreign timestamp is an unbounded citation query with the same exit codes and the same silence as a bounded one. Write every row with \`cite_ts\` of the same authline the quote comes from."

# --- I50: every scripts/ai-dlc/<script> a shipped file names is one core actually ships ---
#
# I49 binds the MODES of one resolver. This is the same join one level out, over every
# validator core tells an agent to run: `scripts/ai-dlc/<x>.sh` is a string typed into a
# role file, a step file or an enforcement-map row, and install.sh DERIVES that directory
# from `core/scripts/` — so a citation naming a file core does not ship resolves to
# nothing in every consumer tree. The agent following that paragraph runs a command that
# is not there, and "the validator did not report anything" is what a clean run looks
# like. This repo's named defect class, reached through a filename instead of a flag.
#
# ONE DIRECTION ONLY, and the reason is measured: `validate-cycle-commits.sh` ships and no
# shipped file names it by path. A shipped-but-uncited validator is reached through the
# gate catalog, a hook, or another script, so the reverse arm would fail on a fact this
# invariant has no business resolving — the same call I49 makes about `--list`.
#
# core/fixtures/ is excluded, and that exclusion is load-bearing rather than tidy: the
# fixtures write 13 deliberately-nonexistent `scripts/ai-dlc/` paths, because inventing a
# validator that is not there is exactly what several of them test. templates/ IS in the
# corpus — it is installed into the consumer's tree, so a dead citation there is dead in
# the same place, for the same reader.
#
# THE NAME CLASS IS THE GATE'S NEGATION, NOT AN ASCII ENUMERATION. `[A-Za-z0-9_.-]` could not spell
# a validator named `café.sh`, so a citation of a non-ASCII ghost was simply not a citation and the
# arm passed it. The class is `self-update-gate.sh`'s INVOKED class -- everything but whitespace,
# quotes, shell operators and the separators that end a name -- with I50's own `\.(sh|js)` ending.
i50_have="$(ls "$REPO_ROOT/core/scripts" 2>/dev/null | sed 's@^@scripts/ai-dlc/@' | sort -u)"
i50_cited="$(grep -rhoE 'scripts/ai-dlc/[^]['"'"'"`[:space:];|&()<>$*?{}\\/,:=#!@%+~]+\.(sh|js)' \
  "$REPO_ROOT/core" "$REPO_ROOT/templates" 2>/dev/null --exclude-dir=fixtures | sort -u)"
if [ -z "$i50_have" ] || [ -z "$i50_cited" ]; then
  err "I50 derived an EMPTY set: $(printf '%s' "$i50_have" | grep -c .) script(s) under core/scripts/, $(printf '%s' "$i50_cited" | grep -c .) citation(s) across core/ and templates/. Every citation is a member of a set that contains everything, so this fails closed rather than reporting an agreement it never computed."
else
  i50_ghost="$(comm -23 <(printf '%s\n' "$i50_cited") <(printf '%s\n' "$i50_have") | tr '\n' ' ')"
  [ -n "$i50_ghost" ] && err "I50 shipped file(s) tell an agent to run validator(s) core does not ship: ${i50_ghost}. install.sh writes scripts/ai-dlc/ from core/scripts/, so that path exists in no consumer tree; the command fails to start, and a validator that never ran reports exactly what a validator that found nothing reports."
fi

# --- I51: the one commit Step 5b licenses has ONE subject across the schema and the step file ---
#
# Two copies of a commit subject, and they are read by different readers at different times:
# `retro.md` Step 5b is what the LEAD types, `backfill_commit.subject_pattern` is what
# --trunk-push MATCHES at push time. Drift between them does not fail loudly — it fails at the
# moment the lead has already written the commit and cannot land it, on the one push in the
# sprint that has no PR to fall back to, with the retro already merged.
#
# The prose carries a template (`<N>`, `<PR>`); the schema carries a regex. Neither is derivable
# from the other by string equality, so the join FILLS the template and matches it — which is
# exactly what the lead does by hand, and what the matcher then sees.
i51_out="$(python3 - "$REPO_ROOT" <<'PY'
import json, os, re, sys
root = sys.argv[1]
try:
    bc  = json.load(open(os.path.join(root, "core/schemas/audit-anchors.json")))["backfill_commit"]
    pat = bc["subject_pattern"]; ex = bc.get("subject_example", "")
except Exception as e:
    print(f"ZERO the schema has no readable backfill_commit block ({e})"); raise SystemExit(0)
if not pat or not ex:
    print("ZERO backfill_commit is missing subject_pattern or subject_example"); raise SystemExit(0)
try:
    prose = open(os.path.join(root, "core/skills/ai-dlc/steps/retro.md")).read()
except Exception as e:
    print(f"ZERO cannot read retro.md ({e})"); raise SystemExit(0)
# The delimiter is a backtick, spelled \x60 throughout. A literal one here is still seen by
# the command substitution this heredoc sits inside and closes nothing, which surfaces as a
# syntax error two hundred lines away with no relation to this block. For the same reason
# there is no apostrophe anywhere in this heredoc: one opens a quote that swallows the rest.
#
# Keyed on "backfill", NOT on the chore(s<N>) prefix: retro.md carries a SECOND commit
# template under that same prefix (gate-log rotation, Step 6f). Keying on the shared prefix
# picked whichever appeared first in the file, so deleting the backfill template selected
# the rotation one and the vacuity case came back as an ordinary mismatch. Exactly one
# template may match; two would make the comparison depend on file order again.
found = re.findall("\x60(chore\\(s<N>\\): backfill[^\x60]*)\x60", prose)
if len(found) != 1:
    print(f"ZERO retro.md carries {len(found)} backfill subject templates in backticks, expected exactly 1")
    raise SystemExit(0)
tmpl   = found[0]
filled = tmpl.replace("<N>", "299").replace("<PR>", "828")
if not re.match(pat, filled):
    print(f"TEMPLATE {tmpl}")
if not re.match(pat, ex):
    print(f"EXAMPLE {ex}")
PY
)"
case "$i51_out" in
  ZERO*)
    err "I51 could not derive both sides: ${i51_out#ZERO }. The subject the lead types and the subject --trunk-push matches are then compared by nothing, and this fails closed rather than reporting an agreement it never computed." ;;
  *TEMPLATE*)
    err "I51 retro.md Step 5b tells the lead to write a subject the shipped matcher rejects: $(printf '%s' "$i51_out" | sed -n 's/^TEMPLATE //p'). A lead who follows the step file to the letter writes a commit --trunk-push refuses, on the one push in the sprint with no PR route around it. Reconcile the template with backfill_commit.subject_pattern." ;;
esac
case "$i51_out" in
  *EXAMPLE*)
    err "I51 backfill_commit.subject_example does not match backfill_commit.subject_pattern in the same block: $(printf '%s' "$i51_out" | sed -n 's/^EXAMPLE //p'). --trunk-push prints that example as the remedy on every rejection, so a consumer told to copy it writes a commit the same run just refused." ;;
esac

# I5b lived here until v0.160.0: it asserted the manifest's 27 enumerated validators
# equalled `ls core/scripts/`. The manifest now claims `scripts/ai-dlc/*`, so the
# direction that mattered -- a validator added upstream with no manifest entry, hence
# unguarded at edit time -- is structurally impossible rather than merely checked, and
# an entry with no file cannot occur. What the enumeration could still detect (a
# consumer file squatting in the core directory) measured zero occurrences and is now
# handled at edit time instead: the guard classifies a squatter as core and denies both
# the edit and the Write that would create it. core/fixtures/core-script-boundary/
# assertion 8 asserts that. Nothing else in the repo joined the manifest to
# core/scripts/, so nothing replaced it.

# --- I12: unregistered-drift scan set is BOUND, not hand-listed ---------------
# reconcile/unregistered-drift.sh scans a HAND-LISTED set of core subtrees for in-place drift.
# Twice that list silently missed a subtree that carried silently-driftable content —
# ai-dlc-setup/ (v0.63.0) and schemas/ (this release) — each overwrite-on-pull, each undetected
# until a real pull hit it. A hand-list is exactly the shape that rots: the next core dir escapes
# the scan and reads, forever, like a dir with no drift. So bind the list to a REVIEWED per-subtree
# policy, and make a new core subtree FAIL the build until it is classified.
#
#   COMPLETENESS — every core/skills/<skill>/ and every other core/<dir>/ has a policy row.
#   SCAN-MATCH   — the rows marked `scan` are EXACTLY the subtrees the ls-tree scans.
# The reason string on each `exempt` row is the review, and it must state a property that
# HOLDS: machinery breaks loudly (not silent prose drift), the update skill self-updates its own
# tree, and test data carries no rule to drift. `fixtures` was exempted as "not consumer-authored"
# until the reference consumer was measured carrying four edited fixture files — the exemption was
# right and its reason was false, which is the shape that survives review by being unread.
UD="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/unregistered-drift.sh"
if [ -f "$UD" ]; then
  DRIFT_POLICY="$(cat <<'POL'
skills/ai-dlc|scan
skills/ai-dlc-setup|scan
skills/ai-dlc-update|exempt:self-update owns this subtree (step 2), not the drift scan
team-roles|scan
hooks|scan
schemas|scan
rules|exempt:a DUPLICATE carrier of SKILL.md prose, not an authority — the rule file itself defers to overrides/, so a consumer changing Rule 23 edits the layer and not this copy, and the text that IS authoritative (SKILL.md) is scan-marked above
scripts|exempt:machinery — an in-place edit breaks loudly (a failing validator), not as silent prose drift
session-driver|exempt:machinery (automation shell), not consumer-read rulebook
ci-templates|exempt:CI templates run from .github/workflows, not consumer-read rulebook
git-hooks|exempt:machinery (git hook), not consumer-read rulebook
fixtures|exempt:test data, not layered rulebook — an in-place edit changes no rule the lead obeys and has no overrides/ entry to refile into, and it cannot be silently destroyed: apply writes only the base→theirs diff, where preclassify already buckets a consumer-edited file as BOTH-CHANGED->CLASSIFY
POL
)"
  # Subtrees actually scanned: the core/ paths on unregistered-drift's ls-tree pathspec line.
  ud_scanned="$(awk '/ls-tree -r --name-only/{f=1} f{print} /2>\/dev\/null/{f=0}' "$UD" \
    | grep -oE 'core/skills/[A-Za-z0-9_-]+|core/[A-Za-z0-9_-]+' | sed 's#^core/##' | sort -u)"
  # Units on disk: each skill under core/skills/, plus each other core/<dir>.
  ud_units="$( { for d in "$REPO_ROOT"/core/skills/*/; do d="${d%/}"; [ -d "$d" ] && echo "skills/${d##*/}"; done
                 for d in "$REPO_ROOT"/core/*/; do d="${d%/}"; b="${d##*/}"; [ "$b" = skills ] && continue; [ -d "$d" ] && echo "$b"; done; } | sort -u)"

  # COMPLETENESS — every unit on disk is classified.
  while IFS= read -r u; do
    [ -n "$u" ] || continue
    grep -q "^${u}|" <<<"$DRIFT_POLICY" \
      || err "core/${u}/ has no drift-scan policy row in validate-enforcement-map.sh I12. Classify it 'scan' (prose/schema a consumer could silently drift) or 'exempt:<reason>' (machinery / self-updated). This is the guard that stops the unregistered-drift scan set rotting the way ai-dlc-setup/ and schemas/ did."
  done <<EOF
$ud_units
EOF
  # Stale rows — every policy row names a real subtree.
  while IFS='|' read -r u disp; do
    [ -n "$u" ] || continue
    [ -d "$REPO_ROOT/core/$u" ] || err "I12 drift-scan policy names core/$u/, which does not exist — stale row."
  done <<EOF
$DRIFT_POLICY
EOF
  # SCAN-MATCH — the scan-marked policy set equals the tool's actual scan set.
  scan_policy="$(printf '%s\n' "$DRIFT_POLICY" | awk -F'|' '$2=="scan"{print $1}' | sort -u)"
  miss_scan="$(comm -23 <(printf '%s\n' "$scan_policy") <(printf '%s\n' "$ud_scanned"))"
  extra_scan="$(comm -13 <(printf '%s\n' "$scan_policy") <(printf '%s\n' "$ud_scanned"))"
  [ -n "$miss_scan" ]  && err "I12: policy marks these core subtrees 'scan' but unregistered-drift.sh does NOT scan them: $(echo $miss_scan). A scan-marked dir the tool skips is a silent-drift hole."
  [ -n "$extra_scan" ] && err "I12: unregistered-drift.sh scans these but the policy does not mark them 'scan': $(echo $extra_scan). Add a 'scan' row or drop them from the ls-tree."

  # --- I31: every scan-marked subtree has a DISPOSITION in register-drift.sh -----
  # I12 above makes a scan-marked subtree REPORTABLE. It says nothing about what the operator
  # does next, and the report hands them exactly one command: register-drift.sh. That script
  # recognised `skills/ai-dlc/*` and `team-roles/*`, named a refusal for `hooks/*`, and dropped
  # everything else into `unrecognized core path` — a message that reads like a typo in a path
  # the REPORT ITSELF supplied. Measured: `skills/ai-dlc-setup` and `schemas` are both scan-marked
  # and both landed there, so a consumer with deliberate divergence in either had no sanctioned
  # disposition at all, and the pull re-reported HARD- forever.
  #
  # So bind the second list to the first. The case labels are DERIVED from the script — a hand
  # copy of them here would be the same rot one file over.
  RD="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/register-drift.sh"
  if [ -f "$RD" ]; then
    rd_disposed="$(awk '/^case "\$REL" in/{f=1; next} f && /^esac/{exit} f' "$RD" \
      | grep -oE '^[[:space:]]*[a-z][A-Za-z0-9_./*|-]*\)' \
      | tr -d ' )' | tr '|' '\n' | sed 's#/\*$##' | grep -v '^\*$' | sort -u)"
    if [ -z "$rd_disposed" ]; then
      err "I31: could not parse any case label out of register-drift.sh — the check below would pass on nothing. Fix the parse, do not delete the check."
    else
      no_disp="$(comm -23 <(printf '%s\n' "$scan_policy") <(printf '%s\n' "$rd_disposed"))"
      [ -n "$no_disp" ] && err "I31: these core subtrees are I12 'scan' (so unregistered-drift.sh REPORTS them and the report hands the operator register-drift.sh) but register-drift.sh has no case for them: $(echo $no_disp). They fall to 'unrecognized core path', which reads as a bad path rather than a structural refusal. Give each one a registering case or a NAMED no-grain refusal."
    fi
  fi
fi

# --- I32: a Check 17 skill PIN names the skill its own step file invokes -------
# THE DEFECT. Check 17's arms pin a provenance block to a skill NAME, and the step file that
# runs the evaluation names the skill it INVOKES. Two files, one fact, nothing comparing them.
# v0.169.0 repointed `research-requirements.md` §3 from `/bmad-validate-prd` to `/bmad-prd` and
# left the arm pinning the old name, so the gate would have failed on a correctly-executed run
# — and nothing said so for three minors, because a pin and an invocation look identical when
# read one file at a time.
#
# SCOPED TO `bmad-*` PINS, on a stated and derivable ground. The native `ai-dlc-*` reviews are
# invoked by NO step file by design — team-roles/adversary.md is explicit that a convergence
# review "invoke[s] NO skill", so the story-readiness arm's `ai-dlc-adversary-review` appears in
# zero step files and always would. Measured before this check was written; a literal-invocation
# join over all arms would have fired on it. A prefix is the rule, not a hand-listed exemption.
GV="$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md"
PB_SCHEMA="$REPO_ROOT/core/schemas/provenance-block.json"
if [ -f "$GV" ] && [ -f "$PB_SCHEMA" ]; then
  # Arms of Check 17, one per line: "<parenthetical>|<required skill>". Multi-line arms are
  # joined first — `--require-skill` routinely wraps onto the next line.
  arms="$(awk '/<!-- CHECK_LOADED: 17 -->/{on=1} /<!-- CHECK_LOADED: 18 -->/{on=0}
    on && /^- \*\*/ { if (buf != "") print buf; buf=$0; next }
    on && buf != ""  { buf = buf " " $0 }
    END { if (buf != "") print buf }' "$GV" \
    | sed -nE 's/^- \*\*[^(]*\(([^)]*)\).*--require-skill[[:space:]]+`?([A-Za-z0-9._-]+)`?.*$/\1|\2/p')"
  # Step-file basenames, DERIVED from the tree — never a second list to keep in sync.
  step_names="$(cd "$REPO_ROOT/core/skills/ai-dlc/steps" 2>/dev/null && ls *.md 2>/dev/null | sed 's/\.md$//')"
  n_bmad_arms=0
  while IFS='|' read -r hint skill; do
    [ -n "$skill" ] || continue
    case "$skill" in bmad-*) ;; *) continue ;; esac
    n_bmad_arms=$((n_bmad_arms + 1))
    step=""
    for s in $step_names; do
      case "$hint" in *"$s"*) [ ${#s} -gt ${#step} ] && step="$s" ;; esac
    done
    if [ -z "$step" ]; then
      err "I32: Check 17's arm '($hint)' pins '$skill' but its parenthetical names no step file under core/skills/ai-dlc/steps/. The arm has to say which step runs the evaluation, or the pin cannot be joined to anything."
      continue
    fi
    # The step may name the pinned skill or any name the schema records as the same evaluation
    # under a different release's name.
    accepted="$skill $(python3 - "$PB_SCHEMA" "$skill" <<'PY' 2>/dev/null
import json, sys
sup = {k: v for k, v in json.load(open(sys.argv[1])).get("superseded_skills", {}).items() if not k.startswith("$")}
want = sys.argv[2]
print(" ".join(sorted({v for k, v in sup.items() if k == want} | {k for k, v in sup.items() if v == want})))
PY
)"
    hit=0
    for a in $accepted; do
      grep -q -- "$a" "$REPO_ROOT/core/skills/ai-dlc/steps/$step.md" 2>/dev/null && hit=1 && break
    done
    [ "$hit" -eq 1 ] || err "I32: Check 17's '$hint' arm pins --require-skill '$skill', but steps/$step.md never names it (nor any superseded name for it). The gate then fails a correctly-executed run: the step invokes one skill and the pin demands another. Repoint whichever is stale — they are one fact in two files."
  done <<EOF
$arms
EOF
  # NON-VACUITY. Every guard above runs inside the loop, so an arm regex that stops matching
  # scans nothing and reports clean — which is the failure this whole check exists to end.
  [ "$n_bmad_arms" -gt 0 ] \
    || err "I32 matched no bmad-* skill pin in Check 17 at all. Either every arm lost its --require-skill, or the arm grammar changed and this check now compares nothing. 'Nothing to compare' must not read as 'the pins agree'."
fi

# --- I33: a fixture never reaches a core subtree by walking up from a RESOLVED script --
# THE DEFECT. `core/fixtures/story-provenance/run.sh` located the schema as
# `$(dirname "$WRITER")/../schemas/...`. That holds in the distribution, where the writer and
# the schema share a parent, and fails on EVERY consumer, where the install mapping splits
# them: core/scripts/<x> -> <root>/scripts/ai-dlc/<x> while core/schemas/ -> <root>/.claude/
# schemas/. The fixture was green here and red there, and because step 2 requires the derived
# fixtures green BEFORE the push, that red was a permanent stop on the consumer's self-update.
#
# The house pattern is already established and is not this: root the chain at the FIXTURE's own
# self-location and name both layouts explicitly (check-17-counts does), or ask the tool that
# owns the path (`stamp-story-provenance.sh --print-schema`). What must not happen is a second,
# private derivation hanging off a path some other resolver produced.
#
# MEASURED BEFORE WRITING: after the fix, this pattern occurs ZERO times across every
# core/fixtures/**/*.sh. The false-positive set is empty today, which is the only reason this
# is a check rather than a lint nobody can keep green. The subtree list is DERIVED from ls core/.
fx_walk_hits=""
fx_sh_count=0
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  fx_sh_count="$(find "$REPO_ROOT/core/fixtures" -name '*.sh' -type f 2>/dev/null | wc -l | tr -d ' ')"
  for sub in $(ls -d "$REPO_ROOT"/core/*/ 2>/dev/null | sed 's|.*/core/||; s|/$||'); do
    [ "$sub" = "fixtures" ] && continue
    hits="$(grep -rlE "dirname \"\\\$[A-Za-z_][A-Za-z0-9_]*\"\)(/\.\.)+/$sub/" \
      "$REPO_ROOT/core/fixtures" --include='*.sh' 2>/dev/null || true)"
    [ -n "$hits" ] && fx_walk_hits="$fx_walk_hits $(echo $hits | sed "s|$REPO_ROOT/||g")"
  done
  if [ "$fx_sh_count" -eq 0 ]; then
    err "I33 found no *.sh under core/fixtures/ to scan. A scan over nothing reports clean, which is the shape this check exists to end."
  elif [ -n "$fx_walk_hits" ]; then
    err "I33: these fixtures reach a core subtree by walking up from a path another resolver produced:$fx_walk_hits. That parent-sharing holds in core/ and is broken by the install mapping on every consumer, so the fixture goes green here and red there — and step 2 turns a red derived fixture into a permanent stop on the self-update. Root the chain at the fixture's own self-location and name both layouts, or ask the tool that owns the path."
  fi
fi

# --- I33b: the same walk, with a VARIABLE in between --------------------------
# I33's grammar requires the `dirname` call and the `/..` walk in ONE expression. The
# defect does not: `core/fixtures/whole-read-pool/run.sh` shipped at v0.322.0 as
#
#     SCRIPTS_DIR="$(dirname "$VALIDATOR")"
#     SPRINT_SCHEMA="$SCRIPTS_DIR/../schemas/sprint-status.json"
#
# which is the identical defect one assignment apart, and I33's own pattern returns ZERO
# on that file. **A zero over the wrong grammar reads exactly like a clean tree** -- and
# I33's header records "this pattern occurs ZERO times" as its false-positive measurement,
# which was true of the single-expression form and blind to this one. Same shape as I54 ->
# I54b, where the pipeline form sat outside I54's grammar by construction.
#
# THE COST WAS PAID BEFORE IT WAS FOUND. The fixture was green in the distribution and
# exited 2 on the reference consumer, whose pre-push blocks on it -- so the consumer could
# not push without --no-verify, and the v0.322.0 pool arm that stops the locked-requirements
# move grading itself was unreachable on every consumer. The consumer filed it as PC-S326.
#
# MEASURED BEFORE SHIPPING: this form occurs ONCE across every core/fixtures/**/*.sh -- the
# file above -- and ZERO times after the fix. The false-positive set is empty.
# ONE PREDICATE, TWO CALLERS. The scan below and the probe beneath it call the SAME
# function. An earlier draft of this invariant inlined the detection twice -- so blinding
# the corpus scan left the probe passing against its own private copy, and the probe would
# have certified an instrument it never exercised. That is the "a check that cannot fire
# reads exactly like one that passed" class, arriving inside the guard against it.
# ONE AWK PASS OVER THE WHOLE CORPUS, NOT ONE sed PLUS ONE sort PER FILE. The per-file form
# this replaced forked a `sed` and a `sort -u` for EVERY member of the corpus and a `grep` per
# declared variable -- 645 forks of the validator's 3835, of which 608 were the unconditional
# per-file pair. Only 29 of 302 corpus files declare a dirname variable at all, so 273 of them
# paid two forks to produce an empty set. Measured on the live corpus, 3 interleaved reps:
# 1.336/1.363/1.403s for the shell form against 0.225/0.218/0.226s for this one.
#
# THE PROGRAM HOLDS NO WHOLE FILE. An earlier draft buffered every line into `lines[]` so the
# walk-up scan could revisit them after the declaration set was complete, which is the shape
# `BL-267` records against I59. This one collects the declared names and the walked-up names
# in the SAME single pass and intersects them at end-of-file, so its memory is the number of
# names in one file rather than that file's length. Order does not matter to the result, and
# must not: the shell form asked `grep` about the WHOLE file, so a walk-up written ABOVE its
# own declaration was a hit there and is a hit here. Both directions are seeded in
# core/fixtures/enforcement-map-derivations.
#
# `[[:space:]]`, NOT `[ \t]`. The predicate this replaced anchored on the POSIX class, which
# has six members; a two-member class is a DIFFERENT predicate that silently reclassifies a
# form-feed-indented declaration as a non-instance. `0.589.0` shipped exactly that narrowing in
# two ported awk programs and invented a false finding with it.
#
# NO APOSTROPHE ANYWHERE IN THIS PROGRAM, comments included. It is a single-quoted shell
# literal, so one apostrophe closes it and the remainder executes as shell.
I33B_WALK_AWK='
  FNR == 1 { if (fn != "") i33b_flush(); fn = FILENAME; nv = 0; delete vars; delete seen; delete walk }
  # A DECLARATION: `NAME="$(dirname "$OTHER")"`, at the head of the line, as the sed anchored it.
  /^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*="\$\(dirname "\$[A-Za-z_][A-Za-z0-9_]*"\)"/ {
    s = $0
    sub(/^[[:space:]]*/, "", s)
    n = substr(s, 1, index(s, "=") - 1)
    # `sort -u` in the shell form: a name declared twice in one file is reported once.
    if (!(n in seen)) { seen[n] = 1; vars[++nv] = n }
  }
  # A WALK-UP: `$NAME/../` or `${NAME}/../`, anywhere on any line. The name is matched to its
  # END, so a bare-sigil reference cannot be satisfied by a LONGER name that merely starts the
  # same way -- the corpus carries both `d` and `_d`, and a substring test conflates them.
  {
    rest = $0
    while ((p = index(rest, "$")) > 0) {
      rest = substr(rest, p + 1)
      if (substr(rest, 1, 1) == "{") {
        t = substr(rest, 2); c = index(t, "}")
        if (c > 0 && substr(t, c + 1, 4) == "/../") walk[substr(t, 1, c - 1)] = 1
      } else if (match(rest, /^[A-Za-z_][A-Za-z0-9_]*/)) {
        if (substr(rest, RLENGTH + 1, 4) == "/../") walk[substr(rest, 1, RLENGTH)] = 1
      }
    }
  }
  END {
    if (fn != "") i33b_flush()
    # THE SCANNED COUNT, to its own file. awk reports an unopenable operand on stderr and exits
    # 1, unlike `getline < file` which returns -1 in silence -- but the caller must not have to
    # rely on that, so what reached the program is counted and compared against what was LISTED.
    if (SCANFILE != "") printf "%d\n", nfiles + 0 > SCANFILE
  }
  function i33b_flush(   i) {
    for (i = 1; i <= nv; i++) if (vars[i] in walk) printf "%s($%s)\n", fn, vars[i]
    nfiles++
  }
'
i33b_scan() { # i33b_scan <file>... -> one line per (file, variable) that walks up
  [ "$#" -gt 0 ] || return 0
  awk -v SCANFILE="${I33B_SCANFILE:-}" "$I33B_WALK_AWK" "$@" 2>/dev/null
}


i33b_hits=""
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  # THE COUNT IS TAKEN OVER WHAT THE SCANNER READ, NOT OVER WHAT THE `find` LISTED. A floor
  # guard on the list is a claim about the `find`; it says nothing about whether the scan ever
  # opened those files, and a corpus listed and never read reports the same clean line as a
  # scanned one. I59 shipped precisely that at `0.588.0` through `getline`, which fails in
  # silence. Here the two counts are derived independently and compared.
  I33B_SCANFILE="$(mktemp 2>/dev/null)"
  i33b_list="$(find "$REPO_ROOT/core/fixtures" -name '*.sh' -type f 2>/dev/null | sort)"
  i33b_listed="$(printf '%s\n' "$i33b_list" | grep -c . || true)"
  if [ "$i33b_listed" -gt 0 ]; then
    # Word-splitting on newline only: a corpus path carrying a space would otherwise split.
    IFS='
'
    set -f
    # shellcheck disable=SC2086
    _r="$(i33b_scan $i33b_list)"
    set +f
    unset IFS
    [ -n "$_r" ] && i33b_hits="$i33b_hits $(printf '%s' "$_r" | sed "s|$REPO_ROOT/||g" | tr '\n' ' ')"
    i33b_scanned="$(cat "$I33B_SCANFILE" 2>/dev/null)"
    [ -n "$i33b_scanned" ] || i33b_scanned=0
    [ "$i33b_scanned" -eq "$i33b_listed" ] || err "I33b listed $i33b_listed fixture script(s) and SCANNED only $i33b_scanned. The corpus its scanner actually opened is smaller than the one it enumerated, so the clean result below is about a set nobody chose. An unreadable or vanished member reads exactly like a conforming one."
  else
    err "I33b found no fixture scripts under core/fixtures, so its corpus scan asserted nothing this run. An empty corpus exits clean and reads exactly like a tree in which every file passed."
  fi
  rm -f "$I33B_SCANFILE"
  unset I33B_SCANFILE
fi

if [ -n "${i33b_hits// /}" ]; then
  err "I33b: these fixtures reach a sibling subtree by walking up from a dirname VARIABLE:${i33b_hits}. I33 catches the one-expression form and this is the same defect one assignment apart -- true in core/, broken by the install mapping on every consumer (core/scripts/<x> -> scripts/ai-dlc/<x> while core/schemas/ -> .claude/schemas/). Root the chain at the fixture's own self-location and name BOTH layouts, the way sprint-status.sh:129-153 resolves this same schema."
fi

# --- I33c: a SELF-ROOTED walk must name BOTH layouts ---------------------------
# I33 AND I33b BOTH CHECK WHERE A CHAIN IS ROOTED, AND NEITHER CHECKS THAT BOTH LAYOUTS ARE
# NAMED. Rooting at the fixture's own location is the form both of them PRESCRIBE as the
# remedy -- "root the chain at the fixture's own self-location and name both layouts" -- and
# only the first half of that sentence has ever been mechanised. So a self-rooted chain
# naming ONE layout passes both invariants and is the identical consumer-side failure.
#
# THE DEFECT. v0.343.0 shipped `core/fixtures/apply-drift-after-write/seed.sh` with
#
#     _SCHEMA_SRC="$(cd "$(dirname "$0")/../.." && pwd)/schemas/layer-adjudication-register.json"
#
# which resolves in the distribution, where the seed and `core/schemas/` share the `core/`
# parent, and resolves nowhere on a consumer, where `install.sh` splits that parent:
# `core/fixtures/` -> `tests/fixtures/` at the project root while `core/schemas/` ->
# `.claude/schemas/`. The seed took its own FIXTURE BROKEN arm and exited 2 on every
# consumer -- and because step 2 requires the derived fixtures green BEFORE the push, that
# red is a permanent stop on the self-update. Reported by the reference consumer against the
# 0.341.0 -> 0.344.0 pull, and reproduced on a tree built by running install.sh into an
# empty directory.
#
# AND THE `cd … && pwd` SPELLING IS A THIRD ONE. I33's grammar wants the dirname and the
# walk in one expression; I33b's wants a variable in between. This form normalises through
# `cd`/`pwd`, so BOTH of them return zero on it -- the third appearance of "a zero over the
# wrong grammar reads exactly like a clean tree", after I33 -> I33b and I54 -> I54b.
#
# MEASURED BEFORE SHIPPING: across every core/fixtures/**/*.sh this grammar matches ONE
# file -- the one above -- and its false-positive set is EMPTY. After the fix it matches
# none.
#
# COMMENTS ARE EXCLUDED, AND THAT NARROWING IS DERIVED FROM ONE MEASURED FALSE POSITIVE --
# this invariant's first run flagged the very file it had just fixed, because the fix's own
# comment QUOTES the defective expression to explain it. A scanner satisfied by its own
# documentation is the I87 narrowing arriving again; the same run that found it is why the
# filter is here rather than in a later release.
#
# ONE PATTERN, TWO USES, AND THE SECOND ONE IS WHY THIS IS NOT A NESTED LOOP. The first
# draft ran `i33c_scan` for every (subtree, fixture file) pair -- 8 x 210 = 1680 invocations,
# three processes each. Measured against the validator this invariant lives in: 13.0s before
# I33c, 18.1s after, a 39% regression on a program the enforcement-map fixtures re-run dozens
# of times per shard, and those shards are the fixture suite's POLE. It moved the suite's
# whole wall clock. The corpus scan below therefore does what I33 does -- one recursive grep
# per subtree to find CANDIDATE files -- and pays for the per-line refinement only on files
# that already matched, which today is none.
i33c_pat() { # i33c_pat <subtree> -> the ERE, defined once and used by both callers
  printf '(dirname "\\$0"\\)(/\\.\\.)+/%s/|cd "\\$\\(dirname "\\$0"\\)(/\\.\\.)+" && pwd\\)/%s/)' "$1" "$1"
}
i33c_scan() { # i33c_scan <file> <subtree> -> the offending line(s), if any
  grep -nE "$(i33c_pat "$2")" "$1" 2>/dev/null \
    | grep -vE '^[0-9]+:[[:space:]]*#' \
    | grep -vE '\.claude/'"$2"'/'
}

i33c_subs="$(ls -d "$REPO_ROOT"/core/*/ 2>/dev/null | sed 's|.*/core/||; s|/$||' | grep -v '^fixtures$')"
if [ -z "$i33c_subs" ]; then
  err "I33c derived NO core subtree to scan for, so its corpus scan could only report clean. The subtree list is derived from ls core/ and an empty one is an instrument failure, not a pass."
fi


i33c_hits=""
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  for _sub in $i33c_subs; do
    # CANDIDATES first, one recursive grep per subtree. The refinement below (comment lines,
    # a consumer candidate on the same line) is per-line and only a matched file can need it.
    for _sf in $(grep -rlE "$(i33c_pat "$_sub")" "$REPO_ROOT/core/fixtures" --include='*.sh' 2>/dev/null | sort); do
      _r="$(i33c_scan "$_sf" "$_sub")"
      [ -n "$_r" ] && i33c_hits="$i33c_hits $(printf '%s' "${_sf#$REPO_ROOT/}" )"
    done
  done
fi
if [ -n "${i33c_hits// /}" ]; then
  err "I33c: these fixtures walk up from their OWN location into a core subtree while naming only the DISTRIBUTION layout:${i33c_hits}. Self-rooting is what I33 and I33b prescribe and it is only half the remedy -- install.sh splits the parent (core/fixtures/ -> tests/fixtures/ at the project root, core/schemas/ -> .claude/schemas/), so the fixture is green here and exits nonzero on every consumer, which step 2 turns into a permanent stop on the self-update. Add the consumer candidate beside the distribution one, as apply-drift-after-write/seed.sh now does."
fi

# --- I106: a SHIPPING fixture never resolves its root by walking for VERSION (I33 family) ---
# I33, I33b and I33c all check the SHAPE of a chain that reaches a core subtree. None of
# them checks the MARKER a fixture walks up for, and a marker walk is the fourth spelling of
# the same consumer-side failure: `while ...; do [ -f "$_d/VERSION" ] && break; done` finds
# the distribution root here and finds NOTHING on an installed consumer, whose stamp is
# `.claude/.ai-dlc-version` and which carries no VERSION file at all. The fixture then takes
# its own FIXTURE BROKEN arm, exits 2, and the consumer's pre-push -- which treats a nonzero
# run.sh as FAIL -- refuses the push that would land the release carrying it.
#
# THE DEFECT. v0.491.0 shipped `core/fixtures/preclassify-rename-row/run.sh` with that walk,
# copied from `settings-merge-unparseable-template/run.sh`, where it is CORRECT -- that
# fixture is `.dist-only` and never reaches a consumer. Reported by the reference consumer
# against the 0.489.0 -> 0.491.0 apply, against a control fixture green in the same run, and
# reproduced on a tree built by running install.sh into an empty directory.
#
# THE POPULATION IS THE SHIP SET, DERIVED THE WAY install.sh DERIVES IT: every fixture
# directory with no `.dist-only` marker. A `.dist-only` fixture may walk for VERSION -- eight
# do today, and the walk is the right resolver for a battery that only ever runs here.
#
# MEASURED BEFORE SHIPPING: the grammar matches 9 files across core/fixtures; 8 are
# `.dist-only`; the ninth is the defect. After the fix it matches 0 shipping files. Comment
# lines are excluded for the reason I33c records --
# the fix's own comment names the walk to explain why it is gone.
i33d_pat='\[ ! -f "\$[A-Za-z_][A-Za-z0-9_]*/VERSION" \]|\[ -f "\$[A-Za-z_][A-Za-z0-9_]*/VERSION" \]'
i33d_scan() { # i33d_scan <file> -> offending non-comment line(s), if any
  grep -nE "$i33d_pat" "$1" 2>/dev/null | grep -vE '^[0-9]+:[[:space:]]*#'
}

i33d_ship_hits() { # i33d_ship_hits <fixtures-root> -> each SHIPPING walk-up file, one per line
  # The fixture dir is the first path component under the root, by parameter expansion only
  # (no dirname fork per step), and .dist-only is checked BEFORE i33d_scan runs.
  local _root="$1" _sf _fd _r
  for _sf in $(grep -rlE "$i33d_pat" "$_root" --include='*.sh' 2>/dev/null | sort); do
    _fd="${_sf#"$_root"/}"
    _fd="$_root/${_fd%%/*}"
    [ -f "$_fd/.dist-only" ] && continue
    _r="$(i33d_scan "$_sf")"
    if [ -n "$_r" ]; then echo "$_sf"; fi
  done
}


i33d_hits=""
i33d_ship_n=0
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  # CANDIDATES first, one recursive grep; the ship-set filter is paid only on matched files.
  for _sf in $(i33d_ship_hits "$REPO_ROOT/core/fixtures"); do
    i33d_hits="$i33d_hits ${_sf#$REPO_ROOT/}"
  done
  i33d_ship_n="$(ls -d "$REPO_ROOT"/core/fixtures/*/ 2>/dev/null | while IFS= read -r _d; do [ -f "$_d.dist-only" ] || echo x; done | grep -c x || true)"
fi
[ "${i33d_ship_n:-0}" -gt 0 ] || err "I106 derived ZERO shipping fixtures, so its corpus scan could only report clean. The ship set is derived from the absence of .dist-only markers and an empty one is an instrument failure, not a pass."
if [ -n "${i33d_hits// /}" ]; then
  err "I106: these SHIPPING fixtures resolve their root by walking up for a VERSION file:${i33d_hits}. An installed consumer has no VERSION at its root (its stamp is .claude/.ai-dlc-version), so the walk finds nothing there, the fixture exits 2, and the consumer's pre-push refuses the push that lands the release. Root at the fixture's own location -- three levels up is the project root in both layouts -- and name the distribution and consumer candidates side by side, as preclassify-rename-row/run.sh and context-provenance/run.sh do. A fixture that genuinely needs the distribution root is .dist-only, and says why in the marker."
fi

# --- I20: every fixture is DRIVEN, or declares in writing that it cannot be -----
# core/git-hooks/pre-push runs the fixture suite as
#
#     for d in tests/fixtures/*/; do
#       [ -f "$d/run.sh" ] || continue
#
# directly beneath the comment "a fixture never driven is a green light nobody earned."
# A fixture with no run.sh is therefore SKIPPED on every push, silently, while still
# being declared an adversarial self-test in the map. Two fixtures (one since removed)
# sat in that hole for their entire existence: both were `echo`
# statements describing artifacts they never created, both were bound to a check, and
# no gate, hook or suite could tell them from fixtures that passed.
#
# The hole is structural, not a property of those two — the NEXT driverless fixture
# disappears the same way. So require, of every fixture on disk: a run.sh, or a README
# that states plainly why one is impossible. Two fixtures legitimately cannot have one
# (check-h1-recursion tests an LLM's control flow; check-manifest-bypass tests an LLM's
# read of loaded context — no script observes either), and the exemption is DERIVED
# from each README rather than hand-listed here, because a hand-list is the shape that
# rots: the list itself becomes the thing nobody updates.
#
# Scope: this validator is a dev-repo gate (not installed, not called by pre-push), so
# I20 binds fixtures where they are AUTHORED. A fixture that reaches a consumer without
# a driver has already passed through here.
EXEMPT_MARKER='No `run.sh`, deliberately'
for d in "$REPO_ROOT"/core/fixtures/*/; do
  [ -d "$d" ] || continue
  name="${d%/}"; name="${name##*/}"
  [ -f "$d/run.sh" ] && continue
  if [ ! -f "$d/README.md" ]; then
    err "I20 fixture '$name' has neither run.sh nor a README. pre-push skips it silently, so it is indistinguishable from a fixture that passed. Add a driver, or a README stating why one is impossible (marker: '$EXEMPT_MARKER')."
    continue
  fi
  grep -qF "$EXEMPT_MARKER" "$d/README.md" \
    || err "I20 fixture '$name' has no run.sh and its README does not declare the exemption. pre-push skips it silently ('[ -f \"\$d/run.sh\" ] || continue'), so it reads exactly like a fixture that passed. Add a driver, or state why one is impossible with the marker '$EXEMPT_MARKER' and the reason."
done

# --- I21: ONE home for the reconcile helpers, and nothing may grow a second.
#
# `section_of()` is THE section resolver the drift classifiers share, and its divergence
# has already SHIPPED TWICE:
#
#   v0.52.0 — readopt-override's copy was WEAKER than layer-drift's, so it could not
#             resolve the anchor layer-drift had just blocked on, found no stale lines,
#             and would have CLEARED the block.
#   v0.54.2 — register-drift's copy was STRICTER, so it misfiled a renamed section
#             (`## Escalation Protocol` vs core's `## Escalation`) as an ADDITION, which
#             would have rendered core's heading and the consumer's side by side.
#
# Both times the remedy was to hand-copy one body over the other, and both times the
# CHANGELOG recorded "there is one resolver" while nothing MADE it one — so the copies
# drifted again. v0.90.0 finally collapsed all three into reconcile/lib.sh, which the
# three classifiers now source. That fixed the INSTANCES. It did not fix the HOLE:
# nothing stops a fourth file from inlining its own `section_of()` tomorrow, and the
# failure mode is silent by construction — a private copy runs, resolves differently,
# and the tool reports a confident verdict computed from the wrong section.
#
# Same shape as I19, and the same remedy: where the duplicate MUST exist the copies are
# bound (I15, I18); here it must not exist at all, so assert it does not come back rather
# than binding a copy into permanence.
#
# The helper set is DERIVED from lib.sh's own definitions, never hand-listed — a
# hand-list is the thing that stops being updated (I8's site table, I12's scan set).
# Two failures, because a helper can go wrong in two directions: a file that REDEFINES
# it has a private copy that can drift, and a file that CALLS it without sourcing lib.sh
# has a call that cannot resolve at all.
RLIB="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/lib.sh"
if [ ! -f "$RLIB" ]; then
  err "I21 cannot find core/skills/ai-dlc-update/reconcile/lib.sh. The check that keeps the shared drift helpers single-homed just went vacuous — it must locate the library or fail loudly, never pass by finding nothing to bind."
else
  # `trap` IS NOT A HELPER. lib.sh defines a function by that name to SHADOW the builtin in every
  # sourcing shell (I115 owns why), and every reconcile script that never sources lib.sh calls
  # the builtin legitimately. Left in the derived set, it scored five of them as calling a lib.sh
  # helper without sourcing it: emit-report, predicate-differential, self-update-gate,
  # settings-merge and setup-site-drift, all false.
  lib_fns="$(sed -n 's/^\([a-z_][a-z0-9_]*\)() {.*/\1/p' "$RLIB" | grep -vx trap)"
  if [ -z "$lib_fns" ]; then
    err "I21 found no function definitions in reconcile/lib.sh. Either the library was emptied or its definition form changed; either way the no-second-copy assertion is now testing nothing and would pass against a tree with four resolvers in it."
  else
    # ONE awk pass per file, not two greps per (file, helper) pair. The predicates are
    # transcribed unchanged — same comment stripping, same two regexes, same
    # define-beats-call precedence — and the reporting loop below still walks lib_fns in
    # lib.sh's own order inside the glob's file order, so the messages and the sequence
    # they appear in are identical. This is a fork count, not a subject set: on today's
    # tree the old shape forked ~600 greps here.
    for f in "$REPO_ROOT"/core/skills/ai-dlc-update/reconcile/*.sh; do
      [ -f "$f" ] || continue
      fbase="${f##*/}"
      [ "$fbase" = "lib.sh" ] && continue
      # Comment lines are stripped: every classifier documents WHY it sources lib.sh,
      # and a check that reads its own documentation as a violation is a check that
      # gets switched off.
      # Space-joined, not newline-joined: BSD awk rejects a literal newline inside a -v
      # value, and the failure is 144 lines of parse noise on stderr rather than a wrong
      # answer -- but a check whose helper set arrives empty would report nothing at all.
      seen="$(awk -v fns="$(printf '%s ' $lib_fns)" '
        BEGIN { n = split(fns, F, " ") }
        /^[[:space:]]*#/ { next }
        {
          if ($0 ~ /lib\.sh/) srcs = 1
          for (i = 1; i <= n; i++) {
            if (F[i] == "") continue
            if ($0 ~ "^[[:space:]]*" F[i] "\\(\\)[[:space:]]*\\{") D[F[i]] = 1
            else if ($0 ~ "(^|[^a-zA-Z0-9_])" F[i] "([^a-zA-Z0-9_]|$)") C[F[i]] = 1
          }
        }
        END {
          print "SOURCES\t" (srcs ? 1 : 0)
          for (i = 1; i <= n; i++) if (F[i] != "") print F[i] "\t" (D[F[i]] ? 1 : 0) "\t" (C[F[i]] ? 1 : 0)
        }
      ' "$f")"
      sources_lib=0
      case "$seen" in SOURCES$'\t'1*) sources_lib=1 ;; esac
      for fn in $lib_fns; do
        row="${seen#*$'\n'"$fn"$'\t'}"; row="${row%%$'\n'*}"
        case "$row" in
          1*)
            err "I21 reconcile/$fbase defines its own ${fn}(), but reconcile/lib.sh is its ONE home. A private copy is exactly the shape that shipped divergent resolvers in v0.52.0 and v0.54.2: each tool reports a confident verdict computed from a different section, and no run compares them. Delete the local definition and source lib.sh." ;;
          0$'\t'1)
            [ "$sources_lib" -eq 0 ] \
              && err "I21 reconcile/$fbase calls ${fn}() but never sources reconcile/lib.sh. The call resolves to nothing at runtime, and these scripts run on a consumer's pull — where the resulting empty section reads as 'no drift' rather than as an error. Add: . \"\$SELF/lib.sh\"" ;;
        esac
      done
    done
  fi
fi

# --- I22: every role has a config entry, and every entry resolves.
#
# The role file no longer states a model or an effort — `aiDlcRoles.<role>` in the
# consumer's settings.json does, and `ai-dlc-dispatch-guard.sh` reads it there. Two
# ways that can be silently wrong, and the guard FAILS OPEN on both, so neither
# announces itself at runtime:
#
#   1. A role file with no `aiDlcRoles` entry. The guard finds no model and no effort
#      and binds nothing; that teammate runs on whatever it inherits.
#   2. An entry whose `model` names a key `aiDlcModels` does not define. The key does
#      not resolve, so again nothing is bound.
#
# Both sides are DERIVED — role files off disk, entries out of the shipped template —
# because a hand-maintained list is this repo's recurring bug (I8's site table, I12's
# scan set, and I22's own two earlier escapes).
attr_of() { # attr_of <newline-prefixed "key<TAB>model<TAB>effort" rows> <key> <2|3>
  local rows="$1" key="$2" n="$3" row
  case "$rows" in *"
$key	"*) ;; *) return 0 ;; esac
  row="${rows#*"
$key	"}"; row="${row%%
*}"
  if [ "$n" = 2 ]; then printf '%s' "${row%%	*}"; else printf '%s' "${row#*	}"; fi
}

if [ ! -f "$SETTINGS_TMPL" ]; then
  err "I22 cannot find templates/settings.json.template. The check that keeps every role's model and effort resolvable just went vacuous — it must locate the shipped config or fail loudly, never pass by finding nothing to compare."
else
  role_files="$( { for _f in "$REPO_ROOT"/core/team-roles/*.md; do [ -f "$_f" ] || continue; _f="${_f##*/}"; printf '%s\n' "${_f%.md}"; done; } 2>/dev/null | sort -u)"
  declared="$(jq -r '.aiDlcRoles // {} | keys[]' "$SETTINGS_TMPL" 2>/dev/null | sort -u)"
  model_keys="$(jq -r '.aiDlcModels // {} | keys[]' "$SETTINGS_TMPL" 2>/dev/null | sort -u)"

  if [ -z "$role_files" ]; then
    err "I22 found no role files in core/team-roles/. Either the directory moved or it was emptied; either way this assertion is testing nothing."
  elif [ -z "$declared" ]; then
    err "I22 templates/settings.json.template declares no aiDlcRoles entries. Every role would dispatch with no model and no effort bound, silently, because ai-dlc-dispatch-guard.sh fails open on a missing entry. Restore the block."
  elif [ -z "$model_keys" ]; then
    err "I22 templates/settings.json.template declares no aiDlcModels keys, so no role's model can resolve. Restore the block."
  else
    for r in $role_files; do
      grep -qx "$r" <<<"$declared" \
        || err "I22 core/team-roles/$r.md ships but templates/settings.json.template has no aiDlcRoles entry for '$r'. A consumer installing fresh gets a role with no model and no effort; the dispatch guard fails open and that teammate runs on whatever it inherits. Add the entry."
    done
    # Every entry's model (when it has one — a party persona's model is optional, and
    # one without a model gets its model from /bmad-party-mode) must be a key aiDlcModels defines.
    #
    # One jq for the whole block instead of one per role, and the membership test moved
    # into the shell. Same two fields off the same file; the loops below still walk
    # `declared` (jq's sorted key order) so the errors keep their order.
    role_attrs="
$(jq -r '.aiDlcRoles // {} | to_entries[] | "\(.key)\t\(.value.model // "")\t\(.value.effort // "")"' "$SETTINGS_TMPL" 2>/dev/null)"
    model_nl="
$model_keys
"
    for r in $declared; do
      k="$(attr_of "$role_attrs" "$r" 2)"
      [ -n "$k" ] || continue
      case "$model_nl" in
        *"
$k
"*) ;;
        *) err "I22 aiDlcRoles.$r names model key '$k' but aiDlcModels does not define it. The key does not resolve, so ai-dlc-dispatch-guard.sh binds no model for that role and takes its fail-open branch. Add the key, or point the role at one that exists." ;;
      esac
    done
    # Effort is injected into the dispatch prompt as a `/effort <level>` directive, so
    # an unrecognised level would instruct a teammate to run a command that does not
    # exist. The guard drops one rather than passing it through; catch it here instead
    # of shipping a value that is silently ignored.
    for r in $declared; do
      e="$(attr_of "$role_attrs" "$r" 3)"
      [ -n "$e" ] || continue
      case "$e" in
        low|medium|high|xhigh|max) ;;
        *) err "I22 aiDlcRoles.$r declares effort '$e', which is not one of low/medium/high/xhigh/max. ai-dlc-dispatch-guard.sh drops an unrecognised level rather than injecting a directive for a command that does not exist, so that role would silently run at the session default." ;;
      esac
    done
    # pre-reviewer is read-only: its disallowedTools must name every direct write tool.
    # Bash stays open (the role runs git diff), so the property is "no direct write tool".
    pr_dt="$(jq -r '.aiDlcRoles["pre-reviewer"].disallowedTools // ""' "$SETTINGS_TMPL" 2>/dev/null)"
    for _t in Write Edit NotebookEdit; do
      case ", $pr_dt, " in
        *", $_t, "*) ;;
        *) err "I22 aiDlcRoles.pre-reviewer.disallowedTools ('$pr_dt') does not include $_t. The read-only pre-reviewer would carry a direct write tool; restore it in templates/settings.json.template." ;;
      esac
    done
  fi
fi

# --- I22b: the guard reads the blocks the template actually ships ---------------
# I22 checks the CONTENT of the config. Nothing checked that the guard still looks
# where that content lives. The hook resolves two top-level blocks by name; rename
# either in the template (or in the hook) and the lookups return empty, the guard
# takes its fail-open branch, and EVERY role dispatches unbound — with the suite
# green, because every other assertion here reads the template directly and would
# still pass. Bind the two ends: the block names are read OUT OF THE HOOK, never
# restated, and must exist in the shipped template.
DG_HOOK="$REPO_ROOT/core/hooks/ai-dlc-dispatch-guard.sh"
if [ ! -f "$DG_HOOK" ]; then
  err "I22b cannot find core/hooks/ai-dlc-dispatch-guard.sh."
elif [ ! -f "$SETTINGS_TMPL" ]; then
  : # I22 already reported the missing template
else
  blocks="$(grep -oE "\.aiDlc[A-Za-z]+\[" "$DG_HOOK" | sed 's/^\.//; s/\[$//' | sort -u)"
  if [ -z "$blocks" ]; then
    err "I22b found no .aiDlc*[...] lookup in ai-dlc-dispatch-guard.sh. Either the hook stopped reading its config or the lookup changed shape; either way this assertion can no longer tell which blocks the guard depends on and would pass without comparing anything."
  else
    for b in $blocks; do
      jq -e --arg b "$b" 'has($b)' "$SETTINGS_TMPL" >/dev/null 2>&1 \
        || err "I22b ai-dlc-dispatch-guard.sh reads the '$b' block but templates/settings.json.template does not ship one. Every lookup against it returns empty, the guard fails open, and every role dispatches with nothing bound — silently. Rename one end or the other, not just one."
    done
  fi
fi

# --- I24: H1's fixture set stays DERIVED, never restated in gate-validation.md --
# H1 used to carry a hand-typed check->fixture enumeration. It listed 7 checks while
# the map bound 11, so four checks shipped fixtures H1 could not see and the omission
# read exactly like coverage. The list is gone and the map is the single source; this
# asserts it does not grow back, and that every fixture the map names is one a check
# actually claims.
H1_SPAN="$(awk '/<!-- CHECK_LOADED: H1 -->/{on=1} on{print} on && /<!-- CHECK_LOADED: H2 -->/{exit}' \
  "$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md" 2>/dev/null)"
if [ -z "$H1_SPAN" ]; then
  err "I24 could not isolate the H1 span in gate-validation.md. A span that does not resolve scans nothing and reports clean."
else
  # H1's OWN fixture is exempt: it proves H1's manifest-completeness pass, so naming it
  # is a self-test reference, not a restatement of the coverage set H1 reads from the map.
  # Derived from the map's H1 entry, never hand-listed here.
  own_fx="$(awk '/^  - id: "H1"/{on=1} on && /fixtures:/{print; exit}' \
    "$REPO_ROOT/core/skills/ai-dlc/enforcement-map.yaml" | grep -oE 'tests/fixtures/[a-z0-9-]+' | sort -u)"
  restated="$(printf '%s\n' "$H1_SPAN" | grep -oE 'tests/fixtures/[a-z0-9-]+' | sort -u \
    | { [ -n "$own_fx" ] && grep -vxF "$own_fx" || cat; })"
  if [ -n "$restated" ]; then
    err "I24 the H1 check body names fixture path(s) directly: $(echo $restated). H1's check->fixture set is derived from enforcement-map.yaml's \`fixtures:\` bindings; a path restated here is the hand-maintained list growing back, and it is what let Checks 2, 2a, 25 and 26 ship fixtures H1 could not see. Cite the map, not the path. (H1's own bound fixture is exempt.)"
  fi
  # And the reverse direction: a fixture bound in the map must exist on disk. I4 already
  # covers this for enforcer paths; this closes it for the fixture bindings H1 now reads.
  for fx in $(grep -oE 'tests/fixtures/[a-z0-9-]+' "$REPO_ROOT/core/skills/ai-dlc/enforcement-map.yaml" | sed 's|tests/fixtures/||' | sort -u); do
    [ -d "$REPO_ROOT/core/fixtures/$fx" ] \
      || err "I24 enforcement-map.yaml binds fixture '$fx' but core/fixtures/$fx does not exist. H1 reads these bindings as its coverage set, so a dangling one is a check reporting coverage it does not have."
  done
fi

# --- I23: every SHIPPED rule-prose file is in the audit corpus -----------------
# audit-rule-files.sh enforces Rule 18 and rule-authoring.md over a corpus it
# builds itself. Nothing compared that corpus to the set install.sh delivers, so
# a rule file could ship to every consumer while being scanned by nothing, and
# the audit would report CLEAN over it. Both sides are DERIVED: the shipped set
# from install.sh's own copy paths, the corpus from `--list`.
AUDIT_SH="$REPO_ROOT/core/scripts/audit-rule-files.sh"
INSTALL_SH="$REPO_ROOT/scripts/install.sh"
if [ ! -f "$AUDIT_SH" ] || [ ! -f "$INSTALL_SH" ]; then
  err "I23 cannot run: audit-rule-files.sh or install.sh is missing. A skipped corpus check reads exactly like a covered corpus."
else
  corpus_list="$(cd "$REPO_ROOT" && bash core/scripts/audit-rule-files.sh --list 2>/dev/null | sort -u)"
  if [ -z "$corpus_list" ]; then
    err "I23 audit-rule-files.sh --list returned nothing from the distribution root. The corpus builder cannot see the distribution layout, so every class it reports is scanned over zero files."
  else
    rule_prose="$(cd "$REPO_ROOT" && ls core/skills/ai-dlc/*.md core/skills/ai-dlc/steps/*.md \
                    core/skills/ai-dlc/rule-bodies/*.md \
                    core/skills/ai-dlc/templates/*.md core/skills/ai-dlc/extensions/*.md \
                    core/skills/ai-dlc/overrides/*.md core/team-roles/*.md \
                    core/team-roles/appendix/*.md \
                    core/skills/ai-dlc-setup/SKILL.md core/skills/ai-dlc-update/SKILL.md \
                    core/skills/ai-dlc-update/reconcile/*.md patterns/*.md 2>/dev/null | sort -u)"
    # install.sh and the corpus list are read ONCE and matched in the shell. `grep -qF`
    # is a fixed-string containment test and so is bash's `*"$s"*`; `grep -qx` against a
    # path is a whole-line match. Same two questions, ~300 fewer forks over today's corpus.
    install_txt="$(cat "$INSTALL_SH")"
    corpus_nl="
$corpus_list
"
    unshipped=""
    for rp in $rule_prose; do
      base="${rp##*/}"; dir="${rp%/*}"
      # A skill-root file is matched by basename only: every skill-root path shares
      # the `core/skills/ai-dlc/` prefix, so a directory match there would call the
      # whole directory shipped and the check would assert nothing.
      if [ "$dir" = "core/skills/ai-dlc" ]; then
        case "$install_txt" in *"$base"*) ;; *) unshipped="$unshipped $rp"; continue ;; esac
      else
        case "$install_txt" in
          *"$dir/"*) ;;
          *"$base"*) ;;
          *) unshipped="$unshipped $rp"; continue ;;
        esac
      fi
      case "$corpus_nl" in
        *"
$rp
"*) ;;
        *) err "I23 $rp is installed into every consumer but is absent from the audit-rule-files.sh corpus. Rule 18 and rule-authoring.md are unenforced over it, and the audit reports CLEAN having never opened it. Add it to the corpus builder." ;;
      esac
    done
    for rp in $unshipped; do
      echo "  note: $rp is a rule-prose file that install.sh never ships; it is correctly outside the audit corpus." >&2
    done
  fi
fi

# --- I30: the two pre-push syntax globs are one set, mapped ---------------------
# vocabulary: pre-push shell-syntax globs
# vocabulary-invariant: I30
# vocabulary-owner: .githooks/pre-push
# vocabulary-extract: syntax-globs
# vocabulary-readers: core/git-hooks/pre-push
# A shipped script with a syntax error is a gate that cannot run at all, so both hooks
# run `bash -n` over every class of shipped script. The two lists are the same set
# expressed in two layouts, and nothing compared them: core validators moved to
# scripts/ai-dlc/ in v0.126.0, the distribution glob followed, the consumer glob did
# not. For four releases no shipped core validator -- and no part of the update engine
# that would deliver the fix -- was syntax-checked on any consumer, while the step
# printed the same green line either way.
#
# DERIVE the consumer set from the distribution set through the same map_consumer()
# apply.sh uses, and compare. A hand-kept pair is the bug; the pair is derivable.
syn_globs() { # <hook file> -> one glob per line, from the sentinel-bounded block
  # Join backslash continuations FIRST. A line-at-a-time reader drops every entry
  # after the first wrap, and it drops them from BOTH hooks alike -- so the compare
  # succeeds on two equally-truncated sets and reports agreement it never tested.
  # That is the exact vacuity this invariant is here to prevent, so it must not be
  # the way this invariant is implemented.
  sed -n '/# SYNTAX_GLOB_BEGIN/,/# SYNTAX_GLOB_END/p' "$1" \
    | awk '{ if (sub(/\\$/,"")) { printf "%s", $0 } else { print } }' \
    | sed -n 's/.*for f in \(.*\); *do.*/\1/p' \
    | tr -s ' \t' '\n' | grep -E '\*' | sort -u
}
if [ ! -f "$PP_DIST" ] || [ ! -f "$PP_CONS" ]; then
  err "I30 could not read one of the pre-push hooks (dist='$PP_DIST' consumer='$PP_CONS'). With one end missing this invariant compares nothing and prints the same line as a pass."
else
  syn_dist="$(syn_globs "$PP_DIST")"
  syn_cons="$(syn_globs "$PP_CONS")"
  if [ -z "$syn_dist" ] || [ -z "$syn_cons" ]; then
    err "I30 parsed ZERO globs out of the syntax_all() block in $( [ -z "$syn_dist" ] && echo '.githooks/pre-push' || echo 'core/git-hooks/pre-push' ). The SYNTAX_GLOB_BEGIN/END sentinels or the \`for f in\` shape changed. An empty set compares equal to an empty set, so this invariant fails closed rather than reporting agreement it never checked."
  else
    # map_consumer(), same rules as reconcile/preclassify.sh:154-163.
    syn_expect="$(printf '%s\n' "$syn_dist" | sed -E '
      s@^core/scripts/@scripts/ai-dlc/@;
      s@^core/fixtures/@tests/fixtures/@;
      s@^core/ci-templates/@.github/workflows/@;
      s@^core/git-hooks/@.githooks/@;
      s@^core/@.claude/@' | sort -u)"
    if [ "$syn_expect" != "$syn_cons" ]; then
      only_dist="$(comm -23 <(printf '%s\n' "$syn_expect") <(printf '%s\n' "$syn_cons") | tr '\n' ' ')"
      only_cons="$(comm -13 <(printf '%s\n' "$syn_expect") <(printf '%s\n' "$syn_cons") | tr '\n' ' ')"
      err "I30 the pre-push syntax globs have forked. Classes the distribution checks but no consumer does:${only_dist:- <none>}. Classes only the consumer checks:${only_cons:- <none>}. A class missing from the consumer hook is a class of shipped script that reaches every consumer with no syntax check, and the step prints the same green line as a full scan. Update core/git-hooks/pre-push's SYNTAX_GLOB block to the mapped image of the distribution's."
    fi
  fi
fi

# --- I66: ONE fixture-suite runner across both pre-push hooks ------------------
# I30 above joins the two hooks on the SYNTAX glob and has done since v0.126.x. The
# suite runner beside it was joined by nothing, and it forked for the project's whole
# history: the distribution ran its fixtures through a worker pool with a completeness
# assertion and an empty-suite guard, while the file install.sh copies into every
# consumer ran a serial `for` loop that returned 0 when the glob matched nothing AND
# when no directory carried a run.sh. Measured on the reference consumer before
# v0.226.0: 3 `xargs -P` here against 0 there, 5 completeness lines against 0, 1
# empty-suite guard against 0 -- and `cmp -s` said the consumer's installed hook was
# byte-identical to what core ships, so the consumer was running exactly that. Its
# suite passed when it ran nothing, in the one gate a consumer actually has.
#
# The consumer could not fix it either: install.sh:445 marks the hook "always
# overwrite -- upstream-owned", so a consumer-side pool is deleted at the next pull
# with nothing reporting the regression. That is what makes this a JOIN rather than
# advice.
#
# THE COMPARISON IS ON EXECUTABLE LINES ONLY, and that is the load-bearing choice.
# The two hooks' prose is deliberately different -- one addresses a maintainer of this
# repo, the other a consumer who must re-derive the pool size on their own box -- so
# requiring byte-identity of the whole block would force one of those audiences to
# read the other's measurements. Comments are therefore stripped before the diff.
# I64's finding is why the strip runs in this direction rather than the other: a join
# a COMMENT can satisfy is no join at all, because the token is present and the
# mechanism is absent. Here the comment is what may differ and the code is what may
# not, so nothing a comment says can make this invariant pass.
#
# The only permitted difference is the fixture root, which the install layout defines:
# core/fixtures/ here, tests/fixtures/ there. It is mapped, not exempted -- a block
# that differed anywhere else would still be reported.
# THE SENTINEL MATCH IS ANCHORED, and the mutant that made it so is worth stating.
# Written unanchored -- `/# FIXTURE_POOL_BEGIN/` -- the address still matches
# `# FIXTURE_POOL_BEGINS`, so renaming the sentinel extracted the block anyway and
# the zero guard below could never be reached by that mutation. The guard read as
# correct and was unreachable: this file's own recurring class, produced while
# building the check that names it. Anchoring is what makes a renamed sentinel
# extract EMPTY, which is the state the guard exists to refuse.
fx_pool_block() {
  sed -n '/^# FIXTURE_POOL_BEGIN$/,/^# FIXTURE_POOL_END$/p' "$1" \
    | grep -vE '^[[:space:]]*#' | grep -vE '^[[:space:]]*$'
}
if [ ! -f "$PP_DIST" ] || [ ! -f "$PP_CONS" ]; then
  err "I66 could not read one of the pre-push hooks (dist='$PP_DIST' consumer='$PP_CONS'). With one end missing this invariant compares nothing and prints the same line as a pass."
else
  fx_dist="$(fx_pool_block "$PP_DIST")"
  fx_cons="$(fx_pool_block "$PP_CONS")"
  # ZERO GUARD, and it is the same one I30 needs: two empty extractions compare EQUAL,
  # so a renamed sentinel would report agreement this invariant never tested. Fail
  # closed on either end being empty rather than reporting a match between nothings.
  if [ -z "$fx_dist" ] || [ -z "$fx_cons" ]; then
    err "I66 parsed ZERO executable lines out of the FIXTURE_POOL block in $( [ -z "$fx_dist" ] && echo '.githooks/pre-push' || echo 'core/git-hooks/pre-push' ). The FIXTURE_POOL_BEGIN/END sentinels moved or the block became comment-only. An empty set compares equal to an empty set, so this invariant fails closed rather than reporting agreement it never checked."
  else
    fx_expect="$(printf '%s\n' "$fx_dist" | sed 's|core/fixtures/|tests/fixtures/|g')"
    if [ "$fx_expect" != "$fx_cons" ]; then
      fx_diff="$(diff <(printf '%s\n' "$fx_expect") <(printf '%s\n' "$fx_cons") | sed -n '1,12p' | tr '\n' ' ')"
      err "I66 the two pre-push fixture-suite runners have forked. Mapped diff (distribution expected, consumer actual): ${fx_diff:-<none>}. The consumer hook is the ONLY fixture gate a consumer has and install.sh always overwrites it, so a runner that loses the pool, the empty-suite guard or the verdict-completeness assertion here reaches every consumer and cannot be repaired downstream. Bring core/git-hooks/pre-push's FIXTURE_POOL block to the mapped image of the distribution's."
    fi
  fi
fi

# I66, THE READSET_TOOLS SPAN SENTINELS. The comparison above strips comments, and the sentinels of the
# tools span are comments, so renaming one in a single hook is invisible to it while the hermetic runner
# (which extracts the span by those exact strings) exits 2 on every declared fixture of the consumer.
# Each hook must carry exactly one BEGIN and one END line, END after BEGIN, with at least one code line
# between them. ONE awk pass reads both hooks
# and prints `<file><TAB><reason>` per file, empty reason when the span is sound: a per-file grep/sed/cut
# chain here cost about fifty forks against the fork budget.
# THE READSET_KEYROWS SPAN IS HELD THE SAME WAY: the runner sources the shared declared-fixture composer out of the
# hook by its sentinel lines, so a renamed or emptied KEYROWS sentinel in one hook leaves --key-only exiting 2 and
# every sandbox run of that consumer with the verdict store OFF, and the comment-stripped compare above cannot see
# it. rt_scan takes the span NAME first.
# THE READSET_LOCK SPAN IS THE THIRD, held the same way AND byte for byte across the two hooks. The read-set deriver
# (core/scripts/derive-fixture-readsets.sh) sources the trace-window slot's pid-file writer and stale test out of
# whichever hook it finds, so a consumer whose span differed would judge the slot by different rules from this repo.
# The span sits INSIDE the FIXTURE_POOL block, so the comment-stripped compare above already binds its executable
# lines; what that compare cannot see is its comments and its sentinels. The compare here is WHOLE-SPAN, comments
# included, because the span is sourced verbatim; it holds no fixture-root path, so no tests/fixtures mapping applies.
rt_scan() { # <span name> <file>... -> one `<file>\t<reason>` line per file
  local rt_sn="$1"; shift
  awk -v B="# ${rt_sn}_BEGIN" -v E="# ${rt_sn}_END" '
    function fin() {
      if (f == "") return
      if (b != 1 || e != 1) r = "BEGIN x" b ", END x" e " (want exactly one of each)"
      else if (el < bl) r = "END (line " el ") is not after BEGIN (line " bl ")"
      else if (code == 0) r = "no code between the sentinels"
      else r = ""
      print f "\t" r
    }
    FNR == 1 { fin(); f = FILENAME; b = 0; e = 0; bl = 0; el = 0; code = 0; r = "" }
    $0 == B { b++; bl = FNR; inb = 1; next }
    $0 == E { e++; el = FNR; inb = 0; next }
    inb && $0 !~ /^[ \t]*#/ && $0 !~ /^[ \t]*$/ { code = 1 }
    END { fin() }' "$@"
}
RT_RUNNER="$REPO_ROOT/core/scripts/hermetic-run.sh"
if [ ! -f "$PP_DIST" ] || [ ! -f "$PP_CONS" ]; then
  err "I66 (tools span) could not read both pre-push hooks, so the span sentinels were not checked."
else
  rt_tab="$(printf '\t')"
  for rt_sn in READSET_TOOLS READSET_KEYROWS READSET_LOCK FIXTURE_EXIT PRESUITE_UNITS; do
    rt_out="$(rt_scan "$rt_sn" "$PP_DIST" "$PP_CONS")"
    while IFS="$rt_tab" read -r rt_f rt_r; do
      [ -n "$rt_r" ] || continue
      if [ "$rt_sn" = FIXTURE_EXIT ]; then
        err "I66 the FIXTURE_EXIT span of ${rt_f#$REPO_ROOT/} is unsound: ${rt_r}. The two hooks' refusal exits are compared through that span, so without exactly one sound pair of sentinel lines in each hook the comparison below reads nothing."
      elif [ "$rt_sn" = PRESUITE_UNITS ]; then
        err "I66 the PRESUITE_UNITS span of ${rt_f#$REPO_ROOT/} is unsound: ${rt_r}. The byte-identity compare below reads the span by those exact sentinel lines, and the consumer's pool-shadow marker exemption is scoped by them."
      else
        err "I66 the ${rt_sn} span of ${rt_f#$REPO_ROOT/} is unsound: ${rt_r}. Its extractor reads it by those exact sentinel lines: the hermetic runner exits 2 on every declared fixture without READSET_TOOLS, --key-only exits 2 and a sandbox run records nothing without READSET_KEYROWS, and the read-set deriver runs every trace window unslotted without READSET_LOCK."
      fi
    done <<RT_EOF
$rt_out
RT_EOF
  done
  # READSET_LOCK BYTE IDENTITY, through one extraction per hook.
  rl_span() { sed -n '/^# READSET_LOCK_BEGIN$/,/^# READSET_LOCK_END$/p' "$1"; }
  rl_d="$(rl_span "$PP_DIST")"; rl_k="$(rl_span "$PP_CONS")"
  if [ "$rl_d" != "$rl_k" ]; then
    rl_diff="$(diff <(printf '%s\n' "$rl_d") <(printf '%s\n' "$rl_k") | sed -n '1,12p' | tr '\n' ' ')"
    err "I66 the two pre-push hooks' READSET_LOCK spans have forked. Diff (distribution expected, consumer actual): ${rl_diff:-<none>}. core/scripts/derive-fixture-readsets.sh sources this span from whichever hook it finds, so a consumer would write and judge the trace-window slot by different rules, and install.sh always overwrites the consumer hook. Bring core/git-hooks/pre-push's READSET_LOCK span byte-identical to the distribution's."
  fi
  # FIXTURE_EXIT IDENTITY: the REFUSED -> exit 2 tail sits outside the pool, so the pool compare cannot see it.
  # Compared with comments and blanks stripped as fx_pool_block strips them; the span names no fixture root.
  fe_span() { awk '$0 == "# FIXTURE_EXIT_BEGIN" { p = 1 } p && $0 !~ /^[ \t]*#/ && $0 !~ /^[ \t]*$/ { print } $0 == "# FIXTURE_EXIT_END" { p = 0 }' "$1"; }
  fe_d="$(fe_span "$PP_DIST")"; fe_k="$(fe_span "$PP_CONS")"
  if [ "$fe_d" != "$fe_k" ]; then
    fe_diff="$(diff <(printf '%s\n' "$fe_d") <(printf '%s\n' "$fe_k") | sed -n '1,12p' | tr '\n' ' ')"
    err "I66 the two pre-push hooks' FIXTURE_EXIT spans have forked. Diff (distribution expected, consumer actual): ${fe_diff:-<none>}. A pool whose only red is a refusal must print 'pre-push: REFUSED.' and exit 2 in both hooks (steps/handoff.md step 3 branches on that line), and install.sh always overwrites the consumer hook. Bring core/git-hooks/pre-push's FIXTURE_EXIT span to the distribution's."
  fi
  # PRESUITE_UNITS IDENTITY, WHOLE SPAN, comments included: the queue, the key pass and the flush that run every pre-suite
  # step concurrently are one program in both hooks. What differs by layout or policy (PS_DECL_ROOT, PS_SKIP_OK) is set
  # OUTSIDE the span. An empty extraction on either end fails closed; two empty spans compare equal.
  pu_span() { sed -n '/^# PRESUITE_UNITS_BEGIN$/,/^# PRESUITE_UNITS_END$/p' "$1"; }
  pu_d="$(pu_span "$PP_DIST")"; pu_k="$(pu_span "$PP_CONS")"
  if [ -z "$pu_d" ] || [ -z "$pu_k" ]; then
    err "I66 parsed ZERO lines out of the PRESUITE_UNITS span in $( [ -z "$pu_d" ] && echo '.githooks/pre-push' || echo 'core/git-hooks/pre-push' ). The sentinels moved or are missing; an empty span compares equal to an empty span, so this invariant fails closed."
  elif [ "$pu_d" != "$pu_k" ]; then
    pu_diff="$(diff <(printf '%s\n' "$pu_d") <(printf '%s\n' "$pu_k") | sed -n '1,12p' | tr '\n' ' ')"
    err "I66 the two pre-push hooks' PRESUITE_UNITS spans have forked. Diff (distribution expected, consumer actual): ${pu_diff:-<none>}. The consumer runs its tree-level steps through the same queue and flush as the distribution, and install.sh always overwrites the consumer hook. Bring core/git-hooks/pre-push's PRESUITE_UNITS span byte-identical to the distribution's; layout and policy values belong outside it."
  fi
  # THE POOL'S OWN NAMES ARE NOT OVERRIDDEN OUTSIDE IT. The compare above holds the two FIXTURE_POOL blocks to
  # one program, but a line after the block that reassigns one of its globals or redefines one of its functions
  # changes what the suite runs or skips in that hook only. ONE awk reads both hooks: the pool's names are its
  # column-0 `name()` definitions, `NAME=` assignments and `rec_home NAME` lines; every non-comment line outside
  # the block that defines or assigns one of them is printed as `<file>\t<line>\t<kind>\t<name>`. A `local`
  # declaration is stripped first. A line ending in `# pool-shadow: subshell` is exempt only inside an open
  # `( ... )` block: one opened by a line matching `^[ \t]*\( ` and closed on the line where the count of `(` minus
  # `)` since the opener returns to 0 (that line is the block's last; an opener that balances on its own line is a
  # one-line block). Only parentheses OUTSIDE quotes and comments count (cut() blanks quoted spans and drops the
  # comment), so `echo ")"` inside a marked subshell stays quiet; an unbalanced `(` outside quotes leaves a block
  # open at the end of a hook and prints `OPEN` with its opener line, failing closed. A marked line outside any
  # block prints `MARKTOP`. The exemption is distribution-only: any `# pool-shadow:` line in the consumer hook
  # prints `MARKER`, except between its PRESUITE_UNITS sentinels (a span held byte-identical to the distribution's
  # by the compare above, so the marker there is the distribution's own). An empty name set prints `<file>\t0\tZERO` and fails closed.
  # Override forms read off a line outside the pool, over the pool's global and function names: `NAME=`, `NAME+=`,
  # `NAME()`, `rec_home NAME`, `for NAME in`, `read [-r] NAME`, `unset [-f|-v] NAME`, `function NAME`, `printf -v NAME`,
  # `${NAME:=x}` / `${NAME=x}` (so `: ${NAME:=x}` too), `eval ...NAME=...` and `alias NAME=`. A ` #` inside a string
  # no longer truncates the line: the comment strip is quote-aware.
  # Also read, over the pool's global and function names: `NAME[i]=` / `NAME[i]+=` (subscript allowed before the
  # assignment operator); `(( ... ))`, `$(( ... ))` and `for (( ... ))` bodies holding NAME with an assignment
  # operator (`=` `+=` `-=` `*=` `/=` `%=` `<<=` `>>=` `&=` `|=` `^=`, never `==`) or `++`/`--` on either side, form
  # `[arith]`; `let` arguments, form `[let]`; and `declare|typeset|local -n X=NAME` keyed on the TARGET NAME, read
  # before the `local` strip, form `[nameref]`. Arithmetic is read off a third image of the line (DQ): RAW with
  # every single-quoted span and every double-quoted span blanked EXCEPT a command substitution inside one, so
  # `echo "$(( NAME++ ))"` fires while `awk '(( NAME++ ))'` and `echo "(( NAME++ ))"` stay quiet. `let` is
  # detected on BLK (a `let` inside a string never matches) and its arguments are read off RAW, as eval does. One
  # row per line and name: a form an earlier branch printed is not printed twice. The nameref ban was NOT put in
  # validate-shell-portability.sh S3: its corpus is `git ls-files '*.sh'`, which holds neither pre-push hook.
  # Measured at the tip over both hooks: zero hits for every form. Also read: `for NAME;`, `select NAME in|;`,
  # `getopts SPEC NAME`, `trap '...NAME=...'` (read off RAW, a trap body is a string), `readonly NAME`, and a nameref
  # declared WITHOUT a target (`declare -n r`, any later `r=NAME` over a pool name, form `[nameref]`).
  # READ-ONLY NAMES (a name the pool reads and never defines): the candidate set is every `$NAME`/`${NAME` in the
  # pool block that is not a column-0 name (304 over each hook, 277 not already a pool global or function; the old
  # unnarrowed count was 77 over both hooks by a coarser census). Narrowing, in order: (1) drop a name the pool
  # DEFINES: an `ident=`/`ident+=`/`ident[i]=` or a name after `local|declare|typeset|read|readonly|for|select`
  # anywhere in the pool block (a bare `unset NAME` or a mention does NOT define it, so `FXCOUNT_LEGACY_OK`, unset at
  # pool line 3306 of the distribution hook, stays a candidate; a first narrowing on any bare word acquitted it and
  # was dropped); 17 names remain per hook, all supplied from outside the pool; (2) read them only AFTER the pool
  # block (a top-level assignment before it is configuration the pool consumes); (3) an INDENTED line is read too, except
  # the six (enclosing function, NAME) pairs in the PAIR list below, the distribution hook's own setters:
  # `fixture_suite_step` `AI_DLC_FX_CL_TREE`; `fxcount_arm` `FXCOUNT_JUDGE`, `FXCOUNT_KEYROWS`, `FXCOUNT_LEGACY_STORE`,
  # `FXCOUNT_LEGACY_OK`; `inproc_pending_step` `FXCOUNT_JUDGE` (7 rows without the list, 0 with it). The function is the
  # nearest column-0 `name()` line above, cleared by a column-0 `}`; the key is the pair, never the name alone, so
  # `FXCOUNT_LEGACY_OK=1` indented in any other function (a new one appended after the pool) prints. The list grows
  # only by a deliberate edit; (4) five exact names are exempt in the pool pre-pass, an exact-name list and never a prefix or pattern:
  # `PREPUSH_CL_ENTRY` (set by the distribution hook's main body at column 0) and the four BL-878 skip-set record
  # names `SKIPS_LOG`, `SKIPS_SHAS`, `SKIPS_TREE`, `SKIPS_KEY`. The distribution hook's real-push entry sets them at
  # column 0 (`.githooks/pre-push:4603` `SKIPS_LOG=""; ... SKIPS_SHAS=""; SKIPS_TREE=""; SKIPS_KEY="-"`, and :4606
  # `SKIPS_LOG="$GITDIR/ai-dlc-fixture-skips.log"`) to arm that record, and the pool reads them only to decide whether
  # and what to write to it, never to move a verdict, a dispatch, an exit code or a count. Read sites, audited:
  # `SKIPS_LOG` at :3785, :3789, :3817 (`skips_header` argument) and :3808, :4132 (`readset_pending_recorded`
  # argument); `SKIPS_SHAS`, `SKIPS_TREE`, `SKIPS_KEY` at :3472 (`skips_header` printf) and :3490
  # (`readset_pending_recorded` awk -v). Real-corpus false-positive set after all four steps: ZERO rows over both
  # hooks; before the four skip-set exemptions the distribution hook printed four rows, all on :4603.
  # The measured escape `FXCOUNT_LEGACY_OK=1` appended at the end of EACH hook prints a row on both. Hits print
  # `(read-only)` after the form. Real-corpus candidate matches of the new `select` and `for NAME;` regexes, all quiet
  # because the name is not a pool name, are enumerated in the BL-1161 LANDED paragraph. An indented override of a
  # read-only name inside a post-pool function is read (the PAIR list above). Arithmetic after the first `))` of a nested group: no offender found (1,900
  # generated nested shapes, 0 missed), so it needs no rule. NOT covered: multi-line arithmetic (`((` on one line and
  # `NAME++ ))` on the next; `x=$((` then `((1)) + NAME++ ))`) and the legacy `$[ NAME++ ]` form.
  # The quote state is a STACK carried across lines (cut() blanks a multi-line string as a whole, so the line that
  # closes an awk string is not read as an opening quote) and resets only at the start of each hook. `s` is a
  # single-quoted span, `d` a double-quoted one; inside a double-quoted span a dollar-paren pushes `c`, a command
  # substitution in which quotes start fresh, an open paren pushes `p`, and a close paren at depth 0 returns to the
  # double quote. BL-1176: with a one-character toggle, a grep of a caret and a double quote inside a dollar-paren
  # inside a double-quoted string closed the string at the inner double quote and opened a single quote that ran
  # to a comment apostrophe lines later, blinding the quote-blanked forms in between (dist 1174-1182, consumer
  # 989-997); both spans are gone with the stack. A hook that ends inside a quote prints `QUOTE`, so an ODD-parity
  # desync fails closed. `COMCLOSE` fails a carried quote span that CLOSES on a comment line: a desync tends to
  # resync on an apostrophe in a comment, and no legitimate span in either hook closes on one (measured: the old
  # cut gave exactly the two spans above, the stack gives none). It sees only a desync that resyncs on a comment
  # line; one that resyncs on a code-line apostrophe stays silent. A backtick command substitution inside a double
  # quote still produces the desync, the case the arm is proved to fire on.
  ps_out="$(awk '
    function cut(s,   i, n, c, top, nx) {
      RAW = ""; BLK = ""; DQ = ""; n = length(s)
      for (i = 1; i <= n; i++) {
        c = substr(s, i, 1); top = substr(QS, length(QS), 1); nx = substr(s, i + 1, 1)
        if (top == "s") { RAW = RAW c; DQ = DQ " "; if (c == "\047") { QS = substr(QS, 1, length(QS) - 1); if (QS == "") { BLK = BLK c; DQ = DQ } } continue }
        if (top == "d") {
          RAW = RAW c
          if (c == "\\") { i++; RAW = RAW nx; DQ = DQ "  "; continue }
          if (c == "$" && nx == "(") { QS = QS "c"; i++; RAW = RAW "("; DQ = DQ "$("; continue }
          DQ = DQ " "
          if (c == "\042") { QS = substr(QS, 1, length(QS) - 1); if (QS == "") BLK = BLK c }
          continue
        }
        if (top == "c" || top == "p") {
          RAW = RAW c; DQ = DQ c
          if (c == "\\") { i++; RAW = RAW nx; DQ = DQ nx; continue }
          if (c == "\047") { QS = QS "s"; continue }
          if (c == "\042") { QS = QS "d"; continue }
          if (top == "c" && c == "$" && nx == "(") { QS = QS "c"; i++; RAW = RAW "("; DQ = DQ "("; continue }
          if (c == "(") { QS = QS "p"; continue }
          if (c == ")") { QS = substr(QS, 1, length(QS) - 1); continue }
          continue
        }
        if (c == "\\") { RAW = RAW c nx; BLK = BLK c nx; DQ = DQ c nx; i++; continue }
        if (c == "\047" || c == "\042") { QS = (c == "\047") ? "s" : "d"; RAW = RAW c; BLK = BLK c; DQ = DQ c; continue }
        if (c == "#" && (i == 1 || substr(s, i - 1, 1) ~ /[ \t]/)) break
        RAW = RAW c; BLK = BLK c; DQ = DQ c
      }
    }
    function roskip(i, nm) { return i <= pe || (L[i] ~ /^[ \t]/ && ((CF SUBSEP nm) in PAIR)) }
    function hit(i, nm, how,   k) {
      if (nm in G) k = "global"; else if (nm in F) k = "function"; else return
      if ((nm in RO) && roskip(i, nm)) return
      if ((i SUBSEP nm) in SEEN) return
      SEEN[i SUBSEP nm] = 1
      print nf "\t" i "\t" k "\t" nm (how == "" ? "" : " [" how "]") (nm in RO ? " (read-only)" : "")
    }
    function idents(i, str, how,   t) {
      gsub(/\$\{?[A-Za-z_][A-Za-z0-9_]*/, " ", str)
      sub(/[;&|)<>].*$/, "", str)
      gsub(/(^|[ \t])-[A-Za-z]+/, " ", str)
      while (match(str, /[A-Za-z_][A-Za-z0-9_]*/)) { t = substr(str, RSTART, RLENGTH); str = substr(str, RSTART + RLENGTH); hit(i, t, how) }
    }
    function arithtok(i, seg, how,   t, hist, pre, id, af, prior, pc) {
      t = seg; hist = ""
      while (match(t, /[A-Za-z_][A-Za-z0-9_]*/)) {
        pre = substr(t, 1, RSTART - 1); id = substr(t, RSTART, RLENGTH); af = substr(t, RSTART + RLENGTH)
        prior = hist pre; hist = prior id; t = af
        if (!(id in G)) continue
        pc = substr(prior, length(prior), 1)
        if (pc ~ /[$A-Za-z0-9_{]/) continue
        if (prior ~ /(\+\+|--)[ \t]*$/) { hit(i, id, how); continue }
        if (match(af, /^\[[^]]*\]/)) af = substr(af, RLENGTH + 1)
        sub(/^[ \t]+/, "", af)
        if (af ~ /^(\+\+|--)/) { hit(i, id, how); continue }
        if (match(af, /^(<<|>>|[-+*\/%&|^])?=/) && substr(af, RLENGTH + 1, 1) != "=") hit(i, id, how)
      }
    }
    function arith(i, str, how,   p, rest, d, j, c, seg) {
      while ((p = index(str, "((")) > 0) {
        rest = substr(str, p + 2); d = 0; seg = ""
        for (j = 1; j <= length(rest); j++) {
          c = substr(rest, j, 1)
          if (c == "(") d++
          else if (c == ")") { if (d == 0) break; d-- }
          seg = seg c
        }
        arithtok(i, seg, how)
        str = substr(rest, j)
      }
    }
    function scan(   i, s, t, rest, pre, nm, kind, n, inblk, dep, u, here, op, r, b, x, was, aa, v, w) {
      if (nf == "") return
      n = 0; pb = 0; pe = 0; ub = 0; ue = 0; QS = ""; inblk = 0; CF = ""; split("", SEEN)
      split("", PAIR)
      PAIR["fixture_suite_step" SUBSEP "AI_DLC_FX_CL_TREE"] = 1
      PAIR["fxcount_arm" SUBSEP "FXCOUNT_JUDGE"] = 1; PAIR["fxcount_arm" SUBSEP "FXCOUNT_KEYROWS"] = 1
      PAIR["fxcount_arm" SUBSEP "FXCOUNT_LEGACY_STORE"] = 1; PAIR["fxcount_arm" SUBSEP "FXCOUNT_LEGACY_OK"] = 1
      PAIR["inproc_pending_step" SUBSEP "FXCOUNT_JUDGE"] = 1
      for (i = 1; i <= nl; i++) {
        if (L[i] == "# FIXTURE_POOL_BEGIN") pb = i
        else if (L[i] == "# FIXTURE_POOL_END") pe = i
        else if (L[i] == "# PRESUITE_UNITS_BEGIN") ub = i
        else if (L[i] == "# PRESUITE_UNITS_END") ue = i
      }
      split("", F); split("", G)
      for (i = pb + 1; pb && i < pe; i++) {
        s = L[i]
        if (match(s, /^[A-Za-z_][A-Za-z0-9_]*[ \t]*\(\)/)) { t = substr(s, 1, RLENGTH); sub(/[ \t]*\(\)$/, "", t); F[t] = 1; n++ }
        else if (match(s, /^[A-Za-z_][A-Za-z0-9_]*=/)) { G[substr(s, 1, RLENGTH - 1)] = 1; n++ }
        else if (match(s, /^rec_home[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) { t = substr(s, 1, RLENGTH); sub(/^rec_home[ \t]+/, "", t); G[t] = 1; n++ }
      }
      if (n == 0) { print nf "\t0\tZERO\t-"; return }
      split("", RO); split("", RD); split("", BARE); split("", NRF); QS = ""
      for (i = pb + 1; i < pe; i++) {
        cut(L[i]); t = RAW; u = ""
        while (match(t, /\$\{?[A-Za-z_][A-Za-z0-9_]*/)) { x = substr(t, RSTART, RLENGTH); sub(/^\$\{?/, "", x); RD[x] = 1; u = u substr(t, 1, RSTART - 1) " "; t = substr(t, RSTART + RLENGTH) }
        u = u t
        v = u
        while (match(v, /(^|[^A-Za-z0-9_])[A-Za-z_][A-Za-z0-9_]*(\[[^]]*\])?\+?=/)) { w = substr(v, RSTART, RLENGTH); v = substr(v, RSTART + RLENGTH); sub(/^[^A-Za-z_]/, "", w); sub(/[^A-Za-z0-9_].*$/, "", w); BARE[w] = 1 }
        v = u
        while (match(v, /(^|[;&|({ \t])(local|declare|typeset|read|readonly|for|select)[ \t]+/)) {
          v = substr(v, RSTART + RLENGTH); w = v; sub(/[;&|)<>].*$/, "", w); gsub(/(^|[ \t])-[A-Za-z]+/, " ", w)
          while (match(w, /[A-Za-z_][A-Za-z0-9_]*/)) { BARE[substr(w, RSTART, RLENGTH)] = 1; w = substr(w, RSTART + RLENGTH) }
        }
      }
      QS = ""
      for (x in RD) if (x != "PREPUSH_CL_ENTRY" && x != "SKIPS_LOG" && x != "SKIPS_SHAS" && x != "SKIPS_TREE" && x != "SKIPS_KEY" && !(x in G) && !(x in F) && !(x in BARE)) { G[x] = 1; RO[x] = 1 }
      for (i = 1; i <= nl; i++) {
        if (nf == cons && index(L[i], "# pool-shadow:") && !(ub && ue > ub && i > ub && i < ue)) print nf "\t" i "\tMARKER\t-"
        s = L[i]
        if (match(s, /^[A-Za-z_][A-Za-z0-9_]*[ \t]*\(\)/)) { CF = substr(s, 1, RLENGTH); sub(/[ \t]*\(\)$/, "", CF) }
        else if (s ~ /^\}/) CF = ""
        was = QS; cut(s); r = RAW; b = BLK
        if (was != "" && QS == "" && s ~ /^[ \t]*#/) print nf "\t" i "\tCOMCLOSE\t-"
        if (!inblk && s ~ /^[ \t]*\( /) { inblk = 1; dep = 0; op = i }
        if (inblk) { u = b; dep += gsub(/\(/, "(", u); u = b; dep -= gsub(/\)/, ")", u) }
        here = inblk; if (inblk && dep <= 0) inblk = 0
        if (i >= pb && i <= pe) continue
        if (s ~ /^[ \t]*#/) continue
        if (s ~ /# pool-shadow: subshell$/) { if (!here && nf != cons) print nf "\t" i "\tMARKTOP\t-"; continue }
        rest = r
        while (match(rest, /(^|[;&|({ \t])(declare|typeset|local)[ \t]+(-[A-Za-z]+[ \t]+)*-[A-Za-z]*n[A-Za-z]*[ \t]+[A-Za-z_][A-Za-z0-9_]*=["\047]?[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH)
          sub(/^.*=["\047]?/, "", t); hit(i, t, "nameref")
        }
        rest = r
        while (match(rest, /(^|[;&|({ \t])(declare|typeset|local)[ \t]+(-[A-Za-z]+[ \t]+)*-[A-Za-z]*n[A-Za-z]*[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH)
          if (substr(rest, 1, 1) != "=") { sub(/^.*[ \t]/, "", t); NRF[t] = 1 }
        }
        rest = " " r
        while (match(rest, /[;&|({ \t][A-Za-z_][A-Za-z0-9_]*=["\047]?[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(rest, RSTART + 1, RLENGTH - 1); rest = substr(rest, RSTART + RLENGTH)
          v = t; sub(/^[^=]*=["\047]?/, "", v); sub(/=.*$/, "", t)
          if (t in NRF) hit(i, v, "nameref")
        }
        gsub(/(^|[;&|({ \t])local[ \t][^;]*/, " ", r)
        gsub(/(^|[;&|({ \t])local[ \t][^;]*/, " ", b)
        rest = " " r
        while (match(rest, /[;&|({ \t][A-Za-z_][A-Za-z0-9_]*(\[[^]]*\])?([ \t]*\(\)|\+?=)/)) {
          pre = (RSTART > 1) ? substr(rest, RSTART - 1, 1) : ""
          t = substr(rest, RSTART + 1, RLENGTH - 1)
          rest = substr(rest, RSTART + RLENGTH)
          if (pre == "$") continue
          if (t ~ /=$/) { nm = t; sub(/(\[[^]]*\])?\+?=$/, "", nm); kind = "global"; if (!(nm in G)) continue }
          else { nm = t; sub(/[ \t]*\(\)$/, "", nm); kind = "function"; if (!(nm in F)) continue }
          if ((nm in RO) && roskip(i, nm)) continue
          if ((i SUBSEP nm) in SEEN) continue
          SEEN[i SUBSEP nm] = 1
          print nf "\t" i "\t" kind "\t" nm (nm in RO ? " (read-only)" : "")
        }
        if (match(r, /(^|[;&|({ \t])rec_home[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(r, RSTART, RLENGTH); sub(/.*rec_home[ \t]+/, "", t)
          if ((t in G) && !((t in RO) && roskip(i, t))) print nf "\t" i "\tglobal\t" t (t in RO ? " (read-only)" : "")
        }
        rest = b
        while (match(rest, /(^|[;&|({ \t])(for|select)[ \t]+[A-Za-z_][A-Za-z0-9_]*([ \t]+in([ \t]|$)|[ \t]*(;|$))/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH)
          v = (t ~ /(^|[^A-Za-z0-9_])select[ \t]/) ? "select" : "for"
          sub(/^[^a-z]*(for|select)[ \t]+/, "", t); match(t, /^[A-Za-z_][A-Za-z0-9_]*/); hit(i, substr(t, 1, RLENGTH), v)
        }
        rest = b
        while (match(rest, /(^|[;&|({ \t])getopts[ \t]+[^ \t]+[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH); sub(/^.*[ \t]/, "", t); hit(i, t, "getopts")
        }
        rest = r
        while (match(rest, /(^|[;&|({ \t])trap[ \t]+["\047]/)) {
          rest = substr(rest, RSTART + RLENGTH - 1)
          while (match(rest, /[;&|({ \t"\047][A-Za-z_][A-Za-z0-9_]*\+?=/)) {
            t = substr(rest, RSTART + 1, RLENGTH - 1); rest = substr(rest, RSTART + RLENGTH)
            if (substr(rest, 1, 1) == "=") continue
            sub(/\+?=$/, "", t); hit(i, t, "trap")
          }
        }
        rest = b
        while (match(rest, /(^|[;&|({ \t])(read|unset|readonly)[ \t]/)) {
          x = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH)
          idents(i, rest, x ~ /readonly/ ? "readonly" : x ~ /read/ ? "read" : "unset")
        }
        if (match(b, /(^|[;&|({ \t])printf[ \t]+-v[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(b, RSTART, RLENGTH); sub(/.*-v[ \t]+/, "", t); hit(i, t, "printf -v")
        }
        rest = b
        while (match(rest, /(^|[;&|({ \t])function[ \t]+[A-Za-z_][A-Za-z0-9_]*/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH); sub(/.*function[ \t]+/, "", t); hit(i, t, "function")
        }
        rest = b
        while (match(rest, /(^|[;&|({ \t])alias[ \t]+[A-Za-z_][A-Za-z0-9_]*=/)) {
          t = substr(rest, RSTART, RLENGTH); rest = substr(rest, RSTART + RLENGTH); sub(/.*alias[ \t]+/, "", t); sub(/=$/, "", t); hit(i, t, "alias")
        }
        rest = r
        while (match(rest, /\$\{[A-Za-z_][A-Za-z0-9_]*:?=/)) {
          t = substr(rest, RSTART + 2, RLENGTH - 2); rest = substr(rest, RSTART + RLENGTH); sub(/:?=$/, "", t); hit(i, t, "${:=}")
        }
        arith(i, DQ, "arith")
        if (b ~ /(^|[;&|({ \t])let[ \t]/ && match(r, /(^|[;&|({ \t])let[ \t]/)) {
          aa = substr(r, RSTART + RLENGTH); sub(/[;&|].*$/, "", aa); arithtok(i, aa, "let")
        }
        if (match(r, /(^|[;&|({ \t])eval[ \t]/)) {
          rest = substr(r, RSTART + RLENGTH)
          while (match(rest, /[A-Za-z_][A-Za-z0-9_]*(\+?=|[ \t]*\(\))/)) {
            t = substr(rest, RSTART, RLENGTH); pre = (RSTART > 1) ? substr(rest, RSTART - 1, 1) : ""; rest = substr(rest, RSTART + RLENGTH)
            if (pre == "$") continue
            sub(/(\+?=|[ \t]*\(\))$/, "", t); hit(i, t, "eval")
          }
        }
      }
      if (inblk) print nf "\t" op "\tOPEN\t-"
      if (QS != "") print nf "\t" nl "\tQUOTE\t-"
    }
    FNR == 1 { scan(); nf = FILENAME; nl = 0 }
    { L[++nl] = $0 }
    END { scan() }' cons="$PP_CONS" "$PP_DIST" "$PP_CONS")"
  while IFS="$rt_tab" read -r ps_f ps_l ps_k ps_n; do
    [ -n "$ps_f" ] || continue
    if [ "$ps_k" = OPEN ]; then
      err "I66 ${ps_f#$REPO_ROOT/}: the '( ... )' block opened at line ${ps_l} never closes by its paren count before the end of the file. The pool-shadow marker is scoped by that count, so a block left open would exempt every marked line after it. Balance the block's parentheses outside quotes and comments."
    elif [ "$ps_k" = MARKTOP ]; then
      err "I66 ${ps_f#$REPO_ROOT/}:${ps_l} carries '# pool-shadow: subshell' outside any '( ... )' block. The marker exempts only a line inside an open subshell, where an override cannot outlive the block; at top level it would hide a real override of the pool. Move the line into a subshell or drop the marker."
    elif [ "$ps_k" = MARKER ]; then
      err "I66 ${ps_f#$REPO_ROOT/}:${ps_l} carries a '# pool-shadow:' marker. The consumer hook has no pool-shadow exemption: an override there changes what only a consumer's suite runs or skips. Remove the marker and move the override inside the pool."
    elif [ "$ps_k" = COMCLOSE ]; then
      err "I66 ${ps_f#$REPO_ROOT/}:${ps_l} closes a quote span carried from an earlier line, and the closing line is a comment. A comment line holds an apostrophe by habit, so a scan whose quote state slipped (a quote the scan read differently from the shell, such as one inside a backtick or a command substitution it could not follow) resyncs there and blanks every line between. Quote the construct so the scan reads it as the shell does, or reword the comment."
    elif [ "$ps_k" = QUOTE ]; then
      err "I66 ${ps_f#$REPO_ROOT/}: the pool-shadow scan ended inside an unclosed quote (last line ${ps_l}), so every line after the quote opened was blanked and no override there could be seen. Close the quote, or an apostrophe in an unquoted heredoc body desynchronised the scan: quote it or reword it."
    elif [ "$ps_k" = ZERO ]; then
      err "I66 derived ZERO top-level names from the FIXTURE_POOL block of ${ps_f#$REPO_ROOT/}, so no override outside the pool could be checked. The sentinels moved or the block lost its column-0 definitions; this check fails closed rather than reporting a clean scan of nothing."
    else
      err "I66 ${ps_f#$REPO_ROOT/}:${ps_l} overrides the FIXTURE_POOL's own ${ps_k} ${ps_n} outside the pool. The pool is held identical across both hooks, but an override after it changes what the suite runs or skips in one hook only. Move it inside the pool or scope it in a subshell and mark it."
    fi
  done <<PS_EOF
$ps_out
PS_EOF
  # The runner-extraction claim is SEPARATE: it is owed only when the hooks carry the spans at all,
  # and a hooks-only scratch copy must therefore copy the runner too.
  if [ ! -f "$RT_RUNNER" ]; then
    err "I66 core/scripts/hermetic-run.sh is absent although the hooks carry the READSET_TOOLS span it extracts, so the runner's sentinel strings were not checked."
  else
    grep -qF "/^# READSET_TOOLS_BEGIN\$/,/^# READSET_TOOLS_END\$/p" "$RT_RUNNER" \
      || err "I66 core/scripts/hermetic-run.sh no longer extracts the span with the literal sentinels '# READSET_TOOLS_BEGIN' / '# READSET_TOOLS_END', so it and the hooks disagree about where the tools span is."
    grep -qF "/^# READSET_KEYROWS_BEGIN\$/,/^# READSET_KEYROWS_END\$/p" "$RT_RUNNER" \
      || err "I66 core/scripts/hermetic-run.sh no longer extracts the span with the literal sentinels '# READSET_KEYROWS_BEGIN' / '# READSET_KEYROWS_END', so it and the hooks disagree about where the declared-fixture composer is."
  fi
  RL_DV="$REPO_ROOT/core/scripts/derive-fixture-readsets.sh"
  if [ ! -f "$RL_DV" ]; then
    err "I66 core/scripts/derive-fixture-readsets.sh is absent although the hooks carry the READSET_LOCK span it extracts, so the deriver's sentinel strings were not checked."
  else
    grep -qF "/^# READSET_LOCK_BEGIN\$/,/^# READSET_LOCK_END\$/p" "$RL_DV" \
      || err "I66 core/scripts/derive-fixture-readsets.sh no longer extracts the span with the literal sentinels '# READSET_LOCK_BEGIN' / '# READSET_LOCK_END', so it and the hooks disagree about where the trace-window slot's lock helpers are."
  fi
fi

# --- I67: the crosswalk file is ONE string, and no reader restates it ----------
# THE DEFECT IT REPLACES, measured. LC-N6 is an ERROR whose only compliant output was a row
# in `extensions/README.md` — a file the distribution ships, `install.sh` scaffolds and
# `unregistered-drift.sh` compares against base. The reference consumer's migration wrote
# nineteen rows there and earned a permanent `HARD-UNREGISTERED-CORE-DRIFT` whose two printed
# remedies respectively DELETE the rows and file them where no reader looks. Relocating the
# table fixes that, and relocating it is exactly the change that creates a new hand-copied
# path: the validator reads it, the installer scaffolds it, and ai-dlc-update's own manifest
# names it. Three spellings and nothing comparing them is I43's defect one release later.
#
# BOTH DIRECTIONS, and the reverse one is again the one that matters:
#   forward  the two declarations agree. Catches a rename in one surface.
#   reverse  NEITHER the validator nor the installer carries the literal path. A reader that
#            hard-codes it passes the forward arm forever while the declaration drifts under
#            it, which is precisely how `CROSSWALK_MD="$EXT_DIR/README.md"` survived.
ccf_decl() { # <file> -> the declared crosswalk file, trailing whitespace stripped
  sed -n 's/^consumer_crosswalk_file:[[:space:]]*//p' "$1" | head -1 | sed 's/[[:space:]]*$//'
}
CCF="$(ccf_decl "$LC_YAML")"
CCF_SS="$(ccf_decl "$SETUP_SITES")"
CCF_READERS="$REPO_ROOT/core/scripts/validate-layer-entries.sh $REPO_ROOT/scripts/install.sh $REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"

if [ -z "$CCF" ] || [ -z "$CCF_SS" ]; then
  err "I67 could not read 'consumer_crosswalk_file:' from layer-contract.yaml and/or reconcile/setup-sites.md (got '${CCF:-<none>}' and '${CCF_SS:-<none>}'). Both copies are required: the validator reads the contract's, ai-dlc-update cannot read pipeline files and reads its own, and an absent declaration leaves the two ends bound by nothing while this check reports the same line as agreement."
elif [ "$CCF" != "$CCF_SS" ]; then
  err "I67 the declared crosswalk file differs between its two declarations — layer-contract.yaml says '$CCF', reconcile/setup-sites.md says '$CCF_SS'. The validator would read one path while the updater reasoned about another, and a consumer's rows would sit in a file nothing enforces against."
else
  # Reverse: no reader may carry the literal. The declaration lines themselves are the only
  # place the string is allowed to appear, and neither reader is one of those files.
  ccf_hard="$(grep -lF -- "$CCF" $CCF_READERS 2>/dev/null || true)"
  if [ -n "$ccf_hard" ]; then
    err "I67 the declared crosswalk path '$CCF' appears LITERALLY in $(echo $ccf_hard). Every reader must derive it from the declaration; one that restates it passes the agreement arm above forever while the declaration moves out from under it, which is exactly how the hard-wired \`CROSSWALK_MD=\"\$EXT_DIR/README.md\"\` outlived the ownership model it broke."
  fi
  # Zero guard: the readers must actually READ the key, or "no literal" is satisfied by a
  # file that has nothing to do with the crosswalk at all.
  for _r in $CCF_READERS; do
    grep -qF 'consumer_crosswalk_file:' "$_r" 2>/dev/null || \
      err "I67 $(basename "$_r") does not read 'consumer_crosswalk_file:' at all. The no-literal arm above is satisfied by a reader that resolves the path some third way just as well as by one that derives it, so the read is asserted rather than assumed."
  done
fi

# --- I68: core's own shipped files yield ZERO crosswalk rows -------------------
# THE DEFECT THIS ENDS, and it had shipped for as long as the table existed. The crosswalk
# reader harvests column 1 of every pipe table in the file it is given, deliberately not
# scoped to a heading — and it did not skip fenced blocks. Core's `extensions/README.md`
# carries a worked example: two rows inside a ``` fence and one live row in the table. All
# three were harvested, so EVERY consumer inherited a crosswalk row for `24` without an
# operator ever writing one, and E16 could not fire on that id in any tree. A worked example
# that satisfies the clause it illustrates is a check that cannot fire for its subject.
#
# The subject is every file CORE ships that the reader is ever pointed at: the retired
# location and the scaffold a new consumer starts from. Derived from the declaration rather
# than hand-listed, so a third such file cannot appear without entering this set.
#
# THE ZERO CARRIES ITS CONTROL IN THE SAME RUN. An extractor that stopped matching reads zero
# on a file full of rows and is indistinguishable from core being clean, so each subject is
# re-read with one unfenced row appended and must then yield exactly one.
cw_harvest() { # cw_harvest <file> -> count of ids the shipping reader would take
  awk -F'|' '
    /^[[:space:]]*```/ { fence = !fence; next }
    fence { next }
    /^[[:space:]]*\|/ {
      v=$2; gsub(/^[ \t`*]+|[ \t`*]+$/,"",v)
      if (v == "" || v ~ /^-+$/) next
      if (tolower(v) ~ /^your (number|id)$/) next
      print v
    }' "$1" | sort -u | grep -c . || true
}
CCF_BASE="$(basename "${CCF:-crosswalk.md}")"
for _cw in "$REPO_ROOT/core/skills/ai-dlc/extensions/README.md" \
           "$REPO_ROOT/core/skills/ai-dlc/templates/$CCF_BASE"; do
  if [ ! -f "$_cw" ]; then
    err "I68 could not read $(basename "$(dirname "$_cw")")/$(basename "$_cw"), so it was not checked. A missing subject is not a clean one — the scaffold and the retired location are the two files core ships that the crosswalk reader is ever pointed at."
    continue
  fi
  _n="$(cw_harvest "$_cw")"
  if [ "$_n" -ne 0 ]; then
    err "I68 core ships $_n crosswalk row(s) in ${_cw#"$REPO_ROOT"/}: $(awk -F'|' '/^[[:space:]]*```/{f=!f;next} f{next} /^[[:space:]]*\|/{v=$2; gsub(/^[ \t`*]+|[ \t`*]+$/,"",v); if (v=="" || v ~ /^-+$/) next; if (tolower(v) ~ /^your (number|id)$/) next; print v}' "$_cw" | sort -u | paste -sd', ' -). Every consumer inherits them, so LC-N6 and LC-R2 clear themselves on those ids in a tree whose operator never wrote a row — a check that cannot fire, for exactly the ids core happened to use in an example. Fence the example, or drop the data row."
  fi
done

# --- I69: prose naming the declaration's HOME must name a file that carries it --
# THE DEFECT, measured on the release that shipped the declaration. Four sites told the
# reader the home was `core-manifest.md`: the clause text of LC-N6 and LC-N7, the
# extensions README, the scaffold template a consumer receives, and W8's own remedy
# string. The key has never been in that file — it is in layer-contract.yaml, and the
# contract's own header explains at length why it is there rather than in the manifest.
# So a consumer following the remedy while migrating its rows would open a file that does
# not carry the declaration, and the one site an operator reads DURING the migration was
# the one shipped inside the message telling them to migrate.
#
# THIS IS THE REMEDY CLASS v0.225.0 CLOSED FOR `anchor_form`, one string over: a fix whose
# instructions cannot be followed literally. W8's site is fixed the same way — it now emits
# `$(rel "$LC_FILE")` and carries no literal at all, which is why it is absent from the
# subject set below rather than passing it. A message that derives its own remedy cannot be
# wrong about it.
#
# THE GRAMMAR IS A HOME CLAIM, NOT A CO-OCCURRENCE, and that distinction is the whole
# false-positive set. Two paragraphs — one in the contract, one in the validator — name
# `core-manifest.md` precisely to say the declaration is NOT there and why, with the
# measurement behind the choice. A rule keyed on "a manifest-shaped filename appears near
# the token" reports both, and a check that fires on the rationale for its own subject gets
# turned off. Measured against the tree that carried the defect: this grammar returns the 4
# real sites and neither rationale paragraph.
#
# The window is the line plus the one before it, because the claim wraps in prose — the
# template's spans two lines and a line-scoped reader missed it while its control fired.
i69_claims() { # i69_claims <root> -> "<file>\t<named-file>" per home claim
  local _f
  for _f in $(grep -rl 'consumer_crosswalk_file' "$1/core" "$1/scripts" 2>/dev/null | grep -v '/fixtures/'); do
    awk -v F="${_f#"$1"/}" '
      { win = prev " " $0; prev = $0
        if (match(win, /[A-Za-z0-9._\/-]+\.(md|yaml)`?[^.]{0,40}declares as `?consumer_crosswalk_file/)) {
          s = substr(win, RSTART, RLENGTH); match(s, /[A-Za-z0-9._\/-]+\.(md|yaml)/)
          print F "\t" substr(s, RSTART, RLENGTH); next }
        if (match(win, /consumer_crosswalk_file:?.?[^.]{0,40}[ `\x27]in[ `\x27]+[A-Za-z0-9._\/-]+\.(md|yaml)/)) {
          s = substr(win, RSTART, RLENGTH)
          if (match(s, /[ `\x27]in[ `\x27]+[A-Za-z0-9._\/-]+\.(md|yaml)/)) {
            t = substr(s, RSTART, RLENGTH); match(t, /[A-Za-z0-9._\/-]+\.(md|yaml)/)
            print F "\t" substr(t, RSTART, RLENGTH) } }
      }' "$_f"
  done | sort -u
}
I69_CLAIMS="$(i69_claims "$REPO_ROOT")"
# ZERO GUARD. An empty claim set means the grammar stopped matching, not that core stopped
# restating the home — and this arm's whole failure mode is going quiet, because every fix
# to it removes one of its own subjects.
if [ -z "$I69_CLAIMS" ]; then
  err "I69 found no 'consumer_crosswalk_file:' home claim anywhere in core/ or scripts/, and there are three: the extensions README, the contract's own clause text, and the scaffold template. A zero here is this grammar having stopped matching, which reads exactly like core having stopped restating the declaration's home."
else
  while IFS="$(printf '\t')" read -r _cf _named; do
    [ -n "$_cf" ] || continue
    if ! grep -q '^consumer_crosswalk_file:' "$REPO_ROOT/core/skills/ai-dlc/$(basename "$_named")" 2>/dev/null \
       && ! grep -q '^consumer_crosswalk_file:' "$REPO_ROOT/core/skills/ai-dlc-update/reconcile/$(basename "$_named")" 2>/dev/null; then
      err "I69 $_cf names '$_named' as the home of the 'consumer_crosswalk_file:' declaration, and that file does not carry it. The declaration lives in core/skills/ai-dlc/layer-contract.yaml, twinned into reconcile/setup-sites.md; a consumer following this text during a migration opens a file with no declaration in it. Name the file that carries the key, or derive the name as W8 does."
    fi
  done <<EOF
$I69_CLAIMS
EOF
fi

# --- I70: the PR-class taxonomy is declared once and derived by every reader ----
# vocabulary: PR classes
# vocabulary-invariant: I70
# vocabulary-owner: (consumer-owned) the taxonomy lives in THEIRS's own contract, which ai-dlc-update reads through git show rather than carrying a copy; no member of it exists in this tree to render
# I67's rule, applied to the third consumer-owned file this contract declares. There is no
# forward arm because there is no twin: `ai-dlc-update` reads THEIRS's own contract through
# `git show` rather than carrying a copy, so the declaration has exactly one home and the
# only way for the ends to drift is a reader that restates the literal.
#
# THE ARMS, and each one exists because the other two are satisfiable without it:
#   no-literal  a reader that hard-codes the path passes every agreement check forever while
#               the declaration moves out from under it — how `CROSSWALK_MD="$EXT_DIR/README.md"`
#               survived, which is the defect I67 was written for.
#   reads-key   "carries no literal" is satisfied just as well by a file that has nothing to
#               do with the taxonomy, so the read is asserted rather than assumed.
#   template    the installer names the template LITERALLY and the pull driver DERIVES it from
#               the declared basename. Those two agree today and nothing compares them, so a
#               rename of the declaration would leave install.sh scaffolding and the pull
#               driver reporting `pr-class-template-missing` — a divergence visible only to a
#               consumer mid-pull, which is the audience least able to act on it.
PCF_DECL="$(sed -n 's/^consumer_pr_class_file:[[:space:]]*//p' "$LC_YAML" 2>/dev/null | head -1 | sed 's/[[:space:]]*$//')"
PCF_READERS="$REPO_ROOT/core/scripts/validate-cycle-commits.sh $REPO_ROOT/scripts/install.sh $REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"
if [ -z "$PCF_DECL" ]; then
  err "I70 could not read 'consumer_pr_class_file:' from core/skills/ai-dlc/layer-contract.yaml. The trunk audit, the installer and the pull driver all derive the taxonomy's location from that one line; without it the audit reports every consumer as predating the declaration, which is silence that reads exactly like a clean trunk."
else
  pcf_hard="$(grep -lF -- "$PCF_DECL" $PCF_READERS 2>/dev/null || true)"
  if [ -n "$pcf_hard" ]; then
    err "I70 the declared PR-class taxonomy path '$PCF_DECL' appears LITERALLY in $(echo $pcf_hard). Every reader must derive it from the declaration; one that restates it agrees with the contract until the day the contract changes, and then disagrees silently."
  fi
  for _r in $PCF_READERS; do
    grep -qF 'consumer_pr_class_file:' "$_r" 2>/dev/null || \
      err "I70 $(basename "$_r") does not read 'consumer_pr_class_file:' at all. The no-literal arm above is satisfied by a file that never touches the taxonomy just as well as by one that derives its location, so the read is asserted here rather than assumed."
  done
  _pcf_tpl="$REPO_ROOT/core/skills/ai-dlc/templates/$(basename "$PCF_DECL")"
  [ -f "$_pcf_tpl" ] || \
    err "I70 core ships no templates/$(basename "$PCF_DECL") to scaffold the declared taxonomy from. install.sh names that template literally and reconcile/apply.sh derives it from the declaration's basename; with the file absent the installer fails loudly and the pull driver files 'pr-class-template-missing', and a consumer that never runs install.sh again sees only the second."
fi

# --- I74: install.sh DERIVES the ship set, and every `.dist-only` says why ----------
# The shipped set is `core/fixtures/*/` minus every directory carrying a `.dist-only` marker.
# That is the only definition, and the marker is the fixture's own colocated declaration.
#
# THIS INVARIANT USED TO JOIN install.sh's HAND-WRITTEN LIST against the tree, in both
# directions. install.sh now derives, so that join would compare a derivation to itself and
# pass for a reason unrelated to anything being right. **A tautology reads exactly like a
# check that holds**, so the join was not kept -- it was replaced by (b), which asserts the
# derivation is still there and still excludes the marker, and the list-vs-tree joins that
# remain live in I8 over uninstall.sh, which still has a list and needs one.
#
# MEASURED WHEN THE ORIGINAL WAS WRITTEN: 93 listed, 94 shipped, exactly ONE unlisted -- the
# fixture the release adding this invariant had just written. Nothing caught it; the consumer
# install did, by not having it. Re-measured at the derivation: 132 on disk, 120 shipped, 12
# `.dist-only`, all three remaining declarations agreeing at 120, and ground-truthed by running
# install.sh into an empty tree: 120 fixture directories, 0 marked ones leaked.
#
# THE MARKER MUST CARRY A REASON. A zero-byte `.dist-only` is a decision nobody can audit, and
# seven of the twelve were zero bytes until this arm existed. The criterion for writing one is in
# CLAUDE.md; the marker states why THIS fixture has one.
# I74(b) -- install.sh must DERIVE, and this arm exists because the arm above stopped
# watching it. If the hand-list ever comes back, or the `.dist-only` exclusion is dropped
# from the derivation, install.sh ships the wrong set and every join above still agrees --
# they are all joined to the DERIVED set, which the derivation is what produces.
i74_iloop="$(sed -n '/^for fixture_dir in /,/^); do$/p' "$REPO_ROOT/scripts/install.sh" 2>/dev/null)"
if [ -z "$i74_iloop" ]; then
  err "I74(b) could not find install.sh's fixture loop at all. Either it was renamed -- in which case every arm above is joining against a set nothing installs -- or this extractor is looking at the wrong shape, and its silence means nothing."
else
  case "$i74_iloop" in
    *'core/fixtures/'*) : ;;
    *) err "I74(b) install.sh's fixture loop does not read core/fixtures/. It is no longer deriving the ship set from the tree." ;;
  esac
  case "$i74_iloop" in
    *'.dist-only'*) : ;;
    *) err "I74(b) install.sh's fixture loop does not exclude \`.dist-only\`. Every distribution-only fixture would be copied into the consumer's suite schedule -- the v0.230.0 defect, and the joins above cannot see it because they all resolve the same marker themselves." ;;
  esac
fi

# I74(d) -- every `.dist-only` marker carries a reason. A zero-byte marker is a decision
# nobody can audit: it excludes a fixture from every consumer and says nothing about why,
# and seven of the twelve were zero bytes when this arm was written.
i74_mute=""
for _fd in "$REPO_ROOT"/core/fixtures/*/; do
  [ -f "$_fd.dist-only" ] || continue
  if [ ! -s "$_fd.dist-only" ]; then
    _fn="${_fd%/}"; i74_mute="${i74_mute} ${_fn##*/}"
  fi
done
[ -n "${i74_mute// /}" ] && err "I74(d) \`.dist-only\` marker(s) with an EMPTY body:${i74_mute}. The marker excludes the fixture from every consumer; with no reason written in it, the next author cannot tell a considered exclusion from one copied by pattern-match. The criterion is in CLAUDE.md."

# I74(e) -- every fixture directory with a `run.sh` is DECLARED or says why it cannot be. Exactly
# one of `inputs.decl` (keyed on its declaration, run by hermetic-run.sh) and a `.undeclarable`
# marker whose FIRST LINE is a non-empty reason; never both, never neither. An undeclared fixture
# has no key but a traced read set, and the sandbox tracer drops reports under load, so a fixture
# left in the trace population without a stated reason is one the next trace can silently lose.
# The marker is a dedicated file for the same reason `.dist-only` is: README.md cannot carry it,
# because many fixtures already have one for other purposes. LINE 1, NOT `-s`: a file whose first
# line is blank is non-empty and states nothing where a reader looks first.
# NOT PACKAGED: install.sh copies a fixture's `*`, which matches no dotfile, so the marker never
# reaches a consumer -- it is only read here, like `.dist-only`.
# COST: builtins only per directory (`[ -f ]`, `read`, parameter expansion), the I74(d) shape;
# the forks are the two command substitutions.
# STANDS DOWN when the tree has no core/fixtures (a scratch tree a fixture copied the validator
# into), and FAILS CLOSED when core/fixtures exists and no run.sh directory was scanned.
i74e_scan() { # <fixtures root> -> `SCANNED <n>`, then one `<name> <neither|both|empty-reason>` per offender
  local d n l1 hd hu c=0
  for d in "$1"/*/; do
    [ -f "${d}run.sh" ] || continue
    c=$((c + 1)); n="${d%/}"; n="${n##*/}"; hd=0; hu=0
    [ -f "${d}inputs.decl" ] && hd=1
    [ -f "${d}.undeclarable" ] && hu=1
    if [ "$hd" = 1 ] && [ "$hu" = 1 ]; then printf '%s both\n' "$n"
    elif [ "$hd" = 0 ] && [ "$hu" = 0 ]; then printf '%s neither\n' "$n"
    elif [ "$hu" = 1 ]; then
      l1=""; IFS= read -r l1 < "${d}.undeclarable" || true
      [ -n "${l1//[[:space:]]/}" ] || printf '%s empty-reason\n' "$n"
    fi
  done
  printf 'SCANNED %s\n' "$c"
}
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  i74e_out="$(i74e_scan "$REPO_ROOT/core/fixtures")"
  i74e_n="${i74e_out##*SCANNED }"
  i74e_bad="${i74e_out%SCANNED *}"
  [ "${i74e_n:-0}" -gt 0 ] 2>/dev/null || err "I74(e) scanned ZERO run.sh directories under core/fixtures, so it could only report clean. An empty subject set has no offenders by construction; this is an instrument failure, not a pass."
  [ -n "${i74e_bad//[[:space:]]/}" ] && err "I74(e) fixture director(ies) with a run.sh that are not exactly one of DECLARED (inputs.decl) or UNDECLARABLE (a .undeclarable whose first line is the reason): $(echo $i74e_bad). Declare the inputs and prove them with core/scripts/hermetic-run.sh, or, where no one declaration holds in both layouts, write .undeclarable with the reason on line 1."
fi

# I74(f) -- an `.undeclarable` fixture never reads the REAL repository's history (BL-1192 item 3). It must be declared
# and hermetic (inputs.decl, no `.undeclarable`) or read a world it builds; a git.decl does NOT acquit it: the range/pin
# rows are keyed only for a fixture with an inputs.decl (.githooks/pre-push:2551-2555 readset_decl_rangeprep) and a pin
# acts only inside the hermetic sandbox, which an `.undeclarable` fixture never enters. Such a fixture IS skippable: the
# traced-map read-set skip skips a mapped fixture whose keys did not move (.githooks/pre-push:3159,3164; both existing
# ones are mapped, .ai-dlc-fixture-readsets.tsv), and the whole-suite key folds history only for a git.decl `range` line.
# Population: <fixture>/*.sh of every `.undeclarable` fixture (comment lines dropped; a `*.py` is not read, and
# retro-compliance-workflow/extract.py carries no git call). A HIT line is `git` in command position (optional
# -c/-C/--no-pager/-P/--git-dir= run) then log, rev-list, merge-base, describe, for-each-ref, `show <rev>` or
# `rev-parse <..>HEAD~|HEAD^`. Each call is classified by ITSELF: own world when it carries `-C <arg>` other than
# "$ROOT|REPO|REPO_ROOT|PROJECT_ROOT|AI_DLC_PROJECT_ROOT" or `--git-dir=`, else by the cwd the file last `cd`-ed to (a
# statement-start `cd`, `( cd` included; a `$(cd` classifies its own line only; start = the repo root; a target naming a root variable or `../..` =
# the repo root, any other target = own world). A bare call at the repo root FIRES; a world built elsewhere in the file
# acquits nothing. BLIND: a root variable named otherwise (R, TOP, ROOT_DIR), a `cd` scope that ended (a subshell) keeps the file in its last world; a verb outside the
# grammar (diff, rev-parse HEAD). FP SET, measured with this function over a copy of EVERY fixture dir marked
# `.undeclarable`: 8 of 298 (the 2 real `.undeclarable` fixtures: 0), 2 true real-repository reads
# (artifact-section-heading-level, self-update-join-gate range.sh) and 6 mention lines in heredoc, prose or seeded-data
# bodies the grammar cannot tell from code (no heredoc mask here); a `$(cd "$W" && git log)` read as a hit before the
# `$(cd` rule and no longer does.
# STANDS DOWN on a scratch tree with no `.undeclarable` fixture (SCANNED 0), which many fixtures copy this validator into.
# COST: one awk per `.undeclarable` fixture.
i74f_scan() { # <fixtures root> -> `SCANNED <n>`, then `<fixture> <file>:<line>` per offender
  local d n c=0 r
  for d in "$1"/*/; do
    [ -f "${d}.undeclarable" ] || continue
    c=$((c + 1)); n="${d%/}"; n="${n##*/}"
    r="$(awk -v fx="$n" '
      BEGIN { cur = "real" }
      FNR == 1 { fl = FILENAME; sub(/.*\//, "", fl); cur = "real" }
      /^[[:space:]]*#/ { next }
      {
        lcur = cur
        if ($0 ~ "[$][(] *cd +") {
          t = $0; sub(/.*[$][(] *cd +/, "", t); lcur = (t ~ "^[\"]?[$][{]?(ROOT|REPO|REPO_ROOT|PROJECT_ROOT|AI_DLC_PROJECT_ROOT)" || t ~ "[.][.]/[.][.]") ? "real" : "own"
        } else if ($0 ~ "(^|[;&{]|[(] )[[:space:]]*cd +") {
          t = $0; sub(/.*cd +/, "", t)
          cur = (t ~ "^[\"]?[$][{]?(ROOT|REPO|REPO_ROOT|PROJECT_ROOT|AI_DLC_PROJECT_ROOT)" || t ~ "[.][.]/[.][.]") ? "real" : "own"
          lcur = cur
        }
      }
      $0 ~ "(^|[;&|({!`]|[$][(]|then|do|else|if|while)[[:space:]]*([A-Za-z_][A-Za-z0-9_]*=[^ ]* +)*git( +(-[cC] +[^ ]+|--no-pager|-P|--git-dir=[^ ]+))* +(log|rev-list|merge-base|describe|for-each-ref|show +[^- ][^ ]*|rev-parse +[^ ]*(HEAD~|HEAD\\^))" {
        real = 0
        if ($0 ~ "git( +-c +[^ ]+)* +-C +[\"]?[$][{]?(ROOT|REPO|REPO_ROOT|PROJECT_ROOT|AI_DLC_PROJECT_ROOT)[}]?[\"]?( |$)") real = 1
        else if ($0 ~ "git( +-c +[^ ]+)* +-C +" || $0 ~ "--git-dir=") real = 0
        else if (lcur == "real") real = 1
        if (real && first == "") first = fl ":" FNR
      }
      END { if (first != "") print fx " " first }' "${d}"*.sh 2>/dev/null)"
    [ -z "$r" ] || printf '%s\n' "$r"
  done
  printf 'SCANNED %s\n' "$c"
}
if [ -d "$REPO_ROOT/core/fixtures" ]; then
  i74f_out="$(i74f_scan "$REPO_ROOT/core/fixtures")"
  i74f_bad="${i74f_out%SCANNED *}"
  [ -n "${i74f_bad//[[:space:]]/}" ] && err "I74(f) .undeclarable fixture(s) reading the real repository's history: $(echo $i74f_bad). Neither skip re-dispatches it when that history moves, and a git.decl does not reach it. Declare it hermetic (inputs.decl, drop .undeclarable) or read a world the fixture builds."
fi

# --- I79: every rule below the re-attach cut declares what CARRIES it -------------
# A compacted lead holds only the rules that survive the harness's skill re-attach cut.
# Measured over 261 real re-attaches, the cut is deterministic and 13 of 30 rules survive
# it, so 17 are absent from every post-compaction lead. Rule 19 sits in that band and HELD
# at 89% across the boundary because a dispatch template carries its requirement; Rule 23
# sits beside it and collapsed 13x because nothing outside its own prose does. A rule
# survives a compaction only if something other than the lead's memory carries it.
#
# WHY THIS IS A DECLARATION AND NOT A SCANNER, WHICH IS THE WHOLE DESIGN. Inference was
# measured and FAILS IN BOTH DIRECTIONS:
#   * Name-matching FALSE-POSITIVES. Rule 30 contains zero occurrences of "Rule 30" and is
#     nonetheless carried by validate-spec-join.sh and Check 30. A scanner keyed on the
#     rule's own number reports a gap that does not exist.
#   * Semantic matching FALSE-NEGATIVES exactly where it costs most. Broadening the probe
#     to context-mode/ctx_search "rescues" Rule 23 with hits that are ALL the filename
#     `context-mode-protection-log.md` and its rotation -- an artifact-budget concern under
#     Rule 25. The one rule with the strongest measured collapse would score as carried.
# So the rule DECLARES its carrier and this invariant verifies the declaration RESOLVES.
#
# RULE NUMBERS AND CHECK NUMBERS ARE UNRELATED NAMESPACES. Check 22 is "Teammate-spawn role
# binding", which is RULE 19's subject; Check 23 is "Analyst-draft sprint stamps (Rule 24)".
# Any join keyed on `Rule N <-> Check N` is wrong by construction -- the collision class
# that has already shipped here twice. This invariant never forms that join: a carrier that
# names a check must spell it `Check <id>` and is looked up in the map by that id alone.
#
# BOTH SIDES DERIVED. The band comes from validate-reattach-budget.sh's own window and
# bytes-per-token, never from a hardcoded "14-30" -- a hardcoded band silently stops
# matching the moment a rule is inserted, and would keep printing this same clean line.
#
# THE RESOLVE ABOVE PROVES A CARRIER EXISTS, NOT THAT IT STILL CARRIES THE RULE. A carrier
# that is a `.claude/rules/*.md` file is a hand-condensed DUPLICATE of the rule's text, so it
# goes stale silently whenever the rule is edited: the 0.619.0 clause added to Rule 23(b)
# never reached `core/rules/ai-dlc-resident-discipline.md`, and this arm stayed green because
# the file still existed. So for every band rule whose carrier maps to `core/rules/*.md`
# (DERIVED in the loop below, never listed), a RECORDED pair -- sha256 of the rule's body
# with its `**Carrier:**` line removed, and sha256 of the carrier's `core/rules/` source --
# is compared with the live pair, and the arm fails naming whichever side moved. A carried
# rule with no recorded pair fails, and so does a recorded pair for a rule no longer carried
# that way, so the set cannot drift in either direction.
#
# WHY A HASH PAIR AND NOT A TOKEN JOIN. The carrier is a deliberate paraphrase: a join of
# the rule's backticked tokens against the carrier measured 7 misses AFTER the clause was
# carried, every one a condensation in (c). A token join would fire forever on correct text.
# The pair makes no claim about CONTENT; it records that someone looked at both sides at
# this exact state, and forces a second look when either moves.
#
# HOW THE FALSE-POSITIVE SET REACHED ZERO. Replayed over every SKILL.md commit since the
# carrier was created -- 25 transitions: a whole-file hash moved on all 25; a hash of the
# Rule 23 span INCLUDING its `**Carrier:**` line moved on 2, one of them (v0.350.0) an edit to
# the Carrier line alone, which changes nothing the carrier duplicates; the span EXCLUDING
# that line moved on exactly 1, at 0.619.0, which is the true positive. The carrier file has
# one commit in that history, so its side contributes none. Removing the Carrier line is
# the narrowing, and the self-probe below holds it (case D).
#
# WHY THE STAMP LIVES HERE. It must not ship: a stamp inside the carrier would be re-injected
# into every consumer session on every compaction and would make the carrier's own hash a
# fixed point problem. A separate data file under scripts/ would be a second file to package,
# classify and keep in step with this arm; inline, a re-stamp is one reviewed line in the
# file that reads it. Format, one line per carried rule: `<rule> <body-sha256> <carrier-sha256>`.
I79_CARRIER_STAMPS='23 38e2d70e7fa971df5212734737f4539e8b8b5e359beba8e1595c05ef15c875fb 511babf700b76102bbad9a7d367eee596779ba80ec23604bc1f06d1e778e3c43'

# The rule-body extractor, as DATA, so the self-probe and the corpus run the same program.
# A FENCED `## ` LINE IS A CODE SAMPLE, NOT A SECTION TERMINATOR, and reading it as one
# truncated Rule 25's body at the heading FORMAT the rule exists to prescribe -- so the
# carrier declared below it became unreachable and this arm reported a gap that was not
# there. The rule and its own example cannot both be right under a fence-blind reader.
# False-positive set of the fence tracking, measured over SKILL.md: ONE rule body carries
# a fenced `^## ` line (Rule 25's own), against a control of 2 fence delimiters present.
i79_body_awk='
  $0 ~ ("^### Rule " n " ") { inb=1; fence=0; next }
  inb && /^```/ { fence = !fence; next }
  inb && !fence && /^### Rule [0-9]/ { exit }
  inb && !fence && /^## / { exit }
  inb { print }
'
# I79_NC <- $1 with its single `**Carrier:**` line removed. Pure parameter expansion, so it
# costs no fork; the caller has already asserted there is exactly one such line.
i79_strip_carrier() {
  local b pre rest
  b=$'\n'"$1"
  pre="${b%%$'\n'\*\*Carrier:\*\**}"
  rest="${b#*$'\n'\*\*Carrier:\*\*}"
  case "$rest" in *$'\n'*) rest="${rest#*$'\n'}" ;; *) rest="" ;; esac
  I79_NC="${pre#$'\n'}"$'\n'"$rest"
}
# I79_PB / I79_PC <- sha256 of the text $1 and of the file $2, in ONE hashing process.
i79_pair() {
  local o
  I79_PB=""; I79_PC=""
  o="$(shasum -a 256 - "$2" <<<"$1" 2>/dev/null)" || o="$(sha256sum - "$2" <<<"$1" 2>/dev/null)" || return 1
  I79_PB="${o%%$'\n'*}"; I79_PB="${I79_PB%% *}"
  I79_PC="${o#*$'\n'}";  I79_PC="${I79_PC%% *}"
  [ "${#I79_PB}" -eq 64 ] && [ "${#I79_PC}" -eq 64 ]
}
# I79_MOVED <- which side of the recorded pair ($1 $2) differs from the live pair ($3 $4).
i79_moved() {
  I79_MOVED=""
  [ "$1" = "$3" ] || I79_MOVED="rule body"
  if [ "$2" != "$4" ]; then
    if [ -n "$I79_MOVED" ]; then I79_MOVED="$I79_MOVED AND carrier"; else I79_MOVED="carrier"; fi
  fi
}

i79_carried=""; i79_carried_n=0

i79_budget="$(sed -n 's/^BUDGET="${AI_DLC_REATTACH_BUDGET:-\([0-9]*\)}"/\1/p' "$REPO_ROOT/core/scripts/validate-reattach-budget.sh" | head -1)"
i79_bpt="$(sed -n 's/^BPT="${AI_DLC_BYTES_PER_TOKEN:-\([0-9]*\)}"/\1/p' "$REPO_ROOT/core/scripts/validate-reattach-budget.sh" | head -1)"
i79_skill="$REPO_ROOT/core/skills/ai-dlc/SKILL.md"
if [ -z "$i79_budget" ] || [ -z "$i79_bpt" ] || [ ! -f "$i79_skill" ]; then
  err "I79 could not derive the re-attach cut (BUDGET='$i79_budget', BPT='$i79_bpt', SKILL.md present=$([ -f "$i79_skill" ] && echo yes || echo no)). An underived band would either scan nothing or scan everything, and both print a clean line."
else
  i79_cut=$(( i79_budget * i79_bpt ))
  i79_total="$(grep -c '^### Rule [0-9]' "$i79_skill")"
  # ONE reading of residency: a heading is resident only when its whole line, newline included,
  # ends at or before the cut. A heading that STARTS before the cut and ends past it is cut
  # mid-line, its body is outside what a compacted lead holds, so it belongs in the band.
  # Offsets are BYTES (LC_ALL=C awk: `length` counts bytes, not characters).
  i79_band="$(LC_ALL=C awk -v cut="$i79_cut" '
    /^### Rule [0-9]/ { if (off + length($0) + 1 > cut) print $3 }
    { off += length($0) + 1 }
  ' "$i79_skill")"
  i79_band_n="$(printf '%s\n' "$i79_band" | grep -c .)" || i79_band_n=0
  i79_resident=$(( i79_total - i79_band_n ))
  if [ "$i79_resident" -lt 1 ] || [ "$i79_resident" -ge "$i79_total" ]; then
    err "I79 derived a degenerate band: $i79_resident resident of $i79_total at a ${i79_cut}-byte cut. Either every rule is resident or none is, so the invariant has no subject and would pass vacuously."
  else
    i79_gaps=0
    for i79_n in $i79_band; do
      # the rule's own body span, so a Carrier line cannot be borrowed from a neighbour;
      # the extractor and its fence story are at `i79_body_awk` above
      i79_body="$(awk -v n="$i79_n" "$i79_body_awk" "$i79_skill")"
      i79_line="$(grep -c '^\*\*Carrier:\*\*' <<<"$i79_body")"
      if [ "$i79_line" -eq 0 ]; then
        err "I79 Rule $i79_n is below the re-attach cut and declares no '**Carrier:**'. A compacted lead does not hold this rule; without a declared carrier nothing does, and the omission is indistinguishable from a rule that genuinely needs none."
        continue
      elif [ "$i79_line" -gt 1 ]; then
        err "I79 Rule $i79_n declares $i79_line '**Carrier:**' lines. One rule, one carrier declaration -- two readings make the resolution below ambiguous."
        continue
      fi
      i79_val="$(grep -m1 '^\*\*Carrier:\*\*' <<<"$i79_body" | sed 's/^\*\*Carrier:\*\* *//')"
      case "$i79_val" in
        none*)
          # A gap is legal, but it must say WHY, or "none" becomes the cheap way out.
          if ! grep -q '^none[[:space:]]*--[[:space:]]*[^[:space:]]' <<<"$i79_val"; then
            err "I79 Rule $i79_n declares 'carrier: none' with no reason. A declared exemption with no argument is the defect this repo keeps finding; write 'none -- <why>'."
          else
            i79_gaps=$(( i79_gaps + 1 ))
          fi
          ;;
        '')
          err "I79 Rule $i79_n has an empty '**Carrier:**' declaration."
          ;;
        *)
          # Resolve it. A carrier that names nothing real is prose wearing a field name.
          i79_target="$(sed -e 's/^`//' -e 's/`.*$//' <<<"$i79_val")"
          case "$i79_target" in
            Check\ *)
              i79_cid="${i79_target#Check }"
              if ! grep -qE "^  - id: \"?${i79_cid}\"?$" "$MAP"; then
                err "I79 Rule $i79_n declares carrier '$i79_target', which is not an id in enforcement-map.yaml. Note that rule numbers and check numbers are UNRELATED namespaces -- Check 22 is Rule 19's subject -- so a check carrier must be one the map actually lists."
              fi
              ;;
            *)
              # TWO LAYOUTS. SKILL.md is a RUNTIME file: it is read by consumers, where a
              # `core/...` path is a dead link. So the declaration carries the CONSUMER
              # path and this invariant maps it back to the distribution tree it is
              # checking, using install.sh's own two mappings. Never walk up from one core
              # file to find another (I33) -- both forms are resolved from the repo root.
              case "$i79_target" in
                scripts/ai-dlc/*)          i79_dist="core/scripts/${i79_target#scripts/ai-dlc/}" ;;
                .claude/skills/ai-dlc/*)   i79_dist="core/skills/ai-dlc/${i79_target#.claude/skills/ai-dlc/}" ;;
                .claude/*)                 i79_dist="core/${i79_target#.claude/}" ;;
                *)
                  err "I79 Rule $i79_n declares carrier '$i79_target', which is neither a consumer path this invariant can map to the distribution tree (scripts/ai-dlc/... or .claude/...) nor a 'Check <id>'. An unmappable carrier cannot be resolved, and an unresolved carrier reads exactly like a real one."
                  i79_dist=""
                  ;;
              esac
              if [ -n "$i79_dist" ] && [ ! -e "$REPO_ROOT/$i79_dist" ]; then
                err "I79 Rule $i79_n declares carrier '$i79_target' (distribution path '$i79_dist'), which does not exist in the tree. A carrier that cannot be resolved carries nothing, and this declaration would keep reading like coverage."
              elif [ -n "$i79_dist" ]; then
                case "$i79_dist" in
                  core/rules/*.md)
                    i79_carried="$i79_carried $i79_n"; i79_carried_n=$(( i79_carried_n + 1 ))
                    # A rule whose body moved to rule-bodies/ is hashed with that file, so an edit
                    # to the body still drifts the pair.
                    i79_hashed="$i79_body"
                    if [ -f "$REPO_ROOT/core/skills/ai-dlc/rule-bodies/rule-${i79_n}.md" ]; then
                      i79_hashed="$i79_body
$(cat "$REPO_ROOT/core/skills/ai-dlc/rule-bodies/rule-${i79_n}.md")"
                    fi
                    i79_strip_carrier "$i79_hashed"
                    if ! i79_pair "$I79_NC" "$REPO_ROOT/$i79_dist"; then
                      err "I79 Rule $i79_n: could not hash the rule body and '$i79_dist' (no shasum -a 256 or sha256sum), so the carrier binding was not checked."
                    else
                      i79_rec=""
                      while read -r i79_sn i79_sb i79_sc; do
                        [ "$i79_sn" = "$i79_n" ] && i79_rec="$i79_sb $i79_sc"
                      done <<<"$I79_CARRIER_STAMPS"
                      i79_restamp="set the Rule $i79_n line of I79_CARRIER_STAMPS in scripts/validate-enforcement-map.sh to '$i79_n $I79_PB $I79_PC'"
                      if [ -z "$i79_rec" ]; then
                        err "I79 Rule $i79_n is carried by '$i79_dist', a hand-condensed duplicate of the rule, and no recorded pair binds the two. Nothing would notice the rule changing under its carrier. Confirm the carrier carries every clause of the rule's current body, then $i79_restamp."
                      else
                        i79_moved "${i79_rec%% *}" "${i79_rec#* }" "$I79_PB" "$I79_PC"
                        [ -n "$I79_MOVED" ] && err "I79 Rule $i79_n and its carrier '$i79_dist' have drifted from their recorded pair: the $I79_MOVED moved. The carrier is a duplicate re-injected on every compaction, so a rule change it does not carry is lost to every compacted session while this arm reads green. Carry the rule change into the carrier (or confirm it is already carried), then re-stamp both: $i79_restamp."
                      fi
                    fi
                    ;;
                esac
              fi
              ;;
          esac
          ;;
      esac
    done
    # The gap count is REPORTED, never silently tolerated. Per CLAUDE.md, a bound the
    # invariant accepts must be visible or it reads as full coverage.
    # A recorded pair for a rule that is no longer carried by a rule file is stale, and a
    # stale stamp is how a re-numbered rule would inherit a pair nobody checked.
    while read -r i79_sn i79_sb i79_sc; do
      [ -n "$i79_sn" ] || continue
      case " $i79_carried " in
        *" $i79_sn "*) : ;;
        *) err "I79 I79_CARRIER_STAMPS records a pair for Rule $i79_sn, which is not a band rule carried by a core/rules/ file (carried set:${i79_carried:- none}). Remove the line, or restore the carrier it attested." ;;
      esac
    done <<<"$I79_CARRIER_STAMPS"
    echo "  I79: ${i79_band_n} rule(s) below the ${i79_cut}-byte re-attach cut; ${i79_gaps} declared carrier gap(s)."
    echo "  I79 carrier stamps: ${i79_carried_n} rule(s) stamp-bound to a .claude/rules/ carrier."
  fi
fi

# --- I78: the copyable example declares the CURRENT contract version ---------------
# `extensions/README.md`'s fenced frontmatter is what an author copies when writing a new
# entry, so a stale `conforms_to:` there seeds every new entry with a stale value that
# [LC-C1] then measures them against. Found at `conforms_to: 9` against
# `contract_version: 13` -- four versions behind, and it reached a consumer, which had
# corrected it locally and thereby tripped HARD-UNREGISTERED-CORE-DRIFT on its own pull.
# Both sides derived, so this cannot go stale again when the contract advances.
i78_cv="$(sed -n 's/^contract_version: //p' "$REPO_ROOT/core/skills/ai-dlc/layer-contract.yaml" | head -1)"
i78_ex="$(sed -n 's/^conforms_to: \([0-9][0-9]*\).*/\1/p' "$REPO_ROOT/core/skills/ai-dlc/extensions/README.md" | head -1)"
if [ -z "$i78_cv" ] || [ -z "$i78_ex" ]; then
  err "I78 could not read both sides (contract_version='$i78_cv', README example='$i78_ex'). An unread side compares equal to nothing, so this fails closed rather than reporting agreement it did not compute."
elif [ "$i78_cv" != "$i78_ex" ]; then
  err "I78 the extensions/README.md example declares 'conforms_to: $i78_ex' while layer-contract.yaml declares 'contract_version: $i78_cv'. The example is what an author COPIES, so every new entry it seeds is born stale and [LC-C1] measures them against it."
fi

# --- I77: every shipped shell file is EXECUTABLE in git ----------------------------
# `apply.sh` derives each file's mode from GIT'S TREE and chmods the consumer copy to match
# (`100644) chmod -x "$2"`), so a mode bit lost upstream is actively STRIPPED on every
# consumer at the next pull. `install.sh` chmods on fresh install, which is exactly why this
# hid: a fresh consumer was fine and an UPDATING one got `rc=126 permission denied` on the
# first invocation by path.
#
# MEASURED WHEN THIS WAS WRITTEN: 12 shipped `.sh` files at `100644`, seven of them
# `core/scripts/` validators that consumers invoke by path -- including
# `validate-bmad-invocations.sh`, the Check 32 driver. They were made non-executable by a
# release that rewrote them with `awk > tmp && mv`, which creates a new file at the umask
# and silently drops the mode. Nothing compared the mode of a shipped file to anything, so
# the release went out green and a real consumer's pull found it.
#
# The subject set is DERIVED: every `*.sh` git tracks under a subtree that ships. A file
# that is data rather than a program does not carry `.sh`.
# THE INDEX, not HEAD: the mode is fixable before the commit that would ship it, and at
# pre-push the index and HEAD agree, so nothing is lost by catching it earlier.
i77_bad="$(cd "$REPO_ROOT" && git ls-files -s 2>/dev/null \
  | awk '$1=="100644" && $4 ~ /\.sh$/ {print "    " $4}')"
i77_n="$(cd "$REPO_ROOT" && git ls-files -s 2>/dev/null | awk '$4 ~ /\.sh$/' | grep -c . || true)"
# SCOPE, and it is a distinction not a loophole. This invariant's subject is git's own
# index, so it can only run where there IS one. Fixture harnesses copy this validator into
# a scratch tree that is not a work tree; failing closed there produced a false red that
# ENTANGLED another fixture's mutants -- two failures where the assertion expected one,
# which is the shape that makes a mutant unattributable. "git is absent" and "git works and
# found nothing" are different answers and only the second is a finding.
if ! (cd "$REPO_ROOT" && git rev-parse --is-inside-work-tree >/dev/null 2>&1); then
  : # not a work tree -- I77 has no index to read. Not a pass and not a failure.
elif [ "$i77_n" -lt 20 ]; then
  err "I77 read git's index and enumerated $i77_n tracked shell file(s). Fewer than twenty inside a real work tree means the enumerator stopped matching, not that the tree shrank -- and an empty subject set has no offenders by construction, so this fails closed rather than reporting a cleanliness it did not measure."
else
  # SELF-PROBE. Without it, an enumerator that silently returned no rows would print the
  # same clean line as a tree with every mode correct.
  i77_probe="$(cd "$REPO_ROOT" && git ls-files -s 2>/dev/null \
    | awk '$1=="100755" && $4 ~ /\.sh$/' | grep -c . || true)"
  [ "$i77_probe" -gt 0 ] || err "I77 self-probe FAILED: the reader found ZERO executable shell files, so it cannot distinguish a 100644 from a 100755 and its verdict below is unattributable."
  if [ -n "$i77_bad" ]; then
    err "I77 shipped shell file(s) tracked as 100644 (not executable):
$i77_bad
    apply.sh derives the consumer's mode from git and chmods to match, so each of these is
    actively made non-executable on every consumer at the next pull -- \`rc=126 permission
    denied\` on the first invocation by path. install.sh chmods on FRESH install, so this is
    invisible until a real consumer updates. Fix with \`git update-index --chmod=+x <path>\`;
    beware editors that rewrite a file via \`> tmp && mv\`, which drops the mode at the umask."
  fi
fi

# --- I76: every flat skill-root file is shipped AND claimed, or declared not-shipped --
# `install.sh` copied the skill root's flat files from a HAND-LIST that nothing compared
# to anything. Two live asymmetries when this was written, in opposite directions:
#
#   `enforcement-map.yaml`   SHIPPED, and absent from `core_manifest:`. The core-write
#                            guard and Check 16's scope filter both key on that manifest,
#                            so the file was UNPROTECTED on every consumer.
#   `research-citations.md`  in `audit-rule-files.sh`'s IN_SCOPE and shipped by NOBODY.
#                            IN_SCOPE is the set of paths a pointer may resolve against,
#                            so an alternand naming a file no consumer has is a target
#                            that can never resolve — a check that cannot fire.
#
# THE INSTALL SIDE IS MEASURED BY RUNNING THE LOOP, not by pattern-matching its source.
# The loop is now a glob, so there is no list to read; and a source-shaped assertion is
# what let the hand-list drift in the first place. I8's site-table precedent.
#
# `.not-shipped` is the same self-declaring exemption I8 uses for `.dist-only`, with the
# same reverse arm: a marked file may not ALSO be claimed by `core_manifest:`, so the
# marker cannot decay into a way of having it both ways.
i76_skill="$REPO_ROOT/core/skills/ai-dlc"
i76_loop="$(sed -n '/^for doc in /,/^done$/p' "$REPO_ROOT/scripts/install.sh")"
[ -n "$i76_loop" ] || err "I76 could not extract install.sh's skill-root copy loop. It measures the ship side by RUNNING that loop; with nothing extracted it would report every file unshipped."
i76_probe="$(mktemp -d)"
mkdir -p "$i76_probe/.claude/skills/ai-dlc"
( cd "$REPO_ROOT" && SCRIPT_DIR="$REPO_ROOT/scripts" PROJECT_ROOT="$i76_probe" \
  bash -c "$i76_loop" ) 2>/dev/null
i76_shipped="$(cd "$i76_probe/.claude/skills/ai-dlc" 2>/dev/null && ls 2>/dev/null | sort)"
rm -rf "$i76_probe"

i76_flat="$(cd "$i76_skill" && ls *.md *.yaml 2>/dev/null | grep -v '^SKILL\.md$' | sort)"
i76_nf="$(grep -c . <<<"$i76_flat" || true)"
if [ "$i76_nf" -lt 3 ]; then
  err "I76 found $i76_nf flat file(s) under core/skills/ai-dlc/. Fewer than three means the enumerator stopped matching, not that the rulebook shrank — and an empty subject set satisfies every requirement, so this fails closed."
else
  i76_bad=""
  while IFS= read -r _f; do
    [ -n "$_f" ] || continue
    _marked=0; [ -f "$i76_skill/$_f.not-shipped" ] && _marked=1
    _ships=0;  grep -qx "$_f" <<<"$i76_shipped" && _ships=1
    _claimed=0; grep -qE "^  - $(printf '%s' "$_f" | sed 's/\./\\./g')$" "$i76_skill/core-manifest.md" && _claimed=1
    if [ "$_marked" -eq 1 ]; then
      [ "$_ships" -eq 0 ] || i76_bad="${i76_bad}$_f(declared not-shipped but the installer copies it) "
      [ "$_claimed" -eq 0 ] || i76_bad="${i76_bad}$_f(declared not-shipped but core_manifest: claims it — the exemption is not self-certifying) "
    else
      [ "$_ships" -eq 1 ]   || i76_bad="${i76_bad}$_f(reaches no consumer and carries no .not-shipped marker) "
      [ "$_claimed" -eq 1 ] || i76_bad="${i76_bad}$_f(ships but core_manifest: does not claim it, so the core-write guard cannot protect it) "
    fi
  done <<<"$i76_flat"

  # SELF-PROBES. Without them a run whose installer probe copied NOTHING would report
  # every file as unshipped, or — worse, if the ls failed — as trivially consistent.
  grep -qx "core-manifest.md" <<<"$i76_shipped" \
    || err "I76 self-probe FAILED: the installer probe did not copy core-manifest.md, a file that plainly ships. The probe is broken, so every verdict below is unattributable."
  [ -n "$(cd "$i76_skill" && ls *.not-shipped 2>/dev/null)" ] \
    || err "I76 self-probe FAILED: no .not-shipped marker exists anywhere, so the exemption arm has never been exercised and cannot be known to fire."

  if [ -n "${i76_bad// /}" ]; then
    err "I76 skill-root flat file(s) whose ship path and manifest claim disagree: ${i76_bad}. Every flat file under core/skills/ai-dlc/ must SHIP and be claimed by core_manifest:, or carry a \`<name>.not-shipped\` marker and be claimed by neither. A file that ships unclaimed is invisible to the core-write guard on every consumer; a file claimed but unshipped is a manifest entry no consumer can satisfy."
  fi
fi

# --- I75: a validator that consults a project root consults it through ONE block ----
# Eight of the fifteen `core/scripts/*.sh` that consult a project root did it with a bare
# `${CLAUDE_PROJECT_DIR:-.}` or `${AI_DLC_PROJECT_ROOT:-.}` — no walk, no fallback to the
# script's own install path. `CLAUDE_PROJECT_DIR` is set by the harness for whatever repo
# the session started in, so a validator installed in repo B and run against repo B
# answered about repo A. MEASURED on a real pair of trees before this shipped: three of
# five answered about the wrong repository and TWO OF THOSE RETURNED 0 where the same
# script returns 1 on the right one — a pass reachable by two structurally different
# roads, which is this repository's recurring defect in its purest form.
#
# The canonical block already existed, inline, in seven siblings, with the right
# precedence: `AI_DLC_PROJECT_ROOT` (operator override) -> walk up from the script's own
# location -> `CLAUDE_PROJECT_DIR` -> walk up from cwd -> exit 2. Inline duplication is
# correct and the block says why: locating a shared lib is the same unsolved problem.
#
# BOTH SIDES DERIVED. The subject set is every script mentioning a root token; the
# required text is the MODAL span across that same subject set, so no donor file is
# named and a rename cannot quietly make this vacuous. Scripts that take the root as an
# ARGUMENT (`${1:-$(pwd)}`, `ROOT="$PWD"`) mention none of the tokens and are out of
# scope BY DECISION, not by accident: that is a different and legitimate contract.
# NOT byte-identity, and that is a measurement rather than a preference. The block's
# PROSE legitimately differs per script — each copy names the failure that script saw,
# which is this repository's house style — and two copies fail closed by substituting an
# unresolvable path instead of `exit 2`, because they must not die mid-parse. Demanding
# identical bytes would force churn on six working scripts to satisfy a requirement
# stricter than the defect. So I75 asserts the two things that actually stop it:
#   (1) the PRECEDENCE CHAIN is the canonical sequence, compared on executable lines
#       with indentation and the script's own variable names normalised away (the I66
#       precedent: compare executable lines so no comment can satisfy the check);
#   (2) the chain FAILS CLOSED. Four scripts had no terminal guard at all: an
#       unresolved root left the variable empty and every derived path became absolute
#       from `/`. Both idioms are accepted; having neither is not. The token is read ONLY
#       from the TERMINAL GUARD -- the executable lines after the cwd-walk line, up to the
#       end marker -- and a start marker with no end marker is a finding of its own.
i75_norm() {
  awk '/^# --- AI_DLC_ROOT ---/,/^# --- end AI_DLC_ROOT ---/' "$1" 2>/dev/null \
    | grep -vE '^[[:space:]]*(#|$)' \
    | sed -e 's/AI_DLC_PROJECT_ROOT/@OVR@/g' \
          -e 's/[A-Z0-9_]*SCRIPT_DIR/SELFVAR/g' \
          -e 's/AI_DLC_SELF_DIR/SELFVAR/g' \
          -e 's/[A-Z][A-Z0-9_]*_ROOT/ROOTVAR/g' \
          -e 's/@OVR@/AI_DLC_PROJECT_ROOT/g' \
          -e 's/^[[:space:]]*//'
}
# The chain only: from the override read to the cwd walk. The terminal guard is asserted
# separately because its two forms are both correct.
i75_chain() { i75_norm "$1" | sed -n '/^ROOTVAR="\${AI_DLC_PROJECT_ROOT:-}"$/,/ai_dlc_resolve_root "\$(pwd)"/p'; }
# THE FAILS-CLOSED TOKEN IS READ FROM THE TERMINAL GUARD ONLY (BL-1000). The span between the
# markers is not the block: merge-review-shards.sh's runs ~1390 lines, its resolver at the top and
# its chain at the bottom, and measured on the whole-span reader 10 lines in it carried the token,
# so deleting its one real guard line left I75 green. And audit-layer-debt.sh had NO end marker, so
# the range ran to EOF and its absent-register `exit 2` acquitted a chain with no guard at all. So:
# only executable lines AFTER the cwd-walk line (`ai_dlc_resolve_root "$(pwd)"`, re-armed at each
# one) and BEFORE the end marker count. Exit 0 = fails closed, 3 = a start marker with no end
# marker, anything else (1, or awk's own 2 on an unreadable file) = does not fail closed.
# ONE awk reading the FILE: no pipe, so no writer is left mid-span when the reader decides (the
# old pipeline printed `stdout: Broken pipe` under git's ignored SIGPIPE, which
# validator-arm-selection's byte-for-byte stderr compare can see).
i75_failsclosed() {
  awk '
    /^# --- AI_DLC_ROOT ---/     { inb = 1; s = 1; next }
    /^# --- end AI_DLC_ROOT ---/ { if (inb) e = 1; inb = 0; next }
    !inb || /^[[:space:]]*(#|$)/ { next }
    /ai_dlc_resolve_root "\$\(pwd\)"/ { w = 1; f = 0; next }
    w && /exit [0-9]|:-\/nonexistent/ { f = 1 }
    END { if (s && !e) exit 3; exit (f ? 0 : 1) }' "$1" 2>/dev/null
}

i75_subjects="$(grep -lE 'AI_DLC_PROJECT_ROOT|CLAUDE_PROJECT_DIR|ai_dlc_resolve_root' \
  "$REPO_ROOT"/core/scripts/*.sh 2>/dev/null | sort)"
i75_n="$(grep -c . <<<"$i75_subjects" || true)"
if [ "$i75_n" -lt 5 ]; then
  err "I75's subject extractor found $i75_n script(s) consulting a project root. Fewer than five means the extractor stopped matching, not that the population shrank — and an empty subject set agrees with every requirement, so this fails closed."
else
  # Each subject's chain is hashed ONCE, as `<hash> <file>`, and both the modal count and the
  # drift loop below read that list. The drift loop used to re-run the chain pipeline per
  # subject, which doubled this arm's per-subject cost for an identical value.
  i75_hashed="$(while IFS= read -r _f; do
      [ -n "$_f" ] || continue
      printf '%s %s\n' "$(i75_chain "$_f" | { shasum -a 256 2>/dev/null || sha256sum; } | cut -d' ' -f1)" "$_f"
    done <<<"$i75_subjects")"
  i75_modal="$(cut -d' ' -f1 <<<"$i75_hashed" | sort | uniq -c | sort -rn | head -1 | awk '{print $2}')"
  i75_empty="$(printf '' | { shasum -a 256 2>/dev/null || sha256sum; } | cut -d' ' -f1)"
  if [ -z "$i75_modal" ] || [ "$i75_modal" = "$i75_empty" ]; then
    err "I75 could not derive a canonical precedence chain: the most common chain across $i75_n subject script(s) is EMPTY, and an empty chain matches every subject. Failing closed rather than reporting an agreement it did not compute."
  else
    i75_drift=""; i75_open=""; i75_unclosed=""
    while IFS=' ' read -r _s _f; do
      [ -n "$_f" ] || continue
      [ "$_s" = "$i75_modal" ]   || i75_drift="${i75_drift}${_f##*/} "
      _r=0; i75_failsclosed "$_f" || _r=$?
      case "$_r" in
        0) ;;
        3) i75_unclosed="${i75_unclosed}${_f##*/} " ;;
        *) i75_open="${i75_open}${_f##*/} " ;;
      esac
    done <<<"$i75_hashed"

    if [ -n "${i75_drift// /}" ]; then
      err "I75 script(s) whose root-resolution precedence chain differs from the canonical one: ${i75_drift}. The chain is override -> walk up from the script's own location -> CLAUDE_PROJECT_DIR -> walk up from cwd. A script that reads CLAUDE_PROJECT_DIR before its own install path answers about whichever repository the session started in; measured on a real pair of trees, two such scripts returned 0 on the wrong repository where they return 1 on the right one. \`core/fixtures/validator-path-resolution\` asserts every subject ignores a CLAUDE_PROJECT_DIR pointing at another tree."
    fi
    if [ -n "${i75_open// /}" ]; then
      err "I75 script(s) whose root resolution does not fail closed: ${i75_open}. With no terminal guard an unresolved root leaves the variable EMPTY, every derived path becomes absolute from \`/\`, and the script reports about a tree that does not exist rather than saying it cannot find one. End the chain with an \`exit\` guard, or substitute an unresolvable path as \`validate-gate-adjudication.sh\` does. The guard must sit AFTER the cwd-walk line and before \`# --- end AI_DLC_ROOT ---\`: an \`exit\` elsewhere in the span is not the chain's guard."
    fi
    if [ -n "${i75_unclosed// /}" ]; then
      err "I75 script(s) whose \`# --- AI_DLC_ROOT ---\` block has NO end marker: ${i75_unclosed}. Without \`# --- end AI_DLC_ROOT ---\` the block runs to the end of the file, so the chain and its guard cannot be told from the program body, and any \`exit\` anywhere below would read as the guard. Close the block after its terminal guard."
    fi
  fi
fi

# --- I73: the derivable story-field list is declared once and derived by every reader
# I67/I70's rule, applied to the fourth consumer-owned file this contract declares. Same three
# arms, and each still exists because the other two are satisfiable without it.
#
# A FOURTH ARM IS HERE THAT I70 DOES NOT HAVE, and it is the one specific to this declaration:
# `status` must NOT be readable from the consumer's list. It is the field Check 5 depends on, it
# is declared in the schema, and the whole point of splitting floor from declaration is that a
# consumer cannot declare its way out of it. If the derive ever read its field set from the
# declaration alone, every arm above would still pass.
SFF_DECL="$(sed -n 's/^consumer_story_fields_file:[[:space:]]*//p' "$LC_YAML" 2>/dev/null | head -1 | sed 's/[[:space:]]*$//')"
SFF_READERS="$REPO_ROOT/core/scripts/sprint-status.sh $REPO_ROOT/scripts/install.sh $REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"
if [ -z "$SFF_DECL" ]; then
  err "I73 could not read 'consumer_story_fields_file:' from core/skills/ai-dlc/layer-contract.yaml. The derive, the installer and the pull driver all derive the list's location from that one line; without it the derive reports every consumer as predating the declaration, which is a worklist line that reads exactly like a consumer who has nothing to declare."
else
  sff_hard="$(grep -lF -- "$SFF_DECL" $SFF_READERS 2>/dev/null || true)"
  if [ -n "$sff_hard" ]; then
    err "I73 the declared story-field list path '$SFF_DECL' appears LITERALLY in $(echo $sff_hard). Every reader must derive it from the declaration; one that restates it agrees with the contract until the day the contract changes, and then disagrees silently."
  fi
  for _r in $SFF_READERS; do
    grep -qF 'consumer_story_fields_file:' "$_r" 2>/dev/null || \
      err "I73 $(basename "$_r") does not read 'consumer_story_fields_file:' at all. The no-literal arm above is satisfied by a file that never touches the declaration just as well as by one that derives its location."
  done
  _sff_tpl="$REPO_ROOT/core/skills/ai-dlc/templates/$(basename "$SFF_DECL")"
  [ -f "$_sff_tpl" ] || \
    err "I73 core ships no templates/$(basename "$SFF_DECL") to scaffold the declared list from. install.sh names that template literally and reconcile/apply.sh derives it from the declaration's basename; with the file absent the installer fails loudly and the pull driver files 'story-fields-template-missing'."
  # The floor arm. `status` must come from the schema's story_entry_fields, and the derive must
  # read it from there rather than from the consumer's list.
  if ! grep -q 'story_entry_fields' "$REPO_ROOT/core/scripts/sprint-status.sh" 2>/dev/null; then
    err "I73 sprint-status.sh does not read the schema's 'story_entry_fields' at all, so the derive's floor is not the schema's -- which means \`status\` is whatever the consumer's list says it is, and a consumer can declare its way out of the one field Check 5 depends on."
  fi
  if ! grep -q '"status"' "$REPO_ROOT/core/schemas/sprint-status.json" 2>/dev/null; then
    err "I73 core/schemas/sprint-status.json declares no 'status' story-entry field, so the floor the arm above reads is empty and the derive would silently derive nothing at all on a consumer that declares 'none'."
  fi
fi

# --- I71: no sed or grep expression uses a bracket class containing \t ---------
# In awk, `[ \t]` is correct: awk processes the escape when it compiles the regex.
# In sed and grep it is NOT. POSIX bracket expressions have no escapes, so the
# class is the three characters SPACE, BACKSLASH and `t` -- and `s/[ \t]*$//`,
# the idiom every declaration reader in this tree used to strip trailing space,
# silently eats a trailing `t` or backslash instead.
#
# Measured on this box, BSD sed: `capture: sprint` -> `capture: sprin`, and
# `validator: x --strict` -> `validator: x --stric`. The leading form is the same
# defect one end over: ` true` -> `rue`. There is no error and no exit code; the
# value is simply the wrong string from then on. It is the false-zero class from
# CLAUDE.md arriving through a character class rather than through a pathspec.
#
# Found by v0.236.0 while extending the PR-class parser, whose own new `capture:`
# names are [A-Za-z][A-Za-z0-9_]* and therefore routinely end in `t`. The sweep
# was 22 sites with an FP set of ZERO -- every candidate was real, including the
# one that also carries `awk` on the same physical line, where the awk is a
# separate stage of the same pipeline and the `sed` is the violation.
#
# The needle is ASSEMBLED rather than written, so this file does not itself carry
# the construct it forbids and needs no exemption for its own definition site --
# an exemption is the thing this repo has learned to distrust most.
i71_needle="$(printf '[ %st]' '\')"
i71_scan() { # $1 = root -- prints `file:line` for every violating line
  grep -rn -F -- "$i71_needle" "$1" 2>/dev/null \
    | grep -E '(^|[^a-zA-Z0-9_])(sed|grep)([^a-zA-Z0-9_]|$)' \
    | cut -d: -f1,2 || true
}
i71_hits="$(i71_scan "$REPO_ROOT/core"; i71_scan "$REPO_ROOT/scripts")"
if [ -n "$i71_hits" ]; then
  err "I71 sed or grep expression(s) using a bracket class that contains a literal backslash and t, which in a POSIX bracket expression is the CHARACTER SET rather than a tab:
$(printf '%s\n' "$i71_hits" | sed 's/^/  /')
Each one silently truncates any value ending in 't' or a backslash -- 'capture: sprint' becomes 'capture: sprin' with no error and no non-zero exit. Use [[:space:]]. If the expression is awk's, this invariant does not report it and something on the same physical line is invoking sed or grep."
fi

# --- I72: the PR-class grammar is ONE key set across the parser and the template
# vocabulary: PR-class taxonomy grammar keys
# vocabulary-invariant: I72
# vocabulary-owner: core/scripts/validate-cycle-commits.sh
# vocabulary-extract: pr-class-keys
# vocabulary-readers: core/skills/ai-dlc/templates/pr-classes.md
# The parser dispatches on a `case`; the template is what a consumer actually reads before
# writing a taxonomy. A key in one and not the other is silent in both directions and both
# directions have a victim:
#   parser-only   the key works and nobody knows it exists, so the obligation it expresses is
#                 kept in the consumer's own script -- which is the exact failure v0.236.0
#                 was written to end, arriving one level up as a documentation gap.
#   template-only the consumer writes the key, the parser's `*)` arm calls it unknown, and
#                 the taxonomy is MALFORMED -- so following core's own instructions wedges
#                 the audit.
# Both sides are DERIVED. A hand-listed key set is the thing this invariant exists to stop.
i72_parser="$(sed -n '/^    case "\$_key" in/,/^    esac/p' \
    "$REPO_ROOT/core/scripts/validate-cycle-commits.sh" 2>/dev/null \
  | grep -oE '^      [a-z|]+\)' | tr -d ' )' | tr '|' '\n' | grep -v '^\*$' | sort -u)"
i72_tpl="$(sed -n '/^## The grammar/,/^### /p' \
    "$REPO_ROOT/core/skills/ai-dlc/templates/pr-classes.md" 2>/dev/null \
  | grep -oE '^- `[a-z]+:' | tr -d '`-: ' | sort -u)"
i72_np="$(grep -c . <<<"$i72_parser" || true)"
i72_nt="$(grep -c . <<<"$i72_tpl" || true)"
if [ "$i72_np" -lt 2 ] || [ "$i72_nt" -lt 2 ]; then
  err "I72's extractors read $i72_np parser key(s) and $i72_nt template key(s). Fewer than two on either side means an extractor stopped matching, not that the grammar shrank -- and an empty set agrees with every other empty set, so this fails closed rather than reporting agreement it did not compute."
else
  i72_only_p="$(comm -23 <(printf '%s\n' "$i72_parser") <(printf '%s\n' "$i72_tpl") | tr '\n' ' ')"
  i72_only_t="$(comm -13 <(printf '%s\n' "$i72_parser") <(printf '%s\n' "$i72_tpl") | tr '\n' ' ')"
  if [ -n "${i72_only_p// /}" ]; then
    err "I72 the PR-class parser dispatches key(s) the template never documents: ${i72_only_p}. A consumer writes its taxonomy from that template, so a key only the parser knows is an obligation nobody can declare -- and keeping an obligation undeclarable is what left 364 lines in the reference consumer's own script."
  fi
  if [ -n "${i72_only_t// /}" ]; then
    err "I72 the PR-class template documents key(s) the parser does not dispatch: ${i72_only_t}. Following core's own instructions would produce 'unknown key' and a MALFORMED taxonomy, which audits nothing and exits 1."
  fi
fi

# --- I54: no shell variable is written into an EARLY-EXITING reader ------------
# `grep -q` stops at its first match. Under `set -o pipefail` the pipeline's status
# is then the WRITER's, and a writer that still had bytes to push gets EPIPE and
# exits non-zero -- so the `if` takes the branch for "not found" on input where the
# pattern WAS found. Measured on this machine: with the match near the start of a
# 64 KiB input, 300 of 300 runs reported not-found; the same test reading the value
# as a here-string reported found 300 of 300. The threshold is the pipe buffer and
# it does not move under load (32 KiB correct, 64 KiB wrong, idle and at -P24
# alike), so this is a size trap rather than a race -- which is worse, because a
# value that grows past the buffer switches the check off permanently and silently.
#
# In a POSITIVE assertion this shows up as a puzzling FAIL, which someone chases.
# In a NEGATIVE one -- match means the tree is bad -- it is a permanent PASS, which
# is this repo's named defect class with no symptom at all.
#
# The remedy has no pipe: read the value as a here-string. There is no legitimate
# reason to prefer the pipe here, and no `#!/bin/sh` script in this tree, so `<<<`
# is always available. The subject set is deliberately NARROW: a builtin writing a
# shell variable. `cmd | grep -q` is fine when cmd is short-lived, and banning it
# outright would be the unmeasured lint CLAUDE.md warns about.
#
# The grammar is assembled from fragments and the messages DESCRIBE the shape
# rather than reproducing it. This scan covers core/fixtures/, so a literal here
# -- or in the fixture that proves this fires -- would report itself.
# Walked from REPO_ROOT rather than asked of git, for the same reason every other
# invariant here resolves that way: this script runs inside seeded fixture trees
# that are not repositories, and `git ls-files` answers EMPTY there -- which would
# trip the zero guard below on every assertion in enforcement-map-sites rather
# than on a real defect. A walk also sees a script that is written but not yet
# added, which is exactly when this idiom gets introduced.
# `.claude/worktrees/` IS PRUNED BY ITS EXACT PATH, AND NOT BY NAME. It holds gitignored agent
# worktrees, each a full checkout carrying a builder's UNCOMMITTED work, and a run from the main
# checkout walked into them and failed I54b on a file no commit carried (BL-401). The prune is
# keyed on `-path "$REPO_ROOT/.claude/worktrees"` so a sibling such as `.claude/worktrees-not/`
# is still scanned; a `-name worktrees` prune would also drop any tracked directory of that
# name anywhere in the tree.
i54_files="$(find "$REPO_ROOT" \( -name .git -o -path "$REPO_ROOT/.claude/worktrees" \) -prune -o -type f -name '*.sh' -print 2>/dev/null)"
i54_n="$(printf '%s\n' "$i54_files" | grep -c .)"
i54_fmt="'%""s'"
i54_re="(printf[[:space:]]+${i54_fmt%\'}(\\\\n)?'|echo)[[:space:]]+\"[^\"]*\"[[:space:]]*[|][[:space:]]*grep[[:space:]]+-[A-Za-z]*q"
# A COMMENT IS NOT A SITE, and this arm shipped for eleven releases without that test.
# Measured: a fixture added in v0.357.0 quoted the banned idiom in a comment warning the
# next author away from it, and was reported as carrying it. That is the failure direction
# that gets a check switched off -- and the remedy the author reaches for first is to
# reword the warning, which deletes the documentation the arm's own message asks for.
# I54b, forty lines below, has carried this exact test since it was written (`a comment is
# not a site`), and I87 carries it on a different corpus for the same measured reason. This
# is that test, not a second approach to it.
#
# ANCHORED, AND ONLY ANCHORED. A `#` mid-line opens a comment only when it is not inside a
# quote, and deciding that needs a quote-aware reader. An unanchored strip would drop any
# line whose match sits after a `#` in a string -- a false NEGATIVE, which is the direction
# that switches the check off silently, and the one this repo names as its defect class.
# So a banned site written after a trailing `#` is still reported; the tree carries zero of
# those today, measured over its whole .sh corpus against this arm's own grammar.
#
# THE GRAMMAR CROSSES INTO awk THROUGH ENVIRON, NEVER THROUGH -v, AND THAT IS MEASURED.
# awk expands escape sequences in a -v VALUE, and this grammar carries the fragment that
# admits a trailing-newline format. Same regex, same two files, one reader each:
#
#   reader                  printf with a bare format    printf with a newline format
#   grep -E (the original)  hit                          hit
#   awk, ENVIRON            hit                          hit
#   awk, -v                 hit                          MISS
#
# The -v row is the whole class this repo is named for: half the grammar goes quiet and the
# arm prints a clean line over the half of the tree it can no longer see.
i54_awk='
  /^[[:space:]]*#/ { next }
  $0 ~ ENVIRON["I54_RE"] { print FILENAME ":" FNR ":" $0 }
'
i54_scan() {   # NUL-separated file list on stdin -> path:line:text per live banned site
  I54_RE="$i54_re" xargs -0 awk "$i54_awk" 2>/dev/null
}
if [ "$i54_n" -eq 0 ]; then
  err "I54 enumerated ZERO tracked .sh files under $REPO_ROOT. It reports an ABSENCE -- that no shipped script writes a variable into an early-exiting reader -- and an absence over an empty corpus is not a finding. Fails closed."
else
  i54_hits="$(printf '%s\n' "$i54_files" | tr '\n' '\0' | i54_scan | sed "s@^${REPO_ROOT}/@@")"
  if [ -n "$i54_hits" ]; then
    i54_c="$(printf '%s\n' "$i54_hits" | grep -c .)"
    err "I54 found ${i54_c} site(s) writing a shell variable into a grep that stops at its first match, across ${i54_n} tracked shell files:
$(printf '%s\n' "$i54_hits" | cut -c1-160)
Under pipefail the pipeline reports the WRITER's status, so once the value passes the pipe buffer (64 KiB here) the test answers 'not found' on input that contains the pattern -- permanently, not intermittently. Where a match means the tree is BAD, that is a check that can no longer fire and a suite that goes green without looking. Read the value as a here-string instead: the redirect goes at the end of the grep command and the pipe disappears. Every one of these was converted in v0.207.0; a new one means the idiom came back."
  fi
fi

# --- I54b: nor does any PIPELINE, where the status is load-bearing -------------
# requires-arms: I54
# The arm above bans one WRITER -- a builtin pushing a shell variable -- and it
# requires the reader to be the IMMEDIATELY next stage. Both halves of that are
# narrower than the defect, and the tree had 17 sites in the gap:
#
#   a COMMAND's output into the reader   git show REF:path | <reader>
#   one filter in between                printf ... "$v" | awk ... | <reader>
#
# Neither is a variant of the guarded form. Each is outside its subject set BY
# CONSTRUCTION, which is why v0.207.0's 300-site sweep did not end the class and
# why the arm above kept printing a clean line over a tree that carried it.
#
# WHAT MADE THIS SHIPPABLE IS THE TWO NARROWINGS, AND BOTH ARE DERIVED FROM THE
# FILE RATHER THAN HAND-LISTED. A plain ban on a pipe into a first-match reader
# is the unmeasured lint CLAUDE.md warns about -- 43 sites, most of them correct.
#
#   1. The file must enable pipefail. Without it the pipeline's status is the
#      READER's alone and the writer's EPIPE is discarded, so the construct is
#      simply correct. Measured behaviourally, not argued: the same 200 KB input
#      answers TRUE under `set -u` and FALSE under `set -uo pipefail`.
#   2. The status must be load-bearing -- a conditional keyword, `&&`, `||` or a
#      negation. A pipeline whose status nothing reads cannot mislead anything.
#
# Together they cut 43 candidate sites to 17, all 17 were converted, and the arm
# now reports zero over a corpus where the unnarrowed grammar would report 28.
#
# THE FALSE-POSITIVE SET IS EMPTY AND THAT IS A MEASUREMENT, NOT A CLAIM. Every
# `grep -q` reading a pipe in this tree was instrumented across a whole suite run
# plus the validators -- 6,737 calls. The number that decides the hazard is the
# bytes sitting AFTER the first match, because that is what the writer still has
# to push when the reader leaves: median 24, max 1,885, and ZERO above the 65,536
# -byte buffer. The control in the same run is the one call that DID exceed it,
# the early-exit-reader fixture's own 200 KB probe, so the zero is a reading and
# not a blind instrument.
#
# So no site in this tree is a LIVE defect today, and the arm is still worth its
# lines for the reason the arm above already gives: the threshold is a SIZE, so a
# site that is safe at 24 bytes switches the check off permanently and silently
# the day its input grows. Seventeen latent inversions, each one token to remove.
#
# `head -N` and `read` were measured in the same pass and are REFUTED as members:
# `| read` has no sites at all, and of 118 `| head -N` sites exactly one sits in a
# file combining `set -e` with pipefail -- the only mode where head's early exit
# can bite -- and that one's upstream emits a single line. Recorded so a fourth
# instance does not re-derive it.
#
# The grammar is assembled from fragments, for the reason the arm above states: this scan
# covers its own file.
i54b_rd="gre""p"
i54b_pf_re="^[[:space:]]*set[[:space:]]+-[a-zA-Z]*[[:space:]]*pipefail"
i54b_re="[^|][|][[:space:]]*${i54b_rd}[[:space:]]+(-[A-Za-z]*q[A-Za-z]*|--quiet)([[:space:]]|\$)"
i54b_st_re="(^|[[:space:]])(if|elif|while|until)[[:space:]]|&&|[|][|]|![[:space:]]"
  # ONE awk pass over the whole corpus -- no fork per file, and no second grep
  # for the pipefail set. §7's gate item 2 says to read each corpus once and
  # answer every question from the index; this arm runs on every push.
  #
  # IT JOINS BACKSLASH CONTINUATIONS FIRST, AND THAT IS NOT TIDINESS. A first cut
  # classified PHYSICAL lines and read three sites as status-free because their
  # `&&` sat on the next one:
  #
  #     lstat "$m" | <reader> "..." \
  #       && bad "the mutant did not fire" \
  #       || ok  "MUTANT killed"
  #
  # The status there decides whether a MUTANT SCORES A KILL, so a false "not
  # found" awards one that was never earned -- this repo's named defect, reached
  # through the check written to catch it. A per-line narrowing cannot see it,
  # so the unit of classification is the LOGICAL line and the reported number is
  # the line it starts on.
  i54b_hits="$(printf '%s\n' "$i54_files" | tr '\n' '\0' \
    | xargs -0 awk -v pfre="$i54b_pf_re" -v re="$i54b_re" -v stre="$i54b_st_re" '
        FNR == 1 { buf = ""; start = 0 }
        {
          if (FILENAME != seen_f) { seen_f = FILENAME; files[++nf] = FILENAME }
          if ($0 ~ pfre) pf[FILENAME] = 1
          line = $0
          if (buf != "") { buf = buf " " line } else { buf = line; start = FNR }
          if (line ~ /\\[[:space:]]*$/) next        # logical line continues
          body = buf; buf = ""
          if (body ~ /^[[:space:]]*#/) next         # a comment is not a site
          if (body !~ re) next
          if (body !~ stre) next                    # narrowing 2: status not load-bearing
          hits[++nh] = FILENAME ":" start
          hitf[nh]  = FILENAME
        }
        END {
          for (i = 1; i <= nh; i++)
            if (hitf[i] in pf) print hits[i]        # narrowing 1: no pipefail, no defect
        }' 2>/dev/null | sed "s@^${REPO_ROOT}/@@")"
  if [ -n "$i54b_hits" ]; then
    i54b_c="$(printf '%s\n' "$i54b_hits" | grep -c .)"
    err "I54b found ${i54b_c} pipeline(s) feeding a reader that stops at its first match, in a file that enables pipefail and on a line whose status decides something:
$(printf '%s\n' "$i54b_hits" | cut -c1-160)
The reader leaves at its first match and the writer is still pushing, so under pipefail the pipeline answers with the WRITER's EPIPE and the test reports 'not found' on input that contains the pattern. It is a SIZE threshold, not a race: correct until the upstream's output after the match passes the pipe buffer, then wrong permanently and with no symptom. Remove the pipe -- put the upstream in a command substitution and feed the reader a here-string. Seventeen sites were converted that way in v0.231.0 and the false-positive set was empty; a new one means the idiom came back through the writer or the intermediate stage this arm exists to see."
  fi

# --- I55: what the suite's content key does NOT cover stays uncovered ----------
# The pre-push hook skips the fixture suite when a content key over the tree is
# unchanged since the last fully green run. That is a check that did not run, and
# a check that did not run reads exactly like one that passed -- so the one thing
# holding it up is that the key covers a SUPERSET of the suite's inputs. It does
# that by including everything except a short declared exclusion set, measured at
# authoring time by overwriting every excluded path and showing all 84 verdicts
# unchanged.
#
# A measurement taken once decays. This is the durable half: it fails the build if
# the declaration drifts from the tree, or if a fixture starts reaching for an
# excluded path at the DISTRIBUTION root -- which is the move that would turn an
# excluded path into a suite input without anyone re-taking the measurement.
#
# Arm 3's subject set is core/fixtures/ and not the whole tree, and that is
# deliberate rather than lazy. `core/scripts/validate-artifact-budget.sh` and
# `validate-ci-gates.sh` both name "$ROOT/docs", but their ROOT is the CONSUMER
# project they are pointed at, which in every fixture that drives them is a
# sandbox; scanning them would report 4 false positives. The fixtures are where a
# subject set is chosen, so that is where the grammar reads. FP set measured
# EMPTY at authoring time against a control of 172 matches for an INCLUDED path
# under the identical grammar.
#
# WHAT ARM 3 DOES NOT SEE, stated rather than implied: a fixture that hands the
# distribution root to a shipped validator as a project argument, without naming
# an excluded path itself. None exists today. The release says so too.
#
# Arm 5 reads the other side of the same hole: a fixture's DECLARATION. A bare
# inputs.decl line under an excluded top keys nothing, so it must be `+`-keyed, or
# carry a resolved `# copy-only:` citation of the existence test that needs it.
# Its narrowing story sits beside the arm.
i55_key_script="$REPO_ROOT/scripts/suite-content-key.sh"
i55_hook="$REPO_ROOT/.githooks/pre-push"
if [ ! -f "$i55_key_script" ]; then
  err "I55 cannot find scripts/suite-content-key.sh. The pre-push hook skips the whole fixture suite on that script's verdict; with the script gone the hook falls back to a full run, but this invariant is then guarding a declaration that no longer exists and would pass over any exclusion set at all. Restore it, or retire I55 and the skip together."
elif [ ! -f "$i55_hook" ]; then
  err "I55 cannot find .githooks/pre-push, the one consumer of the content key. Restore it, or retire I55."
else
  i55_excl="$(sed -n '/^# EXCLUDE_BEGIN$/,/^# EXCLUDE_END$/p' "$i55_key_script" \
              | sed -n 's/^\([A-Za-z._][A-Za-z0-9._/-]*\)$/\1/p')"
  i55_n="$(printf '%s\n' "$i55_excl" | grep -c .)"
  if [ "$i55_n" -eq 0 ]; then
    err "I55 parsed ZERO entries out of suite-content-key.sh's EXCLUDE block. Every arm below then compares against an empty set and reports agreement it never computed -- and an empty exclusion set is indistinguishable here from a correct one. Fails closed: fix the markers or the grammar."
  else
    # Arm 1: every exclusion is a bare TOP-LEVEL name. suite-content-key.sh filters
    # by exact string equality against `ls -A`, so `docs/analysis` or `*.md` matches
    # no entry and excludes nothing -- while reading, to the author and to every
    # reviewer after them, exactly like an exclusion that took effect. That is this
    # repo's named defect class inside the declaration that the rest of I55 guards.
    # Deliberately tree-independent: this invariant also runs inside seeded fixture
    # trees that carry no docs/ or .git, where an existence test would fire on the
    # pristine seed and take every other assertion with it.
    i55_shape=""
    while IFS= read -r e; do
      [ -n "$e" ] || continue
      case "$e" in
        */*|*'*'*|*'?'*|*'['*) i55_shape="${i55_shape} $e" ;;
      esac
    done <<<"$i55_excl"
    [ -n "$i55_shape" ] && err "I55 suite-content-key.sh excludes entr(ies) that are not bare top-level names:${i55_shape}. That filter compares each entry for exact string equality against a top-level listing, so a path with a slash or a glob matches nothing and excludes nothing -- the declaration reads as coverage removed and removes none. Name the top-level entry, or teach the filter the shape you meant."

    # Arm 2: .git must stay excluded. Not a fidelity matter -- the opposite. The
    # object store changes on every commit, so including it makes the key miss
    # every time and the machinery becomes 0.3s of dead weight nobody notices.
    grep -qx '\.git' <<<"$i55_excl" || err "I55 suite-content-key.sh no longer excludes .git. The object store changes on every commit, so the key can never match a previous run and the suite skip is now unreachable code that still prints. Re-exclude it; the one thing inside .git the suite reads -- the tracked path set -- is already folded in as the key's 'tracked' component."

    # Arm 3: no fixture reaches an excluded path at the DISTRIBUTION root.
    #
    # THE `+` EXEMPTION. A fixture may key a file under an excluded top by declaring it in its OWN
    # inputs.decl with a leading `+`: the hook's READSET_KEYROWS span keys it per fixture and
    # suite-content-key.sh hashes it into the outer key, so that reach is covered and is not this
    # arm's subject. i55_reach_scan acquits a hit LINE only when every root-prefixed reach of the
    # excluded entry on it names, literally, a file that the same fixture's inputs.decl carries with
    # `+`. Everything else is flagged as before: an undeclared path, a path declared without `+`, a
    # `+` on a different path, a `+` in a SIBLING fixture's declaration, and a reach whose path is a
    # variable (`$ROOT/docs/$x`), because nothing can say what it names. An unreadable declaration
    # acquits nothing (awk getline returns -1 there and the count stays short).
    # ONE FUNCTION FOR THE PROBE AND THE CORPUS, so the probe certifies the instrument the scan uses.
    #
    # ONE PASS FOR EVERY ENTRY. The entries arrive as one space-separated argument (the EXCLUDE
    # grammar admits no space). One grep selects every line reaching ANY of them by alternation; the
    # awk then re-derives, PER ENTRY and in argument order, the exact `-o` matches a per-entry
    # `grep -o` would have printed: each root-prefixed reach whose following text is literally that
    # entry and then a boundary, as `<file>:<line>:<prefix><entry><boundary>`. Matching the entry by
    # substr equality rather than by a regex is what keeps attribution exact: a line reaching two
    # entries is reported under each, `docs` cannot claim `docs.x`, and a dot is never a wildcard. The
    # hits are held per entry INDEX and printed in END, entry by entry, so the output is the
    # concatenation the per-entry calls produced, a duplicated entry included. Cost: one grep and one
    # awk per call, where the corpus used to pay one of each per excluded entry.
    #
    # WHICH VARIABLES ARE THE DISTRIBUTION ROOT IS DERIVED PER FILE, FROM THE SHAPE OF WHAT IS
    # ASSIGNED TO THEM, NOT FROM THEIR NAMES. The grammar used to be the four names in i55_roots,
    # so a read through any other name (`$ROOT_DIR/VERSION`, `$OWN/docs`) was never seen and the arm
    # stayed green over a real instance (BL-674). Those four are now a FLOOR, still read in every
    # file because most fixtures bind them through a helper this scan cannot follow. On top of the
    # floor a file roots any name it assigns (1) `$(cd "$HERE/../../.." ...)` or
    # `$(cd "$(dirname "$0")/../../.." ...)`, a climb to the distribution root; (2) the target of a
    # walk-up for ANY marker file, `[ ! -f "$X/<marker>" ]; do X=`, because a fixture finds the root
    # by walking up for whatever file it needs (`VERSION`, `scripts/install.sh`, its own subject);
    # (3) an alias of a floor name, `X="$ROOT"`.
    # A literal `$HERE/../../../<entry>` climb is a reach with no variable at all and is read too.
    # The same one grep selects those assignment lines beside the reach lines, and the awk buffers a
    # file, derives its roots from every line of it, then judges its reaches, so a root assigned
    # below its first read still counts and no second pass exists.
    # HOW THE FALSE-POSITIVE SET REACHED ZERO. The first candidate keyed on the NAME (`*ROOT=`) and
    # measured 3 false positives over core/fixtures/*/*.sh, among them backlog-ledger reading
    # `$MROOT/...` (a seeded tree, not the distribution), and 2 false zeros (names not ending in
    # ROOT). Keyed on the assignment SHAPE it measured 5 hits and 0 false positives: three
    # `$ROOT/docs/` reads in backlog-real-ledger (acquitted then by its `+docs/backlog.md`; BL-872
    # moved that fixture onto its own frozen ledger.snapshot and dropped the `$ROOT` climb, so those
    # three reaches and their acquittal are gone, and the live ledger's joins run as R9 of
    # scripts/validate-backlog-receipts.sh), schema-install-fallback's `$ROOT_DIR/VERSION` walk-up
    # and enforcement-map-sites' `$HERE/../../../VERSION` climb. Neither of the last two reads
    # VERSION any more: schema-install-fallback walks up for `scripts/install.sh` and
    # enforcement-map-sites climbs to `scripts/validate-enforcement-map.sh`, both included paths,
    # and neither inputs.decl carries a `+` line. Today the excluded-entry scan reports 0.
    # THE ANY-MARKER WALK-UP, AND ITS FALSE-POSITIVE SET. Keyed on the VERSION marker alone, the
    # walk-up rule stopped seeing schema-install-fallback's `ROOT_DIR` the moment that fixture
    # switched markers, and a later `$ROOT_DIR/docs/...` read would have passed. Generalised to any
    # marker, it matched 6 lines over core/fixtures/*/*.sh: 5 bind `ROOT`, already a floor name, and
    # 1 binds `ROOT_DIR`; every one walks up to the distribution root, so the false-positive set is
    # empty. The same count without the `do X=` anchor is also 6: every such line assigns its
    # variable, and the corpus's wait loops (`while [ ! -e "$d/release" ]; do sleep`, or a
    # path-less `! -f "$STUB_GO"`) fall out before the anchor applies, on `-e` or on the missing
    # `/<marker>`. The anchor removes nothing today. It is there for a `-f "$W/<marker>"` wait loop
    # that assigns nothing, and probe fixture r holds that near-miss. Measured through this
    # function, the included-path control rose by exactly schema-install-fallback's one
    # `$ROOT_DIR/core/...` reach and the excluded-entry scan stayed at 0.
    # A mktemp root (`TMPROOT="$(mktemp -d)"`) is acquitted because nothing roots it.
    # WHAT THIS CANNOT SPELL: a climb from any base other than $HERE or `dirname $0`, a walk-up not
    # written as one `! -f "..." ]; do X=` line (an `-e` or `-d` test, a marker holding a double
    # quote, or `if [ -f "$d/VERSION" ]` inside a loop body), an alias of a DERIVED name, a root
    # bound in a sourced file, and a read reached through `exec` of a sibling fixture's run.sh.
    i55_roots='(REPO_ROOT|ROOT|D_ROOT|C_ROOT)'
    i55_reach_scan() { # <tree root> <excluded entries, space-separated> -> unacquitted `<abs file>:<line>:<match>` hits, grouped by entry in argument order
      local alt id='[A-Za-z_][A-Za-z0-9_]*' s e
      local -a lits
      [ -n "$2" ] || return 0
      alt="${2//./\\.}"; alt="${alt// /|}"   # parameter expansion, not a split loop: no glob, no fork
      # THE LITERAL PREFILTER. Three of the five regexes open on an unanchored identifier, so run
      # over every line of the corpus they cost more than the rest of the arm; a fixed-string grep
      # first passes only the lines that CAN match, and the regex stage below decides them with
      # its prefix-free `-E` (no -H/-n), so the `file:ln:` prefix passes through as before. Each
      # literal is one its pattern cannot match without, read off the pattern text:
      #   `/<entry>`, one per entry of $2 -- the reach pattern spells `}?/(` then the entry with
      #     only `.` escaped, so the slash and the entry's bytes appear verbatim;
      #   `/../../..` -- the HERE reach and both climbs spell `/\.\./\.\./\.\.` after their base;
      #   `ROOT"` and `ROOT}"` -- the alias pattern ends `(REPO_ROOT|ROOT|D_ROOT|C_ROOT)\}?"`,
      #     and every alternative ends in ROOT;
      #   `" ]; do ` -- the walk-up spells `/<marker>" \]; do ` before its target, for any marker.
      # The list is a superset per pattern, so the prefilter drops only lines no regex matches.
      # A prefilter that matches nothing hands the regex an empty stream, the same empty stream
      # the one-stage grep wrote, so the awk answers the empty corpus and the hitless one alike.
      lits=(-e '/../../..' -e 'ROOT"' -e 'ROOT}"' -e '" ]; do ')
      s="$2 "
      while [ -n "$s" ]; do
        e="${s%% *}"; s="${s#* }"
        [ -z "$e" ] || lits=("${lits[@]}" -e "/$e")
      done
      grep -rHnF "${lits[@]}" "$1"/core/fixtures/*/*.sh 2>/dev/null \
        | grep -E -e '\$\{?'"$id"'\}?/('"$alt"')([/"'"'"' ]|$)' \
                  -e '\$\{?HERE\}?/\.\./\.\./\.\./('"$alt"')([/"'"'"' ]|$)' \
                  -e "$id"'="?\$\(cd "?(\$\{?HERE\}?|\$\(dirname "\$0"\))/\.\./\.\./\.\.' \
                  -e "$id"'="?\$\{?'"$i55_roots"'\}?"' \
                  -e '! -f "\$\{?'"$id"'\}?/[^"]+" \]; do '"$id"'=' \
        | awk -v el="$2" -v rootre="$i55_roots" '
          function plusset(dir,   f, l, c, x) {
            if (dir in PD) return; PD[dir] = 1; f = dir "/inputs.decl"
            while ((getline l < f) > 0) { sub(/\r$/, "", l); x = 0
              if (substr(l, 1, 1) == "+") { x = 1; l = substr(l, 2) }
              if (x && substr(l, 1, 1) != "!") PLUS[dir SUBSEP l] = 1 }
            close(f) }
          function roots(s, re, walk,   m) {
            while (match(s, re)) { m = substr(s, RSTART, RLENGTH); s = substr(s, RSTART + RLENGTH)
              if (walk) sub(/.*do /, "", m); else sub(/^[^A-Za-z_]+/, "", m)
              sub(/=.*/, "", m); if (m != "HERE") RT[m] = 1 } }
          function flush(   j, n, inner) {
            if (cf == "") return
            inner = substr(rootre, 2, length(rootre) - 2); for (n in RT) inner = inner "|" n
            pat = "(\\$\\{?(" inner ")\\}?|\\$\\{?HERE\\}?/\\.\\./\\.\\./\\.\\.)/"
            file = cf; dir = file; sub(/\/[^\/]*$/, "", dir); plusset(dir)
            for (j = 1; j <= nb; j++) judge(BUF[j], BL[j])
            nb = 0; split("", RT); split("", BUF); split("", BL) }
          BEGIN { ne = split(el, E, " ")
            CLIMB = "(^|[^A-Za-z0-9_])[A-Za-z_][A-Za-z0-9_]*=\"?\\$\\(cd \"?(\\$\\{?HERE\\}?|\\$\\(dirname \"\\$0\"\\))/\\.\\./\\.\\./\\.\\."
            ALIAS = "(^|[^A-Za-z0-9_])[A-Za-z_][A-Za-z0-9_]*=\"?\\$\\{?" rootre "\\}?\""
            WALK = "! -f \"\\$\\{?[A-Za-z_][A-Za-z0-9_]*\\}?/[^\"]+\" ]; do [A-Za-z_][A-Za-z0-9_]*=" }
          { line = $0; t = index(line, ":"); f = substr(line, 1, t - 1); rest = substr(line, t + 1)
            t = index(rest, ":"); src = substr(rest, t + 1)
            if (f != cf) { flush(); cf = f }
            roots(src, CLIMB, 0); roots(src, ALIAS, 0); roots(src, WALK, 1)
            nb++; BUF[nb] = src; BL[nb] = substr(rest, 1, t - 1) + 0 }
          function judge(src, ln,   i, e, ok, all, s, hits, m, nx, p, r, b) {
            for (i = 1; i <= ne; i++) { e = E[i]
            ok = 0; all = 0; s = src; hits = ""
            while (match(s, pat)) {
              m = substr(s, RSTART, RLENGTH)
              s = substr(s, RSTART + RLENGTH)
              if (substr(s, 1, length(e)) != e) continue
              nx = substr(s, length(e) + 1, 1)
              if (nx != "/" && nx != "\"" && nx != "'"'"'" && nx != " " && nx != "") continue
              all++; hits = hits file ":" ln ":" m e nx "\n"
              p = e; r = substr(s, length(e) + 1)
              if (match(r, /^(\/[A-Za-z0-9._-]+)+/)) { p = e substr(r, 1, RLENGTH); r = substr(r, RLENGTH + 1) }
              # THE PATH MUST END AT A BOUNDARY. A following `$`, `*`, `?`, `[`, `{` or backtick
              # extends the name past the literal (`backlog.md$sfx`, `backlog.md"*`), so the reach names
              # something other than the declared file and acquits nothing. A closing quote counts
              # only when what follows it is a boundary too.
              b = substr(r, 1, 1)
              if (b == "\"" || b == "'"'"'") b = substr(r, 2, 1)
              if (b != "" && b != " " && b != "\t" && b != ";" && b != ")" && b != "<" && b != ">" && b != "|" && b != "&") continue
              if ((dir SUBSEP p) in PLUS) ok++ }
            if (!(all > 0 && ok == all)) OUT[i] = OUT[i] hits } }
          END { flush(); for (i = 1; i <= ne; i++) printf "%s", OUT[i] }'
    }
    # Arm 5: a fixture DECLARATION under an excluded top keys what it names, or says why it need not.
    #
    # Arm 3 reads what a fixture REACHES at the distribution root; this arm reads what a fixture
    # DECLARES. A bare `inputs.decl` line whose top is in the EXCLUDE set keys nothing: the hook has
    # no `.now` row for it, so the per-fixture key carries no value for that path, and the outer key
    # skips the whole top. The line reads as a declared input and is not one -- edit the file and no
    # verdict that reads it re-runs (BL-797: 33 such lines over 257 declarations, 9 of them content
    # reads). A `+` keys it (see arm 3, and readset_decl_parse in .githooks/pre-push). The excluded
    # set is $i55_excl, derived from the EXCLUDE block above and never retyped here.
    #
    # THE THIRD CLASS, AND HOW THE FALSE-POSITIVE SET REACHED ZERO. The first census split the 33 into
    # content reads (`+` them) and lines nothing reads (delete them), and left 11 `VERSION` lines that
    # are neither. Each fixture, or the script it copies, tests for VERSION with `-f` to find its root
    # inside the sandbox, so the FILE must be copied while its CONTENT is never read. Keying it would
    # re-run those 12 fixtures on every release bump for nothing; deleting it breaks the walk-up. So a
    # line may be acquitted by a `# copy-only: <path>:<line> <text>` comment DIRECTLY above it, the
    # `# <key>:` comment grammar of the `# reason:` line on a whole-tree declaration (every other
    # comment is ignored). The citation is RESOLVED, not trusted: the cited
    # line of the cited file, under the scanned tree, must hold a `-f`, `-e` or `-d` test naming the
    # declared path's basename, must not read that file (`cat`, `<`, `grep`, `awk` and kin), and must
    # not be a shell comment: a cited line whose first non-blank character is `#` tests nothing. A
    # citation past the end of its file, or of a file that cannot be opened, is a finding -- awk
    # getline returns -1 there, and a short count is how this tells it from a read. With that class
    # admitted the corpus measured 0 findings, against a control of the bare `core/` lines the same
    # pass counts.
    # ONE awk PASS over every declaration, so the cost is one process however many fixtures exist.
    # WHAT THIS CANNOT SEE: a `+` line whose fixture never reads the file (keyed for nothing, which
    # costs re-runs, not coverage), and a copy-only citation whose test is true for a reason other
    # than the marker it names.
    i55_bare_scan() { # <tree root> <excluded tops, space-separated> <control top> -> `<decl>:<ln>: <line> -- <why>` per unacquitted line, then `CTL <bare control lines> <decls read>`
      awk -v el="$2" -v ctl="$3" -v root="$1" '
        function ccheck(c, base,   k, cf, cl, n, l, b, ext, rd) {
          if (!match(c, /^[^ :]+:[0-9]+( |$)/)) return "the copy-only line is not <path>:<line> <text>"
          k = substr(c, 1, RLENGTH); sub(/ $/, "", k)
          cf = k; sub(/:[0-9]+$/, "", cf); cl = substr(k, length(cf) + 2) + 0
          if (cf ~ /^\// || cf ~ /(^|\/)\.\.(\/|$)/) return "copy-only cites " k ", outside the tree"
          n = 0; l = ""
          while (n < cl && (getline l < (root "/" cf)) > 0) n++
          close(root "/" cf)
          if (cl == 0 || n != cl) return "copy-only cites " k ", which does not exist"
          if (l ~ /^[[:blank:]]*#/) return "copy-only cites " k ", which is a comment and tests nothing"
          b = base; gsub(/\./, "[.]", b)
          ext = "(^|[^A-Za-z0-9_-])-[efd][[:blank:]]+\"?([^[:blank:]\"]*/)?" b "\"?([[:blank:];]|]|$)"
          rd = "(^|[^A-Za-z0-9_])(cat|grep|awk|sed|head|tail|cut|wc|diff|cmp|source)[[:blank:]][^|;&]*" b "|<[[:blank:]]*\"?[^[:blank:]\"]*" b
          if (l ~ rd) return "copy-only cites " k ", which reads the content of " base
          if (l !~ ext) return "copy-only cites " k ", which holds no -f, -e or -d test naming " base
          return "" }
        BEGIN { n = split(el, E, " "); for (i = 1; i <= n; i++) X[E[i]] = 1 }
        FNR == 1 { prev = ""; nd++ }
        { l = $0; sub(/\r$/, "", l); p = prev; prev = l
          if (l == "" || substr(l, 1, 1) == "#") next
          s = l; plus = 0
          while ((c = substr(s, 1, 1)) == "!" || c == "+") { if (c == "+") plus = 1; s = substr(s, 2) }
          t = s; sub(/\/.*/, "", t)
          if (plus || t == "") next
          if (t == ctl) { nc++; next }
          if (!(t in X)) next
          base = s; sub(/\/+$/, "", base); sub(/.*\//, "", base)
          if (substr(p, 1, 13) == "# copy-only: ") { why = ccheck(substr(p, 14), base); if (why == "") next }
          else why = "a bare line under an excluded top keys nothing"
          f = FILENAME; if (index(f, root "/") == 1) f = substr(f, length(root) + 2)
          print f ":" FNR ": " l " -- " why }
        END { print "CTL " nc + 0 " " nd + 0 }' "$1"/core/fixtures/*/inputs.decl 2>/dev/null
    }
    i55_tops=""
    while IFS= read -r e; do [ -n "$e" ] && i55_tops="${i55_tops} $e"; done <<<"$i55_excl"
    i55_tops="${i55_tops# }"
    i55_nl='
'
    # THE CONTROL COUNTS THROUGH THE SAME FUNCTION, so it reads the per-file derived roots the scan
    # reads: `core` is an included top no fixture declares with `+`, so every reach of it is printed.
    i55_ctl="$(i55_reach_scan "$REPO_ROOT" core | grep -c .)" || i55_ctl=0
    if [ "${i55_ctl:-0}" -lt 10 ]; then
      err "I55 arm 3's control found only ${i55_ctl:-0} reference(s) to an INCLUDED path under the same grammar it uses to report an absence. It is about to report that no fixture names an excluded path at the distribution root; over a corpus this grammar cannot read, that zero is a broken matcher and not a finding. Fails closed."
    else
      i55_reach=""
      i55_nl='
'
      i55_ents=""
      while IFS= read -r e; do
        [ -n "$e" ] || continue
        [ "$e" = ".git" ] && continue
        i55_ents="${i55_ents} $e"
      done <<<"$i55_excl"
      # One scan for every entry; strip the root prefix from each line with parameter expansion.
      i55_raw="$(i55_reach_scan "$REPO_ROOT" "${i55_ents# }")"
      if [ -n "$i55_raw" ]; then
        while IFS= read -r i55_l; do
          i55_reach="${i55_reach}${i55_nl}${i55_l#"$REPO_ROOT"/}"
        done <<<"$i55_raw"
      fi
      [ -n "$i55_reach" ] && err "I55 fixture(s) reach a content-key-EXCLUDED path at the distribution root:${i55_reach}
The pre-push hook skips the entire fixture suite when the key is unchanged, and the key does not hash those paths -- so a fixture reading one is a fixture whose input can change without the suite ever re-running. Either stop reading it, or delete its line from suite-content-key.sh's EXCLUDE block and re-take the mutation measurement recorded in that script's header."
    fi

    # Arm 5 over the corpus. THE CONTROL COUNTS THROUGH THE SAME PASS: bare `core/` lines, an included
    # top dozens of declarations carry, read by the same line grammar that reports the absence.
    i55_bout="$(i55_bare_scan "$REPO_ROOT" "$i55_tops" core)"
    i55_bctl="${i55_bout##*CTL }"; i55_bnd="${i55_bctl#* }"; i55_bctl="${i55_bctl%% *}"
    case "$i55_bout" in *CTL\ *) ;; *) i55_bctl=0; i55_bnd=0 ;; esac
    if [ "${i55_bctl:-0}" -lt 10 ] || [ "${i55_bnd:-0}" -lt 10 ]; then
      err "I55 arm 5's control read ${i55_bctl:-0} bare core/ line(s) across ${i55_bnd:-0} inputs.decl file(s). It is about to report that no declaration names an excluded top without keying it; over a corpus this pass did not read, that zero is a broken scan and not a finding. Fails closed."
    else
      i55_bfind="${i55_bout%CTL *}"
      [ -n "$i55_bfind" ] && err "I55 fixture declaration(s) name a content-key-EXCLUDED path without keying it:${i55_nl}${i55_bfind%${i55_nl}}
A bare inputs.decl line under an excluded top has no key row in the hook and no hash in the outer key, so the file can change and no verdict that reads it re-runs. Key it with a leading \`+\` if the fixture reads its content; delete the line if nothing reads it; if the fixture only needs the file to EXIST, put \`# copy-only: <path>:<line> <text>\` directly above it, citing the -f, -e or -d test that needs it."
    fi

    # Arm 6: a fixture that keys tracked docs/**/*.sh by `+` line keys ALL of them and ONLY them. The decl
    # grammar expands only a `<dir>/*/<name>` glob, so a walk that reads every *.sh at any depth (I54, :6773, in
    # a full run of validator-fork-budget) is declared by name, and a NEW tracked docs .sh would get no key row
    # while the walk read it. Subject: each inputs.decl carrying a `+docs/...sh` line, derived, never counted. The
    # corpus is `git ls-files -- 'docs/*.sh'`, one call; a non-repo root (a copied world) is no subject, and a
    # repo that lists ZERO fails, so an empty listing cannot pass.
    #
    # The same single ls-files call also lists two directories whole, partitioned below by `case` in a builtin
    # loop (no extra exec). Five NAMED (fixture, prefix) pairs below declare a directory as one file line per
    # tracked file, because a bare directory line fails invalidation-guard.sh r1; a NEW tracked file there gets
    # no key row while the fixture's code reads the directory whole. fixture-git-env-seam reads reconcile/
    # through its cells.decl `drives setup-config-drift`. A fixture that copies a directory whole and is not
    # listed here is not bound.
    i55_pfx_rules='.claude/rules/'
    i55_pfx_rec='core/skills/ai-dlc-update/reconcile/'
    i55_pairs="validator-arm-selection|${i55_pfx_rules}
apply-drift-refile-b|${i55_pfx_rec}
apply-drift-refile-c|${i55_pfx_rec}
reconcile-pull-driver|${i55_pfx_rec}
reconcile-pull-driver-b|${i55_pfx_rec}
fixture-git-env-seam|${i55_pfx_rec}"
    i55_dsub="$(grep -l '^+docs/.*\.sh$' "$REPO_ROOT"/core/fixtures/*/inputs.decl 2>/dev/null)"
    i55_dtr=""; i55_ltr=""; i55_rtr=""
    i55_all="$(git -C "$REPO_ROOT" ls-files -- 'docs/*.sh' "${i55_pfx_rules}*" "${i55_pfx_rec}*" 2>/dev/null)"; i55_drc=$?
    if [ "$i55_drc" -eq 0 ]; then
      while IFS= read -r i55_dl; do
        case "$i55_dl" in
          "$i55_pfx_rules"*) i55_ltr="${i55_ltr}${i55_dl}${i55_nl}" ;;
          "$i55_pfx_rec"*) i55_rtr="${i55_rtr}${i55_dl}${i55_nl}" ;;
          docs/*.sh) i55_dtr="${i55_dtr}${i55_dl}${i55_nl}" ;;
        esac
      done <<<"$i55_all"
      i55_dtr="${i55_dtr%"$i55_nl"}"
      while IFS='|' read -r i55_pfx_fx i55_pfx; do
        [ -n "$i55_pfx_fx" ] || continue
        i55_pdecl="$REPO_ROOT/core/fixtures/${i55_pfx_fx}/inputs.decl"
        if [ ! -f "$i55_pdecl" ]; then
          err "I55 arm 6: the whole-directory pair (${i55_pfx_fx}, ${i55_pfx}) names a fixture with no core/fixtures/${i55_pfx_fx}/inputs.decl. REMEDY: delete that pair from the list in arm 6 of scripts/validate-enforcement-map.sh."
          continue
        fi
        case "$i55_pfx" in "$i55_pfx_rules") i55_ptr="${i55_ltr%"$i55_nl"}" ;; *) i55_ptr="${i55_rtr%"$i55_nl"}" ;; esac
        if [ -z "$i55_ptr" ]; then
          err "I55 arm 6: git ls-files -- '${i55_pfx}*' listed ZERO tracked files while the pair (${i55_pfx_fx}, ${i55_pfx}) binds its inputs.decl to that listing. Over an empty corpus both directions compare equal and read as agreement; the listing is broken or the directory is gone, in which case delete the pair from arm 6."
          continue
        fi
        i55_pd=""; i55_pwhole=""
        while IFS= read -r i55_dl || [ -n "$i55_dl" ]; do
          case "$i55_dl" in ''|'#'*) continue ;; '!'*|'+'*) i55_dl="${i55_dl#?}" ;; esac
          case "$i55_dl" in "$i55_pfx"|"${i55_pfx%/}") i55_pwhole=1 ;; "$i55_pfx"?*) i55_pd="${i55_pd}${i55_dl}${i55_nl}" ;; esac
        done < "$i55_pdecl"
        if [ -n "$i55_pwhole" ]; then
          err "I55 arm 6: core/fixtures/${i55_pfx_fx}/inputs.decl carries a whole-directory line for ${i55_pfx}, so the pair (${i55_pfx_fx}, ${i55_pfx}) is pointless. REMEDY: delete that pair from the list in arm 6 of scripts/validate-enforcement-map.sh."
        fi
        i55_dmiss=""; i55_dextra=""
        while IFS= read -r i55_dt; do
          case "${i55_nl}${i55_pd}" in *"${i55_nl}${i55_dt}${i55_nl}"*) ;; *) i55_dmiss="${i55_dmiss}${i55_nl}  ${i55_dt}" ;; esac
        done <<<"$i55_ptr"
        while IFS= read -r i55_dt; do
          [ -n "$i55_dt" ] || continue
          case "${i55_nl}${i55_ptr}${i55_nl}" in *"${i55_nl}${i55_dt}${i55_nl}"*) ;; *) i55_dextra="${i55_dextra}${i55_nl}  ${i55_dt}" ;; esac
        done <<<"$i55_pd"
        if [ -n "$i55_dmiss" ] || [ -n "$i55_dextra" ]; then
          err "I55 arm 6: core/fixtures/${i55_pfx_fx}/inputs.decl names files under ${i55_pfx} one per line, and the list differs from \`git ls-files -- '${i55_pfx}*'\`; the fixture's code reads that directory whole.${i55_dmiss:+${i55_nl}tracked but not named (the fixture reads it and no key row covers it):${i55_dmiss}}${i55_dextra:+${i55_nl}named but not tracked (the file is gone or was never tracked):${i55_dextra}}
REMEDY: add each missing path and delete each stale line in the same change that adds or removes the file, or delete the pair from arm 6 if the fixture no longer reads the directory whole."
        fi
      done <<<"$i55_pairs"
    fi
    if [ -n "$i55_dsub" ]; then
      if [ "$i55_drc" -eq 0 ] && [ -z "$i55_dtr" ]; then
        err "I55 arm 6: git ls-files -- 'docs/*.sh' listed ZERO tracked files while a fixture's inputs.decl names +docs/...sh lines. Over an empty corpus both directions compare equal and read as agreement; the listing is broken or every named file is gone, in which case delete the lines."
      elif [ "$i55_drc" -eq 0 ]; then
        while IFS= read -r i55_df; do
          [ -n "$i55_df" ] || continue
          i55_dd=""
          while IFS= read -r i55_dl || [ -n "$i55_dl" ]; do
            case "$i55_dl" in +docs/*.sh) i55_dd="${i55_dd}${i55_dl#+}${i55_nl}" ;; esac
          done < "$i55_df"
          i55_dmiss=""; i55_dextra=""
          while IFS= read -r i55_dt; do
            case "${i55_nl}${i55_dd}" in *"${i55_nl}${i55_dt}${i55_nl}"*) ;; *) i55_dmiss="${i55_dmiss}${i55_nl}  ${i55_dt}" ;; esac
          done <<<"$i55_dtr"
          while IFS= read -r i55_dt; do
            [ -n "$i55_dt" ] || continue
            case "${i55_nl}${i55_dtr}${i55_nl}" in *"${i55_nl}${i55_dt}${i55_nl}"*) ;; *) i55_dextra="${i55_dextra}${i55_nl}  ${i55_dt}" ;; esac
          done <<<"$i55_dd"
          if [ -n "$i55_dmiss" ] || [ -n "$i55_dextra" ]; then
            err "I55 arm 6: ${i55_df#"$REPO_ROOT"/} names tracked docs/**/*.sh by \`+\` line, and the list differs from \`git ls-files -- 'docs/*.sh'\`.${i55_dmiss:+${i55_nl}tracked but not named (a full-run I54 walk reads it and no key row covers it):${i55_dmiss}}${i55_dextra:+${i55_nl}named but not tracked (the file is gone or was never tracked):${i55_dextra}}
REMEDY: add each missing path as a \`+docs/<path>.sh\` line and delete each stale one, in the same change that adds or removes the file; the listing is \`git ls-files -- 'docs/*.sh'\`."
          fi
        done <<<"$i55_dsub"
      fi
    fi

    # Arm 4: EVERY cross-run record the hook keeps lives outside the working tree. A
    # record inside it would be hashed by the key it stores, so writing it would
    # invalidate that key and no push could ever hit -- the machinery would run forever
    # and never pay.
    #
    # THE SUBJECT SET IS DERIVED, and v0.229.0 is why. This arm read one hand-named
    # variable, `KEY_RECORD`, for as long as the hook kept one record. The LPT dispatch
    # order added a SECOND -- `DURATIONS_RECORD`, written once per run for the next run
    # to schedule on -- and a hand-named arm would have gone on reporting green about
    # the first while the second sat wherever it was put. The prohibition is the same
    # for both, so the grammar names the SHAPE and the arm inherits every record the
    # hook grows. A third one is covered the moment it is written.
    i55_recs="$(sed -n 's/^\([A-Z][A-Z0-9_]*_RECORD\)="\(.*\)"$/\1 \2/p' "$i55_hook")"
    if [ -z "$i55_recs" ]; then
      err "I55 found no <NAME>_RECORD= assignment in .githooks/pre-push. This arm exists to prove every cross-run record the hook keeps lives outside the tree its own content key hashes; over an empty subject set it proves nothing and prints exactly what a pass prints. Fails closed: either a record was renamed out of this grammar, or the machinery it guards is gone and this arm should be retired with it."
    else
      # A LITERAL `.git/` IS WRONG IN A LINKED WORKTREE, so a RESOLVED git dir is
      # admitted too -- and only when the hook itself resolves it. In a worktree `.git`
      # is a FILE, so every record spelled literally fails to open; each write is
      # error-suppressed, so the suite proceeds and the banner is unaffected while the
      # cross-run evidence is silently lost (`BL-277`). `--git-common-dir` answers
      # `.git` in a primary checkout and the shared admin directory from a worktree,
      # which is outside the hashed tree in BOTH shapes -- so it satisfies this arm's
      # actual subject rather than widening it.
      #
      # THE EXEMPTION IS BOUND TO THE ASSIGNMENT, NOT TO THE NAME. `$GITDIR/` is
      # accepted only where the same file assigns GITDIR from `rev-parse
      # --git-common-dir`; a hook that merely names a variable called GITDIR, or points
      # it at a path inside the tree, is convicted exactly as before. Without that
      # conjunct the arm would acquit any record whose prefix happened to be a variable.
      i55_gitdir_ok=0
      grep -qE '^GITDIR="\$\(git rev-parse --git-common-dir' "$i55_hook" && i55_gitdir_ok=1
      i55_badrec=""
      while IFS=' ' read -r i55_rn i55_rv; do
        [ -n "$i55_rn" ] || continue
        case "$i55_rv" in
          .git/*) : ;;
          '$GITDIR'/*) [ "$i55_gitdir_ok" -eq 1 ] || i55_badrec="${i55_badrec} ${i55_rn}='${i55_rv}' (no resolved GITDIR assignment in this file)" ;;
          *) i55_badrec="${i55_badrec} ${i55_rn}='${i55_rv}'" ;;
        esac
      done <<<"$i55_recs"
      [ -n "$i55_badrec" ] && err "I55 .githooks/pre-push keeps a cross-run record inside the working tree:${i55_badrec}. suite-content-key.sh hashes that tree, so a file the hook writes there is part of the key it is trying to match: the key moves on every run, every push misses, and the suite skip becomes machinery that can never fire. Put it under .git/, which the key's exclusion set already accounts for."
    fi
  fi
fi

# --- I56: the model pin is ONE rule across the dispatch guard and the gate -----
# `core/hooks/ai-dlc-dispatch-guard.sh` resolves a role's pin at PreToolUse and binds
# the teammate's model to it. `core/scripts/validate-spawn-ledger.sh` re-asks the same
# question at the gate for Check 22 -- is the model each recorded spawn actually ran on
# the one its role's config pins. The two must agree on what the pin IS (`pin_key`) and
# on when a value matches it (`matches_pin`), or a spawn the guard corrected clears the
# gate, or one it bound correctly fails it, and the operator believes whichever ran.
#
# Same shape as I25 and I40, and a COPY rather than a sourced helper for I25's reason:
# a guard that sources a helper stops binding models entirely when a partial install
# omits it -- fail-open, silently -- and a disabled dispatch guard is far worse than
# two bound copies of eleven lines.
#
# ARM 2 IS NOT DECORATION. Before v0.211.0 the guard carried TWO definitions of
# `matches_pin()`, verbatim apart from one word of comment, the first shadowed and
# dead. Nothing was looking, and a range-extraction like arm 1's silently concatenates
# both spans -- so a second definition does not fork the comparison, it breaks the
# check that would have caught a fork. Count first, then compare.
i56_guard="$REPO_ROOT/core/hooks/ai-dlc-dispatch-guard.sh"
i56_val="$REPO_ROOT/core/scripts/validate-spawn-ledger.sh"
if [ ! -f "$i56_guard" ] || [ ! -f "$i56_val" ]; then
  err "I56 cannot find core/hooks/ai-dlc-dispatch-guard.sh and/or core/scripts/validate-spawn-ledger.sh. It binds the dispatch-time model pin to the gate-time one; with either file gone it compares nothing and reports agreement it never computed."
else
  # THREE MORE SHARED PREDICATES (BL-842): `row_in_scope` (the citation deny keys on Check 22's own
  # scope test) and `cover_missing`, an AWK function both files carry inside an awk program at
  # column 0 (arm S4 and the cover deny). An awk function opens `function <name>(`, so the
  # definition pattern is chosen per name; the extraction runs from that line to the first `}` at
  # column 0, as for the shell functions.
  for i56_f in pin_key matches_pin row_in_scope cover_missing; do
    case "$i56_f" in
      cover_missing) i56_dp="^function ${i56_f}(" ; i56_ap="^function ${i56_f}\("; i56_lbl="function ${i56_f}(...)" ;;
      *)             i56_dp="^${i56_f}() {"       ; i56_ap="^${i56_f}\(\) \{"  ; i56_lbl="${i56_f}()" ;;
    esac
    i56_ng="$(grep -c "$i56_dp" "$i56_guard" || true)"
    i56_nv="$(grep -c "$i56_dp" "$i56_val" || true)"
    if [ "$i56_ng" != 1 ] || [ "$i56_nv" != 1 ]; then
      err "I56 expected exactly one ${i56_lbl} definition in each of ai-dlc-dispatch-guard.sh (found ${i56_ng}) and validate-spawn-ledger.sh (found ${i56_nv}). Zero means the binding below extracts nothing and passes vacuously; more than one means the later definition silently shadows the earlier, the byte-identity arm compares two spans against one, and a genuine fork could hide behind a duplicate. This is the exact state the guard shipped in until v0.211.0."
      continue
    fi
    i56_a="$(awk "/${i56_ap}/,/^\}/" "$i56_guard" 2>/dev/null)"
    i56_b="$(awk "/${i56_ap}/,/^\}/" "$i56_val" 2>/dev/null)"
    if [ -z "$i56_a" ] || [ -z "$i56_b" ]; then
      err "I56 located a ${i56_f}() definition line in both files but extracted an EMPTY body from at least one. The comparison below would pass on two empty strings, so it fails here instead."
    elif [ "$i56_a" != "$i56_b" ]; then
      err "the model pin has forked between ai-dlc-dispatch-guard.sh and validate-spawn-ledger.sh at ${i56_f}(). One decides at dispatch what a teammate runs on, the other decides at the gate whether that was right; a rule that differs between them means Check 22 clears a spawn the guard corrected, or fails one it bound correctly. Make ${i56_f}() byte-identical."
    fi
  done
fi

# --- I56b: the party seat acceptance is ONE predicate across the dispatch guard and the party join -----
# The guard's party-seat deny (`dg_mark_scan`'s awk) clears on a `mark_file` only when the join
# (`seat_row_scan`'s awk, join-remediator-shards.sh) would read that value as a seat of the same role and sprint.
# The two awk functions that decide it, `seat_tail` (quote strip, `party-mode/s<n>/<basename>` tail) and
# `seat_parse` (basename -> step, seat, ordinal), sit at column 0 inside an awk program in BOTH files, as I56's
# `cover_missing` does, and are bound byte-identical here (a copy, never a sourced helper, for I56's reason).
# Count first (exactly one definition per file), then compare, and fail on an empty extraction.
i56b_guard="$REPO_ROOT/core/hooks/ai-dlc-dispatch-guard.sh"
i56b_join="$REPO_ROOT/core/scripts/join-remediator-shards.sh"
if [ ! -f "$i56b_guard" ] || [ ! -f "$i56b_join" ]; then
  err "I56b cannot find core/hooks/ai-dlc-dispatch-guard.sh and/or core/scripts/join-remediator-shards.sh. It binds the guard's party-seat acceptance to the join's; with either file gone it compares nothing and reports agreement it never computed."
else
  for i56b_f in seat_tail seat_parse; do
    i56b_ng="$(grep -c "^function ${i56b_f}(" "$i56b_guard" || true)"
    i56b_nj="$(grep -c "^function ${i56b_f}(" "$i56b_join" || true)"
    if [ "$i56b_ng" != 1 ] || [ "$i56b_nj" != 1 ]; then
      err "I56b expected exactly one function ${i56b_f}(...) definition at column 0 in each of ai-dlc-dispatch-guard.sh (found ${i56b_ng}) and join-remediator-shards.sh (found ${i56b_nj}). Zero extracts nothing and passes vacuously; two let the later definition shadow the earlier."
      continue
    fi
    i56b_a="$(awk "/^function ${i56b_f}\(/,/^\}/" "$i56b_guard" 2>/dev/null)"
    i56b_b="$(awk "/^function ${i56b_f}\(/,/^\}/" "$i56b_join" 2>/dev/null)"
    if [ -z "$i56b_a" ] || [ -z "$i56b_b" ]; then
      err "I56b located a ${i56b_f}() definition line in both files but extracted an EMPTY body from at least one; the comparison would pass on two empty strings."
    elif [ "$i56b_a" != "$i56b_b" ]; then
      err "the party seat acceptance has forked between ai-dlc-dispatch-guard.sh and join-remediator-shards.sh at ${i56b_f}(). The guard clears its deny on what the join would accept; a rule that differs lets the guard launch a seat the join refuses after the repair runs. Make ${i56b_f}() byte-identical."
    fi
  done
fi

# --- I57: a check that tells the lead an exit code decides it names its enforcer ---
# The row-10b class, generalised. Three releases (v0.209.0 Check 16, v0.210.0 Check 18,
# v0.211.0 Check 22) each found the same defect one instance at a time: a check whose own
# body publishes a MECHANICAL predicate -- run this validator, exit 0 required -- while its
# enforcement-map row says nothing enforces it. The map is the one artifact that answers
# "what actually enforces this check", so an unbound predicate is a check the efficacy audit
# reads as adjudicated prose and the operator reads as a paragraph to re-perform at every
# gate. This ends the class instead of the next instance.
#
# The SUBJECT is not "a check that mentions a validator". Naming a validator is not being
# enforced by it, and the map has three legitimate ways to name one that is not the
# predicate: `reads:` (a delegation the bound script makes internally), a producer the check
# describes, and the remedy a check offers on FAIL. Measured over gate-validation.md at
# v0.211.0, 35 citations sit inside check bodies and only 12 are predicates.
#
# THE DISCRIMINATOR IS THE FORM OF THE SENTENCE, NOT THE CITATION. A predicate asserts that
# an exit code binds the gate -- "exit 0 required", "this check FAILS", "Check 15 FAILS" --
# where a delegation publishes a code LEGEND ("exit 0 = dropped, exit 1 = consumer-owned")
# and a remedy sits under an On-FAIL heading. Both non-predicate forms cite a validator in
# an imperative sentence, so an imperative-verb scan does not separate them; the exit-code
# POSTURE does. Measured false-positive set: EMPTY. 12 selected, 10 already bound, 2 real
# (both stamp-story-provenance.sh --check at Check 17, bound in the same release).
#
# THE POSTURE REGEX WAS CASE-SENSITIVE ON ONE ALTERNATIVE AND NOT THE OTHER (v0.357.0). The
# `FAILS` alternative had always been written `[Cc]heck`; the exit-code alternative was a bare
# `exits?`, so a check body ending its sentence at the clause boundary -- `. Exit 0 required.`
# rather than `; exit 0 required.` -- was INVISIBLE to arm 1. That is an author stepping
# outside a grammar without meaning to, in a file whose sentences are wrapped and re-flowed
# constantly, and it is not detectable by reading the invariant: both spellings look correct.
#
#   MEASURED on gate-validation.md:  lowercase `exit N required`   12   (selected)
#                                    capitalised `Exit N required`  2   (INVISIBLE)
#
# The two were Check 26 -- the fail-closed check through which the lead adopts EVERY
# adjudication:llm verdict -- and Check 30. LATENT, NOT LIVE, and the difference matters for
# how this is written up: both rows were bound anyway (26 -> validate-gate-adjudication.sh,
# 30 -> validate-spec-join.sh, both confirmed by reading the map rows), so no wrong PASS was
# ever emitted. What the hole cost was the ability to NOTICE if either row were removed.
#
# FALSE-POSITIVE MEASUREMENT OF THE WIDENING, which is the part that is not optional, since
# widening a selector adds rows to the subject set and every added row must genuinely bind:
# the LIVE i57_awk was extracted from this file and run against gate-validation.md with both
# regexes. Before 15 pairs, after 17, newly selected EXACTLY `26 validate-gate-adjudication.sh`
# and `30 validate-spec-join.sh`, nothing lost (the widening is strictly additive), and the
# full validator run with the widened grammar emits ZERO I57 findings. No row was bound to
# make the lint quiet and the grammar was not narrowed back.
#
# TWO RESOLUTIONS THE NAIVE JOIN GETS WRONG, and each produced phantom findings before it
# was added. (i) `verdict.sh` is a DISPATCHER -- `verdict.sh <validator> [args]` -- so the
# citation's basename is the wrapper and the enforcer is its first argument; without this,
# Checks 2 and 26 report unbound while their rows bind the dispatched validator correctly.
# (ii) A `non_catalog_units:` row can bind a validator and name the check as a `call_sites:`
# site, which is how the artifact-budget unit binds Checks 14 and 15; the binding is real and
# reviewable, just not on the check's own row. Five of the eight pairs a basename-only join
# reports are these two shapes, not defects.
i57_awk='
function base(p) { sub(/^.*\//, "", p); return p }
{ line[NR] = $0 }
END {
  cur = ""
  for (i = 1; i <= NR; i++) {
    if (line[i] ~ /^<!-- CHECK_LOADED: [^ ]+ -->/) {
      id = line[i]; sub(/^<!-- CHECK_LOADED: /, "", id); sub(/ -->.*$/, "", id)
      if (id != "<id>") cur = id
      owner[i] = ""
      continue
    }
    owner[i] = cur
  }
  for (i = 1; i <= NR; i++) {
    if (owner[i] == "") continue
    n = 0
    t = line[i]
    while (match(t, /scripts\/ai-dlc\/verdict\.sh[ \t]+[A-Za-z0-9._-]+/)) {
      m = substr(t, RSTART, RLENGTH); sub(/^scripts\/ai-dlc\/verdict\.sh[ \t]+/, "", m)
      if (m !~ /\.sh$/) m = m ".sh"
      names[++n] = m
      t = substr(t, RSTART + RLENGTH)
    }
    t = line[i]
    while (match(t, /scripts\/ai-dlc\/[A-Za-z0-9._-]+\.sh/)) {
      m = base(substr(t, RSTART, RLENGTH))
      if (m != "verdict.sh") names[++n] = m
      t = substr(t, RSTART + RLENGTH)
    }
    if (n == 0) continue
    a = i; b = i
    while (a > 1) {
      if (line[a-1] ~ /^[ \t]*$/) {
        if (a-2 >= 1 && (line[a-2] ~ /^    / || line[a] ~ /^    /)) { a--; continue }
        break
      }
      a--
    }
    while (b < NR) {
      if (line[b+1] ~ /^[ \t]*$/) {
        if (b+2 <= NR && (line[b+2] ~ /^    / || line[b] ~ /^    /)) { b++; continue }
        break
      }
      b++
    }
    posture = 0
    for (j = a; j <= b; j++)
      if (line[j] ~ /[Ee]xits?[ ]+[0-9][ ]+required/ || line[j] ~ /[Cc]heck([ ]+[0-9A-Za-z]+)?[ ]+FAILS/)
        posture = 1
    if (posture) for (k = 1; k <= n; k++) print owner[i] "\t" names[k]
    for (k = 1; k <= n; k++) delete names[k]
  }
}'

# The binding side: OWN rows come from the check itself, SITE rows from a
# non_catalog_units enforcer whose call_sites names a gate-validation.md check.
i57_map_awk='
function base(p) { sub(/^.*\//, "", p); return p }
function flush(  ne, ns, ii, jj, ea, sa, cid, s) {
  if (id == "") return
  ne = split(enf, ea, "\n")
  if (blk == "c") {
    for (ii = 1; ii <= ne; ii++) if (ea[ii] != "") print "OWN\t" id "\t" base(ea[ii])
  } else {
    ns = split(sites, sa, "\n")
    for (ii = 1; ii <= ne; ii++) {
      if (ea[ii] == "") continue
      for (jj = 1; jj <= ns; jj++) {
        s = sa[jj]
        if (s !~ /gate-validation\.md/) continue
        cid = s
        sub(/^.*gate-validation\.md[ \t]+/, "", cid)
        sub(/^[Cc]heck[ \t]+/, "", cid)
        sub(/[^0-9A-Za-z-].*$/, "", cid)
        if (cid != "") print "SITE\t" cid "\t" base(ea[ii])
      }
    }
  }
  enf = ""; sites = ""
}
/^checks:/            { flush(); blk = "c"; id = ""; fld = ""; next }
/^non_catalog_units:/ { flush(); blk = "n"; id = ""; fld = ""; next }
blk == "" { next }
/^  - id:/ {
  flush()
  id = $0; sub(/^  - id:[ \t]*/, "", id); gsub(/"/, "", id); sub(/[ \t]*#.*$/, "", id)
  fld = ""
  next
}
/^    [a-z_]+:/ {
  fld = $0; sub(/:.*$/, "", fld); gsub(/[ \t]/, "", fld)
  v = $0; sub(/^    [a-z_]+:[ \t]*/, "", v); sub(/[ \t]+#.*$/, "", v); gsub(/"/, "", v)
  if (fld == "enforcer" && v != "" && v !~ /^\[/) enf = enf v "\n"
  next
}
/^      - site:/ {
  if (fld == "call_sites") { v = $0; sub(/^      - site:[ \t]*/, "", v); sites = sites v "\n" }
  next
}
/^      - / {
  if (fld == "enforcer") { v = $0; sub(/^      - /, "", v); sub(/[ \t]+#.*$/, "", v); gsub(/"/, "", v); enf = enf v "\n" }
  next
}
END { flush() }'

i57_sel="$(awk "$i57_awk" "$GV" | sort -u)"
i57_bind="$(awk "$i57_map_awk" "$MAP" | sort -u)"
i57_nsel="$(printf '%s\n' "$i57_sel" | grep -c . )"
i57_nbind="$(printf '%s\n' "$i57_bind" | grep -c . )"

if [ "$i57_nsel" -eq 0 ] || [ "$i57_nbind" -eq 0 ]; then
  err "I57 derived an EMPTY set: ${i57_nsel} exit-code-posture citation(s) in ${GV##*/}, ${i57_nbind} enforcer binding(s) in ${MAP##*/}. It reports an ABSENCE -- that no check states a mechanical predicate its row leaves unbound -- and over an empty corpus that absence is a broken extractor, not a finding. Fails closed."
else
  i57_unbound=""
  i57_ctl=0
  while IFS="$(printf '\t')" read -r i57_cid i57_scr; do
    [ -z "$i57_cid" ] && continue
    if grep -qxF "OWN	${i57_cid}	${i57_scr}" <<<"$i57_bind" \
    || grep -qxF "SITE	${i57_cid}	${i57_scr}" <<<"$i57_bind"; then
      i57_ctl=$((i57_ctl + 1))
    else
      case "
$i57_unbound" in
        *"
  Check ${i57_cid}: ${i57_scr}"*) : ;;
        *) i57_unbound="${i57_unbound}
  Check ${i57_cid}: ${i57_scr}" ;;
      esac
    fi
  done <<EOF
$i57_sel
EOF
  if [ "$i57_ctl" -eq 0 ]; then
    err "I57's control is empty: of ${i57_nsel} exit-code-posture citation(s), NOT ONE resolved to a binding in the enforcement map. A correct tree has many; zero means the binding extractor stopped reading the map, and every check is about to be reported as unbound. Fails closed rather than printing a wall of findings it did not compute."
  elif [ -n "$i57_unbound" ]; then
    err "check(s) whose own body makes a validator's exit code decide the gate, while the enforcement map binds nothing to them:${i57_unbound}
The map is the one artifact that answers 'what actually enforces this check'. A row reading \`enforcer: []\` under a body that says 'exit 0 required' tells the efficacy audit the check is adjudicated prose and tells the operator to re-perform a mechanical comparison by reading a paragraph at every gate -- which is exactly the state Checks 16, 18 and 22 shipped in until v0.209.0-v0.211.0. Bind it on the check's row, or on a non_catalog_units row whose call_sites names this check. If the citation is NOT the predicate -- a producer, or the remedy offered on FAIL -- then the check's own wording is wrong, because it currently states an exit code that binds the gate."
  fi
fi

# --- I91: harness-origin prefixes are ONE declaration, never a second copy ------
# WHY. The harness raises UserPromptSubmit identically when a backgrounded task completes as
# when a human types, so three readers in three languages must tell those apart: the capture
# hook (bash), Check 33's enforcer (Python), and validate-steering-budget.sh's
# genuineOperatorText (JS). ai-dlc-pause.sh's own header foresaw this and left an instruction
# rather than a list -- "if a broader predicate is ever needed, single-source it, do not copy
# it" -- because a hand-maintained enumeration of harness spellings in a second language is
# two lists that drift. v0.265.0 needed the broader predicate. This is what keeps it one.
#
# BOTH SIDES DERIVED. The declaration's prefixes are read from the schema, and the JS
# predicate's are extracted from its own alternation. Neither is written here, so this
# invariant cannot pass by agreeing with a copy of itself.
i91_schema="core/schemas/harness-origin.json"
if [ ! -f "$i91_schema" ]; then
  err "I91: $i91_schema is missing. It is the single declaration of harness-raised prompt prefixes, and without it the capture hook records background events as operator requests and Check 33 compares the sprint plan against one — measured on the reference consumer as a NOT-APPLICABLE pass where the operator's real ask exits 1."
else
  # BOTH SIDES SORTED BY THE SAME COLLATION. Python's sorted() is byte order and the shell's
  # `sort` is locale-aware; `[` lands on opposite sides of the alphabetics between them, and
  # comm then reports a prefix present in both as missing from each. That is a drift report
  # produced by the comparison rather than by the code, and it cost a debugging pass here.
  i91_declared="$(python3 -c 'import json,sys; print("\n".join(json.load(open(sys.argv[1]))["prefixes"]))' "$i91_schema" 2>/dev/null | LC_ALL=C sort)"
  # The JS side: the alternation inside genuineOperatorText's prefix test.
  # The JS literal escapes `[` for the regex engine; the declaration carries the plain
  # character. Unescape before comparing, or the two sides differ on a backslash and the
  # invariant reports drift that is only a quoting convention.
  i91_js="$(sed -n 's/.*if (\/^(\(<task-notification[^)]*\))\/\.test(txt)) return "";.*/\1/p' \
              core/scripts/validate-steering-budget.sh | head -1 | tr '|' '\n' \
            | sed -e 's/\\//g' | sed '/^$/d' | LC_ALL=C sort)"
  if [ -z "$i91_declared" ] || [ -z "$i91_js" ]; then
    err "I91 could not parse one side: declared=$(printf '%s' "$i91_declared" | grep -c .) js=$(printf '%s' "$i91_js" | grep -c .). An empty set compares equal to nothing, so this fails closed rather than reporting an agreement it never computed."
  else
    i91_only_js="$(LC_ALL=C comm -13 <(printf '%s\n' "$i91_declared") <(printf '%s\n' "$i91_js") | tr '\n' ' ' | sed 's/ *$//')"
    i91_only_decl="$(LC_ALL=C comm -23 <(printf '%s\n' "$i91_declared") <(printf '%s\n' "$i91_js") | tr '\n' ' ' | sed 's/ *$//')"
    [ -n "$i91_only_js" ] && err "I91: genuineOperatorText rejects prefix(es) the declaration does not carry:${i91_only_js:+ $i91_only_js}. The two readings have drifted, which means a prompt one component treats as harness noise the other records as the sprint's ask. Add it to $i91_schema."
    [ -n "$i91_only_decl" ] && err "I91: $i91_schema declares prefix(es) genuineOperatorText does not reject:${i91_only_decl:+ $i91_only_decl}. The capture would drop a prompt the steering budget still counts as a genuine operator turn."
  fi
  # No shipped file may restate a declared prefix outside the declaration and the one
  # predicate bound to it. A copy is how this becomes two lists again, and a comment naming
  # one is exactly how the last copy got in.
  # The exempt set is DECLARED, not written here -- see copy_scan_exempt's own description
  # for the measured false-positive set that produced it.
  i91_exempt="$(python3 -c 'import json,sys; print("\n".join(json.load(open(sys.argv[1])).get("copy_scan_exempt") or []))' "$i91_schema" 2>/dev/null)"
  # ONE `grep -rloF` pass would lose attribution, so this is `grep -roF` (path:literal per hit) over
  # core/ and scripts/ for every non-exempt declared prefix PLUS the two handback literals declared
  # under `handback`. It replaces a per-prefix loop that cost about six forks per prefix. This arm
  # binds LITERALS only; it does not bind the hand-back grammar. Exempt prefixes are matched by shell
  # `case` (no fork). The four file exclusions are unchanged, folded into one grep -vE.
  i91_hb="$(python3 -c 'import json,sys; h=json.load(open(sys.argv[1])).get("handback") or {}; print(h.get("frame","")); print(h.get("agent_message_from",""))' "$i91_schema" 2>/dev/null)"
  { IFS= read -r i91_hb_frame; IFS= read -r i91_hb_from; } <<<"$i91_hb"
  i91_pats="$i91_declared"
  # i91_scan <root>: the copy scan, called with "" for the live tree.
  i91_scan() {
    local root="$1" pfx
    set --
    while IFS= read -r pfx; do
      [ -n "$pfx" ] || continue
      case "
$i91_exempt
" in *"
$pfx
"*) continue ;; esac
      set -- "$@" -e "$pfx"
    done <<EOF2
$i91_pats
$i91_hb_frame
$i91_hb_from
EOF2
    grep -roF "$@" "${root}core/" "${root}scripts/" 2>/dev/null \
      | grep -vE "^${root}(core/schemas/harness-origin\.json|core/scripts/validate-steering-budget\.sh|scripts/validate-enforcement-map\.sh|core/fixtures/)" \
      | LC_ALL=C sort -u
  }
  if [ -z "$i91_hb_frame" ] || [ -z "$i91_hb_from" ] || [ "$i91_hb_frame" = "$i91_hb_from" ]; then
    err "I91: $i91_schema carries no usable handback.frame / handback.agent_message_from. The copy-scan would silently drop the two hand-back literals, so this fails closed rather than scanning fewer patterns than declared."
  else
      i91_copies="$(i91_scan "" | sed -e 's/^/  /')"
      [ -n "$i91_copies" ] && err "I91: shipped file(s) restate a harness-origin literal outside the declaration (path:literal):
$i91_copies
Resolve it from core/schemas/harness-origin.json instead. A second copy in a second language is the drift v0.265.0 exists to end, and the file that carried the last one warned about it in prose that nothing enforced."
  fi
fi

# --- I94: the pause branch text and the handoff-intent PATTERNS are ONE declaration ---
# WHY. Two hooks now hand the lead the same three-way branch when the pipeline pauses --
# ai-dlc-pause.sh on a typed message, ai-dlc-answer-capture.sh on an AskUserQuestion answer
# carrying handoff intent -- and those two plus ai-dlc-continue.sh's Check 0 share the two
# regular expressions that decide what "handoff intent" means. Every one of those was a
# string literal in a hook before the answer channel was routed. A second copy of the branch
# is a lead given different instructions depending on which channel the operator used, and a
# second copy of a pattern is a request one component routes and another ignores.
# ai-dlc-pause.sh's own header had already ruled on this for its harness-prefix list, and
# I91 is the same invariant one subject over.
#
# NOT A VOCABULARY, AND THE HEADER SAYS PATTERNS FOR THAT REASON. What is bound here is two
# EREs and three prose strings; there is no enumerable member set, so there is nothing for
# render-vocabulary-index.sh to render and no `# vocabulary:` marker to write. Its guard
# reads arm headers for the word and demanded one when this header carried it -- correctly,
# since a header claiming a set with no marker is how the index goes blind.
#
# THREE ARMS, AND THE THIRD IS THE ONE THAT COULD NOT BE SKIPPED. (a) the declaration is
# present and every field carries a value -- an empty field would let both readers emit
# nothing and agree perfectly. (b) no shipped file restates a declared value. (c) every
# reader actually READS it: a copy scan alone passes against a hook that resolves nothing
# and emits nothing, which is exactly the shape a broken install has, so the bind is keyed
# on the line that FEEDS the schema path to jq, not on a file that mentions the filename.
#
# ONE `python3`, NOT ELEVEN. The first draft resolved each field with its own interpreter
# start, twice over -- once per arm -- and validator-fork-budget caught it at 7020 against a
# 7000 ceiling. That budget is not cosmetic: the suite runs this validator well over a
# hundred times per push, so an arm's fork count is a change to the suite's wall clock. The
# whole declaration is dumped once, as `name<TAB>value` lines, and both arms read the dump.
i94_schema="core/schemas/pause-routing.json"
if [ ! -f "$i94_schema" ]; then
  err "I94: $i94_schema is missing. It is the single declaration of the pause branch text and the handoff-intent patterns; without it ai-dlc-pause.sh emits no branch at all, ai-dlc-continue.sh's Check 0 skips entirely, and a handoff arriving as an AskUserQuestion answer goes unrouted — which is the defect the declaration was created to close."
else
  # Tab-delimited is safe here and asserted to be: every declared value is a single-line JSON
  # string with no tab in it, and the dump refuses to emit a field that has one rather than
  # producing a row that would silently truncate at the split below.
  i94_dump="$(python3 - "$i94_schema" <<'PY' 2>/dev/null
import json, sys
want = ["pause_branch_text", "prompt_pause_preamble", "answer_pause_preamble",
        "handoff_intent_pattern", "handoff_mention_exclusion_pattern"]
d = json.load(open(sys.argv[1]))
for k in want:
    v = d.get(k) or ""
    if "\t" in v or "\n" in v:
        v = ""          # unsplittable -> reported as EMPTY, never as a truncated value
    print("%s\t%s" % (k, v))
PY
)"
  i94_empty=""
  i94_copies=""
  if [ -z "$i94_dump" ]; then
    err "I94 could not read $i94_schema at all — it is present but did not parse, so neither the empty-field arm nor the copy scan below ran. A silent parse failure would leave both reporting clean."
  else
    # (b) THE COPY SCAN, folded into the same pass as (a). Fixtures are IN scope, unlike
    # I91's: nothing here is an ordinary transcript token that unrelated code legitimately
    # handles, and a fixture that hard-coded the branch text would keep passing across a
    # change to the declaration. FALSE-POSITIVE SET MEASURED AT ZERO over core/ and scripts/
    # with all five values, which is the whole corpus these ship into; the narrowing that got
    # it there was writing every reader to resolve the value through jq rather than to
    # compare against a literal.
    while IFS="$(printf '\t')" read -r _f _v; do
      [ -n "$_f" ] || continue
      if [ -z "$_v" ]; then i94_empty="$i94_empty $_f"; continue; fi
      # ONE FORK PER FIELD. The obvious `grep -rlF | grep -v | tr` is three processes, and
      # this loop runs once per declared field -- 15 forks for a filter and a join the shell
      # does for free. The declaration's own path is excluded here rather than by a second
      # grep, and the list is joined by accumulation rather than by `tr`.
      _out="$(grep -rlF -- "$_v" core/ scripts/ 2>/dev/null)"
      _hits=""
      while IFS= read -r _p; do
        [ -n "$_p" ] || continue
        [ "$_p" = "$i94_schema" ] && continue
        _hits="$_hits $_p"
      done <<EOF
$_out
EOF
      [ -n "${_hits// /}" ] && i94_copies="$i94_copies
  $_f ->$_hits"
    done <<EOF
$i94_dump
EOF
  fi
  [ -n "${i94_empty// /}" ] && err "I94: $i94_schema declares empty, missing, or unsplittable field(s):${i94_empty}. Both readers concatenate these, so an empty one produces a shorter instruction in every channel at once and the copies still agree — the join passes while the lead is told nothing."
  [ -n "${i94_copies// /}" ] && err "I94: shipped file(s) restate a pause-routing value outside the declaration:$i94_copies
Resolve it from $i94_schema instead. A second copy of the branch text hands the lead one instruction on one channel and a stale one on the other, and nothing compares them."

  # (c) THE READER BIND, keyed on the line that passes the resolved path to jq. A hook that
  # merely names the file in a comment satisfies a whole-file grep and reads nothing.
  #
  # THE SHARED PREDICATE IS A READER TOO, AND IT WAS NOT IN THIS LIST. ai-dlc-handoff-pending.sh
  # reads both patterns through its own `$_schema` argument (it is sourced, not invoked, so it
  # never sees PAUSE_ROUTING_SCHEMA), and it is the reader that decides key 3 -- the channel
  # the incident behind BL-164 arrived on. The list named the three hooks that emit or consume
  # the BRANCH TEXT and omitted the one that consumes the PATTERNS. Each entry therefore carries
  # the variable its jq line feeds, and the grep is keyed on that pair.
  for _rv in core/hooks/ai-dlc-pause.sh:PAUSE_ROUTING_SCHEMA \
             core/hooks/ai-dlc-answer-capture.sh:PAUSE_ROUTING_SCHEMA \
             core/hooks/ai-dlc-continue.sh:PAUSE_ROUTING_SCHEMA \
             core/hooks/ai-dlc-handoff-pending.sh:_schema; do
    _r="${_rv%%:*}"; _v="${_rv#*:}"
    if [ ! -f "$_r" ]; then
      err "I94(c): $_r is missing, so this invariant cannot establish that the declaration has the readers it claims."
    elif ! grep -q "jq -rj .*\"\\\$${_v}\"" "$_r"; then
      err "I94(c): $_r does not READ $i94_schema — no line feeds \$${_v} to jq. Either it went back to a literal, in which case arm (b) above is scanning for a value this file no longer carries verbatim, or it stopped reading the declaration at all. Both are silent."
    fi
  done
fi

# --- I95: every pipeline state path is CLASSIFIED transient or durable, in one place ---
# WHY. The distribution shipped no .gitignore rule at all -- install.sh carried zero
# references to one -- so every consumer discovered the transient half of _bmad-output/ by
# finding churn in its own git history and hand-adding entries. The reference consumer had
# added four that way over roughly four hundred releases, and meanwhile three others had
# quietly become TRACKED: .wait-beats/ at 134 files, .driver/ at 3, .context-sensor-state at
# 1. Nothing joined that hand-written list to the hooks creating the paths, so it could only
# ever lag, and nothing reported the lag.
#
# THE SUBJECT IS THE PARTITION, NOT THE IGNORE LIST, and that is the whole reason this arm
# earns its cost. Binding only the transient half would leave a new state path invisible until
# someone noticed it in a diff -- the same failure one level up. Every top-level name the
# machinery constructs must be classified one way or the other, so an unclassified path fails
# the push the moment it is written. What renders into .gitignore is then a projection of a
# complete declaration rather than a list somebody maintains.
#
# THE GRAMMAR IS SHARED WITH THE DECLARATION AND IS DELIBERATELY COMMENT-BLIND. core carries
# worked path EXAMPLES in prose -- _bmad-output/x.md, s177/foo.md, party-mode/s<N>/ -- and an
# arm that counted those would demand a declaration for names no program ever creates. The
# false-positive set was measured over the live tree at ZERO with comments excluded and at
# five with them included, and the five were all documentation examples. That exclusion is
# also why arm (a) checks a declared producer with the SAME grammar rather than a whole-file
# grep: a producer that only NAMES its path in a header comment constructs nothing, and a
# substring search cannot tell those apart.
#
# ONE `python3`. An arm's fork count is a change to
# the suite's wall clock -- validator-fork-budget exists to say so, and I94's first draft
# breached it by resolving fields one interpreter start at a time.
i95_schema="core/schemas/pipeline-state-paths.json"
if [ ! -f "$i95_schema" ]; then
  err "I95: $i95_schema is missing. It is the single classification of every path the shipped machinery writes under the pipeline root, and install.sh renders the consumer's .gitignore from it — without the file the installer writes NO ignore rules and reports that it skipped them, which is how 134 transient files became tracked in the reference consumer in the first place."
else
  i95_out="$(python3 - live "$REPO_ROOT" "$REPO_ROOT/$i95_schema" <<'PY' 2>&1
import io, json, os, re, sys

NAME = r'[A-Za-z0-9_.-]+'
PAT = re.compile(r'(?:\$\{(?:STATE_DIR|LOG_DIR)\}|_bmad-output)/(' + NAME + r')')
DIRS = ['core/hooks', 'core/scripts', 'core/session-driver', 'core/git-hooks']


def population(root):
    """name -> first constructing file:line, over non-comment lines only."""
    found = {}
    for d in DIRS:
        ad = os.path.join(root, d)
        if not os.path.isdir(ad):
            continue
        for dirpath, _dirs, filenames in os.walk(ad):
            _dirs[:] = [d for d in _dirs if d != '__pycache__']
            for fn in sorted(filenames):
                fp = os.path.join(dirpath, fn)
                try:
                    raw = io.open(fp, encoding='utf-8', errors='replace').read()
                except Exception:
                    continue
                for i, line in enumerate(raw.splitlines(), 1):
                    if line.lstrip().startswith('#'):
                        continue
                    for m in PAT.finditer(line):
                        nm = m.group(1).rstrip('.')
                        if nm and nm != '_bmad-output':
                            found.setdefault(nm, '%s:%d' % (os.path.relpath(fp, root), i))
    return found


def constructs_ledger(path, lname):
    """(e): the producer builds `<dir>/<lname>` on a non-comment line."""
    pat = re.compile(r'/' + re.escape(lname) + r'(?![A-Za-z0-9_.-])')
    try:
        raw = io.open(path, encoding='utf-8', errors='replace').read()
    except Exception:
        return False
    return any(pat.search(l) for l in raw.splitlines() if not l.lstrip().startswith('#'))


def ledger_findings(tag, root, entries):
    """(e) NESTED LEDGERS. A ledger below a declared DIRECTORY is not a top-level name, so the
    population grammar above cannot reach it and must not be widened to. It is declared on the
    entry of its parent directory instead, and bound here to the line that builds it. No
    apostrophe may appear in this heredoc: bash 3.2 scans it inside the command substitution."""
    n = 0
    for e in entries:
        led = e.get('ledgers')
        if led is None:
            continue
        pn = (e.get('name') or '').strip()
        if not isinstance(led, list) or not led:
            print('%s\tLEDGER\t%s\tledgers is not a non-empty list' % (tag, pn))
            continue
        if e.get('transient') is not False:
            print('%s\tLEDGER\t%s\tledgers declared on a non-durable entry' % (tag, pn))
        for l in led:
            ln = (l.get('name') or '').strip() if isinstance(l, dict) else ''
            lp = (l.get('producer') or '').strip() if isinstance(l, dict) else ''
            if not ln or not lp or '/' in ln:
                print('%s\tLEDGER\t%s\ta ledger needs a slash-free name and a producer' % (tag, pn))
                continue
            n += 1
            pp = os.path.join(root, lp)
            if not os.path.isfile(pp):
                print('%s\tLEDGER\t%s/%s\t%s does not exist' % (tag, pn, ln, lp))
            elif not constructs_ledger(pp, ln):
                print('%s\tLEDGER\t%s/%s\t%s does not construct it on a non-comment line'
                      % (tag, pn, ln, lp))
    print('%s\tLEDGERS\t%d\t-' % (tag, n))


def ignore_scope(decl):
    """(f) SCOPE OF EVERY IGNORE PATTERN, BL-685. A transient entry of paths must render under
    root, and the ONLY declared way to put an out-of-root rule into the block is the out_of_root
    field. So an in-root ignore that escapes root is refused, and an out_of_root pattern that is
    really under root is refused too (it belongs in paths, where the set-compare can see it).
    Returns (name, message) pairs."""
    root = decl.get('root') or ''
    out = []
    for e in (decl.get('paths') or []):
        if not isinstance(e, dict) or e.get('transient') is not True:
            continue
        ig = (e.get('ignore') or '').strip()
        if ig and not ig.startswith(root + '/'):
            out.append(((e.get('name') or '<unnamed>').strip(),
                        'ignore pattern %s is not under the declared root; an out-of-root '
                        'pattern is declared in out_of_root' % ig))
    oor = decl.get('out_of_root')
    if oor is None:
        return out
    if not isinstance(oor, list) or not oor:
        out.append(('out_of_root', 'is not a non-empty list'))
        return out
    for o in oor:
        p = (o.get('pattern') or '').strip() if isinstance(o, dict) else ''
        r = (o.get('reason') or '').strip() if isinstance(o, dict) else ''
        if not p or not r:
            out.append(('out_of_root', 'an entry needs a pattern and a reason'))
        elif p == root or p.startswith(root + '/') or p.startswith('/' + root + '/'):
            out.append(('out_of_root', 'pattern %s is under the declared root; declare it in '
                        'paths, where the set-compare can see it' % p))
    return out


def constructs(path, name):
    try:
        raw = io.open(path, encoding='utf-8', errors='replace').read()
    except Exception:
        return False
    for line in raw.splitlines():
        if line.lstrip().startswith('#'):
            continue
        for m in PAT.finditer(line):
            if m.group(1).rstrip('.') == name:
                return True
    return False


args = sys.argv[1:]
for i in range(0, len(args), 3):
    tag, root, schema_p = args[i], args[i + 1], args[i + 2]
    derived = population(root)
    if not derived:
        print('%s\tDISARMED\t-\tthe grammar matched nothing under %s' % (tag, ', '.join(DIRS)))
        continue
    try:
        decl = json.load(io.open(schema_p, encoding='utf-8'))
    except Exception as exc:
        print('%s\tUNPARSED\t%s\t%s' % (tag, schema_p, exc))
        continue

    declared = {}
    for e in (decl.get('paths') or []):
        nm = (e.get('name') or '').strip()
        if not nm:
            print('%s\tFIELD\t<unnamed>\tan entry declares no name' % tag)
            continue
        if nm in declared:
            print('%s\tFIELD\t%s\tdeclared twice' % (tag, nm))
        declared[nm] = e
        for req in ('producer', 'reason'):
            if not (e.get(req) or '').strip():
                print('%s\tFIELD\t%s\tempty %s' % (tag, nm, req))
        if not isinstance(e.get('transient'), bool):
            print('%s\tFIELD\t%s\ttransient is not a boolean' % (tag, nm))
            continue
        ig = (e.get('ignore') or '').strip()
        if e['transient']:
            if not ig:
                print('%s\tFIELD\t%s\ttransient but declares no ignore pattern' % (tag, nm))
        elif ig:
            print('%s\tFIELD\t%s\tdurable but declares an ignore pattern (%s)' % (tag, nm, ig))
        prod = (e.get('producer') or '').strip()
        if prod:
            pp = os.path.join(root, prod)
            if not os.path.isfile(pp):
                print('%s\tPRODUCER\t%s\t%s does not exist' % (tag, nm, prod))
            elif not constructs(pp, nm):
                print('%s\tPRODUCER\t%s\t%s does not construct it on a non-comment line'
                      % (tag, nm, prod))

    for nm, msg in ignore_scope(decl):
        print('%s\tFIELD\t%s\t%s' % (tag, nm, msg))
    ledger_findings(tag, root, decl.get('paths') or [])
    for nm in sorted(set(derived) - set(declared)):
        print('%s\tUNDECLARED\t%s\t%s' % (tag, nm, derived[nm]))
    if tag == 'live':
        for nm in sorted(set(declared) - set(derived)):
            print('%s\tORPHAN\t%s\t-' % (tag, nm))
    print('%s\tPOP\t%d\t%d' % (tag, len(derived), len(declared)))
PY
)"

  if [ -z "$i95_out" ]; then
    err "I95's reader produced NO output at all, not even its population count. It did not run, so the corpus verdict means nothing. This fails closed."
  else
    i95_live_pop=0
    i95_led_n=""
    while IFS="$(printf '\t')" read -r _tag _kind _what _where; do
      [ -n "$_tag" ] || continue
      case "$_tag:$_kind" in
        live:LEDGERS) i95_led_n="$_what" ;;
        live:LEDGER)
          err "I95(e): nested ledger $_what -- $_where. A ledger declared on its parent directory's entry is bound to the line that BUILDS it, so a name no shipped file writes, or one written only in a comment, is a declaration of nothing." ;;
        live:POP) i95_live_pop="$_what" ;;
        live:UNDECLARED)
          err "I95: $_what is constructed at $_where and is classified NOWHERE in $i95_schema. Add it with transient true or false: transient means per-run coordination state, which renders into the consumer's .gitignore, and durable means a pipeline artifact the consumer commits. An unclassified path is exactly how .wait-beats/ reached 134 tracked files." ;;
        live:ORPHAN)
          err "I95: $i95_schema declares '$_what', but no shipped file under core/hooks, core/scripts, core/session-driver or core/git-hooks constructs it on a non-comment line. Either the machinery that wrote it was removed — in which case delete the entry, and if it was transient the consumer's .gitignore keeps a rule for a path nothing creates — or it moved somewhere this arm does not look, which means the population it scans is no longer the population that matters." ;;
        live:FIELD)
          err "I95: entry '$_what' in $i95_schema is malformed — $_where. Every field is load-bearing: a transient entry with no ignore pattern is classified correctly and still reaches no .gitignore, and a durable entry that carries one gets a consumer's committed artifact ignored." ;;
        live:PRODUCER)
          err "I95: entry '$_what' names a producer that does not hold up — $_where. The producer is checked with the same grammar that derived the population, so naming the path in a header comment does not satisfy it. A declaration pointing at the wrong file cannot tell anyone where a path comes from when they need to change it." ;;
        live:UNPARSED)
          err "I95: $_what did not parse as JSON ($_where), so nothing below it ran and the corpus arm reported nothing rather than reporting clean." ;;
        live:DISARMED)
          err "I95's population grammar matched NOTHING in the live tree — $_where. Every hook that writes pipeline state would have to have stopped doing so; far likelier is that the directories moved, in which case this arm is scanning an empty set and passing." ;;
      esac
    done <<EOF
$i95_out
EOF

    if [ -z "$i95_led_n" ]; then
      err "I95(e) printed no nested-ledger count for the live tree, so the sub-arm did not run over $i95_schema."
    else
      echo "  I95(e): $i95_led_n nested ledger(s) bound to the line that builds them."
    fi
    [ "${i95_live_pop:-0}" -lt 2 ] && err "I95 derived ${i95_live_pop:-0} path(s) from the live tree. A population that small means the corpus scan did not resolve to core/, and its set-compare is meaningless."

    # (c) THE READERS, keyed on the line that FEEDS the schema path to jq. A script that names
    # the file in a comment satisfies a whole-file grep and reads nothing, and the failure is
    # silent in the worst direction: a consumer with no rendered block looks exactly like one
    # whose block is up to date.
    for _r in core/scripts/sync-transient-ignore.sh scripts/uninstall.sh; do
      if [ ! -f "$_r" ]; then
        err "I95(c): $_r is missing, so this invariant cannot establish that $i95_schema has the readers it claims."
      elif ! grep -q 'jq [^|]*"\$[A-Z_]*SCHEMA"' "$_r"; then
        err "I95(c): $_r does not READ $i95_schema — no line feeds a resolved schema path to jq. The renderer projects the declaration's transient half into the consumer's .gitignore and uninstall.sh cuts that block by the markers declared in it; a copy of either the markers or the path list inside those scripts is a second source that drifts from this one silently."
      fi
    done

    # (d) THE RENDERER SHIPS, AND install.sh CALLS IT. This is the arm that would have caught
    # the shape this release started with. The renderer lived inside install.sh, which no
    # consumer has: apply.sh would have delivered the declaration on every pull and the code
    # that renders it on none, so the consumers with committed transient state -- the whole
    # subject -- were the ones it could never reach. Keyed on the INVOCATION, because
    # install.sh naming the script in a comment is how that regression would read.
    if [ ! -f core/scripts/sync-transient-ignore.sh ]; then
      err "I95(d): core/scripts/sync-transient-ignore.sh is missing. It is the only thing that writes the consumer's .gitignore block, and install.sh's copy loop over core/scripts/ is what delivers it to a consumer as scripts/ai-dlc/sync-transient-ignore.sh — without it the declaration ships to every consumer and nothing renders it anywhere."
    elif ! grep -q 'bash "\$SYNC_IGNORE"' scripts/install.sh 2>/dev/null; then
      err "I95(d): scripts/install.sh does not INVOKE sync-transient-ignore.sh. A fresh install would copy the renderer into scripts/ai-dlc/ and never run it, so a new consumer starts with no ignore block and no indication that one was expected."
    fi
  fi
fi

# --- I80: an enumeration of the intensity SET names every member of it -------------
# vocabulary: validation intensities
# vocabulary-invariant: I80
# vocabulary-owner: core/skills/ai-dlc/SKILL.md
# vocabulary-extract: intensity-table
# vocabulary-readers: core/skills/ai-dlc/steps/route-fresh-start.md, core/skills/ai-dlc/steps/gate-validation.md
# I19 binds the intensity table's MINIMUMS column: it forbids a second copy of what an
# intensity requires. It does not bind the SET. So the same row kept dropping out of the
# other half — route.md, the file that ASSIGNS validation_intensity, listed three of four
# and omitted carry-over-single, which meant the one value that governs a carry-over sprint
# could not be selected by a lead following the assignment step literally. Check 14's
# snapshot-content spec dropped the identical row.
#
# This is the second time this row has been dropped and the first fix is why: v0.74.0
# repaired the READER (Check 20 now resolves the minimum from the table) and left the
# WRITERS untouched, and I19's own comment names route.md as a sanctioned shape — naming an
# intensity is fine, restating its minimum is not. A file may name ONE intensity and branch
# on it; a file that enumerates two or more is claiming to present the set, and a partial
# set is the defect.
#
# The set is DERIVED from Rule 8's table, never hand-listed. Two enumeration shapes exist in
# the tree and both wrap across source lines, so paragraphs are whitespace-flattened before
# matching — a line-oriented scan sees neither, and reports CLEAN on both.
i80_out="$(python3 - "$REPO_ROOT" <<'PY' 2>&1
import re, glob, io, os, sys
root = os.path.join(sys.argv[1], 'core/skills/ai-dlc')
skill_p = os.path.join(root, 'SKILL.md')
if not os.path.isfile(skill_p):
    print("DISARMED: %s unreadable" % skill_p); sys.exit(0)
skill = io.open(skill_p, encoding='utf-8').read()
tbl = re.search(r'\| Intensity \| Trigger.*?\n(?:\|.*\n)+', skill)
if not tbl:
    print("DISARMED: Rule 8 intensity table not found in SKILL.md"); sys.exit(0)
names = re.findall(r'^\| `([a-z-]+)`', tbl.group(0), re.M)
if len(names) < 2:
    print("DISARMED: derived %d intensity name(s) from the table; need >=2" % len(names)); sys.exit(0)
alt = '|'.join(re.escape(n) for n in sorted(names, key=len, reverse=True))
for f in sorted(glob.glob(os.path.join(root, 'steps/*.md'))) + [skill_p]:
    raw = io.open(f, encoding='utf-8').read()
    off = 0
    for para in re.split(r'\n\s*\n', raw):
        idx = raw.find(para, off)
        line_no = raw[:idx].count('\n') + 1 if para.strip() else 0
        off = idx + len(para)
        if not para.strip() or para.lstrip().startswith('|'):
            continue
        flat = ' '.join(para.split())
        pipe = re.findall(r'(?:`?(?:%s)`?\s*\|\s*)+`?(?:%s)`?' % (alt, alt), flat)
        for grp, kind in ((set(re.findall(alt, ' '.join(pipe))), 'inline'),
                          (set(re.findall(r'-\s+`(%s)`' % alt, flat)), 'bullet')):
            if len(grp) >= 2 and grp != set(names):
                print("  %s:%d  %s enumeration names %d of %d — missing %s"
                      % (os.path.relpath(f, sys.argv[1]), line_no, kind,
                         len(grp), len(names), ', '.join(sorted(set(names) - grp))))
PY
)"
case "$i80_out" in
  DISARMED:*) err "I80 could not derive the intensity set: $i80_out
      The set is read from SKILL.md Rule 8's table. An unreadable table is not an empty one, so this reports rather than passing." ;;
  ?*) err "I80: a validation-intensity enumeration is missing a member of the set:
$i80_out
      Rule 8's table is the set. A file may name ONE intensity and branch on it; enumerating two or more claims to present the set, and a partial set is how carry-over-single became unassignable in the step that assigns it." ;;
esac

# --- I81: the live adversarial series is derived ONE way, in both hooks ----------
# WHY. Two hooks decide whether the Rule 8 stall/divergence block is armed --
# ai-dlc-continue.sh (Stop) and ai-dlc-acknowledge.sh (PreToolUse, which owns the DENY) --
# and each has to answer "which adversarial cycle is live" before it can ask the validator
# anything. They carried that derivation as two copies, and the copies were both wrong the
# same way: pick the newest glob match FIRST, strip the pass suffix SECOND. A filename the
# strip could not match then yielded a SERIES that was the whole filename, which resolves as
# a ONE-PASS series -- and a one-pass series can never be STALLED or DIVERGENT, so the guard
# returned CONTINUE and allowed the dispatch while a real multi-pass series sat stalled.
# Measured on the reference consumer: 6 of 135 files matching the glob defeat the strip.
#
# The fix filters INSIDE the pick (`sed -n 's/.../p'` prints only where it substituted), so
# a non-conforming name is never a candidate. This invariant keeps that ONE expression: a
# second copy is how it became two wrong copies the first time, and the DENY hook is the one
# that would go quiet.
#
# THE DERIVATION IS NOW A BLOCK, NOT A LINE, and the invariant follows it. v0.299.0 scoped the
# glob to the DECLARED sprint's own directory, which takes three statements -- resolve, reject a
# non-numeric answer, glob -- and splitting a two-copy hazard across three lines while checking
# one of them is how the other two drift apart. The hooks delimit the block themselves; this
# extractor reads between the markers and strips leading whitespace, because acknowledge.sh
# carries the block inside an `if` and indentation is not a difference in the program.
#
# BOTH SIDES DERIVED, and neither written here. The block is extracted from each hook by its own
# markers, so this cannot pass by agreeing with a literal kept in this file.
i81_hooks="core/hooks/ai-dlc-continue.sh core/hooks/ai-dlc-acknowledge.sh"
# FAILS CLOSED. A failed extraction prints nothing, and an empty block reads as the content
# finding below (rc 1), so a transient awk or sed failure would score as a broken hook. Its
# status is read from PIPESTATUS (no extra process) and refused as a tool failure, exit 2.
i81_expr_of() {
  awk '/>>> I81 LIVE-SERIES BLOCK >>>/{f=1;next} /<<< I81 LIVE-SERIES BLOCK <<</{f=0} f' "$1" | sed 's/^[[:space:]]*//'
  i81_ps="${PIPESTATUS[*]}"
  [ "$i81_ps" = "0 0" ] && return 0
  echo "tool-fail: I81 cannot extract the live-series block from $1 (awk|sed exit $i81_ps)" >&2
  return 2
}
i81_missing=""
for i81_h in $i81_hooks; do [ -f "$i81_h" ] || i81_missing="$i81_missing $i81_h"; done
if [ -n "$i81_missing" ]; then
  err "I81 cannot find hook(s):${i81_missing}. These are the two readers that arm the Rule 8 stall block; an absent one makes this invariant compare a single copy against itself, which is its PASS."
else
  i81_a="$(i81_expr_of core/hooks/ai-dlc-continue.sh)" || exit 2
  i81_b="$(i81_expr_of core/hooks/ai-dlc-acknowledge.sh)" || exit 2
  # ONE block per hook, and it must be non-empty. The marker count is what catches a second
  # block; the line count is what catches a marker pair that opens and closes on nothing.
  i81_na="$(grep -c '>>> I81 LIVE-SERIES BLOCK >>>' core/hooks/ai-dlc-continue.sh)"
  i81_nb="$(grep -c '>>> I81 LIVE-SERIES BLOCK >>>' core/hooks/ai-dlc-acknowledge.sh)"
  i81_la="$(printf '%s\n' "$i81_a" | grep -c .)"
  i81_lb="$(printf '%s\n' "$i81_b" | grep -c .)"
  if [ "$i81_na" -ne 1 ] || [ "$i81_nb" -ne 1 ] || [ "$i81_la" -eq 0 ] || [ "$i81_lb" -eq 0 ]; then
    err "I81 found $i81_na live-series block(s) in ai-dlc-continue.sh ($i81_la line(s)) and $i81_nb in ai-dlc-acknowledge.sh ($i81_lb line(s)); each must have exactly ONE, and it must not be empty. Zero blocks, or an empty one, means the markers or the derivation moved and this invariant is scanning for something that no longer exists -- which reads exactly like agreement. More than one means the hook decides the live series in two places."
  elif [ "$i81_a" != "$i81_b" ]; then
    err "I81 the two hooks derive the live adversarial series DIFFERENTLY:
  ai-dlc-continue.sh:    $i81_a
  ai-dlc-acknowledge.sh: $i81_b
The PreToolUse hook is the one that DENIES a dispatch; if it resolves a different series than the Stop hook that reports the state, the pipeline reports a stall it will not enforce. Make them one expression."
  else
    # TWO PROPERTIES, not just agreement. Byte-identity alone is satisfied by two copies of the
    # OLD expression, which is how this became two wrong copies the first time.
    case "$i81_a" in
      *"sed -E -n 's/(pass|p)[0-9]+\\.md\$//p'"*) : ;;
      *) err "I81 both hooks agree, but not on the filtering form. The live-series expression must select with \`sed -E -n 's/(pass|p)[0-9]+\\.md\$//p'\`, which emits ONLY where the substitution succeeded. Picking the newest match and stripping afterwards lets a non-conforming filename become a one-pass series, and a one-pass series can never be STALLED or DIVERGENT -- the guard then reports CONTINUE and allows the dispatch. Got: $i81_a" ;;
    esac
    # ...and it must be SCOPED to the declared sprint's directory. An unscoped glob agrees with
    # itself just as happily, and it is the form that let a touch on a long-converged series
    # redirect the guard across 56 sprints in one directory.
    case "$i81_a" in
      *'"${ART_DIR}/s${SPRINT_N'*) : ;;
      *) err "I81 both hooks agree, but the live-series glob is not scoped to the declared sprint's directory (\`\${ART_DIR}/s\${SPRINT_N...\`). An unscoped glob asks 'which cycle is live' of every series the project has ever written and answers it by mtime -- measured at 135 files across 56 sprints on the reference consumer. The sprint is DECLARED (\`sprint-status.sh sprint-id\`); compose the path from it. Got: $i81_a" ;;
    esac
  fi
fi

# --- I126: the ai-dlc session-marker scan is ONE line, in every hook that asks the question ---
# WHY. "Is this session an /ai-dlc session, the updater, or neither?" is answered by scanning the
# session's own transcript for the LAST ai-dlc marker: the harness's typed-command user record, or
# a structural Skill tool_use -- never a mention. ai-dlc-acknowledge.sh asks it to gate Rule 29,
# ai-dlc-pause.sh asks it so a prompt typed in a side session does not raise the project-wide pause
# flag, and ai-dlc-continue.sh asks it so a side session's Stop is not forced to continue (and told
# to touch that flag, which pauses the real lead). Three copies of a regex whose every alternative
# was measured against the reference consumer's corpus drift one edit at a time, and a hook whose
# copy drifts answers the SAME session differently from the other two -- one hook pausing a session
# another hook lets stop.
#
# THE SPAN IS ONE OPENER AND THE SINGLE LINE AFTER IT, deliberately not an opener/closer pair. In
# acknowledge.sh the scan line opens a statement block that gate-remediation-deny's 3b-bind arm
# byte-compares against the frozen guard from `LAST_SKILL=` through `esac`; a closing marker inside
# that range would fork the two. A one-line span sits outside it.
#
# ADDING A HOOK: put the opener comment on the line above that hook's scan and append the path to
# i126_hooks. Nothing else in this arm names a hook.
#
# THE GUARD IS BOUND HERE TOO. core/hooks/ai-dlc-gate-remediation-guard.sh carries the scan inside the
# block gate-remediation-deny's 3b-bind arm byte-compares against acknowledge.sh (`LAST_SKILL=` through
# `esac`). Its opener sits on the line ABOVE that range, as acknowledge.sh's does, so 3b-bind's block
# is unchanged; the two arms bind different spans and neither replaces the other.
#
# THE SPAN MUST BE FOUND IN EVERY BOUND HOOK, exactly once, and be a LAST_SKILL= scan, so a
# broken extractor (two empty strings compare equal) reports OPENERS or EMPTY, never SAME.
i126_hooks="core/hooks/ai-dlc-acknowledge.sh core/hooks/ai-dlc-pause.sh core/hooks/ai-dlc-continue.sh core/hooks/ai-dlc-advisor-gate.sh core/hooks/ai-dlc-recover.sh core/hooks/ai-dlc-recover-gate.sh core/hooks/ai-dlc-postcompact.sh core/hooks/ai-dlc-gate-remediation-guard.sh core/hooks/ai-dlc-inflight-row.sh core/hooks/ai-dlc-dispatch-guard.sh core/hooks/ai-dlc-commit-inflight-guard.sh"
i126_open='>>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>'
# ONE awk, ONE fork: the bound hooks are its file arguments, and it prints one `real <verdict>`
# line. Every assignment and read here is a builtin.
I126_AWK='
function start(g, u) {
  if (!(g in gn)) { gn[g] = 0; order[++ng] = g }
  gn[g]++; gu[g, gn[g]] = u; cur = g SUBSEP u; cnt[cur] = 0; got[cur] = ""; want = 0
}
FNR == 1 { start("real", FILENAME) }
want                   { l = $0; sub(/^[[:space:]]+/, "", l); got[cur] = l; want = 0 }
index($0, m)           { cnt[cur]++; if (cnt[cur] == 1) want = 1 }
END {
  for (k = 1; k <= ng; k++) {
    g = order[k]; v = ""; first = ""
    for (i = 1; i <= gn[g]; i++) {
      u = gu[g, i]; c = cnt[g SUBSEP u]
      if (c != 1) { v = "OPENERS:" u ":" c; break }
      l = got[g SUBSEP u]
      if (substr(l, 1, 11) != "LAST_SKILL=") { v = "EMPTY:" u; break }
      if (i == 1) first = l
      else if (l != first) { v = "DIFFER"; break }
    }
    if (v == "") v = (gn[g] < 2) ? "TOO-FEW" : "SAME"
    print g " " v
  }
}'
i126_missing=""; i126_present=""
for i126_h in $i126_hooks; do
  if [ -f "$i126_h" ]; then i126_present="$i126_present $i126_h"; else i126_missing="$i126_missing $i126_h"; fi
done
if [ -n "$i126_missing" ]; then
    err "I126 cannot find bound hook(s):${i126_missing}. A missing hook leaves the others compared among themselves, which reads as agreement."
else
  # shellcheck disable=SC2086
  i126_out="$(awk -v m="$i126_open" "$I126_AWK" $i126_present 2>/dev/null)"
  i126_v=""
  while IFS=' ' read -r i126_g i126_r; do
    [ "$i126_g" = real ] && i126_v="$i126_r"
  done <<<"$i126_out"
    case "$i126_v" in
      SAME) : ;;
      DIFFER) err "I126 the ai-dlc session-marker scan has FORKED between the bound hooks ($i126_hooks). Each answers 'is this an /ai-dlc session, the updater, or neither' for the same transcript; one copy drifting means one hook pauses or blocks a session another lets through. Make the line after each '$i126_open' marker byte-identical (leading whitespace aside)." ;;
      OPENERS:*) err "I126 expected exactly ONE '$i126_open' marker per bound hook; got ${i126_v#OPENERS:}. Zero means the marker moved and this arm scans nothing; more than one means the hook asks the question in two places." ;;
      EMPTY:*) err "I126 the line after the marker in ${i126_v#EMPTY:} is not a LAST_SKILL= scan. The marker sits on the line ABOVE the scan; anything else between them makes this arm compare the wrong line." ;;
      *) err "I126 unexpected verdict '$i126_v'." ;;
    esac
fi

# --- I128: Check B's pause-write allow list, updater-marker ERE and Explore role ERE are the pause hook's, byte for byte ---
# requires-arms: I126
# WHY. validate-steering-budget.sh's Check B scores a steamroll: an operator message the lead
# executed straight through. ai-dlc-acknowledge.sh is what decides that live, and the validator
# must not score what the hook allows. Three hook facts are copied into the validator, because the
# hook is not edited and the validator gains no new input file:
#   ALLOW  the empty-bodied `<pattern>) ;;` arms of the hook's `case "$FP" in` (the Write|Edit arm
#          of the pause gate) that precede its generic `*/_bmad-output/*|_bmad-output/*)` arm --
#          the writes the hook allows while paused. Validator side: one `"<pattern>",` per line
#          between its `>>> I128 PAUSE-WRITE ALLOW ARMS` and `<<< I128 PAUSE-WRITE ALLOW ARMS` lines.
#   ERE    the hook's session-marker scan pattern, the single-quoted `grep -oE` argument on the
#          line after its I126 opener. Validator side: the String.raw body on the line after its
#          `>>> I128 UPDATER MARKER ERE` opener. I126 cannot carry it: its grammar requires a
#          `LAST_SKILL=` line, which a JS copy is not.
#   XERE   the role-citation ERE of the hook's lead-Explore allowance, the single-quoted argument
#          of the ONE line carrying `grep -qE '` and `' <<< "$EXPLORE_PROMPT"`. Validator side: the
#          String.raw body on the line after its `>>> I128 EXPLORE ROLE ERE` opener, which Check B's
#          isPausedExploreAllowed tests a prompt against. The hook's other conjuncts (Agent|Task,
#          exact `Explore`, no `name`/`team_name` key) are tool-shape facts the fixture
#          check-25-steering-conduct scores through --count, not text this arm can compare.
#   CONSTRUCT  the ERE bytes are not the RegExp tested unless the line that builds it reads them:
#          the line IMMEDIATELY after each `<<< I128 EXPLORE ROLE ERE <<<` / `<<< I128 UPDATER
#          MARKER ERE <<<` terminator must be byte-exactly `const EXPLORE_ROLE_RE = new
#          RegExp(EXPLORE_ROLE_ERE);` / `const UPDATER_MARKER_RE = new RegExp(UPDATER_MARKER_ERE,
#          "g");`. Any other line there is CONSTRUCT-DIFFER (a construction naming another literal
#          left the String.raw bytes equal and read SAME before this member), and a missing
#          terminator is ANCHOR. Narrowing: exact whole-line equality, no trimming and no regex, on
#          the one line after a fixed-string terminator; each terminator occurs once in the
#          validator (control: the opener of each block also once). FP set on the live tree: empty.
#          Inside the same awk; no fork added.
# A hook arm added, removed or edited without the validator moving, or the reverse, fails here.
#
# COMPARISON. ALLOW is a SET (order is not a property the validator reads; it tests every
# member), compared both directions; ERE and XERE are one string each, byte-compared. A hook
# carrying the XERE line twice is ANCHOR:explore-hook-lines, since two copies make "the hook's
# ERE" ambiguous. A ZERO-member side is
# refused on either side, as is a missing opener, terminator or generic arm: an empty set equals
# an empty set, and a moved anchor would otherwise read as agreement.
#
# ONE awk, ONE fork: the hook and the validator are its two arguments, and one `real <verdict>`
# line is printed.
#
# NARROWING, AND THE FP SET. Measured on the live tree: 0 findings, hook 4 arms, validator 4
# members, ERE equal. (1) Hook arms are taken only AFTER `case "$FP" in` and only BEFORE the
# generic arm, so the Agent|Task arm's empty-bodied lines and the arms after the generic one are
# outside the population. (2) Inside that region the arm REFUSES rather than skips. Blank lines
# and `#` lines are skipped; a trailing ` # comment` is cut; the accepted allow shapes are
# `<pattern>) ;;`, `<pattern>);;` and `<pattern>)` followed IMMEDIATELY by a bare `;;` line. ANY
# other line there is REFUSE-SHAPE, and so is a blank or `#` line between a `<pattern>)` line and
# its `;;`: bash reads that as one empty arm, but it is a spelling no probe of the accept path
# covers, so it is refused rather than accepted on reasoning. An earlier version counted only lines ending `) ;;` and silently skipped
# the rest as "a body is a decision"; that read a trailing-comment arm, a `);;` arm and a
# `) : ;;` arm as SAME, and `:` is a no-op -- bash ALLOWS that write. A no-op body is refused
# here, not normalised: this arm does not parse case bodies, and a shape it cannot classify must
# fail loudly. (3) An allow pattern carrying `?`, `[`, a quote or a backslash is REFUSE-PATTERN,
# because Check B's caseGlobRe converts only `*`; the live allow region has 0 such patterns
# against 43 non-comment hook lines carrying `?` or `[` elsewhere. (4) The ERE is cut between
# fixed delimiters, never by regex, so the brace and backslashes inside it are bytes, not syntax.
# (5) XERE, measured on the live tree: 0 findings, ERE equal; `grep -qE '` is on 1 hook line,
# `' <<< "$EXPLORE_PROMPT"` on 1, the same one (control: an impossible token on 0). The key is
# BOTH fixed strings on one line, so a second `grep -qE` added elsewhere in the hook stays outside
# the population, and a second copy of the keyed line is refused rather than last-wins. The cut is
# index()/substr(), so `[`, `*` and `\.` inside it are bytes. The validator side is the line after
# its opener only, as for ERE. FP set: empty on the live tree.
i128_hook=core/hooks/ai-dlc-acknowledge.sh
i128_val=core/scripts/validate-steering-budget.sh
I128_AWK='
function start(g, r) {
  if (!(g in seen)) { seen[g] = 1; order[++ng] = g }
  cur = g; role = r; incase = 0; done = 0; inval = 0; wantere = 0; wantx = 0; wantxc = 0; wantec = 0; pend = ""
  if (r == "hook") { hopen[g] = 0; hgen[g] = 0; hxn[g] = 0 } else { vopen[g] = 0; vclose[g] = 0; vxc[g] = ""; vec[g] = "" }
}
function arm(p) {
  if (index(p, "?") || index(p, "[") || index(p, "\"") || index(p, q) || index(p, "\\")) { if (!(cur in hpat)) hpat[cur] = p }
  if (!((cur, p) in hm)) { hm[cur, p] = 1; hn[cur]++ }
}
function shape(s) { if (!(cur in hshape)) hshape[cur] = s }
FNR == 1 { start("real", (FILENAME == hf) ? "hook" : "val") }
role == "hook" && wantere {
  wantere = 0; a = index($0, "grep -oE " q); b = index($0, q " \"$TRANSCRIPT\"")
  if (a && b > a) here[cur] = substr($0, a + 10, b - a - 10)
}
role == "hook" && index($0, i126) { wantere = 1; next }
role == "hook" && (a = index($0, "grep -qE " q)) && (b = index($0, q " <<< \"$EXPLORE_PROMPT\"")) && b > a {
  hxn[cur]++; hxere[cur] = substr($0, a + 10, b - a - 10); next
}
role == "hook" && !done && index($0, "case \"$FP\" in") { incase = 1; next }
role == "hook" && incase && !done {
  l = $0; sub(/^[[:space:]]+/, "", l)
  if (pend != "" && (l == "" || substr(l, 1, 1) == "#")) { shape(pend ") / " (l == "" ? "<blank>" : l)); pend = ""; next }
  if (l == "" || substr(l, 1, 1) == "#") next
  sub(/[[:space:]]+#.*$/, "", l); sub(/[[:space:]]+$/, "", l)
  if (l == "*/_bmad-output/*|_bmad-output/*)") { done = 1; hgen[cur] = 1; if (pend != "") shape(pend ")"); next }
  if (pend != "") { if (l == ";;") arm(pend); else shape(pend ") / " l); pend = ""; next }
  if (l ~ /\)[[:space:]]*;;$/) { sub(/\)[[:space:]]*;;$/, "", l); arm(l); next }
  if (l ~ /\)$/) { pend = substr(l, 1, length(l) - 1); next }
  shape(l); next
}
role == "val" && wantere {
  wantere = 0; a = index($0, "String.raw`"); b = index($0, "`;")
  if (a && b > a) vere[cur] = substr($0, a + 11, b - a - 11)
}
role == "val" && wantx {
  wantx = 0; a = index($0, "String.raw`"); b = index($0, "`;")
  if (a && b > a) vxere[cur] = substr($0, a + 11, b - a - 11)
}
role == "val" && wantxc { wantxc = 0; vxc[cur] = ($0 == xcon) ? "ok" : $0; next }
role == "val" && wantec { wantec = 0; vec[cur] = ($0 == econ) ? "ok" : $0; next }
role == "val" && index($0, xterm) { wantxc = 1; next }
role == "val" && index($0, eterm) { wantec = 1; next }
role == "val" && index($0, vereo) { wantere = 1; next }
role == "val" && index($0, vxo) { wantx = 1; next }
role == "val" && index($0, vopenm) { inval = 1; vopen[cur]++; next }
role == "val" && index($0, vclosem) { inval = 0; vclose[cur]++; next }
role == "val" && inval {
  l = $0; sub(/^[[:space:]]+/, "", l)
  if (l ~ /^".*",[[:space:]]*$/) {
    sub(/^"/, "", l); sub(/",[[:space:]]*$/, "", l)
    if (!((cur, l) in vm)) { vm[cur, l] = 1; vn[cur]++ }
  }
}
END {
  for (k in hm) { split(k, p, SUBSEP); if (!((p[1], p[2]) in vm)) miss[p[1]] = miss[p[1]] " hook-only:" p[2] }
  for (k in vm) { split(k, p, SUBSEP); if (!((p[1], p[2]) in hm)) miss[p[1]] = miss[p[1]] " val-only:" p[2] }
  for (i = 1; i <= ng; i++) {
    g = order[i]
    if (!hgen[g]) v = "ANCHOR:hook-generic-arm"
    else if (vopen[g] != 1 || vclose[g] != 1) v = "ANCHOR:val-opener-closer:" vopen[g] "/" vclose[g]
    else if (g in hshape) v = "REFUSE-SHAPE:" hshape[g]
    else if (g in hpat) v = "REFUSE-PATTERN:" hpat[g]
    else if (hn[g] + 0 == 0) v = "EMPTY:hook"
    else if (vn[g] + 0 == 0) v = "EMPTY:val"
    else if (here[g] == "") v = "ERE-EMPTY:hook"
    else if (vere[g] == "") v = "ERE-EMPTY:val"
    else if (g in miss) v = "ALLOW-DIFFER:" miss[g]
    else if (here[g] != vere[g]) v = "ERE-DIFFER"
    else if (hxn[g] > 1) v = "ANCHOR:explore-hook-lines:" hxn[g]
    else if (hxere[g] == "") v = "ERE-EMPTY:explore-hook"
    else if (vxere[g] == "") v = "ERE-EMPTY:explore-val"
    else if (hxere[g] != vxere[g]) v = "ERE-DIFFER:explore"
    else if (vxc[g] == "") v = "ANCHOR:explore-terminator"
    else if (vxc[g] != "ok") v = "CONSTRUCT-DIFFER:explore:" vxc[g]
    else if (vec[g] == "") v = "ANCHOR:updater-terminator"
    else if (vec[g] != "ok") v = "CONSTRUCT-DIFFER:updater:" vec[g]
    else v = "SAME:" hn[g]
    print g " " v
  }
}'
i128_q="'"
i128_vo='// >>> I128 PAUSE-WRITE ALLOW ARMS: the hook'"'"'s case patterns, verbatim >>>'
i128_vc='// <<< I128 PAUSE-WRITE ALLOW ARMS <<<'
i128_veo='// >>> I128 UPDATER MARKER ERE:'
i128_vxo='// >>> I128 EXPLORE ROLE ERE:'
i128_xterm='// <<< I128 EXPLORE ROLE ERE <<<'
i128_eterm='// <<< I128 UPDATER MARKER ERE <<<'
i128_xcon='const EXPLORE_ROLE_RE = new RegExp(EXPLORE_ROLE_ERE);'
i128_econ='const UPDATER_MARKER_RE = new RegExp(UPDATER_MARKER_ERE, "g");'
if [ ! -f "$i128_hook" ] || [ ! -f "$i128_val" ]; then
  err "I128 cannot find $i128_hook or $i128_val. With either side absent there is nothing to compare, which would read as agreement."
else
  i128_out="$(awk -v hf="$i128_hook" -v q="$i128_q" -v i126="$i126_open" -v vopenm="$i128_vo" -v vclosem="$i128_vc" -v vereo="$i128_veo" -v vxo="$i128_vxo" -v xterm="$i128_xterm" -v eterm="$i128_eterm" -v xcon="$i128_xcon" -v econ="$i128_econ" "$I128_AWK" "$i128_hook" "$i128_val" 2>/dev/null)"
  i128_v=""
  while IFS=' ' read -r i128_g i128_r; do
    case "$i128_g" in
      real)  i128_v="$i128_r" ;;
    esac
  done <<<"$i128_out"
    case "$i128_v" in
      SAME:*) : ;;
      ALLOW-DIFFER:*) err "I128 Check B's pause-write allow list in $i128_val has drifted from the empty-bodied arms before the generic _bmad-output arm of $i128_hook:${i128_v#ALLOW-DIFFER:}. Check B would score a write the hook allows while paused as a steamroll, or acquit one the hook denies. Copy the hook's case pattern verbatim into PAUSE_WRITE_ALLOW." ;;
      ERE-DIFFER:explore) err "I128 the Explore role ERE in $i128_val (line after its '$i128_vxo' opener) is not byte-identical to the grep -qE pattern on $i128_hook's '<<< \"\$EXPLORE_PROMPT\"' line. Check B would acquit an Explore dispatch whose prompt the hook treats as a role citation, or count one the hook allows. Copy the hook's pattern verbatim into EXPLORE_ROLE_ERE." ;;
      CONSTRUCT-DIFFER:*) i128_cs="${i128_v#CONSTRUCT-DIFFER:}"; err "I128 the RegExp construction line after $i128_val's '${i128_cs%%:*}' ERE terminator is not exactly the one that tests that ERE: it reads '${i128_cs#*:}'. The ERE bytes this arm compares would then not be the RegExp Check B tests, and a different literal would read as agreement. Restore it to '$i128_xcon' (explore) or '$i128_econ' (updater)." ;;
      ERE-DIFFER) err "I128 the updater-marker ERE in $i128_val (line after its '$i128_veo' opener) is not byte-identical to the grep -oE pattern on the line after $i128_hook's I126 opener. Check B would decide 'updater session' differently from the hook that allows its calls." ;;
      REFUSE-SHAPE:*) err "I128 cannot classify a line in the case region of $i128_hook's pause-write arm, before its generic _bmad-output arm: '${i128_v#REFUSE-SHAPE:}'. This arm reads only an empty-bodied '<pattern>) ;;' arm (a trailing comment, ');;', or the pattern and ';;' on two ADJACENT lines); any other shape there, a comment or blank line between a pattern and its ';;' included,, a ': ;;' no-op body included, may be a write the hook allows that Check B cannot see, so it is refused rather than read as agreement. Respell it as '<pattern>) ;;'." ;;
      REFUSE-PATTERN:*) err "I128 an allow arm of $i128_hook carries a quote, backslash, '?' or '[' ('${i128_v#REFUSE-PATTERN:}'). Check B converts only '*' to a regex and takes every other byte literally, so this pattern would compare equal here and match differently there. Spell the arm with literal bytes and '*' only." ;;
      EMPTY:*|ERE-EMPTY:*|ANCHOR:*) err "I128 derived nothing comparable (${i128_v}): an anchor this arm keys on has moved or a side has zero members, and an empty side compares equal to an empty side." ;;
      *) err "I128 unexpected verdict '$i128_v'." ;;
    esac
fi

# --- I82: core's own artifact-path prescriptions obey core's own grammar --------
# artifact-path-grammar.md declares that the DIRECTORY is the only sprint slot: `s<N>/`, and no
# basename may carry a sprint token. Core prescribed FIVE spellings across four positions before
# this existed, and the consumer's four-position mess is that grammar faithfully executed — so a
# declaration with no enforcer here would be re-broken by the next step file anyone writes.
#
# WHAT IT ASSERTS, in both directions:
#   * every artifact path core prescribes either conforms, or is named in the grammar file's
#     migration ledger. This is the arm that stops a SIXTH spelling.
#   * every ledger entry is still prescribed somewhere. A ledger that can outlive what it
#     excuses is a carve-out; one that must shrink is a ratchet, and the difference is exactly
#     this direction of the join.
#
# THE GRAMMAR FILE IS EXCLUDED FROM ITS OWN CORPUS, and that exclusion is load-bearing rather
# than tidy. The ledger lists the offending paths verbatim; if the file were scanned, every entry
# would be "still prescribed" by the ledger itself, the stale-entry arm could never fire, and the
# ratchet would be a carve-out wearing its clothes.
#
# THE POPULATION ALSO INCLUDES THE BODIES OF `cat <<WORD` HEREDOCS in core/scripts/*.sh -- the text
# a script prints to a model, which is where a brief prescribes an artifact path. Prose-only scanning
# was blind to it: a brief printing `.../dev-${NAME}.md` (NAME holding `s<N>-<idx>`) passed. The
# charset therefore carries `$`, so a `${VAR}` stays inside its component instead of cutting the
# path at `dev-`, and an expansion in a basename with no slot component anywhere in the path is
# flagged by the shell twin of I99's no-slot clause (artifact-path-config.sh
# --conceal-var-re-prescribed; `s${N}` / `s$N` as a whole component is the slot). The static arm
# judges the `${VAR}` SPELLING only, never the expanded path: that is seen at use time by the
# dispatch guard's deliverable_of, and no runtime check is added here.
# HOW THE FALSE-POSITIVE SET REACHED ZERO. Scanning EVERY line of core/scripts/*.sh adds 8
# comment/example hits that only the ledger could excuse, and ledgered validator comments would
# leave the stale-ledger direction below unable to fire. Narrowing to cat-heredoc BODIES gives 0
# false positives on the live tree, and the markdown seen-set is byte-identical with and without
# `$` in the charset. It fires on the pre-fix dispatch-story.sh brief (`dev-${NAME}.md`). A
# `${SPRINT}` holding a whole slot (rotate-gate-adjudication.sh) is not in a cat heredoc and is out
# of this population. I82b and I99 read the same widened set.
I82_GRAMMAR="$REPO_ROOT/core/skills/ai-dlc/artifact-path-grammar.md"
if [ ! -r "$I82_GRAMMAR" ]; then
  err "I82 cannot read core/skills/ai-dlc/artifact-path-grammar.md. It is the declared home of the artifact path grammar and of the migration ledger this invariant joins against; absent it, every prescription core makes is unchecked and this invariant's silence is indistinguishable from conformance."
else
  # A path component carries a sprint token when it names a sprint ANYWHERE but the reserved
  # slot. Placeholder (`<N>`, bare `N`, `*`) and literal digits alike, prefix and suffix alike,
  # both capitalisations of `s` — the four positions measured in the tree.
  # `s*` is the SAME reserved slot quantified over every sprint, and it is exempt only as a
  # WHOLE component. A cross-sprint read is not a currency question, so it is not the search
  # rule 2 exists to stop; `s*-retro.md` is a basename carrying a sprint token and is still
  # rejected below. The probe block asserts exactly that boundary, because widening an
  # exemption is how a predicate stops seeing the thing it was written for.
  #
  # THE ERE IS RESOLVED, NOT WRITTEN HERE, and that is a fix rather than a tidy-up. This block
  # carried its own widened copy while `artifact-path-config.sh`'s header claimed to be the single
  # home of the sprint-token expression — a claim true of the digits form and false of the rule.
  # The two then differed in the one way that matters: the shipped form is `[0-9]+`, so a checker
  # built on it matches no PRESCRIPTION at all and reports a clean zero on its own subject. There
  # is one home now, with two modes, and the probes below prove this reader still gets the wider
  # one. A resolver that cannot answer is a REFUSAL here, never a fallback to a local literal:
  # falling back is how the fork would grow back silently.
  i82_tok_re="$(bash "$REPO_ROOT/core/scripts/artifact-path-config.sh" --token-re-prescribed 2>/dev/null)"
  if [ -z "$i82_tok_re" ]; then
    err "I82 could not resolve the prescribed-path sprint-token ERE from core/scripts/artifact-path-config.sh --token-re-prescribed. That resolver is the single home of the expression; without it this invariant has no predicate, and a predicate that matches nothing reports every prescription core makes as conforming."
    i82_tok_re='(?!)'
  fi
  # THE SLOT EXEMPTION IS RESOLVED TOO, and this invariant is the third site that hand-listed it.
  # It skipped the literal `s<N>` and `s*` and nothing else, so a core prescription naming a
  # CONCRETE slot -- `docs/retro/s294/retro.md` -- would be reported as carrying a token outside
  # the slot, which is the spelling the remedy asks for. The consumer-facing clause built on the
  # same hand-list did exactly that on 7 of 7 of a consumer's rows before it was fixed. Same
  # refusal discipline as the expression above: an unresolvable slot ERE keeps the OLD literal
  # pair rather than widening to match everything, because an empty ERE in the `grep` below would
  # exempt every component and report a clean zero over a corpus it never judged.
  i82_slot_re="$(bash "$REPO_ROOT/core/scripts/artifact-path-config.sh" --slot-re-prescribed 2>/dev/null)"
  [ -n "$i82_slot_re" ] || err "I82 could not resolve the sprint-slot ERE from core/scripts/artifact-path-config.sh --slot-re-prescribed. Falling back to the literal pair, which under-exempts: a prescription naming a concrete slot will be reported as a violation of the rule it satisfies."
  i82_var_res="$(bash "$REPO_ROOT/core/scripts/artifact-path-config.sh" --conceal-var-re-prescribed 2>/dev/null)"
  i82_var_re="${i82_var_res%%$'\n'*}"
  i82_var_rest="${i82_var_res#*$'\n'}"
  i82_varslot_re="${i82_var_rest%%$'\n'*}"
  i82_vartok_re="${i82_var_rest#*$'\n'}"
  if [ -z "$i82_var_res" ] || [ "$i82_var_re" = "$i82_var_res" ] || [ "$i82_vartok_re" = "$i82_var_rest" ]; then
    err "I82 could not resolve the \`\${VAR}\` expansion EREs from core/scripts/artifact-path-config.sh --conceal-var-re-prescribed (three lines: basename, slot, sprint-token). Without them an expansion hidden in a brief's basename is invisible, and the arm reports it as conforming."
    i82_var_re='(?!)'; i82_varslot_re='(?!)'; i82_vartok_re='(?!)'
  fi
  # `[[ =~ ]]`, NOT `grep -qE <<<`, and the reason is I82b's verbatim: this runs once per
  # COMPONENT of every extracted path -- 316 components on today's corpus -- so the obvious
  # spelling forks twice per component. Measured before and after over the live 316: the grep
  # form 993-1053ms, this one 14-16ms, identical hit counts.
  #
  # THE RHS IS UNQUOTED ON PURPOSE AND QUOTING IT INVERTS THE ARM. Inside `[[ =~ ]]` a quoted
  # right-hand side is a LITERAL, so `"$i82_slot_re"` would match the eleven characters of the
  # expression rather than a slot, every exemption would miss, and every conforming prescription
  # would be reported. Scored against the arm's own nine probes: this form 0 failures, the quoted
  # form 7, the slot expression stripped of its anchors 4, the exemption dropped 1 -- with
  # never-flags at 7 and always-flags at 2 as the two controls.
  #
  # THE `[ -n ]` GUARD IS LOAD-BEARING HERE IN A WAY IT WAS NOT BEFORE. An EMPTY ERE makes
  # `grep -qE` match everything (rc 0) and `[[ =~ ]]` raise rc 2, so the two forms diverge on
  # exactly the input the guard already refuses. Keep the guard; it is what makes them equal.
  i82_is_sprint_token() { # <component> -> 0 when it carries one
    if [ -n "$i82_slot_re" ]; then
      [[ "$1" =~ $i82_slot_re ]] && return 1           # the reserved directory slot, any spelling
    else
      [ "$1" = 's<N>' ] && return 1
      [ "$1" = 's*' ] && return 1
    fi
    [[ "$1" =~ $i82_tok_re ]]
  }

  # THE CORPUS IS DERIVED, never listed: every step file, every skill-root rule file except the
  # grammar itself, and every role file and role appendix. A hand list here would be a second
  # declaration of what core's rulebook is, and the one thing added to it would be the one thing
  # not scanned.
  i82_corpus=()
  for f in "$REPO_ROOT"/core/skills/ai-dlc/steps/*.md "$REPO_ROOT"/core/skills/ai-dlc/*.md "$REPO_ROOT"/core/team-roles/*.md "$REPO_ROOT"/core/team-roles/appendix/*.md; do
    [ -f "$f" ] || continue
    [ "$f" = "$I82_GRAMMAR" ] && continue
    i82_corpus+=("$f")
  done
  # The cat-heredoc BODIES of core/scripts/*.sh, ONE awk over every file, into one temp file that the
  # extractions below read beside the markdown corpus. `<<-` strips leading tabs from the terminator.
  i82_hd="$(mktemp)"
  i82_hdtxt="$(awk 'FNR==1 { term="" }
    term != "" { t=$0; if (strip) sub(/^\t+/, "", t); if (t == term) { term=""; next } print; next }
    { s=$0
      if (match(s, /cat[^<|;]*<<-?[ ]*['"'"'"]?[A-Za-z_][A-Za-z0-9_]*['"'"'"]?/)) {
        w=substr(s, RSTART, RLENGTH); strip = (index(w, "<<-") > 0)
        sub(/^cat[^<]*<<-?[ ]*/, "", w); gsub(/['"'"'"]/, "", w); term=w } }' "$REPO_ROOT"/core/scripts/*.sh 2>/dev/null)"
  printf '%s\n' "$i82_hdtxt" >"$i82_hd"
  [ -n "$i82_hdtxt" ] || err "I82 extracted ZERO cat-heredoc body lines from core/scripts/*.sh. The distribution prints briefs from them; zero means the heredoc extraction no longer matches, and an extractor that matches nothing reports every brief as conforming."

  # Both roots lists come from the grammar's own blocks, so widening either moves the
  # enforcement with it rather than leaving the new prefix unscanned. They answer different
  # questions -- `areas:` is where an `s<N>/` directory may live, `scan-roots` is what this
  # invariant READS -- and scan-roots is the wider of the two by construction, because rule 2
  # governs paths that are not sprint artifacts at all (a rotation archive of a live log).
  #
  # BOTH ARE RESOLVED BY core/scripts/artifact-path-config.sh, WHICH IS THE ONLY READER OF THOSE
  # BLOCKS. This invariant carried its own copy of the two extractions, byte-identical to the
  # pair in migrate-artifact-paths.sh — which is what a fork looks like the day before it stops
  # being one, and the conformance validator would have been the third. There is one now, and
  # I83 below forbids a second. The consumer-area join the resolver performs is a no-op here:
  # the distribution has no `.claude/skills/ai-dlc/artifact-paths.md`, and an area declared by
  # some consumer would in any case still have to sit under a scan root.
  i82_cfg="$REPO_ROOT/core/scripts/artifact-path-config.sh"
  i82_areas="$(bash "$i82_cfg" --areas --root "$REPO_ROOT" --grammar "$I82_GRAMMAR" 2>/dev/null)"
  i82_roots="$(bash "$i82_cfg" --scan-roots --root "$REPO_ROOT" --grammar "$I82_GRAMMAR" 2>/dev/null)"
  i82_narea="$(printf '%s\n' "$i82_areas" | grep -c .)"
  i82_nroot="$(printf '%s\n' "$i82_roots" | grep -c .)"
  if [ "${#i82_corpus[@]}" -eq 0 ] || [ "$i82_narea" -eq 0 ] || [ "$i82_nroot" -eq 0 ]; then
    err "I82 derived ${#i82_corpus[@]} corpus file(s), $i82_narea area root(s) and $i82_nroot scan root(s); all three must be non-zero. A zero on any of them makes this invariant scan nothing and report conformance."
  else
    # An area outside every scan root is an area nothing reads, and it would go unenforced
    # while the grammar went on declaring it. Widen one, widen the other.
    i82_orphan=""
    while IFS= read -r a; do
      [ -n "$a" ] || continue
      i82_under=0
      while IFS= read -r r; do
        [ -n "$r" ] || continue
        case "$a/" in "$r"/*) i82_under=1 ;; esac
      done <<<"$i82_roots"
      [ "$i82_under" -eq 1 ] || i82_orphan="${i82_orphan} $a"
    done <<<"$i82_areas"
    [ -n "$i82_orphan" ] && err "I82 artifact-path-grammar.md declares area root(s) that sit under no scan root:${i82_orphan}. The grammar would govern them and this invariant would never read them — a declared area nothing enforces."

    i82_alt="$(printf '%s\n' "$i82_roots" | sed 's#/*$##' | paste -sd'|' -)"
    i82_seen="$(grep -rhoE "(${i82_alt})/[A-Za-z0-9_./<>{}*\$-]*" "${i82_corpus[@]}" "$i82_hd" 2>/dev/null \
      | sed -e 's/[.,)]*$//' -e 's#/$##' | grep -E '.' | sort -u)"
    i82_ledger="$(awk '/^```legacy-artifact-paths$/{f=1;next} f&&/^```/{f=0} f' "$I82_GRAMMAR" | grep -E '.' | sort -u)"

    if [ -z "$i82_seen" ]; then
      err "I82 extracted ZERO artifact paths from ${#i82_corpus[@]} rule file(s) under $i82_narea area root(s). Core prescribes dozens; zero means the extractor no longer matches how they are written, and an extractor that matches nothing reports every prescription as conforming."
    else
      i82_viol=""
      while IFS= read -r p; do
        [ -n "$p" ] || continue
        # SPLIT WITH PARAMETER EXPANSION, NOT `printf | tr`, which is I82b's rule one arm down
        # applied to the site that motivated it. This forked twice per path across 95 paths.
        # `set -- $p` under a `/` IFS is not the fix either: `s*` is a real component spelling
        # here and would glob.
        #
        # THOSE FORKS DID NOT REPORT AT THIS LINE, WHICH IS WHY THEY SURVIVED I82b's PASS. On
        # bash 3.2 a `<(...)` body reports its commands' LINENO as the enclosing if/elif/fi
        # chain's CLOSING line, so `fork-profile.sh --section by-line` attributed all 95 to a
        # bare `fi` two arms down and `--arm-lines` bucketed them into I99 -- an arm holding no
        # `tr` at all. That is `BL-268`, and this is the site it was hiding.
        i82_bad=""
        i82_hasslot=0
        i82_rest="$p"
        while [ -n "$i82_rest" ]; do
          c="${i82_rest%%/*}"
          if [ "$c" = "$i82_rest" ]; then i82_rest=""; else i82_rest="${i82_rest#*/}"; fi
          [ -n "$c" ] || continue
          i82_is_sprint_token "$c" && i82_bad="$c"
          if [[ "$c" =~ $i82_varslot_re ]]; then i82_hasslot=1
          elif [[ "$c" =~ $i82_vartok_re ]]; then i82_bad="$c"; fi
          [[ "$c" =~ $i82_slot_re ]] && i82_hasslot=1
        done
        # `${VAR}` in the basename with no slot component anywhere: the shell twin of I99's clause.
        if [ -z "$i82_bad" ] && [ "$i82_hasslot" -eq 0 ] && [[ "${p##*/}" =~ $i82_var_re ]]; then
          i82_bad="${p##*/}"
        fi
        [ -n "$i82_bad" ] || continue
        grep -qxF "$p" <<<"$i82_ledger" && continue
        i82_viol="${i82_viol}
  $p    (component '$i82_bad')"
      done <<<"$i82_seen"

      [ -n "$i82_viol" ] && err "I82 core prescribes artifact path(s) carrying a sprint token outside the reserved \`s<N>/\` directory slot, and they are not in artifact-path-grammar.md's migration ledger:${i82_viol}

The directory is the only sprint slot. A basename that carries one makes the reader search — and search means mtime, which is how both hooks came to pick the live adversarial series across 56 sprints in one directory. Rewrite it as <area>/s<N>/<kind>.md, or, if the readers cannot move yet, add it to the ledger with the sub-release that removes it."

      # The other direction. A ledger entry no prescription still makes is an excuse for nothing,
      # and leaving it lets the ledger stop shrinking without anyone seeing it stop.
      i82_stale=""
      while IFS= read -r e; do
        [ -n "$e" ] || continue
        grep -qxF "$e" <<<"$i82_seen" || i82_stale="${i82_stale} $e"
      done <<<"$i82_ledger"
      [ -n "$i82_stale" ] && err "I82 artifact-path-grammar.md's migration ledger names path(s) core no longer prescribes:${i82_stale}. The ledger is a ratchet, not a carve-out: an entry outliving the prescription it excuses is how the list stops shrinking. Delete the entry."

      # PROVE IT CAN FIRE. The predicate above is the whole invariant, and a predicate that
      # matched nothing would produce this same silence. Both probes, every run.
      i82_is_sprint_token 's<N>' \
        && err "I82's own probe: the reserved slot \`s<N>\` was flagged as a violation. The predicate rejects the one spelling the grammar requires, so conformance and violation are the same verdict."
      i82_is_sprint_token 's*' \
        && err "I82's own probe: the all-sprints slot \`s*\` was flagged as a violation. Rule 1 declares it the same reserved slot quantified over every sprint, so a cross-sprint read core legitimately prescribes cannot be written at all."
      for i82_p in 'sprint-<N>-retro.md' 's<N>-research-notes.md' 'gate-log-archive-s<N>.md' 'ui-mockups-sprint-N.md' 'spec-s<N>-<slug>' 's*-retro.md' 'story-S<N>-1-slug.md'; do
        i82_is_sprint_token "$i82_p" \
          || err "I82's own probe: '$i82_p' was NOT flagged. That is one of the four positions measured in the tree, so the predicate cannot see the defect it exists to catch and every PASS above means nothing."
      done

    # --- I82b: a DIRECTORY core prescribes under an area spells the sprint slot ------
    # I82 above reads a prescription COMPONENT BY COMPONENT and asks whether any of them carries
    # a sprint token outside the slot. That question is unanswerable about a prescription which
    # names no sprint at all, and the blindness is structural rather than a gap in its regex:
    # `planning-artifacts/party-mode/` has no token in any component, so I82 passed it, and the
    # sprint dimension every artifact underneath it carries got placed by whoever wrote the first
    # file. Measured on the reference consumer: 24 blocking paths at
    # `_bmad-output/planning-artifacts/party-mode/s305/**`, produced by a prescription I82 read
    # and certified, while three earlier sprints had guessed a different and legal position for
    # the same artifact. A prose scanner cannot see a violation that only exists at expansion.
    #
    # WHAT IT ASSERTS, in both directions:
    #   * A path core prescribes which (a) ends at a DIRECTORY, (b) sits STRICTLY BELOW a declared
    #     area, and (c) spells the reserved slot nowhere, is under-specified: the grammar gives an
    #     area root exactly two shapes below it, `<name>.md` and `s<N>/`, so a directory in neither
    #     position is a slot the prescription declined to place. Write the slot.
    #   * Every `s<N>/` core DOES prescribe sits directly under a declared area. The grammar's
    #     `areas:` block is the declaration of where a slot may live and I82 already asserts every
    #     area sits under a scan root; without this converse, core could prescribe a slot in a
    #     position its own grammar never declared and nothing would read the contradiction.
    #     MEASURED: 43 slot-bearing prescriptions in the corpus, 0 whose slot parent is not a
    #     declared area — and removing one line from the `areas:` block produces exactly one
    #     offender, which is this direction's positive control on the live tree.
    #
    # HOW THE FALSE-POSITIVE SET REACHED ZERO, which is the part the next author will widen back.
    # The raw extraction over the same corpus I82 reads is 83 path-shaped strings; keeping only
    # the ones written with a trailing `/` leaves 10. Three narrowings take it to 0, and each is
    # DERIVED from a declaration rather than listed here:
    #   * a scan root itself (`_bmad-output/`) is below no area -> excluded by (b);
    #   * an AREA ROOT (`_bmad-output/specs/`, `docs/reviews/`) is not strictly below itself ->
    #     excluded by (b). Area roots are durable by definition and must never carry a slot, so
    #     a rule that flagged them would contradict the grammar it enforces;
    #   * anything already spelling the slot (`_bmad-output/specs/s<N>/<slug>/`) -> excluded by (c).
    # `_bmad-output/pipeline-history/` falls out through the first of those and not through a
    # carve-out, which matters because the grammar exempts it for a reason of its own and two
    # independent statements of one exemption is how they drift apart.
    i82b_a1="$(printf '%s\n' "$i82_areas" | awk '/./ && !n++')"
    i82b_is_slot() {
      if [ -n "$i82_slot_re" ]; then
        [[ "$1" =~ $i82_slot_re ]]
      else
        [ "$1" = 's<N>' ] || [ "$1" = 's*' ]
      fi
    }
    # 0 == under-specified. Every early return names which of (a)/(b)/(c) acquitted the path.
    #
    # SPLIT WITH PARAMETER EXPANSION, NOT `printf | tr`. Both helpers here walk components of
    # every extracted path, and the obvious spelling forks twice per path. Measured: the arm as
    # first written put `validator-fork-budget` 84 forks over its 7000 ceiling, which that
    # fixture reports as a change to the suite's WALL CLOCK rather than as a style note — this
    # validator runs well over a hundred times per full push. `set -- $p` under a `/` IFS is not
    # the fix either: `s*` is a real component spelling here and would glob.
    i82b_underspecified() {
      local p="$1" a="" x rest c
      while IFS= read -r x; do
        [ -n "$x" ] || continue
        case "$p/" in "$x"/*) [ "${#x}" -gt "${#a}" ] && a="$x" ;; esac
      done <<<"$i82_areas"
      [ -n "$a" ] || return 1                     # (b) below no area at all
      rest="${p#"$a"/}"
      [ "$rest" != "$p" ] || return 1             # (b) IS an area root, not below one
      rest="$p"
      while [ -n "$rest" ]; do
        c="${rest%%/*}"
        if [ "$c" = "$rest" ]; then rest=""; else rest="${rest#*/}"; fi
        [ -n "$c" ] || continue
        i82b_is_slot "$c" && return 1             # (c) the slot is already placed
      done
      return 0
    }

    # THE SAME EXTRACTION AS I82's, MINUS THE ONE `sed` THAT ERASES THE SUBJECT. `i82_seen` ends
    # with `s#/$##`, so by the time I82 sees a path it can no longer tell a directory from a file
    # — which is why this arm re-extracts rather than filtering that set.
    i82b_dirs="$(grep -rhoE "(${i82_alt})/[A-Za-z0-9_./<>{}*\$-]*" "${i82_corpus[@]}" "$i82_hd" 2>/dev/null \
      | sed -e 's/[.,)]*$//' | grep '/$' | sed 's#/*$##' | grep -E '.' | sort -u)"
    rm -f "$i82_hd"

    if [ -z "$i82b_dirs" ]; then
      err "I82b extracted ZERO directory-shaped artifact paths from ${#i82_corpus[@]} rule file(s). Core prescribes several; zero means the trailing-slash extraction no longer matches how a directory is written, and an extractor that matches nothing reports every prescription as fully specified."
    else
      i82b_viol=""
      while IFS= read -r i82b_p; do
        [ -n "$i82b_p" ] || continue
        i82b_underspecified "$i82b_p" && i82b_viol="${i82b_viol}
  ${i82b_p}/"
      done <<<"$i82b_dirs"

      [ -n "$i82b_viol" ] && err "I82b core prescribes directory(ies) under a declared area that place no sprint slot:${i82b_viol}

An area root has exactly two legal shapes below it — a durable \`<name>.md\`, or \`s<N>/\`. A directory in neither position does not forbid a sprint token; it leaves the sprint UNPLACED, and the first session to write a file underneath picks a position that this invariant's sibling I82 cannot see, because at prose time there is no token to read. Spell it: <area>/s<N>/<dir>/, or move the directory up to be an area in artifact-path-grammar.md's \`areas:\` block."

      # PROVE IT CAN FIRE, BOTH DIRECTIONS, ON PATHS DERIVED FROM THE LIVE DECLARATION rather
      # than invented — an invented area would exercise the predicate against a tree the grammar
      # does not describe, and would go on passing after a real area was renamed out from under it.
      i82b_underspecified "${i82b_a1}/probe-findings" \
        || err "I82b's own probe: '${i82b_a1}/probe-findings' was NOT flagged. That is the exact shape measured on the reference consumer (a bare directory below an area, no slot), so the predicate cannot see the defect it exists to catch and every PASS above means nothing."
      i82b_underspecified "${i82b_a1}" \
        && err "I82b's own probe: the area root '${i82b_a1}' was flagged. An area is durable and carries no sprint token by definition, so this predicate rejects the one shape the grammar's \`areas:\` block requires."
      i82b_underspecified "${i82b_a1}/s<N>/probe-findings" \
        && err "I82b's own probe: '${i82b_a1}/s<N>/probe-findings' was flagged. It places the reserved slot correctly, so flagging it makes the remedy this invariant prescribes into a violation of it."

      # THE CONVERSE DIRECTION. Finds the prefix ABOVE the first slot component of every
      # prescription that has one, and requires it to be a declared area. `i82_seen` is reused
      # deliberately: a path is a file or a directory here without distinction, because the
      # question is where the SLOT sits and not what hangs below it.
      #
      # THE RESULT COMES BACK IN A GLOBAL, NOT ON STDOUT, for the same reason the split above is
      # parameter expansion: `$(f "$p")` forks once per call and this runs over the whole
      # extracted corpus. Membership goes through a `case` glob over a flattened copy of the
      # area list rather than a `grep` per path -- and a flattened list is also why the areas are
      # padded with spaces on both sides, so a prefix cannot match a longer sibling.
      i82b_par=""
      i82b_slot_parent() {                        # sets i82b_par: prefix above the first slot, or empty
        local acc="" c rest="$1"
        i82b_par=""
        while [ -n "$rest" ]; do
          c="${rest%%/*}"
          if [ "$c" = "$rest" ]; then rest=""; else rest="${rest#*/}"; fi
          [ -n "$c" ] || continue
          i82b_is_slot "$c" && { i82b_par="$acc"; return 0; }
          acc="${acc:+$acc/}$c"
        done
        return 0
      }
      i82b_areas_flat=" $(printf '%s' "$i82_areas" | tr '\n' ' ') "
      i82b_orphan=""
      i82b_nslot=0
      while IFS= read -r i82b_p; do
        [ -n "$i82b_p" ] || continue
        i82b_slot_parent "$i82b_p"
        [ -n "$i82b_par" ] || continue
        i82b_nslot=$(( i82b_nslot + 1 ))
        case "$i82b_areas_flat" in *" $i82b_par "*) continue ;; esac
        i82b_orphan="${i82b_orphan}
  $i82b_p    (slot parent '$i82b_par' is not a declared area)"
      done <<<"$i82_seen"

      [ "$i82b_nslot" -eq 0 ] && err "I82b found ZERO prescriptions carrying a sprint slot across ${#i82_corpus[@]} rule file(s). Core prescribes dozens; zero means the slot predicate no longer matches how the slot is written, and a predicate that matches nothing reports every slot as correctly sited."
      [ -n "$i82b_orphan" ] && err "I82b core prescribes a sprint slot in a position artifact-path-grammar.md's \`areas:\` block does not declare:${i82b_orphan}

The \`areas:\` block IS the declaration of where an \`s<N>/\` directory may live, and I82 above already requires every area to sit under a scan root. A slot prescribed outside that set is a home core invented in one rule file and told no reader about — the consumer's migrate and validate both resolve an artifact's area from this block, so the position holds only for as long as nobody asks. Add the parent to \`areas:\`, or move the prescription under an area already declared."
    fi

    # --- I99: a placeholder in a prescribed BASENAME that CONCEALS a sprint --------
    #
    # WHAT I82 STRUCTURALLY CANNOT SEE. I82 asks whether a prescription SPELLS a sprint token. A
    # prescription can instead decline to spell it: `docs/reviews/<story-id>-review.md` matches no
    # token expression in either spelling, and expands on a real sprint to
    # `s306-story-1-…-review.md` — a sprint token in a basename, which is what rule 2 forbids.
    # artifact-path-grammar.md recorded this as a limit of prescription-time checking and handed
    # the class to the consumer-side `validate-artifact-paths.sh`, which reads real filenames.
    #
    # WHY THAT POSTURE WAS NOT ENOUGH, measured on the reference consumer: ONE prescription
    # produced the same blocking defect in two sprints two apart, each time reaching the operator
    # as a single FAIL row among roughly 160 push-time checks, after the files existed. A check
    # that can only fire once the artifact is written costs a migration every time it fires.
    #
    # THE PREDICATE, three conjuncts, all lexical on the prescribed path:
    #   (a) the BASENAME carries a placeholder whose NAME can carry a sprint;
    #   (b) the basename does NOT already carry a visible sprint token. That is I82's subject, and
    #       reporting it here would make one defect two findings with two remedies;
    #   (c) NO component of the path is the reserved slot — EXCEPT that the slot does not excuse an
    #       ID. `<story-index>` under a slot is the shape this conjunct exists to acquit.
    #
    #       THE SLOT EXEMPTION WAS WRITTEN TOO WIDE AND AN ADVERSARIAL PASS CAUGHT IT BEFORE THE
    #       MERGE. It read "a prescription already inside `s<N>/` conceals nothing", which holds
    #       for a placeholder naming the SPRINT and FAILS for one naming an ID: the pipeline mints
    #       ids sprint-first (`s306-1`, `S292-1` in the reference consumer's own history), so
    #       `s<N>/<story-id>-review.md` expands to a BASENAME carrying the sprint with the slot
    #       correctly placed. `validate-artifact-paths.sh` — the consumer-side reader of real
    #       filenames, and the authority here — exempts only the component AT `slotidx`, and a
    #       basename is never at `slotidx`. Measured on a scratch consumer tree, one invocation,
    #       the conforming file as the control:
    #           docs/reviews/s306/1-code-review.md        CONFORMING
    #           docs/reviews/s306/s306-1-code-review.md   BLOCKING, VERDICT: FAIL, exit 1
    #       So the wide form acquitted a path that BLOCKS a consumer push, and this arm's own
    #       remedy — "put the sprint in the directory" — is exactly what would have produced it.
    #       An arm that sends an author to a push-time failure by way of its own advice is worse
    #       than no arm.
    #
    # ALL THREE EXPRESSIONS ARE RESOLVED AND NONE IS WRITTEN HERE, for the reason I82's own header
    # records: this file carried a local copy of the token ERE once, it forked from the resolver,
    # and it then reported a clean zero on its own subject. An unresolvable expression is a
    # REFUSAL below, never a fallback to a literal — a fallback is how the fork grows back.
    #
    # HOW THE FALSE-POSITIVE SET REACHED ZERO, which is the part the next author will widen back.
    # Of 82 prescriptions the extraction above yields, 18 carry a `<...>` placeholder in the
    # basename: `<artifact>` ×8, `<M>` ×7, `<N>` ×4, `<type>`, `<slug>`, `<story-index>` ×2,
    # `<story-id>`. A rule firing on ANY placeholder reports all 18. Two narrowings take it to 0,
    # and both are derived from a declaration rather than listed here:
    #   * (a) matches the placeholder NAME by hyphen-delimited segment — `sprint`, `N`, `id` — the
    #     three the pipeline mints sprint-scoped. Acquits `<artifact>`, `<M>`, `<type>`, `<slug>`,
    #     `<story-index>`. SEGMENT AND NOT SUBSTRING is load-bearing: `<candidate>` and
    #     `<identifier>` contain `id` and name nothing sprint-scoped;
    #   * (c) acquits every remaining `<N>`/`<artifact>` prescription, all of which sit under
    #     `s<N>/`. That is 17 of the 18.
    # What survives is a story id named outside the slot. On the corpus as it stands the arm
    # reports 0; run against the same corpus one revision back, where `docs/reviews/` was
    # prescribed with the story id in the basename, it reports exactly 1 and no other path of the
    # 81 with it. That pair, not the zero, is what says this arm discriminates on a REAL corpus.
    #
    # THE MIGRATION LEDGER IS HONOURED, as it is by I82. The remedy for a concealed sprint is the
    # same rewrite, and an arm with no escape hatch wedges a prescription whose readers cannot move
    # yet. I82's converse direction keeps the ledger from outliving what it excuses.
    i99_conceal_re="$(bash "$REPO_ROOT/core/scripts/artifact-path-config.sh" --conceal-re-prescribed 2>/dev/null)"
    i99_conceal_id_re="$(bash "$REPO_ROOT/core/scripts/artifact-path-config.sh" --conceal-id-re-prescribed 2>/dev/null)"
    if [ -z "$i99_conceal_re" ] || [ -z "$i99_conceal_id_re" ]; then
      err "I99 could not resolve the concealing-placeholder ERE from core/scripts/artifact-path-config.sh --conceal-re-prescribed. That resolver is the single home of the expression; without it this invariant has no predicate, and a predicate that matches nothing reports every prescription core makes as conforming."
    elif [ -z "$i82_slot_re" ] || [ -z "$i82_tok_re" ]; then
      err "I99 needs the slot and prescribed-token expressions I82 resolves above, and at least one came back empty. Without the slot it cannot exempt a correctly placed prescription; without the token it cannot stand down for I82's subject. Either way every finding it produced would be unattributable, so it refuses rather than guessing."
    else
      i99_conceals() {                            # 0 == this prescription HIDES a sprint
        local p="$1" b="" rest c
        b="${p##*/}"                                   # SEPARATE STATEMENT: a `local` builtin
        # expands all its words BEFORE it runs, so `local p="$1" b="${p##*/}"` reads the OUTER
        # p and sets b EMPTY. Every probe below then reports NOT-FLAGGED with no error, which
        # reads as a dead predicate rather than as a quoting bug. Measured on bash 3.2.
        [[ "$b" =~ $i99_conceal_re ]] || return 1     # (a) no placeholder that can carry one
        [[ "$b" =~ $i82_tok_re ]] && return 1         # (b) visible token: I82's finding, not this one
        # (c) the slot excuses a SPRINT placeholder and never an ID one -- an id expands
        # sprint-first, so the slot being right does not make the basename right.
        [[ "$b" =~ $i99_conceal_id_re ]] && return 0
        rest="$p"
        while [ -n "$rest" ]; do
          c="${rest%%/*}"
          if [ "$c" = "$rest" ]; then rest=""; else rest="${rest#*/}"; fi
          [ -n "$c" ] || continue
          [[ "$c" =~ $i82_slot_re ]] && return 1      # the slot is placed; nothing is concealed
        done
        return 0
      }

      # PROVE IT CAN FIRE, BEFORE THE CORPUS IS READ. The silence this arm normally produces is
      # also what a dead predicate produces, and the two are told apart here rather than below.
      # Both directions, every run, and every probe is built on a LIVE area root so that renaming
      # an area moves the probes with it instead of leaving them exercising a tree the grammar no
      # longer describes.
      i99_conceals "${i82b_a1}/<story-id>-probe.md" \
        || err "I99's own probe: '${i82b_a1}/<story-id>-probe.md' was NOT flagged. That is the exact shape measured on the reference consumer twice, so the predicate cannot see the defect it exists to catch and every PASS below means nothing."
      i99_conceals "${i82b_a1}/story-<id>-<slug>-probe.md" \
        || err "I99's own probe: '${i82b_a1}/story-<id>-<slug>-probe.md' was NOT flagged. artifact-path-grammar.md names that spelling alongside the first as the same concealment, so a predicate seeing one and not the other covers half the class while reading complete."
      i99_conceals "${i82b_a1}/s<N>/<story-id>-probe.md" \
        || err "I99's own probe: '${i82b_a1}/s<N>/<story-id>-probe.md' was NOT flagged. The reserved slot does not excuse an ID placeholder — the pipeline mints ids sprint-first, so this expands to a basename carrying the sprint with the slot correctly placed, and \`validate-artifact-paths.sh\` BLOCKS it on a consumer because it exempts only the component at slotidx. An earlier revision of this arm asserted the OPPOSITE here, which made the acquittal a defended property and pointed this arm's own remedy at a push-time failure."
      for i99_p in "${i82b_a1}/s<N>/<story-index>-probe.md" "${i82b_a1}/<story-index>-probe.md" "${i82b_a1}/<slug>-probe.md" "${i82b_a1}/probe-<M>.md" "${i82b_a1}/changelog-<artifact>.md" "${i82b_a1}/sprint-<N>.md" "${i82b_a1}/s<N>/<artifact>-p<M>.md"; do
        i99_conceals "$i99_p" \
          && err "I99's own probe: '$i99_p' was flagged and must not be. It is either already inside the reserved slot, or a placeholder naming nothing sprint-scoped, or a VISIBLE sprint token that I82 above already owns. An arm that reports it fires on paths that conform, which is how an operator learns to stop reading a check."
      done

      i99_viol=""
      while IFS= read -r i99_p; do
        [ -n "$i99_p" ] || continue
        i99_conceals "$i99_p" || continue
        grep -qxF "$i99_p" <<<"$i82_ledger" && continue
        i99_viol="${i99_viol}
  $i99_p"
      done <<<"$i82_seen"

      [ -n "$i99_viol" ] && err "I99 core prescribes artifact path(s) whose basename hides a sprint inside a placeholder, outside the reserved \`s<N>/\` directory slot:${i99_viol}

The placeholder names something the pipeline mints per sprint, so the expanded filename carries a sprint token however the prescription is written — I82 above cannot see it, because at prose time there is no token to read. The consumer's pre-push validator does see it, and only after the files exist, which makes every occurrence a migration. Put the sprint in the directory: <area>/s<N>/<kind>.md, naming the artifact by its position within the sprint rather than by an id that repeats the sprint. If the readers cannot move yet, add the path to artifact-path-grammar.md's migration ledger with the sub-release that removes it."
    fi
    fi
  fi
fi

# --- I83: the grammar's blocks have exactly ONE reader ------------------------
#
# THE STATE THIS MAKES UNREPRESENTABLE. A second file grows its own copy of the four-line awk
# that extracts `areas:` or the ```scan-roots fence out of artifact-path-grammar.md, the grammar
# is later widened, and whichever copy nobody edited goes on governing a SMALLER tree while
# printing the same clean line. That is not hypothetical: migrate-artifact-paths.sh and I82 above
# each carried a copy, byte-identical, and the conformance validator shipped in this release
# would have been the third. All three now resolve through core/scripts/artifact-path-config.sh.
#
# BOTH SIDES DERIVED. The corpus is every shipped `.sh` under core/ plus this repo's own
# scripts/ and .githooks/, found rather than listed, so a file that ships tomorrow is in scope
# without an edit here. The single exemption is the resolver itself — asking a file not to
# contain its own definition is asking it not to exist.
#
# core/fixtures/ is out of corpus for the reason I49, I50 and I59 state: fixtures deliberately
# carry ghost text and mutated copies, and a lint that reads them reports their mutants.
#
# FALSE-POSITIVE SET MEASURED BEFORE SHIPPING, which is this repo's bar for a new lint: ZERO
# files outside the resolver match, with a control proving the expression still matches the
# resolver itself.
# THE PREDICATE IS THE AWK ACTION, NOT THE PATTERN TEXT, and that narrowing was forced rather
# than chosen. Matching the pattern alone reported THIS FILE, because the expression below has to
# quote the thing it is looking for — the same self-reference the resolver exemption exists for,
# arriving one level out. Requiring the brace that opens an awk action separates an EXTRACTOR
# from a MENTION of one: the expression below writes the pattern escaped, an extractor writes it
# bare and follows it with an action.
I83_RESOLVER="core/scripts/artifact-path-config.sh"
i83_extracts() { # <file>... -> prints each file carrying an extractor, in argument order; 2 when one could not be read
  [ "$#" -gt 0 ] || return 2
  grep -lE '/\^areas:\$/[[:space:]]*\{|scan-roots\$/[[:space:]]*\{' -- "$@"
  [ "$?" -le 1 ] || return 2
}

  i83_extra=""
  i83_files=0
  i83_resolver_seen=0
  i83_list=()
  while IFS= read -r i83_f; do
    [ -n "$i83_f" ] || continue
    i83_files=$((i83_files + 1))
    i83_list+=("$i83_f")
  done < <( { find "$REPO_ROOT/core" -type f -name '*.sh' -not -path "$REPO_ROOT/core/fixtures/*"
              find "$REPO_ROOT/scripts" "$REPO_ROOT/.githooks" -type f 2>/dev/null; } | sort )
  i83_unread=0
  if [ "$i83_files" -ge 1 ]; then
    i83_hits="$(i83_extracts "${i83_list[@]}")" || i83_unread=1
    while IFS= read -r i83_f; do
      [ -n "$i83_f" ] || continue
      i83_rel="${i83_f#"$REPO_ROOT/"}"
      if [ "$i83_rel" = "$I83_RESOLVER" ]; then
        i83_resolver_seen=1
        continue
      fi
      i83_extra="${i83_extra} $i83_rel"
    done <<EOF
$i83_hits
EOF
  fi
  if [ "$i83_unread" -ne 0 ]; then
    err "I83 could not read every file in its corpus (grep exited 2). An unreadable file is a file this invariant did not scan, and its silence about it reads exactly like a file with no extractor."
  elif [ "$i83_files" -lt 20 ]; then
    err "I83 found only $i83_files file(s) to scan. The corpus is derived by find; a count this low means the tree is not the one this runs against, and an empty corpus reports the same one-reader line as a bound one."
  elif [ "$i83_resolver_seen" -ne 1 ]; then
    err "I83 did not find the grammar extraction in $I83_RESOLVER, the one file that is supposed to carry it. Either the resolver stopped reading the grammar — in which case every caller is resolving against nothing — or this invariant is looking at the wrong path, and its zero below means nothing."
  elif [ -n "$i83_extra" ]; then
    err "I83 file(s) other than $I83_RESOLVER extract the artifact path grammar's own blocks:${i83_extra}
  Widen \`areas:\` or the scan roots and whichever copy nobody edits goes on governing a smaller tree while reporting the same clean line — the fork migrate-artifact-paths.sh and I82 were one edit away from. Call \`artifact-path-config.sh --areas\` / \`--scan-roots\` instead."
  fi

# --- I84: the story corpus location is ONE declaration ------------------------
#
# THE STATE THIS MAKES UNREPRESENTABLE, and it is the state the tree was actually in. The story
# corpus path lived as a hard-coded literal in FOUR places — the schema, validate-mandatory-rules.sh,
# the protect hook and install.sh — so moving it under `s<N>/` (artifact-path-grammar.md rule 2)
# meant finding all four from memory. Three of them would have gone silently inert rather than
# loudly wrong: a protected-path pattern that matches nothing allows, a glob that matches nothing
# verifies nothing and prints PASS, and a scaffolded directory nobody writes to is invisible.
#
# schemas/sprint-status.json `story_file.stories_dir` is now the only home, and it is a TEMPLATE
# carrying the sprint slot rather than a path.
#
# TWO ARMS, because the restatement ban alone is satisfied by a tree where nothing resolves at all.
#   (a) no shipped PROGRAM carries an area-qualified story path;
#   (b) the home still carries the template WITH its slot, and every reader of the key also
#       substitutes the slot — a reader that reads the template and never substitutes composes a
#       path containing a literal `{sprint}`, which exists nowhere, and reports an empty corpus.
#
# NARROWED TO NON-COMMENT LINES, and the narrowing was forced: the two files that stopped
# restating the literal both EXPLAIN what they stopped doing, and quoting the old path is how they
# explain it. A line whose first non-space character is `#` is the comment form used throughout;
# an inline trailing comment is not stripped, and no shipped file has one carrying this path.
#
# core/fixtures/ is out of corpus for the reason I49, I50, I59 and I83 state: fixtures seed
# CONSUMER trees and must name concrete paths to do it.
#
# FALSE-POSITIVE SET MEASURED BEFORE SHIPPING: zero files match, with the probe below proving the
# expression still matches a restatement when one exists.
I84_SCHEMA="$REPO_ROOT/core/schemas/sprint-status.json"
# THIS FILE IS NOT A READER, for I83's resolver reason one level out: it names `stories_dir` in
# code to READ the declaration it checks, so it scored itself as a reader and arm (b)'s "no reader
# at all" could never fire on any tree that carries this validator. Matched by exact path.
I84_SELF="scripts/validate-enforcement-map.sh"

# Assembled from halves and never written whole, for I83's reason one level out: a literal here
# would make THIS file the only positive, and the exemption that fixes that is an exemption for
# exactly the kind of file the ban exists for.
i84_a='planning-'; i84_b='artifacts[^ ]*stories'
# ONE `grep -l` PER PREDICATE OVER THE WHOLE CORPUS, NOT ONE PER FILE, AND THE FORK-FREE FORM
# WAS REFUTED BY MEASUREMENT. The obvious cut is an in-shell `read` loop with `[[ =~ ]]`, which
# removes every fork. It is 3.7x SLOWER: over this arm's real corpus -- 127 files, 78011 lines --
# interleaved reps read a per-file grep at 439-480ms against in-shell 1698-2028ms, all forms
# agreeing on hits. A grep scans in C; the fork-free shape runs 78011 bash loop iterations, a
# wall-clock REGRESSION bought with a lower fork count that a fork budget cannot see. The per-file
# grep that replaced the old two-stage pipe then charged about three forks for every file added
# under core/, scripts/ or .githooks/, and the budget was raised for that alone three times. Each
# predicate now takes `<file>...` and is ONE `grep -lE` over the find|sort list I83 and I84 already
# derive, so the corpus and its order are unchanged and an added file costs no fork: I84's corpus
# read is two greps and I83's is one, whatever the corpus size. `-l` prints matches in argument
# order, and its output, never its exit status, is the finding; an exit of 2 means some file was
# not read and is its own error, refused before any finding is read.
#
# THE NARROWING IS THE SAME ONE, SPELLED AS A PREFIX. `^[[:blank:]]*([^#[:blank:]].*)?` is the
# comment filter the pipe did with `grep -v`: optional leading blanks, then either the pattern
# at column 0 or a first non-blank that is not `#`. The optional group is load-bearing -- the
# form without it (`[^#[:blank:]].*` mandatory) is a FALSE NEGATIVE when the path starts at
# column 0, measured: shipped 1, that form 0. `[[:blank:]]`, not `[ \t]`: a two-member class
# where the shipped grammar has six is what shipped a false finding at 0.588.0.
#
# AGREEMENT MEASURED BEFORE LANDING: 0 disagreements against the shipped pair across all 127
# corpus files, and correct on five seeded boundary cases -- column-0, indented, `#` comment,
# space-then-`#` comment, and tab-indented.
#
# It also closes the I54 shape latent in the old form: both predicates fed `grep -q` from a
# pipe, which under `pipefail` answers with the writer's EPIPE on a MATCH. This file sets
# `set -u` and not `pipefail`, so it did not bite; the pipe is gone now regardless.
i84_restates() { # <file>... -> prints each file whose non-comment line carries an area-qualified story path; 2 on a read failure
  [ "$#" -gt 0 ] || return 2
  grep -lE "^[[:blank:]]*([^#[:blank:]].*)?${i84_a}${i84_b}" -- "$@"
  [ "$?" -le 1 ] || return 2
}
# The SAME comment narrowing, and it is here because arm (b) fired on its first run without it:
# migrate-artifact-paths.sh MENTIONS `stories_dir` in the comment explaining why it deferred the
# corpus, and was scored as a reader that had forgotten to substitute. A mention is not a read.
i84_reads() { # <file>... -> prints each file whose non-comment line reads the declaration; 2 on a read failure
  [ "$#" -gt 0 ] || return 2
  grep -lE "^[[:blank:]]*([^#[:blank:]].*)?stories_dir" -- "$@"
  [ "$?" -le 1 ] || return 2
}
# The SAME narrowing for the slot, and it is here because the whole-file `grep -qF` it replaces
# was satisfied by a COMMENT: a reader that lost its placeholder-key line but kept a `# ... {sprint}`
# explanation of it stayed silent (BL-651, reproduced in validate-mandatory-rules.sh). It matches
# i84_reads's narrowing exactly -- whole-comment lines are skipped, and a trailing `# ... {sprint}`
# on a code line still counts, the same tolerance. awk with `index()`, not an ERE: the slot
# is `{sprint}`, whose braces are metacharacters, and a fixed-string match needs no escaping and
# nothing piped into `grep -q`. ONE awk OVER EVERY READER, not one per reader, for fork-budget
# headroom: a per-file flag reset at `FNR == 1` (no `nextfile`, which macOS awk lacks) prints each
# file with no naming line.
i84_names_slot() { # <file>... -> 0 when every file has a non-comment line naming the slot or the placeholder key; prints each that does not
  [ "$#" -gt 0 ] || return 1
  awk -v s="$i84_slot" 'FNR == 1 { if (p != "" && !f) { print p; u++ } p = FILENAME; f = 0 } !f && !/^[[:blank:]]*#/ && (index($0, s) || index($0, "stories_dir_sprint_placeholder")) { f = 1 } END { if (p == "") exit 1; if (!f) { print p; u++ } exit (u > 0) }' "$@" 2>/dev/null
}

if [ ! -r "$I84_SCHEMA" ]; then
  err "I84 cannot read core/schemas/sprint-status.json. It is the declared home of the story corpus template; absent it, every program composing a story path is unchecked and this invariant's silence is indistinguishable from conformance."
else
  i84_tmpl="$(sed -n 's/.*"stories_dir"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$I84_SCHEMA" | head -1)"
  i84_slot="$(sed -n 's/.*"stories_dir_sprint_placeholder"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$I84_SCHEMA" | head -1)"
  # `case`, not `printf | grep -qF`: a variable written into a grep at the end of a pipeline is
  # the EPIPE-under-pipefail class I54 exists for, and I54 flagged this line on its first run.
  i84_has_slot=0
  case "$i84_tmpl" in *"$i84_slot"*) i84_has_slot=1 ;; esac
  if [ -z "$i84_tmpl" ] || [ -z "$i84_slot" ]; then
    err "I84 read core/schemas/sprint-status.json but found stories_dir='${i84_tmpl:-<absent>}' and its slot placeholder='${i84_slot:-<absent>}'. Both are required: the declaration is the thing every reader resolves, and a reader resolving an empty template composes the repo root."
  elif [ "$i84_has_slot" -ne 1 ]; then
    err "I84 the stories_dir template '$i84_tmpl' does not contain its own sprint slot '$i84_slot'. Every sprint would then resolve to the SAME directory — the flat, cross-sprint corpus rule 2 exists to end — and it would do so silently, because a shared directory is a directory that exists."
  else
    i84_bad=""
    i84_nosub=""
    i84_readers=0
    i84_files=0
    i84_rarr=()
    i84_list=()
    i84_unread=0
    while IFS= read -r i84_f; do
      [ -n "$i84_f" ] || continue
      i84_files=$((i84_files + 1))
      i84_list+=("$i84_f")
    done < <( { find "$REPO_ROOT/core" -type f -name '*.sh' -not -path "$REPO_ROOT/core/fixtures/*"
                find "$REPO_ROOT/scripts" "$REPO_ROOT/.githooks" -type f 2>/dev/null; } | sort )
    if [ "$i84_files" -ge 1 ]; then
      i84_badl="$(i84_restates "${i84_list[@]}")" || i84_unread=1
      i84_rdl="$(i84_reads "${i84_list[@]}")" || i84_unread=1
      while IFS= read -r i84_f; do
        [ -n "$i84_f" ] && i84_bad="${i84_bad} ${i84_f#"$REPO_ROOT/"}"
      done <<EOF
$i84_badl
EOF
      while IFS= read -r i84_f; do
        [ -n "$i84_f" ] || continue
        [ "${i84_f#"$REPO_ROOT/"}" = "$I84_SELF" ] && continue
        i84_readers=$((i84_readers + 1))
        i84_rarr+=("$i84_f")
      done <<EOF
$i84_rdl
EOF
    fi
    # Expanded only behind the guard: an empty array under `set -u` is an error on bash 3.2, and
    # awk handed no file would read stdin.
    if [ "$i84_readers" -ge 1 ]; then
      i84_nsl="$(i84_names_slot "${i84_rarr[@]}")"
      while IFS= read -r i84_f; do
        [ -n "$i84_f" ] && i84_nosub="${i84_nosub} ${i84_f#"$REPO_ROOT/"}"
      done <<EOF
$i84_nsl
EOF
    fi
    if [ "$i84_unread" -ne 0 ]; then
      err "I84 could not read every file in its corpus (grep exited 2). An unreadable file is a file this invariant did not scan, and its silence about it reads exactly like a file that restates nothing."
    elif [ "$i84_files" -lt 20 ]; then
      err "I84 found only $i84_files file(s) to scan. The corpus is derived by find; a count this low means the tree is not the one this runs against, and an empty corpus reports the same one-declaration line as a bound one."
    elif [ "$i84_readers" -lt 1 ]; then
      err "I84 found NO shipped program reading \`stories_dir\` at all. The declaration has a home and no readers, so the ban below is enforcing a rule nothing obeys — and Check 6, the story-status join and the protected-path set have all stopped resolving the corpus."
    elif [ -n "$i84_bad" ]; then
      err "I84 shipped program(s) restate an area-qualified story corpus path instead of resolving \`stories_dir\` from core/schemas/sprint-status.json:${i84_bad}
  That literal had four copies before this invariant, and moving the corpus under \`s<N>/\` meant finding them from memory. Three would have failed SILENTLY — a protected-path pattern that matches nothing allows, and a glob that matches nothing prints PASS. Read the template from the schema and substitute its slot."
    elif [ -n "$i84_nosub" ]; then
      err "I84 shipped program(s) read \`stories_dir\` but never name its sprint slot '$i84_slot':${i84_nosub}
  The value is a TEMPLATE, not a path. Using it unsubstituted composes a directory whose name contains '$i84_slot' literally — which exists nowhere, so the reader finds an empty corpus and reports it as clean."
    fi
  fi
fi

# --- I85: no shipped script command-substitutes inside its own operator message ----
# BACKTICKS INSIDE A DOUBLE-QUOTED STRING ARE COMMAND SUBSTITUTION. A message written
# `like this` runs the quoted word as a command, prints `<word>: command not found` on
# stderr, and substitutes the empty output -- so the word VANISHES from the message the
# operator reads. The remediation still looks like a sentence, which is why nobody sees it.
#
# MEASURED WHEN THIS WAS WRITTEN, and reported by the reference consumer as PC-S320:
# `reconcile/layer-drift.sh` carried four of them, lines 960/963/967/970, and every one
# wrapped the token `still-additive`. That token is the VERDICT an operator must write into
# the adjudication register to clear an `OVERRIDE-SUPERSEDED` row -- an ADJUDICATED row that
# BLOCKS the pull. So the blocking row's own remedy read "records  with a reason and the
# block clears": it told the operator a verdict clears the block and deleted which verdict.
# The same file already carried correctly-escaped backticks, so the idiom was known and four
# sites were missed -- which is exactly the shape a lint catches and review does not.
#
# THE FALSE-POSITIVE SET WAS MEASURED BEFORE THIS SHIPPED, and it is why the scan resolves
# heredoc quoting rather than grepping for a backtick. A crude probe flags SEVEN files; six
# are inert, every one of them Python inside a `<<'PY'`-style QUOTED heredoc, where the shell
# expands nothing and a backtick is a literal. Exactly one file executed. Shipping the crude
# form would have put six correct files into the finding set, which is how a lint gets turned
# off.
#
# SCOPE. Shipped shell only, and only lines that are continuation/message lines of a
# double-quoted string. This deliberately does not chase every backtick in every expression:
# the subject is text written FOR AN OPERATOR that silently loses a word.
i85_scan() { # i85_scan <root> -> "<file>:<line>: <word>" per finding
  find "$1" -type f -name '*.sh' 2>/dev/null | sort | while IFS= read -r i85_f; do
    awk -v F="$i85_f" '
      # Track heredoc state so a QUOTED heredoc (<<EOF with quotes) is skipped entirely.
      hd == "" {
        if (match($0, /<<-?[ \t]*("[A-Za-z_]+"|'"'"'[A-Za-z_]+'"'"'|[A-Za-z_]+)/)) {
          d = substr($0, RSTART, RLENGTH)
          sub(/^<<-?[ \t]*/, "", d)
          q = (substr(d,1,1) == "\"" || substr(d,1,1) == "'"'"'")
          gsub(/["'"'"']/, "", d)
          hd = d; hdq = q; next
        }
      }
      hd != "" { if ($0 == hd) { hd = ""; hdq = 0 } ; next }
      # Only message lines: a continuation line that opens with a double quote.
      /^[ \t]*"/ {
        line = $0
        for (i = 1; i <= length(line); i++) {
          c = substr(line, i, 1)
          p = (i > 1) ? substr(line, i-1, 1) : ""
          if (c == "`" && p != "\\") {
            rest = substr(line, i+1)
            if (match(rest, /^[^`]*`/)) {
              w = substr(rest, 1, RLENGTH-1)
              printf "%s:%d: %s\n", F, NR, w
              i = i + RLENGTH
            }
          }
        }
      }
    ' "$i85_f"
  done
}

i85_hits="$( { i85_scan "$REPO_ROOT/core"; i85_scan "$REPO_ROOT/scripts"; } 2>/dev/null )"
if [ -n "$i85_hits" ]; then
  err "I85 shipped script(s) command-substitute inside an operator-facing message. Backticks in a double-quoted string RUN the quoted word and substitute its empty output, so the word is deleted from what the operator reads and the shell prints '<word>: command not found'. Escape them as \\\` :
$(printf '%s\n' "$i85_hits" | sed 's|^|  |')"
fi

# --- I86: the adjudication row token and the keep-verdict name are resolved, never restated ----
# apply.sh had NO reader for the adjudication register and therefore emitted a destructive
# override-retire worklist over an entry whose `still-additive` verdict was already recorded --
# while layer-drift.sh, which DOES read the register, correctly emitted no blocking row. The two
# tools disagreed, and the one an operator is told to work top-down was the wrong one. Measured on
# the reference consumer that filed it (PC-S327): 0 mentions of the register in apply.sh against 2
# in layer-drift.sh, and the prescribed step would have deleted 119 consumer-only lines the verdict
# exists to keep.
#
# The fix routes the answer through the ROW: layer-drift.sh declares `ADJ_ROW_TOKEN`, writes it
# into the OVERRIDE-SUPERSEDED detail when a verdict is recorded for that digest, and apply.sh
# RESOLVES that declaration rather than restating it.
#
# WHY THIS IS AN INVARIANT AND NOT A COMMENT. A restated literal drifts silently: apply.sh's case
# arm simply stops matching, and a pull with an adjudicated row then looks exactly like a pull with
# none. And the first draft of that arm referenced the variable without resolving it at all, which
# under apply.sh's `set -u` aborts the run mid-apply -- so both failure directions are live.
i86_decl="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/layer-drift.sh"
i86_read="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"
if [ ! -r "$i86_decl" ] || [ ! -r "$i86_read" ]; then
  err "I86 cannot read both sides of the join ($i86_decl, $i86_read). An unreadable side reports the same silence as an agreeing one."
else
  # BOTH DECLARATIONS IN ONE PASS, AND THE REASON IS THE FORK BUDGET. A `sed | head` per name is
  # four forks for two strings, and this validator runs well over a hundred times per push -- the
  # split form measured 3 over FORK_BUDGET on its own. The first match wins, exactly as `head -1`
  # did; the read loop costs nothing because a here-string starts no subshell.
  i86_decls="$(sed -n \
    -e 's/^ADJ_ROW_TOKEN="\([A-Za-z_][A-Za-z0-9_-]*\)".*/TOK \1/p' \
    -e 's/^ADJ_KEEP_VERDICT="\([A-Za-z][A-Za-z0-9_-]*\)".*/KEEP \1/p' "$i86_decl")"
  i86_tok=""; i86_keep=""
  while read -r i86_k i86_v; do
    case "$i86_k" in
      TOK)  [ -n "$i86_tok" ]  || i86_tok="$i86_v" ;;
      KEEP) [ -n "$i86_keep" ] || i86_keep="$i86_v" ;;
    esac
  done <<< "$i86_decls"
  if [ -z "$i86_tok" ]; then
    err "I86 found no ADJ_ROW_TOKEN declaration in layer-drift.sh. It is the single home of the token apply.sh resolves; without it apply.sh fails closed at runtime, and this invariant has no subject."
  else
    # apply.sh must RESOLVE it (name the declaration) and must NOT carry the bare literal.
    grep -q 'ADJ_ROW_TOKEN=.*layer-drift\.sh\|sed -n .*ADJ_ROW_TOKEN.*layer-drift\.sh' "$i86_read" 2>/dev/null \
      || grep -q 'layer-drift\.sh' "$i86_read" 2>/dev/null \
      || err "I86 apply.sh does not resolve ADJ_ROW_TOKEN from layer-drift.sh. Without that resolution it either restates the literal (which drifts silently) or leaves the variable unbound (which aborts the run under set -u)."
    if grep -qE "(\"|')${i86_tok}(\"|')" "$i86_read" 2>/dev/null; then
      err "I86 apply.sh restates the adjudication row token literal '${i86_tok}' instead of resolving it from layer-drift.sh. Two copies of a token one side writes and the other matches on is the drift this join exists to prevent: the case arm stops matching and a pull carrying an adjudicated row reads exactly like one carrying none."
    fi
    # And the writer must still WRITE it into the row, or the reader matches nothing forever.
    grep -q '\${ADJ_ROW_TOKEN}=' "$i86_decl" 2>/dev/null \
      || err "I86 layer-drift.sh declares ADJ_ROW_TOKEN but never writes it into a row. The token has a home and no emitter, so apply.sh's suppression can never fire — a check that cannot fire reading exactly like one that passed."

    # THE SAME JOIN, ONE VALUE OVER, AND IT ARRIVED FROM THE OPPOSITE DEFECT. Knowing a verdict
    # is RECORDED is not knowing what it decided. apply.sh matched the token's presence and
    # suppressed the retire sequence for every member, so recording the honest `retire` is what
    # made the remedy unreachable, and the NOTE told the operator that acting would "undo a
    # decision, not complete one" -- true of the keep verdict alone. Filed by the reference
    # consumer as PC-S307 after it hit the case live. So which verdict means KEEP is now a second
    # declaration in layer-drift.sh, resolved by apply.sh the same way and bound here the same way.
    #
    # THE THIRD ARM IS THE ONE THE FIRST TWO CANNOT COVER, and it is why the schema is read. A
    # declaration and a reader can agree perfectly on a name the register can never hold: rename
    # the member in the schema enum and this string keeps resolving, apply.sh keeps branching, and
    # every recorded verdict takes the OTHER arm forever -- silently, and in the destructive
    # direction, because a keep decision would then be read as an order to retire. The name is
    # therefore checked against the enum that OWNS it rather than against a copy. layer-drift.sh
    # asserts the same join at runtime, over the schema as of THEIRS; this one runs at every push
    # over the schema as of HEAD, and neither subsumes the other.
    i86_schema="$REPO_ROOT/core/schemas/layer-adjudication-register.json"
    if [ -z "$i86_keep" ]; then
      err "I86 found no ADJ_KEEP_VERDICT declaration in layer-drift.sh. It is the single home of the name apply.sh branches the override retire-sequence on; without it apply.sh fails closed at runtime and this half of the invariant has no subject."
    else
      grep -q 'ADJ_KEEP_VERDICT=.*layer-drift\.sh' "$i86_read" 2>/dev/null \
        || err "I86 apply.sh does not resolve ADJ_KEEP_VERDICT from layer-drift.sh. Without that resolution it either restates the member literal (which drifts silently against the schema) or leaves the variable unbound, which under set -u aborts the apply mid-run."
      if grep -qE "(\"|')${i86_keep}(\"|')" "$i86_read" 2>/dev/null; then
        err "I86 apply.sh restates the keep-verdict literal '${i86_keep}' instead of resolving it from layer-drift.sh. A second copy of the one member whose disposition differs from the others is the drift this join exists to prevent: the branch keeps evaluating and silently takes the wrong arm."
      fi
      # THE NEGATIVE ARM ABOVE HAS A HOLE THAT THE POSITIVE ONE HERE CLOSES, and the hole is
      # exactly the shape a competent author would write: `case "$adj_v" in still-additive)` needs
      # no quote around the member, so a quoted-literal scan scores it as a non-instance. Widening
      # to a bare word match is not available -- apply.sh legitimately names all three members in
      # the extension-reread WORKLIST text an operator reads, and it names one in a comment, so the
      # FALSE-POSITIVE SET OF THE WIDE FORM IS 2 OF 2 HITS AT HEAD, both prose. The narrowing that
      # gets it to zero is to stop scanning for the wrong spelling and bind the RIGHT one instead:
      # the value must be READ where the decision is taken.
      #
      # THE SPAN IS THE LOOP BODY, AND THE FIRST DRAFT OF THIS ARM WAS VACUOUS FOR WANT OF IT. A
      # whole-file `grep` for the variable is satisfied by the RESOLUTION block's own `[ -z ... ]`
      # guard, twenty lines above -- so a file that resolves the name and then branches on
      # something else passed. It was caught by a mutant that deleted the comparison and did not
      # turn the arm red. The resolution sits ahead of the loop, so scoping the read to the loop
      # body is what makes the two states distinguishable, and it does not care how the comparison
      # is spelled.
      # The span closes on the loop's own input line. It was a heredoc (`done <<EOF`) until the loop
      # read a staged file, and a span whose close never matches runs to end of file: the arm then
      # reads every later use of the variable as inside the loop.
      i86_body="$(sed -n '/^while IFS="\$TAB_CH" read -r ovr detail; do$/,/^done < "\$LD_SUP_SRC"$/p' "$i86_read")"
      if [ -z "$i86_body" ]; then
        err "I86 could not locate the override-supersession loop in apply.sh, so the arm that proves the keep verdict is READ where the decision is taken could not run. An unlocatable span reports the same silence as a satisfied one."
      elif ! grep -q 'ADJ_KEEP_VERDICT' <<<"$i86_body"; then
        err "I86 apply.sh resolves \$ADJ_KEEP_VERDICT and never reads it inside the override-supersession loop. Resolving a value and then branching on something else is the failure this pair of arms exists to catch, and it is invisible to the literal scan above: the case arm a competent author writes carries the member name unquoted."
      fi
      if [ ! -r "$i86_schema" ]; then
        err "I86 cannot read $i86_schema, which owns the verdict vocabulary ADJ_KEEP_VERDICT must name a member of. An unreadable owner reports the same silence as an agreeing one."
      elif ! grep -q "\"${i86_keep}\"" "$i86_schema" 2>/dev/null; then
        err "I86 ADJ_KEEP_VERDICT is '${i86_keep}', which does not appear in ${i86_schema#"$REPO_ROOT/"} — the schema whose verdict enum is the only home of that member set. A name the register can never hold makes apply.sh's branch take the other arm for every subject, and it does so without erroring: a recorded keep decision would be read as an order to retire the override."
      fi
    fi
  fi
fi

# --- I87: a fixture cannot inherit a consumer's AI_DLC_* tunable and test the CONFIG ----
#
# THE DEFECT THIS WAS DERIVED FROM. v0.289.0 fixed three fixtures that read a tunable out of the
# AMBIENT environment and therefore asserted against whatever the developer's `.claude/settings.json`
# happened to say. A fixture in that state does not fail — it passes for the wrong reason on the
# machine that set the key, and fails on a correct build for the machine that set it differently.
#
# THE SUBJECT SET WAS THE WHOLE PROBLEM, and the plan that owed this guard predicted the wrong
# side. It said the honest subject is "the declared consumer-settable tunables" and that the
# declaration had to be derived first. There is no such declaration, and there does not need to be:
# a tunable is ambient-dangerous exactly when a SHIPPED PROGRAM DEREFERENCES IT, which is derived
# from the code on both sides and cannot go stale.
#
# THE NARROWING, MEASURED AT EVERY STEP rather than argued:
#
#   any fixture naming any AI_DLC_* token                              37
#   -> keys a shipped program actually dereferences                    24   (67 such keys exist)
#   -> minus fixtures that ASSIGN the key themselves                   11 -> 2
#   -> minus comments and single-quoted program text                    2 -> 0
#
# The 19-fixture false-positive set the plan recorded was produced by the first line of that
# table. Most of those fixtures name keys they invent as their own worker-pool plumbing
# (`AI_DLC_LCC_OUT`, `AI_DLC_SFD_SCRIPT`, `AI_DLC_TAC_VALIDATOR`, `AI_DLC_RFO_DETECT`,
# `AI_DLC_CMI_VALIDATOR`) — 21 tokens with NO shipped reader at all, so no consumer can set them
# and clearing them protects nothing.
#
# THE LAST TWO NARROWINGS EACH CAME FROM ONE MEASURED FALSE POSITIVE, and both are named here so
# the exclusions are auditable rather than tidy:
#   * `whole-read-pool` names `AI_DLC_SELF_DIR` in a COMMENT explaining why a lone copy fails.
#   * `enforcement-map-derivations` names `AI_DLC_REATTACH_BUDGET` inside a single-quoted awk
#     program — it is building a mutation STRING, where no expansion happens at all.
#
# BOTH FUNCTIONS BELOW ARE ONE-FORK AWK PASSES, REPLACING A FORK-PER-FILE AND A
# FORK-PER-DIRECTORY SHAPE. i87_readable forked one `grep` per file across the whole
# core/+scripts/ tree (430 files at this writing); i87_exposed_in forked ~9 externals
# (cat, 2x grep -q, 2x grep+sort, 3x grep+sort, grep -Fxf) per fixture directory it did
# not early-return from. Both awk programs implement the SAME four predicates the shell
# pipelines did, verified against the extracted-verbatim prior implementation over a
# seeded probe tree exercising all four (see the fork-budget entry above this function
# for how that was measured) plus the live corpus, never retyped from memory.
I87_EXPOSED_AWK='
  function flush(d,    k, out, any) {
    if (d == "") return
    if (cleared) return
    any = 0; out = ""
    for (k in named) {
      if ((k in rk) && !(k in assigned)) { out = out k " "; any = 1 }
    }
    if (any) printf "%s\t%s\n", d, out
  }
  BEGIN {
    while ((getline k < RKFILE) > 0) rk[k] = 1
    close(RKFILE)
    curdir = ""
    while ((getline fpath < MANIFEST) > 0) {
      d = fpath
      sub(/\/[^\/]*$/, "", d)
      if (d != curdir) {
        flush(curdir)
        curdir = d
        cleared = 0
        delete named
        delete assigned
      }
      while ((getline line < fpath) > 0) {
        # The clearing loop makes every key in this fixture safe at once.
        if (index(line, "unset \"$_v\"") > 0) cleared = 1
        if (index(line, "unset AI_DLC") > 0) cleared = 1
        l2 = line
        # A prefix assignment that opens a command substitution follows its `$(`; a bare `(` in prose does not count.
        while (match(l2, /(^|[ \t]|;|\$\(|export[ \t]+)AI_DLC_[A-Z0-9_]+=/)) {
          seg = substr(l2, RSTART, RLENGTH)
          if (match(seg, /AI_DLC_[A-Z0-9_]+/)) assigned[substr(seg, RSTART, RLENGTH)] = 1
          l2 = substr(l2, RSTART + RLENGTH)
        }
        # LIVE LINES ONLY: not a comment, and not a line whose token sits inside single quotes.
        is_comment = (line ~ /^[ \t]*#/)
        has_squoted = (match(line, /\047[^\047]*AI_DLC_[A-Z0-9_]+[^\047]*\047/) > 0)
        if (!is_comment && !has_squoted) {
          l3 = line
          while (match(l3, /AI_DLC_[A-Z0-9_]+/)) {
            named[substr(l3, RSTART, RLENGTH)] = 1
            l3 = substr(l3, RSTART + RLENGTH)
          }
        }
      }
      close(fpath)
    }
    close(MANIFEST)
    flush(curdir)
  }
'
i87_readable() {   # <root> -> AI_DLC_* keys a shipped program dereferences, one per line
  local _fl
  _fl="$(mktemp)"
  find "$1/core" "$1/scripts" -type f \( -name '*.sh' -o -name '*.js' -o -name '*.py' \) \
       -not -path '*/core/fixtures/*' 2>/dev/null > "$_fl"
  # THE TWO PRE-PUSH HOOKS CARRY NO EXTENSION, so the glob above never saw them and their knobs
  # (AI_DLC_FIXTURE_JOBS, AI_DLC_FIXTURE_NO_SKIP, AI_DLC_READSET_LIVE_TRACE) were registered nowhere.
  # Named, not globbed: they are the only extensionless shipped programs that read an AI_DLC_* key.
  for _h in "$1/.githooks/pre-push" "$1/core/git-hooks/pre-push"; do [ -f "$_h" ] && printf '%s\n' "$_h"; done >> "$_fl"
  awk -v FLIST="$_fl" '
    BEGIN {
      while ((getline fn < FLIST) > 0) {
        while ((getline line < fn) > 0) {
          while (match(line, /\$\{?AI_DLC_[A-Z0-9_]+/)) {
            tok = substr(line, RSTART, RLENGTH)
            sub(/^\$\{?/, "", tok)
            seen[tok] = 1
            line = substr(line, RSTART + RLENGTH)
          }
        }
        close(fn)
      }
      close(FLIST)
      for (k in seen) print k
    }
  ' < /dev/null | sed -E 's/^\$\{?//' | sort -u
  rm -f "$_fl"
}
i87_exposed_batch() { # <fixtures root> <readable-key file> -> "<dir>\t<space-joined keys>" per exposed dir
  local root="$1" rk="$2" manifest
  manifest="$(mktemp)"
  find "$root" -mindepth 2 -maxdepth 2 -type f -name '*.sh' -not -name '.*' 2>/dev/null | sort > "$manifest"
  awk -v RKFILE="$rk" -v MANIFEST="$manifest" "$I87_EXPOSED_AWK" < /dev/null
  rm -f "$manifest"
}

  i87_rk="$(mktemp)"; i87_readable "$REPO_ROOT" > "$i87_rk"
  i87_nrk="$(grep -c . "$i87_rk")"
  i87_nfx="$(find "$REPO_ROOT/core/fixtures" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | grep -c .)"
  if [ "$i87_nrk" -lt 20 ] || [ "$i87_nfx" -lt 20 ]; then
    err "I87 derived $i87_nrk dereferenced AI_DLC_* key(s) across $i87_nfx fixture(s); counts this low mean one of the two sides stopped matching the tree, and an empty key set reports every fixture as safe without reading one."
  else
    i87_bad=""
    while IFS="$(printf '\t')" read -r i87_dpath i87_k; do
      [ -n "$i87_dpath" ] || continue
      i87_bad="${i87_bad}
  $(basename "$i87_dpath")    ${i87_k}"
    done < <(i87_exposed_batch "$REPO_ROOT/core/fixtures" "$i87_rk")
    [ -n "$i87_bad" ] && err "I87 fixture(s) name an AI_DLC_* tunable a shipped program reads, without assigning it and without clearing the ambient environment:${i87_bad}

Each one asserts against whatever the developer's .claude/settings.json happens to say — it passes for the wrong reason on the machine that set the key and fails on a correct build for the machine that set it differently. v0.289.0 fixed three fixtures in exactly that state. Add the clearing loop the suite already uses (\`for _v in \$(env | sed -n 's/^\\(AI_DLC_[A-Za-z0-9_]*\\)=.*/\\1/p'); do unset \"\$_v\"; done\`) or set the key explicitly."
    rm -f "$i87_rk"
  fi

# --- I89 / I90: the procedure citation join, and the fix-imperative attribution --
#
# Two invariants over the same corpus in one python process, because the cost of this
# script is process spawn (see in_lines above) and both read the same twenty-odd step
# files. Measured: 62ms for ten runs of the pair, against this script's 13.9s baseline.
#
# =============================================================================
# I89 -- a procedure citation must resolve to a heading that exists.
# =============================================================================
# `_gate-procedures.md` holds ten procedures that step files invoke BY NAME -- the file
# says so itself: "These procedures are invoked **by name** from pipeline step files."
# The name IS the linkage. There is no anchor, no id, no include; a step file that says
# READ AND FOLLOW `_gate-procedures.md` "Adversarial repair dispatch" finds it by
# scanning for that string.
#
# WHAT THIS RELEASE ALMOST SHIPPED, AND WHY I11 COULD NOT SEE IT. v0.357.0 widened the
# heading from `## Adversarial repair dispatch` to `## Adversarial repair dispatch
# (referenced by step files and by the gate)`, because the gate became its second caller.
# Five step-file edits landed in the same change citing the procedure by its old name.
# They still resolve -- the new heading CONTAINS the cited string as a prefix -- and that
# is luck, not a mechanism. I11 substring-matches the literal "Adversarial repair
# dispatch" in the STEP FILES to derive its set (b); it never reads the heading at all,
# so a rename in the other direction (`## Repair dispatch`) would strand every citation
# in the corpus and I11 would report the same clean line it reports today. A pointer that
# fails silently is worse than no pointer: the step file still tells the reader to go and
# follow a procedure, and nothing is there.
#
# BOTH SIDES ARE DERIVED. Headings come from `^## ` with the `(referenced by ...)`
# qualifier stripped -- stripped on the HEADING side rather than tolerated on the citing
# side, so the qualifier stays free to change without touching thirteen files. Citations
# come from an emphasised phrase ADJACENT to a `_gate-procedures.md` mention, in the five
# forms the corpus actually uses (`file, "Name"`, `file — "Name"`, `file \"Name\"`,
# `file **Name**`, `file § *Name*`, and `**Name** sub-routine (file)`).
#
# ADJACENCY IS THE WHOLE FALSE-POSITIVE MEASUREMENT. A plain proximity window (+/-200
# chars) over the same corpus returns 59 candidates with ELEVEN non-citations: bold field
# labels (`**Carrier:**`, `**Review passes:**`), quoted prose ("the user is still
# active"), and sentences that happen to be emphasised near a file mention
# (`**Join it with the bounded-join beat**`). Requiring adjacency drops those eleven and
# keeps every real citation: 48 candidates across 13 files, ZERO unresolved, all ten
# headings cited.
#
# The second arm is dormancy. A procedure nobody invokes reads exactly like a live one,
# and this file's contract is that every procedure in it has a caller.
#
# =============================================================================
# I90 -- a fix-imperative names a seat, or declares that it does not.
# =============================================================================
# Rule 28(c): the lead owns PASS/FAIL, the disposition and the escalation; the EDIT that
# follows is dispatched. v0.25.0 purged the bare "fix it directly" imperatives from the
# step files once. They grew back -- v0.357.0 requalified six more, measured against a
# consumer session in which the lead made 104 inline `Edit` calls during one gate
# remediation and dispatched the `remediator` zero times. This is the mechanism that
# stops the third growth; the PreToolUse deny is what stops the edits.
#
# THE GRAMMAR IS THE ENTIRE DESIGN, AND TWO BROADER ONES WERE MEASURED AND REJECTED
# rather than argued about:
#
#   (1) line starts with a fix verb                    19 hits, mostly `### 14. Update
#                                                      pipeline snapshot.` headings and
#                                                      line-wrap fragments
#   (2) sentence-initial fix imperative                20 hits, 15 with no dispatch
#                                                      target -- and 11 of those 15 are
#                                                      correct prose
#   (3) sentence-initial fix imperative whose OBJECT     8 hits, 4 firing, and all four
#       is a FINDING                                     just-requalified sites silent
#
# (3) ships. The object test is what makes it shippable: the lead's Rule 28(a) mutations
# name a FILE -- "Update `_bmad-output/pipeline-snapshot.md`", "Update sprint-status.yaml
# in the same commit" -- and drop out of the population on their own, with nothing
# hand-listed anywhere. A remediation imperative names a FINDING: gaps, findings,
# improvements, a mismatch. That is the class Rule 28(c) is about.
#
# FIRST-RUN YIELD, recorded because it is the argument for the check existing: the A6
# purge requalified ONE site per file and left a second one of identical shape in the
# SAME file twice -- `stories-test-strategy.md` (:548 fixed, :18 left) and
# `research-requirements.md` (:40 fixed, :105 left). Both were repaired before this
# shipped. A hand sweep found six; this found the two the hand sweep walked past.
#
# THE CARVE-OUT IS DECLARED IN THE STEP FILE, NEVER LISTED HERE. That is the I20/I74
# posture and it exists for the same reason: a carve-out list living in the checker is
# invisible to the person reading the rule. Two accepted forms -- a `Rule 28(a)` citation,
# or `<!-- inline-ok: <reason> -->`. The reason is REQUIRED to be non-empty, because a
# marker with no reason is a decision nobody can audit; seven `.dist-only` markers were
# zero bytes until I74(d) said the same thing.
#
# SKILL.md IS IN THE CORPUS, AND ARM 2 IS WHY. Extending a step-file grammar onto normative
# rule text is not obviously safe, so the wrong answers were measured before the right one:
#
#   arm 1 alone, applied to SKILL.md                       population 0
#   "any imperative in a RESIDENT rule with no actor named" 12 hits, 12 of them CORRECT
#
# That second grammar is the one to refuse, and the reason generalises. SKILL.md's implicit
# grammatical subject IS the lead -- every rule is addressed to it -- so "the actor is
# unattributed" is the NORMAL and correct form of nearly every rule sentence ("Do not skip
# sections", "Do not summarize", "Write escalations to pending.md"). What separated Rule 7's
# defect from those twelve was never attribution; it was whether the ACT is delegable. That
# is a semantic judgment and a lint cannot make it.
#
# What CAN be checked is the narrow rhetorical form Rule 7 actually used, which arm 2 is:
# `Just`/`Simply` + a repair verb + a pronoun. Those two words are an instruction not to
# route the act, which is exactly the thing Rule 28(c) removes. Measured false-positive set
# across steps/*.md AND SKILL.md: EMPTY. A bare pronoun-object widening without the prefix
# takes it to 1 -- `route.md`'s "Resolve it here", where "it" is a sprint_id being DERIVED --
# and that one line is why the prefix is mandatory rather than decorative.
#
# WHY THE FILE IS WORTH THE CORPUS SLOT AT ALL: Rule 7 sits at byte 8,722, RESIDENT above the
# 20,000-byte re-attach cut. Rule 28, which attributed it, sits at 79,510, and
# `_gate-procedures.md` is a separate file the lead never loaded. 13 of 32 rules are resident,
# 19 are below the cut. A compacted lead therefore holds "Just fix it" verbatim and holds
# nothing that says who fixes it. Proven: reverting Rule 7 to its pre-v0.357.0 text makes this
# invariant fire at SKILL.md:185, against a same-tree control that reports nothing.
#
# NOT ATTEMPTED, DELIBERATELY: reporting which resident rules depend on below-cut material
# for their attribution. 9 of 13 cite a below-cut rule or an external step file, and that
# count is not 9 defects -- most are legitimate pointers to a procedure. Separating "points
# at a procedure" from "depends on it for who acts" is the valuable half and this grammar
# cannot do it, so it does not pretend to.
I89_PY="$(mktemp)"
cat > "$I89_PY" <<'I89EOF'
import os, re, sys

ROOT = sys.argv[1]
STEPS = os.path.join(ROOT, "core/skills/ai-dlc/steps")
GP = os.path.join(STEPS, "_gate-procedures.md")
ROLES_DIR = os.path.join(ROOT, "core/team-roles")

def out(msg):
    sys.stdout.write("ERR\t" + msg.replace("\n", "\\n") + "\n")

def collapse(t):
    return re.sub(r"\s+", " ", t)

# ---------------------------------------------------------------- I89 predicates
# Side A. The heading lines as written. The resolve is CONTAINMENT against these (see
# i89 below); base_name only supplies a readable name for the dormancy message.
def raw_headings(gp_text):
    return [m.group(1).strip() for m in re.finditer(r"^## (.+)$", gp_text, re.M)]

def base_name(h):
    return re.sub(r"\s*\(referenced by [^)]*\)\s*$", "", h).strip()

# Side B. A citation is an EMPHASISED phrase ADJACENT to a `_gate-procedures.md`
# mention. Adjacency is what keeps the false-positive set empty -- see the header.
_EMPH = r'(?:\\?"([^"\\]{3,60})\\?"|\*\*([^*]{3,60})\*\*|\*([^*]{3,60})\*)'
_FILE = r'_gate-procedures\.md`?'
CITE_PATS = [
    re.compile(_FILE + r'[\s,\.—\-§]{0,6}' + _EMPH),
    re.compile(_EMPH + r'\s+sub-routines?\s*\(`?' + _FILE),
]

def citations(text):
    coll = collapse(text)
    found = []
    for pat in CITE_PATS:
        for m in pat.finditer(coll):
            g = [x for x in m.groups() if x]
            if g:
                found.append((g[0].strip(), coll[max(0, m.start() - 70):m.end() + 30]))
    return found

def i89_corpus():
    files = []
    for base in (os.path.join(ROOT, "core/skills/ai-dlc"), ROLES_DIR):
        for d, _, fs in os.walk(base):
            for f in fs:
                if f.endswith(".md") and f != "_gate-procedures.md":
                    files.append(os.path.join(d, f))
    return sorted(files)

def i89(gp_path, corpus):
    # BIND ON THE SUBSTRING, NOT THE HEADING LINE. A citation resolves when SOME heading
    # CONTAINS the cited phrase. Equality against the whole line would go red the moment
    # anyone touched the `(referenced by ...)` qualifier — churn, not protection — and
    # containment is also how I11 already reads this file (`"Adversarial repair dispatch"
    # in collapsed_text`), so the two cannot disagree about what a citation is. Stripping
    # the parenthetical is kept for NAMING a heading in the dormancy message; the resolve
    # itself never depends on the qualifier having a particular shape, which matters
    # because the next qualifier may not be parenthesised at all.
    raw = raw_headings(open(gp_path, encoding="utf-8").read())
    unresolved, cited = [], set()
    n = 0
    for p in corpus:
        for name, ctx in citations(open(p, encoding="utf-8").read()):
            n += 1
            hit = [h for h in raw if name in h]
            if hit:
                cited.update(hit)
            else:
                unresolved.append((p, name, ctx))
    dormant = sorted(base_name(h) for h in raw if h not in cited)
    return unresolved, dormant, n, len(raw)

# ---------------------------------------------------------------- I90 predicates
# A fix-imperative is a SENTENCE-INITIAL repair verb whose object is a FINDING, not a
# named file. That object test is the narrowing; see the header for the three grammars
# measured and the population each returned.
# CASE-TOLERANT FIRST LETTER, and it is not cosmetic: the `Just `/`Simply ` prefix leaves the
# verb LOWERCASE ("Just fix it"), so a capitalised-only class cannot match the one sentence
# this invariant most exists to catch. The same defect I57 carried until v0.357.0. The match
# is anchored at a SENTENCE start, so admitting lowercase costs nothing mid-prose.
I90_VERBS = r"(?:[Aa]pply|[Ff]ix|[Rr]epair|[Cc]orrect|[Rr]emediate|[Rr]esolve|[Aa]ddress)"
I90_OBJ = (r"(?:gap|finding|improvement|fix|issue|mismatch|misalignment|defect"
           r"|error|ERROR|problem|violation)(?:e?s)?")
# ARM 1 -- the object is a FINDING. See the header for the populations measured.
I90_PAT = re.compile(
    r"^(?:Just\s+|Simply\s+|Then\s+|Also\s+)?" + I90_VERBS +
    r"\s+(?:all\s+|any\s+|the\s+|every\s+|each\s+|its\s+|those\s+|these\s+)?"
    r"(?:\S+\s+){0,2}?" + I90_OBJ + r"\b")
# ARM 2 -- the DISMISSIVE bare imperative: "Just fix it", "Simply apply them". A pronoun
# object is far too broad on its own (it selects `route.md`'s "Resolve it here", where "it"
# is a sprint_id being DERIVED, not a finding being repaired). The `Just`/`Simply` prefix is
# the whole discriminator, and it is a discriminator about MEANING rather than a lucky
# narrowing: those words are the rhetorical instruction not to route the act. Measured FP set
# across steps/*.md and SKILL.md: EMPTY.
I90_DISMISSIVE = re.compile(
    r"^(?:Just|Simply)\s+" + I90_VERBS + r"\s+(?:it|them|these|those)\b")
# A closing quote or bracket may sit between the stop and the space. Without this the
# sentence `Do not ask "should I fix this?" Just fix it.` is ONE unit beginning "Do", and
# Rule 7's "Just fix it" is invisible -- measured against the pre-fix text.
I90_SENT = re.compile(r"""(?<![A-Z0-9])[.!?]["'”’)\]]*(?:\s+|$)""")

def i90_dispatch_re(roles):
    return re.compile(
        r"`(?:" + "|".join(sorted(roles)) + r")`|dispatch|teammate"
        r"|route (?:it |them )?back to|delegat|sub-routine", re.I)

# The carve-out is DECLARED IN THE STEP FILE, never listed here -- the I20/I74 posture.
I90_MARKER = re.compile(r"<!--\s*inline-ok:\s*(.*?)\s*-->", re.S)
I90_RULE28A = re.compile(r"Rule 28\(a\)")

def i90_blocks(path):
    """[(line_no, block_text)]. A block is one list item or one paragraph run.
    Headings and fenced code are excluded: `### 4. Apply Process Improvements` is a
    section title, not an instruction."""
    out_, fence, cur = [], False, None
    for i, l in enumerate(open(path, encoding="utf-8").read().split("\n"), 1):
        if l.lstrip().startswith("```"):
            fence = not fence
            continue
        if fence:
            continue
        if l.startswith("#") or not l.strip():
            if cur:
                out_.append(cur)
                cur = None
            continue
        m = re.match(r"^\s*(?:[-*+]\s+|\d+\.\s+)", l)
        if m:
            if cur:
                out_.append(cur)
            cur = [i, l[m.end():]]
        elif cur:
            cur[1] += " " + l.strip()
        else:
            cur = [i, l.strip()]
    if cur:
        out_.append(cur)
    return out_

def i90_corpus(root):
    """The step files AND SKILL.md. SKILL.md is in the corpus because Rule 7 ended on a
    bare `Just fix it.` whose actor was established only by Rule 28 -- and Rule 7 sits at
    byte 8,722, RESIDENT above the 20,000-byte re-attach cut, while Rule 28 sits at 79,510
    and `_gate-procedures.md` is a separate file the lead never loaded. A compacted lead
    holds the imperative and holds neither thing that attributes it. The reader who does not
    follow the pointer is not a careless reader; after a compaction it is the only reader."""
    files = []
    steps = os.path.join(root, "core/skills/ai-dlc/steps")
    if os.path.isdir(steps):
        files += [os.path.join(steps, f) for f in sorted(os.listdir(steps))
                  if f.endswith(".md")]
    sk = os.path.join(root, "core/skills/ai-dlc/SKILL.md")
    if os.path.isfile(sk):
        files.append(sk)
    return files

def i90_scan(paths, roles, root=None):
    disp = i90_dispatch_re(roles)
    fires, silent, bad = [], [], []
    for path in paths:
        name = os.path.relpath(path, root) if root else os.path.basename(path)
        for ln, block in i90_blocks(path):
            block = collapse(block)
            for m in I90_MARKER.finditer(block):
                if not m.group(1).strip():
                    bad.append((name, ln))
            start = 0
            for sm in list(I90_SENT.finditer(block)) + [None]:
                end = sm.start() + 1 if sm else len(block)
                sent = re.sub(r"^[\*_\s]+", "", block[start:end].strip())
                start = sm.end() if sm else 0
                if not (I90_PAT.match(sent) or I90_DISMISSIVE.match(sent)):
                    continue
                declared = any(m.group(1).strip() for m in I90_MARKER.finditer(block)) \
                    or bool(I90_RULE28A.search(block))
                if disp.search(block) or declared:
                    silent.append((name, ln, sent))
                else:
                    fires.append((name, ln, sent))
    return fires, silent, bad

# ---------------------------------------------------------------- run
if not os.path.isfile(GP):
    out("I89/I90 could not read %s. An unreadable side reports the same silence as an "
        "agreeing one." % GP)
    sys.exit(0)

unres, uncited, ncite, nhead = i89(GP, i89_corpus())
if ncite < 10 or nhead < 5:
    out("I89 derived %d citation(s) against %d heading(s); counts this low mean one side "
        "stopped matching the tree, and an empty citation set resolves vacuously."
        % (ncite, nhead))
for p_, name, ctx in unres:
    out("I89 %s cites `_gate-procedures.md` procedure \"%s\", and no `## ` heading in that "
        "file carries that name.\nThe citation resolves to nothing: a step file told to READ "
        "AND FOLLOW a named procedure will not find it, and the pointer fails silently "
        "because nothing but this join reads both sides.\nEither restore the heading or "
        "update the citation. The heading may carry a `(referenced by ...)` qualifier -- "
        "that part is stripped before comparing, so only the base name has to agree.\n"
        "  at: ...%s..." % (os.path.relpath(p_, ROOT), name, ctx[-150:]))
for name in uncited:
    out("I89 `_gate-procedures.md` heads a procedure \"%s\" that NOTHING cites. That file's "
        "own contract is that its procedures are invoked BY NAME from step files; a "
        "procedure with no caller is dormant, and a dormant procedure reads exactly like a "
        "live one." % name)

roles = set(f[:-3] for f in os.listdir(ROLES_DIR) if f.endswith(".md")) \
    if os.path.isdir(ROLES_DIR) else set()
if not roles:
    out("I90 derived no role names from core/team-roles/. The dispatch-target test then "
        "matches nothing and every requalified site becomes a finding.")
else:
    # THE CORPUS IS ASSERTED, NOT ASSUMED. Deleting SKILL.md from i90_corpus() produced no
    # error at all until this arm existed: the invariant simply scanned a smaller tree and
    # printed the same clean line, which is this file's own recurring defect committed inside
    # the check written to close it. Membership is named here because it is a DECISION (rule
    # text is in scope) rather than a glob result.
    i90_files = i90_corpus(ROOT)
    i90_names = set(os.path.relpath(f, ROOT) for f in i90_files)
    for owed in ("core/skills/ai-dlc/SKILL.md",
                 "core/skills/ai-dlc/steps/gate-validation.md",
                 "core/skills/ai-dlc/steps/_gate-procedures.md"):
        if owed not in i90_names:
            out("I90's corpus does not contain %s. The scan below covers a SMALLER tree than "
                "this invariant claims and reports the same clean line it would report for a "
                "clean one. SKILL.md in particular is in scope by decision, not by glob: Rule "
                "7's `Just fix it` sat there, RESIDENT above the re-attach cut, with its actor "
                "established only by a rule below the cut." % owed)
    if len(i90_files) < 15:
        out("I90 derived only %d corpus file(s); the step directory has stopped enumerating "
            "and an empty corpus reports no bare imperatives without reading one."
            % len(i90_files))
    fires, silent, badm = i90_scan(i90_files, roles, ROOT)
    if not silent:
        out("I90's population contains no site that NAMES a dispatch target. The requalified "
            "sites (v0.25.0's sprint-review model and v0.357.0's) are the standing control "
            "that the silent arm can still be reached; with none of them present the grammar "
            "is matching something other than its subject.")
    for fn, ln in badm:
        out("I90 %s:%d carries an `<!-- inline-ok: -->` marker with "
            "an EMPTY reason. A carve-out with no reason is a decision nobody can audit. "
            "Write why the lead edits this one inline." % (fn, ln))
    for fn, ln, sent in fires:
        out("I90 %s:%d is a bare fix-imperative -- it names no "
            "dispatch target and declares no inline carve-out:\n    %s\nRule 28: the lead "
            "owns PASS/FAIL, the disposition and the escalation; the EDIT that follows is "
            "dispatched. A step file that says only \"fix it\" leaves the subject "
            "unattributed, and the most context-saturated agent in the pipeline is the one "
            "that reads it.\nResolve it one of three ways:\n  * name the seat -- a "
            "`remediator` for planning artifacts (`_gate-procedures.md`, \"Adversarial repair "
            "dispatch\"), dev teammates for code. steps/sprint-review.md and "
            "steps/stories-test-strategy.md carry the requalified wording.\n  * cite `Rule "
            "28(a)` if this really is one of the lead's own sanctioned mutations.\n  * "
            "declare it: `<!-- inline-ok: <why the lead edits this one inline> -->`. The "
            "reason is required and is checked for being non-empty." % (fn, ln, sent))
I89EOF
I89_OUT="$(python3 "$I89_PY" "$REPO_ROOT" 2>&1)" || err "I89/I90 could not run: $I89_OUT"
rm -f "$I89_PY"
while IFS="$(printf '\t')" read -r i89_tag i89_msg; do
  [ "$i89_tag" = "ERR" ] || continue
  err "$(printf '%b' "$i89_msg")"
done <<EOF
$I89_OUT
EOF

# --- I92: the transcript-corpus predicate is one rule in four copies, byte-identical ---
# WHAT IT BINDS. `steer_dir_has_transcript()` answers a single question -- does this directory
# hold a readable `*.jsonl` -- and at all four sites that one answer decides the same thing:
# whether the steer is issued as `--dir <corpus>` or falls back. Three of the four are gate
# validators handed the directory as `--transcript-dir`; the fourth is the remediation guard,
# which derives it from the session transcript and gates a dispatch on it. All three previously
# tested only that the path EXISTED, which classified an EMPTY corpus as operator forgery and
# denied every dispatch. The repair is one predicate written into four files, and four copies
# are four chances for the guard to deny what the validators accept -- a disagreement that
# surfaces as a refused dispatch with two green validators beside it, which reads as a correct
# denial.
#
# COPIES RATHER THAN A SHARED SOURCE, for I25's reason and I33's. install.sh splits what shares
# a parent here: `core/scripts/<x>` lands at `scripts/ai-dlc/<x>` and `core/hooks/` lands
# elsewhere, and I33 fails the build on locating one core file by walking up from another, so in
# an installed tree there is no path all four could source. A hook that sources a helper also
# fails OPEN when a partial install omits it, which is the failure I25 records at length. The
# duplication is only safe because this assertion exists.
#
# NOT A VOCABULARY, so no `# vocabulary:` marker. The subject is an executable predicate's BODY,
# not an enumerated membership a second reader could restate: there is no owner-and-readers
# split to render and nothing for docs/vocabulary-index.md to list. What is bound here is that
# four byte strings are one byte string.
#
# THE FIFTH-COPY HALF, AND ITS MEASURED FALSE-POSITIVE SET. Byte-equality across four
# hand-written paths cannot see a fifth copy appearing in a fifth file, so the site list is
# DERIVED as well as declared: every file under core/ and scripts/ that names the helper must be
# one of the four. A declared site that stops defining it fails the first half; an undeclared
# file that starts naming it fails this one.
#
# Measured over the real tree, every hit outside the four declared sites is a MUTATION
# BATTERY under core/fixtures/ that seeds a REVERT of this very repair, and therefore has to
# quote the line it reverts. That is the entire false-positive set. It is excluded by DIRECTORY
# and not by name, and the reason is measured rather than tidy: the battery count went from one
# to three inside the single session that wrote this arm, as the fixtures for the same repair
# landed. A per-file exemption list would have been stale twice before it was committed.
#
# The exclusion is also the right shape on its own terms. Nothing under core/fixtures/ is ever
# executed as the guard or as a validator, so it cannot be the fourth copy that drifts, and a
# fixture written to prove THIS arm would have to name its subject for the same reason. This
# file is excluded one level up for that reason exactly -- an arm names the helper it binds,
# and it is read back below as this half's positive control.
i92_needle='steer_dir_has_transcript'
i92_declared='core/scripts/validate-adversarial-convergence.sh
core/scripts/validate-escalation-resolution.sh
core/scripts/validate-gate-adjudication.sh
core/hooks/ai-dlc-gate-remediation-guard.sh'

# The same extractor I25 and I40 use, for the same reason: a function body is a line range
# between its opening line at column 0 and the matching closing brace at column 0.
i92_body() { awk "/^$2\(\) \{/,/^\}/" "$1" 2>/dev/null; }
# The site scan, as a function taking its roots.
i92_sites() { i92_n="$1"; shift; grep -rlF -- "$i92_n" "$@" 2>/dev/null; }

  # HALF ONE: the four declared copies are one byte string. Read against the FIRST readable
  # copy rather than pairwise, so N files cost N extractions.
  i92_ref=''; i92_ref_of=''; i92_vacuous=''; i92_drift=''
  while IFS= read -r i92_rel; do
    [ -n "$i92_rel" ] || continue
    i92_abs="$REPO_ROOT/$i92_rel"
    i92_got="$(i92_body "$i92_abs" "$i92_needle")"
    if [ -z "$i92_got" ]; then
      i92_vacuous="$i92_vacuous $i92_rel"
    elif [ -z "$i92_ref" ]; then
      i92_ref="$i92_got"; i92_ref_of="$i92_rel"
    elif [ "$i92_got" != "$i92_ref" ]; then
      i92_drift="$i92_drift $i92_rel"
    fi
  done <<EOF
$i92_declared
EOF
  [ -z "$i92_vacuous" ] || err "I92 cannot find a ${i92_needle}() definition in:$i92_vacuous. The check binding the four readings of what makes a transcript directory a usable corpus just went vacuous -- it must locate all four or fail loudly, never pass by finding nothing. If the helper was renamed or lifted, rename it here in the same change."
  [ -z "$i92_drift" ] || err "I92: the transcript-corpus predicate has forked. $i92_ref_of and$i92_drift define ${i92_needle}() differently. Three of the four sites are gate validators deciding whether a --dir corpus is real; the fourth is the remediation guard deciding whether a dispatch may proceed. A copy that differs means the guard denies a dispatch over a directory the validators just accepted, and the operator sees a refusal with three green validators beside it. Make ${i92_needle}() byte-identical across all four."

  # HALF TWO: no fifth site. The hit list is DERIVED; the four declared paths and the two
  # excluded directories are the only things written down.
  #
  # THE POSITIVE CONTROL IS THIS FILE, AND IT REPLACED A GUARD THAT COULD NOT FIRE. The first
  # cut asserted the hit list was non-EMPTY, on the reasoning that an empty one satisfies the
  # fourth-copy half by having nothing left to check. Measured against a tree with the helper
  # renamed out of all four files that carry it: that guard stayed silent, because this arm is
  # itself inside the scanned roots and names the needle at i92_needle= and throughout the prose
  # above. An empty hit list is unconstructible while the arm exists, so the guard was a
  # condition that changes no outcome -- and one that reads exactly like a check that passed.
  #
  # What IS constructible is a scan that stops reading one of its roots: narrow it to core/, or
  # let REPO_ROOT resolve somewhere else -- this file run from a copy under /tmp answers with a
  # different root and finishes in milliseconds -- and the fourth-copy half goes quiet over a
  # corpus it never opened. So the control is a token already known to be present, read in the
  # same invocation: this file must appear in its own scan.
  i92_hits="$(i92_sites "$i92_needle" "$REPO_ROOT/core" "$REPO_ROOT/scripts" | LC_ALL=C sort)"
  i92_self="scripts/validate-enforcement-map.sh"
  if ! in_lines "$REPO_ROOT/$i92_self" "$i92_hits"; then
    err "I92's site scan did not find $i92_self, which carries ${i92_needle} in this arm's own i92_needle= assignment and in the paragraphs above it. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed, so its report of no fourth copy would be a zero taken over a corpus it never opened. Fix the roots passed to i92_sites, or the resolution of REPO_ROOT, before reading anything below."
  else
    i92_extra=''
    while IFS= read -r i92_hit; do
      [ -n "$i92_hit" ] || continue
      i92_r="${i92_hit#"$REPO_ROOT"/}"
      case "$i92_r" in
        core/fixtures/*) continue ;;
        scripts/validate-enforcement-map.sh) continue ;;
      esac
      in_lines "$i92_r" "$i92_declared" || i92_extra="$i92_extra $i92_r"
    done <<EOF
$i92_hits
EOF
    [ -z "$i92_extra" ] || err "I92: file(s) outside the four bound sites name ${i92_needle}:$i92_extra. A fifth copy is an unbound copy -- the equality half above compares only the four it is given, so a fifth drifts in silence and decides the same corpus question its own way. Either resolve it from one of the four bound sites, or add it to i92_declared here in the same change so it is held byte-identical with them. A file that merely CITES the name in prose still counts: that is how the last unbound copy in this repository arrived."
  fi

# --- I103: the operator-citation PARSER is one rule in four copies, byte-identical ---
# WHAT IT BINDS. `cite_segments()`, `cite_quote()` and `cite_ts()` read the one field that
# decides whether a
# HARD_BLOCK was adjudicated by the operator or by the lead claiming to be one:
# `<ISO ts> | "<verbatim substring of the operator's message>"`. Four programs parse it -- the
# escalation gate, the adjudication gate's SUPPRESSED carve-out, the convergence gate, and the
# remediation guard's lift arm -- and all four
# feed the result to the SAME `--cite` predicate, so a fork in the parse is a fork in the answer
# with no other evidence to catch it. On the guard the fail-open direction LIFTS a gate deny.
#
# BOTH HALVES OF THE FIELD ARE THE SAME RULE. `cite_quote()` reads the WORDS and `cite_ts()`
# reads the TIMESTAMP that says when they were said; the sibling takes them as `--cite` and
# `--authorized-at` and answers with one exit code. A fork in the timestamp parse is therefore
# a fork in the same answer -- a copy that reads no timestamp where its siblings read one
# silently drops the bound and verifies against the project's whole session history, which is
# exactly the state before the bound existed and is invisible in the exit code.
#
# `cite_norm()` IS THE FLOOR'S MEASURE, AND IT IS THE FOURTH NEEDLE FOR THE SAME REASON. Every
# caller's 12-character floor is measured on the quote as `--cite` matches it -- whitespace
# collapsed and trimmed -- and `cite_quote()`'s own segment pick calls it, so it already had to
# exist in all four files. A copy that normalised differently would let a padded quote past the
# floor at one site and not another; the predicate refuses it anyway (NOMATCH-SHORT), but
# `--any-authorized` never calls the predicate, so there the helper IS the check. `cite_nlen()`
# is the fifth needle beside it: the floor is counted in UTF-16 units, as the predicate counts,
# and a copy counting differently moves the floor at one site. Whether the two helpers agree
# with node at all is I120's subject, not this arm's -- this one says the four copies agree.
#
# WHY IT IS ONE RULE AND NOT THREE. The parse used to be `sed -n 's/.*"\(.*\)".*/\1/p'`, whose
# leading `.*` is GREEDY: the LAST quoted segment won, and on an odd quote count the capture was
# the CONNECTIVE BETWEEN two quotes. The repair is one predicate written into four files, and
# four copies are four chances for the guard to lift what a validator would refuse.
#
# COPIES RATHER THAN A SHARED SOURCE, for I92's reason exactly: install.sh splits `core/scripts/`
# from `core/hooks/`, I33 fails the build on locating one core file by walking up from another,
# and a hook that sources a missing helper fails OPEN. This arm is what makes the duplication
# safe, and it is a SECOND subject over I92's four sites rather than a widening of I92 -- the
# two predicates answer different questions and their remedies read differently, so folding them
# would cost the specific remedy text that makes either finding actionable.
#
# NOT A VOCABULARY, so no `# vocabulary:` marker: the subject is an executable predicate's BODY,
# not an enumerated membership a second reader restates.
#
# THE FIFTH-COPY HALF AND ITS FALSE-POSITIVE SET. Byte-equality across four hand-written paths
# cannot see a fifth copy in a fifth file, so the site list is DERIVED as well as declared.
# Measured over the real tree, the only hits outside the four declared sites are this file and
# the mutation battery under core/fixtures/ that seeds a REVERT of this repair and therefore has
# to name what it reverts. Both are excluded by DIRECTORY rather than by name, for the reason
# I92 records: a per-file exemption list goes stale the release somebody adds a battery.
i103_needles='cite_segments
cite_quote
cite_ts
cite_norm
cite_nlen'
i103_declared='core/scripts/validate-adversarial-convergence.sh
core/scripts/validate-escalation-resolution.sh
core/scripts/validate-gate-adjudication.sh
core/hooks/ai-dlc-gate-remediation-guard.sh'

# The same extractor I25, I40 and I92 use: a function body is the line range between its
# opening line at column 0 and the matching closing brace at column 0.
#
# ONE awk PER FILE FOR EVERY NEEDLE, NOT ONE PER (needle, file). The per-pair form forked
# needles x files extractions, and two more needles pushed the tree 17 over FORK_BUDGET. The rule
# is the same -- a body starts at a column-0 `<needle>() {` and runs through the next column-0
# `}` -- and every defined needle comes back as one line, `<needle>` SEP `<body lines joined by
# JN>`, which i103_pick reads with parameter expansion and no fork. SEP and JN are control bytes
# no shell source here carries, so the join is injective and byte-equality of two joined bodies
# is byte-equality of the bodies. `index(..) == 1` and not a regex, so no needle character needs
# escaping through awk's dynamic-regex layer; the trailing `() {` is what keeps `cite_tsx() {`
# out of `cite_ts`.
# The extractor itself is `fn_bodies`/`fn_pick`, HOISTED above the first arm header because I120
# reads the same bodies and `--arms I120` runs without this unit. These wrappers bind it to
# this arm's needles; a wrapper is a function call, not a fork.
i103_bodies() { fn_bodies "$i103_needles" "$1"; }
i103_pick() { fn_pick "$1" "$2"; i103_picked="$fn_picked"; }
# ONE scan for every needle, I134's included. Two recursive greps over core/ and scripts/ is a
# cost the suite pole pays on every shard, and the union answers the same question. The scan
# prints `<file>:<line>`; each matching line is split per needle with `[[ =~ ]]`, no fork.
i103_sites() { grep -raE -- "$1" "$REPO_ROOT/core" "$REPO_ROOT/scripts" 2>/dev/null; }

# The scan grammar is the one the corpus half uses, word-bounded so `cite_quoted_span` and
# `cite_segment_of` are not members. `\b` is a GNU extension BSD grep does not honour, so the
# boundary is spelled as a bracket class. THE `|$` ALTERNATIVE IS LOAD-BEARING and the probe is
# what found that: a mention that ENDS the line -- which is what a prose citation of the helper
# looks like -- has no character after the name at all, so a bracket class alone scored the
# seeded fourth site as a non-instance and the fourth-copy half went quiet.
i103_re='(cite_segments|cite_quote|cite_ts|cite_norm|cite_nlen)([^A-Za-z0-9_]|$)'
  # HALF ONE: for each needle, the four declared copies are one byte string. Read against the
  # FIRST readable copy rather than pairwise. Each declared file is extracted ONCE, for every
  # needle together, so the cost is one awk per file however many needles the arm binds.
  i103_vacuous=''; i103_drift=''
  i103_x1=''; i103_x2=''; i103_x3=''; i103_x4=''; i103_xn=0
  while IFS= read -r i103_rel; do
    [ -n "$i103_rel" ] || continue
    i103_xn=$((i103_xn + 1))
    eval "i103_x${i103_xn}=\"\$(i103_bodies \"\$REPO_ROOT/\$i103_rel\")\""
  done <<EOF
$i103_declared
EOF
  while IFS= read -r i103_needle; do
    [ -n "$i103_needle" ] || continue
    i103_ref=''; i103_ref_of=''; i103_xi=0
    while IFS= read -r i103_rel; do
      [ -n "$i103_rel" ] || continue
      i103_xi=$((i103_xi + 1))
      eval "i103_pick \"\$i103_x${i103_xi}\" \"\$i103_needle\""
      i103_got="$i103_picked"
      if [ -z "$i103_got" ]; then
        i103_vacuous="$i103_vacuous ${i103_needle}@${i103_rel}"
      elif [ -z "$i103_ref" ]; then
        i103_ref="$i103_got"; i103_ref_of="$i103_rel"
      elif [ "$i103_got" != "$i103_ref" ]; then
        i103_drift="$i103_drift ${i103_needle}@${i103_rel}(vs ${i103_ref_of})"
      fi
    done <<EOF
$i103_declared
EOF
  done <<EOF
$i103_needles
EOF
  [ -z "$i103_vacuous" ] || err "I103 cannot find a definition for:$i103_vacuous. The check binding the four readings of the operator-citation field just went vacuous -- it must locate every needle at every declared site or fail loudly, never pass by finding nothing. If a helper was renamed or lifted, rename it in i103_needles here in the same change."
  [ -z "$i103_drift" ] || err "I103: the operator-citation parser has forked:$i103_drift. All four sites feed their extracted quote and its timestamp to the same --cite predicate, so a copy that differs decides the same citation differently with no second piece of evidence anywhere. Three of the four are gate validators; the fourth is the remediation guard, where the permissive direction LIFTS a gate deny on an authorization no operator wrote. Make cite_segments(), cite_quote(), cite_ts(), cite_norm() and cite_nlen() byte-identical across all four."

  # HALF TWO: no fourth site. THE POSITIVE CONTROL IS THIS FILE, read in the same invocation --
  # it carries both needles in i103_needles= and throughout the prose above, so a scan that is
  # not reading the roots it was handed shows up here rather than as a clean fourth-copy report.
  i134_re='(^|[^A-Za-z0-9_])deliverable_of([^A-Za-z0-9_]|$)'
  # I135's needle rides the same scan: i135_re is a PREFILTER every carrier of the literal matches,
  # and each prefiltered line is tested for the whole literal as a fixed string below, no fork.
  i135_lit='^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:'
  i135_re='\[Ss\]tatus:'
  i103_lines="$(i103_sites "$i103_re|$i134_re|$i135_re")"
  i103_hits=''; i134_hits=''; i135_hits=''; i103_lf=''; i134_lf=''; i135_lf=''
  while IFS= read -r i103_l; do
    [ -n "$i103_l" ] || continue
    i103_f="${i103_l%%:*}"; i103_t="${i103_l#*:}"
    if [ "$i103_f" != "$i103_lf" ] && [[ $i103_t =~ $i103_re ]]; then
      i103_hits="$i103_hits$i103_f"$'\n'; i103_lf="$i103_f"
    fi
    if [ "$i103_f" != "$i134_lf" ] && [[ $i103_t =~ $i134_re ]]; then
      i134_hits="$i134_hits$i103_f"$'\n'; i134_lf="$i103_f"
    fi
    # Every carrying LINE is kept, not the first per file: I135 binds a per-file line count.
    if [[ $i103_t == *"$i135_lit"* ]]; then
      i135_hits="$i135_hits$i103_f"$'\n'
    fi
  done <<EOF
$i103_lines
EOF
  i103_self="scripts/validate-enforcement-map.sh"
  if ! in_lines "$REPO_ROOT/$i103_self" "$i103_hits"; then
    err "I103's site scan did not find $i103_self, which carries both needles in this arm's own i103_needles= assignment. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed, so its report of no fourth copy would be a zero taken over a corpus it never opened. Fix the roots passed to i103_sites, or the resolution of REPO_ROOT, before reading anything below."
  else
    i103_extra=''
    while IFS= read -r i103_hit; do
      [ -n "$i103_hit" ] || continue
      i103_r="${i103_hit#"$REPO_ROOT"/}"
      case "$i103_r" in
        core/fixtures/*) continue ;;
        scripts/validate-enforcement-map.sh) continue ;;
      esac
      in_lines "$i103_r" "$i103_declared" || i103_extra="$i103_extra $i103_r"
    done <<EOF
$i103_hits
EOF
    [ -z "$i103_extra" ] || err "I103: file(s) outside the three bound sites name the citation parser:$i103_extra. A fourth copy is an unbound copy -- the equality half above compares only the three it is given, so a fourth drifts in silence and parses the operator's own words its own way. Either resolve it from one of the three bound sites, or add it to i103_declared here in the same change so it is held byte-identical with them. A file that merely CITES the name in prose still counts."
  fi

  # --- I134: deliverable_of is named in three files only: the dispatch guard, the in-flight row writer and render-brief.sh ---
  # BINDS: no file under core/ or scripts/ other than core/hooks/ai-dlc-dispatch-guard.sh,
  # core/hooks/ai-dlc-inflight-row.sh and core/scripts/render-brief.sh names `deliverable_of`, a
  # prose citation included; core/fixtures/ is excluded by directory and this file by name. The
  # three copies' byte-identity is core/fixtures/dispatch-model-guard's DELIVERABLE-LINE bind.
  # The hits are I103's one scan, split per needle above; the grammar is word-bounded on both
  # sides, so `x_deliverable_of` and `deliverable_ofx` are not members and a line-final mention is.
  # FALSE-POSITIVE SET: empty. On the live tree the scan hits the three sites, this file and
  # core/fixtures/dispatch-model-guard/; the two exclusions remove the last two.
  # POSITIVE CONTROL: this file carries the needle in i134_re, so the scan must list it; a scan
  # that does not is broken and errs as one.
  i134_declared='core/hooks/ai-dlc-dispatch-guard.sh
core/hooks/ai-dlc-inflight-row.sh
core/scripts/render-brief.sh'
  if ! in_lines "$REPO_ROOT/$i103_self" "$i134_hits"; then
    err "I134's site scan did not find $i103_self, which carries the needle in i134_re. The scan is broken, so its report of no fourth copy of deliverable_of is unread; fix i103_sites or REPO_ROOT."
  else
    i134_extra=''
    while IFS= read -r i134_hit; do
      [ -n "$i134_hit" ] || continue
      i134_r="${i134_hit#"$REPO_ROOT"/}"
      case "$i134_r" in
        core/fixtures/*|scripts/validate-enforcement-map.sh) continue ;;
      esac
      in_lines "$i134_r" "$i134_declared" || i134_extra="$i134_extra $i134_r"
    done <<EOF
$i134_hits
EOF
    [ -z "$i134_extra" ] || err "I134: file(s) outside the three bound sites name deliverable_of:$i134_extra. A fourth copy drifts unbound from the three the dispatch-model-guard fixture holds byte-identical. Resolve it from one of the three sites, or add it to i134_declared here and to the fixture's bind in the same change; a prose citation counts."
  fi

  # --- I135: the inline-entry opener literal is carried byte-identically, on a declared line count, by exactly the three pending.md inline-entry parsers ---
  # BINDS: the awk regex that opens an inline `**[ID]** Status: <TOKEN>` entry, held in i135_lit,
  # appears as a fixed string on exactly the declared number of lines of each file in i135_declared
  # (`<path> <count>` rows) and in no other file under core/ or scripts/. A declared site whose
  # count differs has DRIFTED: one of its copies (span close, entry open, field read) now reads
  # inline entries by a rule the other two parsers do not, and a site keeping one copy while
  # another drifts is exactly that case, so membership alone would acquit it. A file outside the
  # set that carries it is an UNBOUND fourth parser. A deliberate edit changes the count here in
  # the same change. The set and counts are DERIVED by I103's one scan (prefilter i135_re, then a
  # fixed-string test per line), no fork.
  # FALSE-POSITIVE SET: empty. On the live tree the literal is carried by the three sites at the
  # declared counts, this file and core/fixtures/scope-confirmation/run.sh; core/fixtures/ is
  # excluded by directory and this file by name.
  # POSITIVE CONTROL: this file carries the literal in i135_lit, so the scan must list it.
  i135_declared='core/scripts/validate-escalation-status-vocabulary.sh 4
core/scripts/validate-scope-confirmation.sh 3
core/scripts/validate-suppression-lifetime.sh 3'
  i135_paths=''
  while read -r i135_r i135_n; do
    [ -n "$i135_r" ] && i135_paths="$i135_paths$i135_r"$'\n'
  done <<EOF
$i135_declared
EOF
  if ! in_lines "$REPO_ROOT/$i103_self" "$i135_hits"; then
    err "I135's site scan did not find $i103_self, which carries the inline-entry opener literal in i135_lit. The scan is broken, so its report of no drifted and no fourth copy is unread; fix i103_sites, i135_re or REPO_ROOT."
  else
    i135_extra=''; i135_drift=''; i135_lr=''
    while IFS= read -r i135_hit; do
      [ -n "$i135_hit" ] || continue
      i135_r="${i135_hit#"$REPO_ROOT"/}"
      [ "$i135_r" != "$i135_lr" ] || continue
      i135_lr="$i135_r"
      case "$i135_r" in
        core/fixtures/*|scripts/validate-enforcement-map.sh) continue ;;
      esac
      in_lines "$i135_r" "$i135_paths" || i135_extra="$i135_extra $i135_r"
    done <<EOF
$i135_hits
EOF
    while read -r i135_r i135_n; do
      [ -n "$i135_r" ] || continue
      i135_got=0
      while IFS= read -r i135_hit; do
        [ "$i135_hit" = "$REPO_ROOT/$i135_r" ] && i135_got=$((i135_got + 1))
      done <<EOF
$i135_hits
EOF
      [ "$i135_got" = "$i135_n" ] || i135_drift="$i135_drift $i135_r($i135_got of $i135_n)"
    done <<EOF
$i135_declared
EOF
    [ -z "$i135_drift" ] || err "I135: declared inline-entry parser(s) do not carry the opener literal $i135_lit byte-identically on their declared number of lines:$i135_drift. The three parsers must agree on what opens an inline **[ID]** Status: entry, or one validator reads an entry the other two miss. Restore the literal, or change it in all three sites, in i135_lit and in i135_declared's counts here in the same change."
    [ -z "$i135_extra" ] || err "I135: file(s) outside the three bound sites carry the inline-entry opener literal:$i135_extra. A fourth parser drifts unbound from the three. Add it to i135_declared here in the same change, or drop the copy."
  fi

# --- I120: the citation floor's bash measure is node's, member for member ---
# WHAT IT BINDS. `cite_norm()` and `cite_nlen()` -- held byte-identical across the four citation
# sites by I103 -- are a bash RENDERING of what `validate-steering-budget.sh --cite` does to a
# needle before its floor: collapse ECMAScript `\s`, trim, count `.length` in UTF-16 units. On
# every `--cite` path the predicate decides and a lenient caller is caught there; on
# `validate-escalation-resolution.sh --any-authorized`, which never calls the predicate, the
# rendering IS the check, so a member it misses is a padded quote counted AUTHORIZED. Measured
# before this arm: an NBSP- or U+2000-padded `yes` was AUTHORIZED under `[[:space:]]`.
#
# CROSS-CHECKED AGAINST WHAT EXECUTES THE DEFINITION, NOT AGAINST A LIST. The member set is
# derived by node over every code point, and the shipping bodies -- extracted from the escalation
# site and run, not read -- must turn `x<member>x` into `x x` for all of them at once, leave every
# near-miss node excludes untouched, and count lengths node's `.length` agrees with. A second
# hand-written list here would be an opinion that agrees with the first.
#
# NOT A VOCABULARY: the set is derived from the runtime, never restated by a second reader.
#
# FORKS: one extraction, one mktemp, one node, one bash, one rm. Both bodies come out of the hoisted
# single-pass extractor `fn_bodies` (never I103's wrapper, which `--arms I120` does not load), the three counts come back in one file read by the `read` builtin, and
# the shipping run in ONE child bash -- three children and three `cat`s
# here were 6 of the 17 that pushed the tree over FORK_BUDGET.
i120_site="$REPO_ROOT/core/scripts/validate-escalation-resolution.sh"
i120_bodies="$(fn_bodies "cite_norm
cite_nlen" "$i120_site")"
fn_pick "$i120_bodies" cite_norm; i120_body_n="${fn_picked//$'\001'/$'\n'}"
fn_pick "$i120_bodies" cite_nlen; i120_body_l="${fn_picked//$'\001'/$'\n'}"
if ! command -v node >/dev/null 2>&1; then
  err "I120 needs node to derive the ECMAScript whitespace set it binds the bash rendering to; without it nothing was compared. The predicate itself needs node, so this tree cannot run its citation checks either."
elif [ -z "$i120_body_n" ] || [ -z "$i120_body_l" ]; then
  err "I120 could not extract cite_norm() and cite_nlen() from core/scripts/validate-escalation-resolution.sh. The rendering of the predicate's floor measure has nothing to be compared, and a missing body is not a matching one. If a helper was renamed, rename it here and in I103's needles in the same change."
else
  # One node launch derives every expectation; bash then runs the shipping bodies once per case.
  # Output: line 1 the member string `x<m1>x<m2>x...`, line 2 its expected normal form, then
  # one `<units>\t<text>` row per length case.
  i120_tmp="$(mktemp -d "${TMPDIR:-/tmp}/i120-XXXXXX")"
  node -e '
    let mem = "x", n = 0;
    for (let c = 0; c <= 0x10FFFF; c++) {
      if (c >= 0xD800 && c <= 0xDFFF) continue;
      const ch = String.fromCodePoint(c);
      if (/\s/.test(ch)) { mem += ch + "x"; n++; }
    }
    const near = ["\u0085", "᠎", "​", "‌", "⁠"].filter(ch => !/\s/.test(ch));
    const fs = require("fs"), d = process.argv[1];
    fs.writeFileSync(d + "/mem", mem);
    fs.writeFileSync(d + "/memwant", "x" + " x".repeat(n));
    fs.writeFileSync(d + "/near", "x" + near.join("x") + "x");
    // U+100000 is astral with an F4 lead byte. U+1F600 alone has an F0 lead, so a count of only
    // `\360` leads agreed with node on every case here until this one was added.
    const lens = ["", "plain ascii", "é", "\u{1F600}", "aé\u{1F600}中", "é".repeat(6), "\u{100000}", "a\u{100000}b\u{50000}"];
    lens.forEach((s, i) => { fs.writeFileSync(d + "/len" + i, s); fs.writeFileSync(d + "/lenwant" + i, String(s.length)); });
    fs.writeFileSync(d + "/counts", n + " " + near.length + " " + lens.length + "\n");
  ' "$i120_tmp" 2>/dev/null
  i120_memn=''; i120_nearn=''; i120_lenn=''
  [ -r "$i120_tmp/counts" ] && read -r i120_memn i120_nearn i120_lenn < "$i120_tmp/counts"
  # THE PROBE. node's set must be the shape that discriminates: more than the six ASCII members
  # (or the gap this arm exists for is not in the population), and every near-miss genuinely
  # outside it (or the "left untouched" direction asserts nothing).
  if [ "${i120_memn:-0}" -le 6 ] || [ "${i120_nearn:-0}" -lt 3 ] || [ "${i120_lenn:-0}" -lt 5 ]; then
    err "I120's derivation is not discriminating: node reported ${i120_memn:-0} whitespace member(s), ${i120_nearn:-0} near-miss(es) and ${i120_lenn:-0} length case(s). The non-ASCII members and the near-misses are what separate a correct rendering from \`[[:space:]]\`; without them every comparison below agrees for the wrong reason."
  else
    # ONE clean bash runs the shipping bodies. Files are read with `$(< f)`, which forks no `cat`.
    # Its last line is the findings line (empty when it agrees with node).
    i120_out="$(I120_N="$i120_body_n" I120_L="$i120_body_l" I120_D="$i120_tmp" I120_C="$i120_lenn" bash -c '
      lens_agree() { i=0; while [ "$i" -lt "$I120_C" ]; do
          [ "$(cite_nlen "$(< "$I120_D/len$i")")" = "$(< "$I120_D/lenwant$i")" ] || { printf "len%s " "$i"; }
          i=$((i + 1)); done; }
      mem="$(< "$I120_D/mem")"; memwant="$(< "$I120_D/memwant")"; near="$(< "$I120_D/near")"
      eval "$I120_N"; eval "$I120_L"
      f=""
      [ "$(cite_norm "$mem")" = "$memwant" ] || f="$f members"
      [ "$(cite_norm "$near")" = "$near" ] || f="$f near-miss"
      l="$(lens_agree)"; [ -z "$l" ] || f="$f ${l% }"
      printf "F:%s\n" "$f"' 2>&1)"
    i120_last="${i120_out##*$'\n'}"
    # The findings line carries an `F:` prefix because `$( )` strips a trailing newline, and an
    # EMPTY findings line would otherwise vanish. A child that died before printing it has no
    # `F:` line, and that reads as a finding, never as agreement.
    case "$i120_last" in
      F:*) i120_got="${i120_last#F:}" ;;
      *)   i120_got=" no findings line from the child bash (output: ${i120_out})" ;;
    esac
    if [ -n "$i120_got" ]; then
      err "I120: the shipped citation-floor measure disagrees with node on:${i120_got}. members: cite_norm() left an ECMAScript \\s character uncollapsed, so a quote padded with it passes the bash floor while the predicate counts it as whitespace -- on --any-authorized that is a padded quote counted AUTHORIZED. near-miss: it collapsed a character node does not. lenN: cite_nlen() counted a length node's .length does not, so the floor sits at a different place in bash. Fix the body at all four I103 sites."
    fi
  fi
  rm -rf "$i120_tmp"
fi

# --- I93: an "examined nothing" verdict is ONE token across every emitter of it ----
# vocabulary: empty-subject verdict token
# vocabulary-invariant: I93
# vocabulary-owner: core/skills/ai-dlc/enforcement-map.yaml
# vocabulary-extract: empty-subject-verdict
# vocabulary-emitters: @owner-declares
# vocabulary-readers: @owner-declares
#
# WHY. Three core validators printed "this run examined nothing" in three spellings at three
# exit codes -- `AUDITED NOTHING` at 4, `PASS -- NOTHING VERIFIED` at 0, `VACUOUS:` at 78 --
# and no vocabulary joined them. Each was argued at length in its own header and none was
# wrong on its own terms; the DISAGREEMENT was the defect, because an operator reading a gate
# log had to know three grammars to recognise one state and a fourth emitter would have
# invented a fourth spelling with nothing to stop it.
#
# THE EXIT CODES ARE NOT BOUND HERE AND MUST NOT BE. 4, 0 and 78 are per-validator caller
# contracts, each argued in its own header (4 = not a pass, the caller decides; 0 = a legal
# state that must still say what it did not do; 78 = a check that COULD NOT run must not share
# a code with one that ran and passed). Unifying them is consumer-visible and is not this
# arm's business. One token says "nothing was examined"; the code says what that is worth.
#
# THE OWNER IS THE MAP, NOT ONE OF THE THREE. They are co-equal peers, so promoting one picks
# a winner on no criterion; the map is the only file in the tree that declares all three under
# `enforcer:` (derived, not asserted: the set of files naming all three emitters is this file,
# the map, the CHANGELOG, docs/ and the generated readset table).
#
# THE FALSE-POSITIVE NARROWING IS THE EMISSION SITE, NOT A DELIMITER, and that is a departure
# from the sibling readers of I39 on purpose. Those narrow with backticks because SKILL.md
# writes every status in backticks and a bare `grep -F` on one member matches a longer member
# containing it. Neither holds here: this corpus is shell and Python, where a backtick RUNS
# the quoted word (I85 fails the push on one), and the set has a single member with no longer
# sibling to be confused with. What a whole-file `grep -qF` gets wrong in THIS corpus is a
# COMMENT -- the same defect one grain over -- so esv_sites drops comment-only lines.
#
# HOW THE FALSE-POSITIVE SET REACHED ZERO, WHICH IS PART OF THE ARM. Over the REAL tree the
# narrowed and unnarrowed forms both report zero, because this change rewrote each emitter's
# exit-code TABLE along with its emission; the real corpus does not discriminate the two and
# therefore cannot be the evidence for the narrowing. What discriminates them is the shape
# arm C has to TOLERATE: a validator whose header RECORDS the retirement -- "78 = EXAMINED
# NOTHING; was VACUOUS: until the vocabulary landed, so a consumer grepping old gate logs
# finds those runs under the new token". That is the right thing for a header to say. Seeded
# and measured side by side in one invocation: narrowed 0 findings, unnarrowed 3, with the
# declared token found on the seed's one emitting line as the control. The narrowing buys
# exactly that, and the probe below asserts both directions of it before the corpus is read.

# `esv_sites <token> <file>...` -> "file:line" for each NON-COMMENT line carrying the token.
# ONE awk over the whole file list rather than a loop: the fixture-suite pole invokes this
# script and a per-file fork is a change to the suite's wall clock. The token is carried by
# `-v`, which strips one level of escaping and transports no newline -- safe here only
# because the declared token holds neither.
esv_sites() {
  esv_t="$1"; shift
  awk -v t="$esv_t" '
    { if (index($0, t) == 0) next
      s = $0; sub(/^[[:space:]]+/, "", s)
      if (substr(s, 1, 1) == "#") next
      print FILENAME ":" FNR }
  ' "$@"
}

# `esv_novel <token> <file>...` -> "file:line" for the FIRST line of each file that states an
# empty subject in a spelling of its own and whose file carries the declared token NOWHERE
# outside a comment. This is arm E's whole decision, factored out so the probe below can drive
# it in six directions before the corpus is read.
#
# ONE awk over the whole file list, and the SAME population arm D sweeps -- every file in
# core/scripts/ and scripts/, at any extension. Arm D's own header records why the extension
# is not the population: a `.js` validator can join this vocabulary too, and `scripts/ab-lead-
# model.js:272` is a live instance of exactly that, so an `*.sh` narrowing here would
# reintroduce one grain over the blindness arm D exists to delete.
#
# THE GRAMMAR IS A VERDICT PHRASE AT AN EMISSION SITE, AND BOTH HALVES WERE MEASURED.
#
# The PHRASE is four alternations over one verb list -- "<verb>ed nothing", "nothing was
# <verb>ed", "nothing to <verb>", "no <noun> was <verb>ed" -- where the verb is one of the
# nineteen this corpus actually uses for adjudication. It is deliberately not the bare word
# "nothing": measured over the two directories, 446 non-comment lines carry it and 21 are
# verdict phrases, so a bare-word scan is a 21-in-446 signal and a hand list of 425
# exemptions. The verb list is what takes it to 21.
#
# The EMISSION SITE is the narrowing that takes the remainder to zero false positives, and it
# is the same narrowing arm D already uses one grain finer. esv_sites drops a `#` comment
# because an exit-code TABLE is not an emission; this additionally requires the line to BE a
# call to one of the six output verbs this corpus emits through (echo/printf/say/note/print/
# console.log), at the start of a statement. That acquits, by grammar and with no hand list:
#   - `err "...nothing below was read..."` and its seven siblings INSIDE THIS UNIT, plus every
#     other validator's err/fail/warn/die argument. A failure message is not the empty-subject
#     verdict, and this arm must not be exempted from its own host file -- an ESV_EXEMPT line
#     for scripts/validate-enforcement-map.sh would acquit every future real emitter added
#     here, which is the shape mechanism-design.md calls a mechanism defending its own defect.
#   - a Python docstring (core/scripts/report-propagation-fanout.sh:344) and an awk-program
#     comment inside a shell string (validate-artifact-budget.sh:894), neither of which is a
#     statement beginning with an output verb.
#   - `# ... nothing to compare` comment prose in ten fixtures and two reconcile helpers.
#
# TWO NARROWINGS WERE BUILT AND REFUTED BY MEASUREMENT, and they are recorded because both
# read as obviously right. (1) DROP STDERR: `>&2` looks like the diagnostic channel, and 19 of
# the 30 non-comment lines that emit the DECLARED token today go to stderr -- audit-upstream-
# routing.sh and validate-spec-join.sh emit every one of theirs there. A stderr narrowing
# therefore acquits the majority of the vocabulary's own conforming emissions and would be a
# blind spot the size of the arm. (2) KEY ON `exit 0` PROXIMITY: 17 of those same 30 sit at
# exit 2 and one at 78, and the map's own comment says 4, 0 and 78 all carry this token, so an
# exit-code key contradicts the declaration it enforces.
#
# ONE FINDING PER FILE LISTING EVERY LINE, and the file is skipped entirely when it already
# emits the declared token somewhere outside a comment. Both follow from what the arm asks:
# whether a FILE has joined the vocabulary. validate-cycle-commits.sh states its worklist
# verdict on four lines and validate-bmad-invocations.sh -- a declared emitter -- says
# "nothing to resolve against" at :123 for a DIFFERENT state than the token it prints at :160,
# so a per-line finding would demand four separate convergences for one verdict and would fire
# on a conforming emitter. The LINES are still all named, because a finding that reports only
# the first leaves the reader converging one line of four and reading the arm's next run as a
# regression; it also hides that a file's first candidate can be a FAILURE path (core-paths.sh
# :158) while its real empty-subject verdict is elsewhere (:182).
#
# TWO NARROWING CLAUSES REMAIN, AND EACH WAS MEASURED AGAINST THE CONFORMING SET BEFORE IT
# SHIPPED -- which is the question that matters, since a clause that acquits a real emission is
# a blind spot and reads exactly like one that acquits only noise.
#
#   `%-Ns`      sprint-status.sh prints a per-VIEW report ROW -- `"  %-15s no \`stories:\` key
#               -- nothing to compare"` -- which is one item's line in a table, not the run's
#               verdict; that run's own verdict is three lines away and this arm reports it.
#               0 of the 30 declared token emissions carry a `%-Ns` field.
#   `> path/`   a line whose output is REDIRECTED INTO A FILE is writing a fixture or a probe
#               seed, not reporting to an operator. 0 of the 30 declared token emissions redirect
#               to a path (they go to stdout or to `&2`), so the clause cannot acquit a conforming
#               one either. It is keyed on a `/` after the `>` for exactly that reason: `>&2` is not a
#               path.
# THE EMISSION-VERB LIST IS SIX, AND TWO REAL SHAPES SIT OUTSIDE IT: a `cat <<EOF` heredoc
# BODY line, and a `sys.stderr.write(` call. A verdict spelled through either escapes this arm.
# Both are empty today, each against a control in the same pass: 0 verdict phrases inside a
# heredoc body over 11 opened heredocs and 228 body lines, and 0 through `sys.stderr.write(`
# while 11 files call it, against 146 verdict-phrase lines overall.
#
#   `there is   a HYPOTHETICAL clause -- "without a floor THERE IS NOTHING TO compare a sprint
#    nothing    against" (validate-spec-adoption.sh's `adopted_from_sprint` refusal, a malformed-declaration `return 1`) --
#    to ...`    argues about what a state would mean; it does not report that this run examined
#               nothing. BL-221's own entry names a `return 1` failure path as one of the three
#               false positives that sank the earlier prototype, and this is that row. The
#               discriminator is the existential subject: a verdict says "nothing WAS compared"
#               about the run just made, while this says "there is nothing to compare" about a
#               hypothetical one. 0 of the 30 declared token emissions use the existential form.
esv_novel() {
  esv_n_t="$1"; shift
  awk -v t="$esv_n_t" '
    BEGIN {
      PAST = "EXAMINED|AUDITED|JUDGED|CHECKED|VERIFIED|COMPARED|INSPECTED|VALIDATED|ADJUDICATED|CONFIRMED|ASSESSED|EVALUATED|REVIEWED|SCORED|MEASURED|CLASSIFIED|SCANNED|TESTED|RESOLVED"
      BASE = "EXAMINE|AUDIT|JUDGE|CHECK|VERIFY|COMPARE|INSPECT|VALIDATE|ADJUDICATE|CONFIRM|ASSESS|EVALUATE|REVIEW|SCORE|MEASURE|CLASSIFY|SCAN|TEST|RESOLVE"
      VERD = "(" PAST ") NOTHING|NOTHING (WAS|WERE|HAS BEEN|HAVE BEEN) (" PAST ")|NOTHING TO (" BASE ")|NO [A-Z]+ (WAS|WERE) (" PAST ")"
      HYPO = "THERE (IS|WAS|ARE|WERE) NOTHING TO"
      EMIT = "(^|[;)&|{}][[:blank:]]*)(echo|printf|say|note|print|console\\.log)[[:blank:](]"
    }
    { s = $0; sub(/^[[:blank:]]+/, "", s)
      if (substr(s, 1, 1) == "#") next
      if (index($0, t) > 0) { tok[FILENAME] = 1; next }
      if (s !~ EMIT) next
      if ($0 ~ /%-[0-9]+(\.[0-9]+)?s/) next
      if ($0 ~ /\>[[:blank:]]*"?\$?[A-Za-z0-9_.{}]*\//) next
      u = toupper($0)
      if (u !~ VERD) next
      if (u ~ HYPO) next
      if (!(FILENAME in hit)) ord[++n] = FILENAME
      hit[FILENAME] = (FILENAME in hit) ? hit[FILENAME] "," FNR : "" FNR }
    END { for (i = 1; i <= n; i++) if (!(ord[i] in tok)) print ord[i] ":" hit[ord[i]] }
  ' "$@"
}

# `esv_glob_matched <count> <first-element>` -> 0 if a `*` glob matched, 1 if it did not.
#
# WHY THIS EXISTS RATHER THAN A PER-FILE `[ -f ]` FILTER. The obvious idiom --
# `for f in dir/*.sh; do [ -f "$f" ] && arr[...]="$f"; done` -- costs ONE FORK PER CANDIDATE.
# Measured by differential on this file: the loop over scripts/*.sh, 19 files, cost 18 forks
# on its own, and the identical loop over core/scripts/*.sh was paying 48. This script is
# invoked by the fixture-suite pole, where a fork is wall clock. An unmatched glob expands to
# the literal pattern, which is exactly one element and is not a file, so ONE test decides the
# whole question and the array is taken from the expansion in one step.
esv_glob_matched() { [ "$1" -gt 1 ] || [ -f "$2" ]; }

# `esv_undeclared <sites> <declared> <exempt> <root>` -> one REPO-RELATIVE path per line,
# deduped, for every file appearing in <sites> (esv_sites' "path:line" rows) that is in
# NEITHER <declared> nor <exempt>. This is arm D's whole decision, factored out so the probe
# below can drive it in all four directions before the corpus is read -- an inline reverse
# join would be a check whose ability to fire nobody had established.
#
# FORK-FREE ON PURPOSE. The dedupe is an in_lines accumulator rather than `sort -u`, and the
# membership tests are the same helper for the reason stated at its definition: this script is
# invoked by the fixture-suite pole, where a fork is wall clock.
esv_undeclared() {
  esv_u_seen=""; esv_u_out=""
  while IFS= read -r esv_u_row; do
    [ -n "$esv_u_row" ] || continue
    esv_u_p="${esv_u_row%:*}"
    esv_u_p="${esv_u_p#$4/}"
    [ -n "$esv_u_p" ] || continue
    in_lines "$esv_u_p" "$esv_u_seen" && continue
    esv_u_seen="$esv_u_seen$esv_u_p
"
    in_lines "$esv_u_p" "$2" && continue
    in_lines "$esv_u_p" "$3" && continue
    esv_u_out="$esv_u_out$esv_u_p
"
  done <<EOF
$1
EOF
  printf '%s' "$esv_u_out"
}

# `esv_rows <yaml>` -> "<key><TAB><value>" rows for the empty_subject_verdict: block ALONE.
# Scoped to the block and exited at the next top-level key, so a `token:` under any other
# key cannot leak in -- the probe below seeds one on each side to prove it.
esv_rows() {
  awk '
    /^empty_subject_verdict:/                     { on = 1; next }
    on && /^[^[:space:]#]/                        { exit }
    !on                                           { next }
    /^  [a-z_]+:[[:space:]]*$/                    { k = $1; sub(/:$/, "", k); next }
    /^  [a-z_]+:[[:space:]]*[^[:space:]]/         { k = $1; sub(/:$/, "", k)
                                                    v = $0
                                                    sub(/^  [a-z_]+:[[:space:]]*/, "", v)
                                                    print k "\t" v; k = ""; next }
    /^    - /                                     { if (k != "") { v = $0
                                                      sub(/^    - /, "", v)
                                                      gsub(/^"|"$/, "", v)
                                                      print k "\t" v } }
  ' "$1"
}
esv_val() { awk -F'\t' -v k="$1" '$1 == k { print $2 }' <<EOF
$2
EOF
}

  esv_rows_all="$(esv_rows "$MAP")"
  esv_tok="$(esv_val token "$esv_rows_all")"
  esv_emitters="$(esv_val emitters "$esv_rows_all")"
  esv_readers="$(esv_val readers "$esv_rows_all")"
  esv_retired="$(esv_val retired "$esv_rows_all")"
  if [ -z "$esv_tok" ] || [ -z "$esv_emitters" ] || [ -z "$esv_readers" ] || [ -z "$esv_retired" ]; then
    err "I93: the \`empty_subject_verdict:\` block in $MAP did not yield all four of token/emitters/readers/retired (token='$esv_tok'; $(printf '%s' "$esv_emitters" | grep -c .) emitter(s), $(printf '%s' "$esv_readers" | grep -c .) reader(s), $(printf '%s' "$esv_retired" | grep -c .) retired spelling(s)). Either the block was removed or its shape changed. This fails closed: with an empty declaration every loop below iterates zero times and the arm reports a unified tree it never looked at."
  else
    # ARM A -- every declared emitter EMITS the token, and emits no retired spelling.
    #
    # ONE awk over the WHOLE declared list per token, never one awk per file. `esv_sites`
    # already takes a file list for exactly this reason, and the first cut of the v0.416.0
    # widening ignored it: going from 3 emitters to 14 under a per-file loop cost 4 forks
    # each and pushed the tree 42 over FORK_BUDGET, which `validator-fork-budget` caught on
    # the push. This shape costs 1 + one-per-retired-spelling forks whatever the
    # declaration's length, so the list can grow again without touching the budget.
    esv_paths=()
    while IFS= read -r esv_f; do
      [ -n "$esv_f" ] || continue
      if [ ! -f "$REPO_ROOT/$esv_f" ]; then
        err "I93: $MAP declares '$esv_f' as an emitter of the empty-subject verdict and no such file exists. A scan over a missing file reads exactly like an emitter that conforms."
        continue
      fi
      esv_paths[${#esv_paths[@]}]="$REPO_ROOT/$esv_f"
    done <<EOF
$esv_emitters
EOF

    if [ "${#esv_paths[@]}" -gt 0 ]; then
      # Matched by path PREFIX against the `FILENAME:FNR` rows awk prints, so the join is a
      # shell case rather than a grep per file -- same answer, no fork.
      esv_tok_hits="$(esv_sites "$esv_tok" "${esv_paths[@]}")"
      for esv_p in "${esv_paths[@]}"; do
        case "$esv_tok_hits" in
          *"$esv_p:"*) : ;;
          *) err "I93: ${esv_p#$REPO_ROOT/} is declared an emitter of the empty-subject verdict and no line of it OUTSIDE A COMMENT prints '$esv_tok'. Either it stopped emitting the verdict, or it emits a spelling of its own -- which is the three-grammar state this vocabulary replaced. The token is declared at $MAP \`empty_subject_verdict: token:\`; change it there and here in one commit, never in one emitter." ;;
        esac
      done
      while IFS= read -r esv_r; do
        [ -n "$esv_r" ] || continue
        esv_hit="$(esv_sites "$esv_r" "${esv_paths[@]}")"
        [ -z "$esv_hit" ] || \
          err "I93: a declared emitter emits the RETIRED spelling '$esv_r' at $esv_hit. It was replaced by '$esv_tok' precisely so that one state has one grammar; an emitter carrying both prints two names for one thing and an operator grepping the gate log for either finds half the runs."
      done <<EOF
$esv_retired
EOF
    fi

    # ARM B -- every declared reader NAMES the token and no retired spelling. These are
    # step files an agent reads at a gate: a step that restates a spelling the script no
    # longer prints tells the agent to look for a line that will never appear. Read with
    # `$(<file)` and matched with in_body, so the whole arm costs no fork -- and matched
    # WHOLE-FILE deliberately, because prose has no emission site to key on and `#` is a
    # markdown heading rather than a comment.
    while IFS= read -r esv_f; do
      [ -n "$esv_f" ] || continue
      if [ ! -f "$REPO_ROOT/$esv_f" ]; then
        err "I93: $MAP declares '$esv_f' as a reader of the empty-subject verdict and no such file exists."
        continue
      fi
      esv_body="$(<"$REPO_ROOT/$esv_f")"
      in_body "$esv_tok" "$esv_body" || \
        err "I93: $esv_f is declared a reader of the empty-subject verdict and never names '$esv_tok'. It is a step file an agent reads AT the gate; if it does not carry the token the agent is told to read a report line by a name nothing prints."
      while IFS= read -r esv_r; do
        [ -n "$esv_r" ] || continue
        ! in_body "$esv_r" "$esv_body" || \
          err "I93: $esv_f still restates the RETIRED spelling '$esv_r'. The emitters print '$esv_tok' now, so this instructs an agent to look for a line that no longer exists."
      done <<EOF
$esv_retired
EOF
    done <<EOF
$esv_readers
EOF

    # ARM C -- no OTHER shipped validator revives a retired spelling. Arm A holds the three
    # declared emitters; this holds the rest of core/scripts/, which is where a fourth
    # emitter would appear. Scoped to emissions for the reason in the header: every one of
    # the three retired spellings still appears, correctly, in the exit-code COMMENT tables
    # and headers that record what each code used to be called.
    esv_files=("$REPO_ROOT"/core/scripts/*.sh)
    esv_glob_matched "${#esv_files[@]}" "${esv_files[0]}" || esv_files=()
    # HELD IN A VARIABLE RATHER THAN COMPUTED AND DISCARDED, so the message below can say what
    # the scan actually found. Assigned INSIDE the empty-glob guard,
    # never above it: `esv_sites "$tok"` with no file arguments reads STDIN and hangs, and an
    # empty array expansion is an error under `set -u` on the bash 3.2 this must run on.
    esv_core_hits=""
    if [ "${#esv_files[@]}" -eq 0 ]; then
      err "I93: the glob core/scripts/*.sh matched no file, so arm C's sweep for revived spellings would report a clean tree having opened nothing. An unmatched glob and a conforming corpus print the same zero."
    elif esv_core_hits="$(esv_sites "$esv_tok" "${esv_files[@]}")"; [ -z "$esv_core_hits" ]; then
      # THE POSITIVE CONTROL, IN THE SAME INVOCATION AS THE ZEROS BELOW. Arm A already
      # requires each declared emitter to print the token and all three live under
      # core/scripts/, so the identical scan over this file list MUST find them. If it does
      # not, the sweep is not reading the corpus it was handed and every "no revived
      # spelling" below is a zero taken over nothing.
      err "I93: arm C's control failed -- scanning $(printf '%s' "${#esv_files[@]}") core/scripts/*.sh file(s) for the DECLARED token '$esv_tok' found no emission, while arm A above requires three of those files to emit it. The file list or esv_sites is not reading the tree, so the retired-spelling sweep below cannot be believed."
    else
    while IFS= read -r esv_r; do
      [ -n "$esv_r" ] || continue
      esv_hits="$(esv_sites "$esv_r" "${esv_files[@]}" | sed "s|^$REPO_ROOT/||" | tr '\n' ' ')"
      [ -z "$esv_hits" ] || \
        err "I93: the retired empty-subject spelling '$esv_r' is emitted again under core/scripts/: $esv_hits. This vocabulary exists because three validators each invented their own name for one state. The declared token is '$esv_tok' ($MAP \`empty_subject_verdict:\`); if a new validator needs this verdict it emits that, and if the token itself must change it changes at the owner."
    done <<EOF
$esv_retired
EOF
    fi

    # ARM D -- THE REVERSE JOIN: every file that EMITS the token is DECLARED an emitter.
    #
    # WHY IT IS A SEPARATE ARM AND NOT A WIDENING OF ARM A. Arms A and B ask whether every
    # DECLARED file emits. Nothing asked the other direction, so a validator that adopted this
    # vocabulary without registering joined it silently and docs/vocabulary-index.md
    # under-reported the set by however many files the last author forgot. A join that runs one
    # way is the mirror of a check that cannot fire -- green forever in the direction nobody is
    # watching. Measured before this arm existed: a new core/scripts validator whose ONLY
    # emission was the declared token, named nowhere in the map, drove this script to rc 0 with
    # no finding, against controls showing the unseeded copy passed, the seed genuinely emitted
    # under the same non-comment reader arm A uses, and the seeded name was genuinely absent.
    #
    # THE POPULATION IS THE TWO VALIDATOR DIRECTORIES AND THE EXCLUSIONS ARE STATED. A file
    # that EMITS this verdict is a validator, and a validator lives in core/scripts/ (shipped)
    # or scripts/ (distribution-only). Both are swept. core/fixtures/ is NOT, and that is a
    # decision rather than an oversight: a fixture carries the token because it ASSERTS on one,
    # so sweeping fixtures would demand an exemption per fixture, which is exactly the
    # hand-list this arm exists to delete. docs/ and CHANGELOG.md are prose about the
    # vocabulary and are excluded for the same reason. Ask of this arm what its population
    # EXCLUDES, because a coverage proof cannot see outside its own.
    #
    # WIDER THAN ARM C's `*.sh`, AND DELIBERATELY. Arm C sweeps shipped SHELL validators for a
    # retired SPELLING, which is a shell-grammar question. This arm asks who joined a
    # vocabulary, and no file extension answers that: core/scripts/gen-architecture-index.js,
    # scripts/ab-lead-model.js and scripts/verify-backlog-bl056.py exist TODAY, so an `*.sh`
    # sweep would have shipped a reverse join carrying the same blind spot, one grain over,
    # as the forward join it exists to fix. Both directories are FLAT -- derived, `find
    # -mindepth 1 -maxdepth 1 -type d` returns 0 for each against a control of 10 under core/
    # -- so a bare `*` matches files only and awk is never handed a directory.
    #
    # THE EXEMPTION CARRIES ITS REASON AND IS ITSELF CHECKED IN THREE DIRECTIONS. An
    # unreasoned exemption is indistinguishable from a forgotten declaration; an exemption for
    # a file that no longer exists, or that no longer emits, is a silent widening of the blind
    # spot. So a bare path fails, a missing file fails, a non-emitting file fails, and a path
    # that is BOTH declared and exempt fails. That last one is the state that satisfies neither
    # reading of the declaration.
    #
    # ONE LINE PER EXEMPTION, `<path> <reason>`. Every one is a `scripts/` file, and they are
    # all here for ONE reason with one shape: the map SHIPS and these do not, so declaring any
    # of them writes an emitter path into every consumer tree that resolves nowhere and can
    # never be falsified at the only place it is wrong. The first is the file that PROVED arm D
    # was missing, which is the shape the entry that filed it predicted: the only file
    # demonstrating the gap is also the only file that must not be declared. The other two
    # joined when arm E converged them -- and note that the exemption is keyed on the
    # DISTRIBUTION-ONLY property, never on the file being this arm's host. An exemption for
    # this script because arm E lives in it would acquit every future real emitter added here.
    ESV_EXEMPT='scripts/validate-plan-shape.sh does not ship, while core/skills/ai-dlc/enforcement-map.yaml does, so declaring it would write an emitter path into every consumer tree that resolves nowhere and can never be falsified at the only place it is wrong.
scripts/validate-enforcement-map.sh does not ship either -- it checks the distribution s own two writers against each other, which a consumer has neither of -- so the same reason holds: a declared path would resolve nowhere in a consumer tree.
scripts/ab-lead-model.js does not ship; it prices this repository s own transcript corpus against two model tiers and no consumer has that corpus, so a declared path would resolve nowhere in one.
scripts/pregate-self-check.sh does not ship; it runs this repository s own validators and fixtures over a builder s diff before a gate slot, and no consumer has that gate, so a declared path would resolve nowhere in a consumer tree.'

    esv_exempt_paths=""
    while IFS= read -r esv_x; do
      [ -n "$esv_x" ] || continue
      esv_xp="${esv_x%% *}"
      esv_xr="${esv_x#* }"
      if [ -z "$esv_xp" ] || [ "$esv_xr" = "$esv_xp" ] || [ -z "$esv_xr" ]; then
        err "I93: arm D's exemption list carries '$esv_x' with no reason after the path. An unreasoned exemption reads exactly like a forgotten declaration, and the next author cannot tell which it was. Write '<path> <why this file must not be declared>'."
        continue
      fi
      if in_lines "$esv_xp" "$esv_emitters"; then
        err "I93: '$esv_xp' is BOTH declared an emitter in $MAP and exempted from arm D's reverse join. Those are opposite claims about one file and nothing downstream can tell which was meant; delete one."
      fi
      esv_exempt_paths="$esv_exempt_paths$esv_xp
"
    done <<EOF
$ESV_EXEMPT
EOF

    # TWO ARRAYS AND TWO TESTS, ONE SCAN. `esv_glob_matched` answers for ONE glob: with two
    # patterns concatenated, a tree where NEITHER matched still holds two elements and the
    # count test reads as a match, which is a guard that cannot fire on the state it exists
    # for. So each population is tested on its own and the awk still runs once.
    esv_rev_core=("$REPO_ROOT"/core/scripts/*)
    esv_rev_dist=("$REPO_ROOT"/scripts/*)
    esv_rev_ok=1
    esv_glob_matched "${#esv_rev_core[@]}" "${esv_rev_core[0]}" || {
      err "I93: the glob core/scripts/* matched no file, so arm D's reverse sweep would report every emitter declared having opened half of nothing. An unmatched glob and a conforming corpus print the same zero."
      esv_rev_ok=0
    }
    esv_glob_matched "${#esv_rev_dist[@]}" "${esv_rev_dist[0]}" || {
      err "I93: the glob scripts/* matched no file, so arm D's reverse sweep would never see a distribution-only emitter -- which is the half that PROVED this arm was missing."
      esv_rev_ok=0
    }
    esv_all_hits=""
    esv_scan_rc=0
    if [ "$esv_rev_ok" -ne 0 ]; then
      esv_all_hits="$(esv_sites "$esv_tok" "${esv_rev_core[@]}" "${esv_rev_dist[@]}")"
      esv_scan_rc=$?
    fi

    # THE SCAN'S OWN STATUS IS READ, AND IT IS THE ARM THAT WAS MISSING AT v0.419.0.
    # BSD awk ABORTS on a file it cannot open rather than skipping it, so ONE broken symlink in
    # either directory ends the walk: esv_sites returns nothing, arm D reports no undeclared
    # emitter over a corpus it never finished, and the only surviving symptom is the exemption
    # control below firing with a message about the EXEMPTION -- which sends the reader to
    # scripts/validate-plan-shape.sh when the cause is a dangling link somewhere else entirely.
    # Measured on the release that shipped this: `5efb3d17^` exited 0 on such a tree and
    # `5efb3d17` exited 1, with a bare `awk: can't open file` on stderr as the whole diagnosis.
    #
    # THE GLOB IS NOT NARROWED TO REGULAR FILES, and that is a measurement rather than a
    # preference. `find -maxdepth 1 -type f` would exclude the dangling link by construction,
    # which is the partition this repo prefers over a detector -- but this file's cost metric
    # charges per directory entry examined, and one find over the two populations measured
    # +116 against a budget with 26 of headroom. A per-file `[ -f ]` filter is worse again at
    # one per candidate. So the abort is ATTRIBUTED rather than prevented, the arm fails
    # CLOSED, and the operator is told which question to ask.
    [ "$esv_scan_rc" -eq 0 ] || \
      err "I93: arm D's sweep over core/scripts/ and scripts/ exited $esv_scan_rc rather than 0, so it did not finish reading its population and every absence it reports below is a zero taken over a corpus nobody proved was read. The cause is a path in one of those two directories that this run cannot open -- a broken symlink, or a regular file without read permission. awk names it on stderr."

    # THE EXEMPTION IS ARM D'S POSITIVE CONTROL, IN THE SAME INVOCATION AS ITS ZERO. Every
    # exempt file must still be found EMITTING by the sweep above; if it is not, the exemption
    # is vestigial and the "no undeclared emitter" verdict below is a zero taken over nothing.
    #
    # IT STANDS DOWN WHEN THE SCAN DID NOT FINISH. Both arms are genuinely true when awk aborts
    # mid-walk, and two findings for one cause is exactly how a reader ends up at the wrong
    # file: all this control can say is "the exempt file does not emit", which is a statement
    # about the exemption, while the cause is a path the run could not open. The scan-status arm
    # OWNS that case; this one owns the case where the scan COMPLETED and the exemption is
    # genuinely stale. Two arms that overlap are made to disagree here rather than left to fire
    # together.
    #
    # THE STAND-DOWN IS A SEPARATE VARIABLE, NEVER A BLANKING OF esv_exempt_paths. That list is
    # ALSO the third argument to the reverse join below, so clearing it stands the control down
    # AND un-exempts every exempt file in one move -- the join then reports each of them as an
    # undeclared emitter, and the aborted sweep yields one finding per exemption instead of the
    # one the scan-status arm owns. That was latent while there was exactly one exemption whose
    # file the aborted sweep had not reached; measured the moment a second was added, on a
    # dangling-symlink tree: 2 findings, the second naming a file whose exemption is sound.
    esv_exempt_ctl="$esv_exempt_paths"
    [ "$esv_scan_rc" -eq 0 ] || esv_exempt_ctl=""
    while IFS= read -r esv_xp; do
      [ -n "$esv_xp" ] || continue
      if [ ! -f "$REPO_ROOT/$esv_xp" ]; then
        err "I93: arm D exempts '$esv_xp' from the reverse join and no such file exists. An exemption naming a file that has moved silently widens the sweep's blind spot, and it reads exactly like an exemption that is doing its job."
      elif ! in_body "$REPO_ROOT/$esv_xp:" "$esv_all_hits"; then
        err "I93: arm D exempts '$esv_xp' and arm D's own sweep found no line of it outside a comment printing '$esv_tok'. Either the file stopped emitting the verdict -- in which case the exemption is vestigial and must be deleted, since a guard whose removal changes nothing is not load-bearing -- or the sweep is not reading its population and every zero it reports below is worthless."
      fi
    done <<EOF
$esv_exempt_ctl
EOF

    while IFS= read -r esv_u; do
      [ -n "$esv_u" ] || continue
      err "I93: $esv_u prints '$esv_tok' outside a comment and $MAP declares it neither an emitter of the empty-subject verdict nor an exemption. It has joined a controlled vocabulary without registering, so docs/vocabulary-index.md under-reports the set and nothing binds this file to the token if the token ever changes. Add it to \`empty_subject_verdict: emitters:\` in $MAP, or -- if it must not be declared, as a distribution-only file must not be -- add it to arm D's ESV_EXEMPT list with the reason."
    done <<EOF
$(esv_undeclared "$esv_all_hits" "$esv_emitters" "$esv_exempt_paths" "$REPO_ROOT")
EOF

    # ARM E -- NO VALIDATOR STATES THE EMPTY-SUBJECT VERDICT IN A SPELLING OF ITS OWN.
    #
    # WHY IT IS A FIFTH ARM AND NOT A WIDENING OF ARM C. Arm C refuses three RETIRED
    # spellings BY NAME, and an enumeration cannot reach a spelling nobody has written yet.
    # The map's own comment predicted this in as many words -- "a fourth spelling is how this
    # became three" -- and the debt was collected: measured on a `git archive HEAD` copy, a
    # seeded validator whose only emission was `NOTHING TO EXAMINE HERE` drove this script to
    # rc 0 with no finding, while the identical seed carrying the RETIRED `AUDITED NOTHING`
    # from the same position was caught. The escape was a property of the GRAMMAR, not of
    # where the probe sat. Arm D is the other half and cannot see this either: it joins on
    # files that print the DECLARED token, so a file that spells the verdict its own way is
    # outside arm D's population by construction.
    #
    # THE POPULATION IS ARM D's, EXACTLY. Same two directories, same any-extension sweep,
    # same excluded core/fixtures/ and docs/, and the same reasons -- which are stated at arm
    # D and not restated here. One consequence is load-bearing: `scripts/ab-lead-model.js` is
    # a live finding of this arm, so the `*.sh` narrowing arm D refuses would have shipped
    # this arm blind to a real instance on the day it landed.
    #
    # ITS OWN HOST FILE IS IN ITS OWN POPULATION, DELIBERATELY. `scripts/validate-enforcement-
    # map.sh` is swept by this arm like any other, and the eight `err` strings inside this
    # unit that carry empty-subject prose are acquitted by the emission-site grammar rather
    # than by a path exemption. An ESV_EXEMPT line for this file would acquit every real
    # emitter a later author adds to it, which is a mechanism defending its own defect; the
    # probe seeds that exact pair (`failpath.sh` against `novel.sh`) to prove the grammar
    # separates them and not the path.
    #
    # THE GRAMMAR AND THE FALSE-POSITIVE NARROWING ARE RECORDED AT `esv_novel`, above,
    # including the two narrowings that were built and REFUTED on measurement (stderr, and
    # exit-code proximity). FALSE-POSITIVE SET MEASURED AT 0 over the two directories at the
    # release tip: the arm reports nothing, every one of the nine files it reported before the
    # convergence now emits the declared token, and the three shapes it must never report --
    # a failure path, comment prose, a conforming emitter -- are each a seed in the probe
    # above rather than a claim here.
    #
    # A FINDING IS A CONVERGENCE, NOT AN EXEMPTION, AND THE REMEDY SAYS SO. The exit code
    # stays whatever that validator's own caller contract says (4, 0, 3 and 78 all carry this
    # token today) and the file's own prose stays after it; what changes is that one state has
    # one name. The one shape that is NOT converged is a failure message, and the grammar
    # already acquits those, so this arm has no exemption list of its own by construction.
    #
    # IT STANDS DOWN WHEN ARM D's SWEEP DID NOT FINISH, for arm D's own reason one arm over.
    # This arm reads the SAME two populations with the same awk, so a path awk cannot open ends
    # this walk too -- and it would then report over a corpus nobody finished reading, beside
    # the scan-status arm's finding, giving one cause two findings pointing at two files.
    #
    # AN EXEMPT PATH IS SKIPPED, AND THAT IS A PARTITION RATHER THAN A HOLE. This arm's whole
    # remedy is "emit the token and ADD THE FILE TO `emitters:`" -- and for an exempt path the
    # second half is the one thing that must never happen, because these three do not ship and
    # a declared path would resolve nowhere in a consumer. So on an exempt file this arm can
    # only ever print a remedy that contradicts the exemption two arms up.
    #
    # THE STATE IS NOT UNGUARDED, IT IS OWNED ELSEWHERE. An exempt file that stops emitting the
    # token is exactly what arm D's exemption CONTROL exists to catch, and it says so in its own
    # words ("the exemption is vestigial and must be deleted, or the sweep is not reading its
    # population"). Measured: mutating the token out of the one exempt file that carries it
    # produced BOTH findings for one cause, arm D's naming the right question and this arm's
    # naming a remedy that is forbidden for that path. Two arms that overlap are made to
    # disagree here rather than left to fire together, and the assertion beside A38's stand-down
    # now COUNTS the findings so a future overlap cannot pass on a message grep alone.
    if [ "$esv_rev_ok" -ne 0 ] && [ "$esv_scan_rc" -eq 0 ]; then
      while IFS= read -r esv_nv; do
        [ -n "$esv_nv" ] || continue
        esv_nv_rel="${esv_nv%%:*}"; esv_nv_rel="${esv_nv_rel#$REPO_ROOT/}"
        in_lines "$esv_nv_rel" "$esv_exempt_paths" && continue
        err "I93: ${esv_nv#$REPO_ROOT/} states an empty-subject verdict in a spelling of its own and prints '$esv_tok' nowhere. This is the fourth-spelling state the vocabulary exists to prevent: an operator reading a gate log has to know one more grammar to recognise one state, and docs/vocabulary-index.md reports a set this run is not in. Emit '$esv_tok' on that line -- keeping this validator's OWN exit code and its own prose after the token, since the codes are per-validator caller contracts and are deliberately not unified -- and add the file to \`empty_subject_verdict: emitters:\` in $MAP. If the line is a FAILURE message rather than a run that examined nothing, it is not this verdict and the emission-site grammar at esv_novel should already acquit it; a line reported here that is genuinely a failure path is a defect in that grammar, not a case for an exemption."
      done <<EOF
$(esv_novel "$esv_tok" "${esv_rev_core[@]}" "${esv_rev_dist[@]}")
EOF
    fi
  fi

# --- I100: no step file prescribes a BARE `git push` -----------------------------------
# A bare `git push` CANNOT SUCCEED on a branch that has never been pushed, and that is not an
# edge case: it is every sprint's FIRST handoff wherever a branch is cut per sprint. The
# reference consumer hit it live -- `fatal: The current branch <b> has no upstream branch` --
# and the handoff's own failure fallback swallowed it, because that fallback enumerates three
# ENVIRONMENTAL causes (no remote, offline, protected branch) and an unpublishable branch is
# none of them. The run reported success over a sprint's planning artifacts and party-mode
# transcripts left in git nowhere, and emitted a resume line for a successor with nothing
# durable behind it. Filed by that consumer as
# `PC-S307-HANDOFF-PUSH-IS-A-BARE-GIT-PUSH-SO-A-FIRST-HANDOFF-CANNOT-SUCCEED`.
#
# PUBLISHING THE BRANCH DOES NOT EXIT THE STATE, which is the half neither side assumed. A
# later run pushed the branch WITHOUT `-u`: the ref is on origin and byte-identical to local,
# and a bare `git push` STILL fails, because the condition is keyed on branch tracking
# configuration rather than on the ref existing remotely. Getting the bytes to the remote is
# not the fix; setting tracking is. Established jointly with that consumer, by neither of us
# beforehand.
#
# THE FIX WAS ALREADY IN THE TREE, ONE STEP FILE OVER. `ai-dlc-update`'s step 1 has resolved
# this exact state with `git push -u origin <branch>` all along, and `steps/retro.md` uses the
# `-u` form too. Two spellings of one command across three step files is what let the wrong one
# survive, so this binds the shape rather than trusting the next author to copy the right file.
#
# THE GRAMMAR IS THE PARENTHESISED PRESCRIPTION, AND THE NARROWING IS THE WHOLE ARM. Scanning
# for a bare `git push` token anywhere flags PROSE ABOUT the command -- `ai-dlc-update/SKILL.md`
# legitimately says "report the `git push` error" three times, and the repaired step files each
# carry the bold prohibition "never a bare `git push`". A proximity scan keyed on the
# prescription sentence flagged BOTH repaired files, on their own prohibition text: measured, 2
# of 2 hits were the fix itself. What discriminates is that a PRESCRIBED command appears
# parenthesised as the thing to run. FALSE-POSITIVE SET MEASURED AT 0 over core/**/*.md, with
# the arm firing on a seeded offender and staying quiet on both near-misses -- the compliant
# parenthesised `-u origin HEAD` form, and prose naming the bare command.
i100_hits="$(grep -rlF '(`git push`)' "$REPO_ROOT/core" --include='*.md' 2>/dev/null || true)"
if [ -n "$i100_hits" ]; then
  err "I100 step file(s) prescribe a BARE \`git push\`, which cannot succeed on a branch that has never been pushed -- every sprint's FIRST handoff where a branch is cut per sprint. Use \`git push -u origin HEAD\`, as ai-dlc-update step 1 and steps/retro.md already do. The failure does not surface: the handoff fallback treats it as environmental and reports success over work that reached no remote:"
  printf '  %s\n' $i100_hits >&2
fi

# --- I101: the adversarial exit ceiling is ONE number, in the enforcer and in the role ---
# The exit criteria are read by two parties that never meet. `team-roles/adversary.md` tells the
# reviewer which verdict its residue earns; `validate-adversarial-convergence.sh` arm B refuses a
# verdict the residue does not earn. If the two carry different numbers the reviewer stamps a
# verdict the gate rejects, and the cycle cannot terminate at all -- the deadlock class this
# validator's own header exists to describe, arrived at from the other side.
#
# WHY THIS ARM AND NOT PROSE. The criteria used to be the sentence "zero CRITICAL and zero MAJOR"
# restated in SIX places across five files, plus three bare literals inside the enforcer, with
# nothing joining any of them. Moving the number by operator instruction required finding all
# nine by hand, and one of the six was in `templates/QUICKSTART.md.template` -- a consumer-facing
# surface that no list of the sites named. The other five now CITE the declaration; these two
# cannot, because one is a shell constant and the other is the rule a model reads, so they are
# bound instead.
#
# BOTH SIDES ARE DERIVED AND AN UNRESOLVABLE SIDE IS A FAILURE, NOT A PASS. A grep that stops
# matching returns empty, and two empty strings compare equal -- which is this repo's canonical
# false green. Each side is required to be a number before they are compared.
#
# FALSE-POSITIVE SET: 0 by construction. The arm compares two derived integers and has no
# corpus to over-match; its failure modes are a real disagreement and an unresolvable side,
# and both are reported distinctly.
#
# ONE FORK FOR THE WHOLE ARM, DELIBERATELY. This validator is invoked by the suite pole and
# `validator-fork-budget` counts every fork it makes: the obvious `grep | sed | head` spelling
# of each side costs three apiece and put this file SIX over budget, and one `awk` per side
# still cost one too many. Both sides are extracted by a single `awk` over both files. The two
# patterns cannot collide across them -- one is a shell assignment, the other a markdown
# expression -- so no file discrimination is needed, and a missing file leaves the pair empty,
# which the `case` below reports as unresolvable rather than passing over.
i101_pair="$(awk '
  /^MAJOR_EXIT_CEILING=[0-9]+$/ { if (enf == "") { split($0, a, "="); enf = a[2] } }
  match($0, /findings_major - findings_major_underived <= [0-9]+/) {
    if (role == "") { s = substr($0, RSTART, RLENGTH); sub(/^.*<= /, "", s); role = s } }
  END { printf "%s %s\n", (enf == "" ? "x" : enf), (role == "" ? "x" : role) }' \
  "$REPO_ROOT/core/scripts/validate-adversarial-convergence.sh" \
  "$REPO_ROOT/core/team-roles/adversary.md" 2>/dev/null)"
i101_enf="${i101_pair%% *}"
i101_role="${i101_pair##* }"
[ -n "$i101_pair" ] || { i101_enf="x"; i101_role="x"; }
case "${i101_enf:-x}${i101_role:-x}" in
  *x*)
    err "I101 the adversarial exit ceiling could not be derived from both sides, so the join is VACUOUS and its silence means nothing. Enforcer (MAJOR_EXIT_CEILING= in core/scripts/validate-adversarial-convergence.sh): '${i101_enf:-<unresolvable>}'. Role (the 'findings_major - findings_major_underived <= N' rule in core/team-roles/adversary.md): '${i101_role:-<unresolvable>}'. Restore the form the other side is keyed on, or move this arm with it." ;;
  *)
    if [ "$i101_enf" -ne "$i101_role" ] 2>/dev/null; then
      err "I101 the adversarial exit ceiling disagrees across the two parties that read it: the enforcer refuses above $i101_enf blocking MAJOR (MAJOR_EXIT_CEILING in core/scripts/validate-adversarial-convergence.sh, arm B) while core/team-roles/adversary.md tells the reviewer to stamp EXIT_CONDITION_MET at up to $i101_role. The reviewer would stamp a verdict the gate rejects and the cycle could not terminate. Change the enforcer's declaration and the role's rule together."
    fi ;;
esac

# --- I102: a rotation destination is spelled the grammar's way, never as a dated archive ---
# =============================================================================
# Rule 25's preamble makes the DIRECTORY the only sprint slot and forbids a basename carrying
# a sprint token; artifact-path-grammar.md owns the one destination every rotation archive
# takes. Four other files stated the destination in prose and FIVE of them said "a dated
# archive" instead -- route.md's Step 1a remedy, validate-artifact-budget.sh twice (once in
# the operator-facing breach message), artifact-consolidation.md, and Rule 25(c) itself, which
# is the rulebook contradicting its own preamble sixty lines up.
#
# WHAT IT COST, and it is why this is an arm rather than a corrected sentence. A consumer hit
# route.md Step 1a HARD_BLOCK on an over-budget continuation log at sprint START, read the
# remedy, found no destination it could resolve -- Step 1a runs before the sprint's own
# directory exists -- and reported the pipeline deadlocked: unable to start the sprint, and
# unable to reach the retro that §4b says is where rotation happens. It is not deadlocked;
# Step 1a's remedy IS a rotation site. The prose was what could not be followed.
#
# THE GRAMMAR IS DESTINATION-SHAPED, AND THE NARROWING IS THE WHOLE DESIGN. A bare `dated
# archive` convicts core/scripts/rotate-snapshot-archive.sh:29 -- "destroyed if all 158 dated
# archives vanish" -- which is a MEASUREMENT about pipeline-snapshot-archive.md, the one
# archive artifact-path-grammar.md explicitly EXEMPTS from the destination rule. Keying on
# the preposition+article form separates an instruction from a measurement: FP set measured
# at 0 against the whole of core/, with that exempt line as the near-miss.
#
# THE REVERSE DIRECTION EXISTS BECAUSE THE FORWARD ONE PASSES VACUOUSLY IF THE OWNER'S
# SENTENCE IS DELETED. Removing the destination from the grammar file makes arm A silent
# forever and reads exactly like a clean tree.
i102_owner="$REPO_ROOT/core/skills/ai-dlc/artifact-path-grammar.md"
i102_re='(to|into) a dated archive'
i102_dest='implementation-artifacts/s<N>/<basename>-archive.md'

  # ARM A -- forward. One recursive grep per subtree; do NOT make this a loop over files, the
  # fixture pole invokes this validator and a nested scan here multiplies across the shards.
  i102_hits="$(grep -rnE "$i102_re" "$REPO_ROOT/core" --include='*.sh' --include='*.md' 2>/dev/null \
                | grep -v '/core/fixtures/' || true)"
  if [ -n "$i102_hits" ]; then
    err "I102 a rotation destination is spelled as a dated archive, which artifact-path-grammar.md retires and Rule 25's preamble forbids -- the directory is the only sprint slot and no basename carries a sprint token. Say $i102_dest instead. This is the spelling that told a consumer its pipeline was deadlocked at sprint start. Sites:
$i102_hits"
  fi

  # ARM C -- the two archive globs travel together in every reader that globs archives.
  # The ordinal is not decoration: `<basename>-archive-2.md` is what an inter-sprint rotation
  # writes, and a reader matching only `*-archive.md` silently drops it out of whatever it
  # protects. MEASURED at v0.471.0, which is why this arm exists rather than a comment:
  # ai-dlc-protect.sh and validate-artifact-budget.sh's is_archive() carried BOTH spellings
  # while report-propagation-fanout.sh's FROZEN_NAME_GLOBS carried only the plain one, so an
  # ordinal rotation was not frozen for fanout and nothing said so.
  #
  # THE POPULATION IS SHELL READERS, AND THE SCOPE IS THE FALSE-POSITIVE STORY. Unscoped, this
  # convicts two PROSE files that name the pair as a class -- artifact-consolidation.md and
  # carry-over-evaluation.md ("do NOT read the `*-history.md` / `*-archive.md`") -- which are
  # descriptions, not readers. Scoped to *.sh the population is 3 and the FP set is 0.
  # Note also that files naming a LITERAL archive (rotate-snapshot-archive.sh,
  # validate-mandatory-rules.sh) carry no `*` and drop out on their own, hand-listed nowhere.
  i102c_pop="$(grep -rl --include='*.sh' -- '\*-archive\.md' "$REPO_ROOT/core" 2>/dev/null \
                | grep -v '/core/fixtures/' || true)"
  if [ -z "$i102c_pop" ]; then
    err "I102 arm C read ZERO shell readers carrying the '*-archive.md' glob, so the pairing join below is empty and its silence means nothing. Either the glob spelling moved or the scope is wrong; a zero here retires this direction silently."
  else
    i102c_missing=""
    for i102c_f in $i102c_pop; do
      grep -q -- '\*-archive-\*\.md' "$i102c_f" 2>/dev/null || i102c_missing="$i102c_missing $i102c_f"
    done
    if [ -n "$i102c_missing" ]; then
      err "I102 arm C: a reader globs '*-archive.md' without its ordinal sibling '*-archive-*.md', so an inter-sprint rotation written as <basename>-archive-2.md falls out of whatever that list protects -- silently, because the plain rotation it was tested on still matches. Add the ordinal glob beside the plain one in:$i102c_missing"
    fi
  fi

  # ARM B -- reverse. The owner must still state the destination, or arm A is vacuous.
  if [ ! -r "$i102_owner" ]; then
    err "I102 reverse: the destination owner core/skills/ai-dlc/artifact-path-grammar.md is unreadable, so arm A is scanning for a spelling nothing defines and its silence means nothing."
  elif ! grep -qF "$i102_dest" "$i102_owner"; then
    err "I102 reverse: core/skills/ai-dlc/artifact-path-grammar.md no longer states the rotation destination '$i102_dest' verbatim. Arm A above would then be silent forever while every reader is free to invent a spelling -- which is the state this invariant was built to end. Restore the destination in the owner, or move this arm with it."
  fi

# --- I104: the snapshot sprint_id READER is one expression in three copies -----
# =============================================================================
# WHAT IT BINDS. Three hooks stamp a dispatch with the sprint they read out of
# `_bmad-output/pipeline-snapshot.md`: ai-dlc-dispatch-guard.sh writes it to the spawn ledger,
# ai-dlc-subagent-probe.sh and ai-dlc-context-sensor.sh to their own rows. Check 22 resolves a
# sprint's dispatches by that stamped field, so a reader that resolves EMPTY writes `null` and
# the check reports PRE-LEDGER on a sprint whose rows are all present and correctly named.
#
# WHY IT IS ONE RULE AND NOT THREE. The three copies required the field name wrapped in emphasis
# markers. The snapshot's writer emits the plain bullet whenever nothing re-emphasises it, and
# the two forms alternate across sprints with no schema mandating either -- measured over 2066
# real snapshot revisions from the reference consumer, the emphasis-spelling reader resolved
# nothing on 195 of them. The consumer worked around it by re-emphasising the line, and it
# drifted back twice. Every arm on that read is `2>/dev/null || true`, so a fork here is silent
# in the direction that loses data.
#
# COPIES RATHER THAN A SHARED SOURCE, for I92's and I103's reason exactly: install.sh splits
# core/hooks/ from core/scripts/, I33 fails the build on locating one core file by walking up
# from another, and a hook that sources a missing helper fails OPEN. Three hand-written copies
# are safe only while something asserts they are the same string.
#
# A SECOND SUBJECT OVER I103's SHAPE, NOT A WIDENING OF IT. I103 binds two function BODIES and
# extracts them with an `/^fn\(\) \{/,/^\}/` range. This subject is a bare expression on an
# assignment line, which that extractor cannot reach at all, and the three sites are different
# files. Folding them would cost the specific remedy text that makes either finding actionable.
#
# NOT A VOCABULARY, so no `# vocabulary:` marker: the subject is one executable expression, not
# an enumerated membership a second reader restates.
#
# THE FOURTH-COPY HALF AND ITS FALSE-POSITIVE SET. Byte-equality across three declared paths
# cannot see a fourth reader written the brittle way in a fourth file, so the site list is
# DERIVED as well as declared. The grammar keys on the EXTRACTION, not on the field name, which
# is what separates a reader from a producer: six fixtures write snapshot lines carrying this
# field on purpose -- that is how the plain-form arm can fail -- and none of them is a member,
# measured. A DIRECTORY exclusion for core/fixtures/ was written first and removed: the reader
# grammar already scores zero of them, so the exclusion had no subject and would only have
# hidden a fixture that grew a real reader. Over the real tree the scan returns exactly the
# three declared sites.
i104_expr='s/^- *[*]*sprint_id:[*]* *\([0-9][0-9]*\).*/\1/p'
i104_declared='core/hooks/ai-dlc-dispatch-guard.sh
core/hooks/ai-dlc-subagent-probe.sh
core/hooks/ai-dlc-context-sensor.sh'

# A READER is a sed extraction of the field; the grammar keys on the two together so a line that
# merely mentions the field is not a member. `\b` is a GNU extension BSD grep does not honour.
i104_reader_re='sed -n .[^;]*sprint_id'
i104_sites() { grep -rlE -- "$i104_reader_re" "$@" 2>/dev/null; }

  # HALF ONE: every declared site carries the canonical expression verbatim, exactly once.
  i104_missing=''
  while IFS= read -r i104_rel; do
    [ -n "$i104_rel" ] || continue
    if [ ! -r "$REPO_ROOT/$i104_rel" ]; then
      i104_missing="$i104_missing ${i104_rel}(unreadable)"
    elif ! grep -qF -- "$i104_expr" "$REPO_ROOT/$i104_rel"; then
      i104_missing="$i104_missing ${i104_rel}"
    fi
  done <<EOF
$i104_declared
EOF
  [ -z "$i104_missing" ] || err "I104: the snapshot sprint_id reader has forked or gone missing at:$i104_missing. All three hooks stamp the sprint Check 22 resolves dispatches by, and a reader that resolves EMPTY writes null rather than failing -- so a fork here is invisible until a gate reports PRE-LEDGER on a sprint whose rows are all present. Make the expression byte-identical across all three, or move this arm with it."

  # HALF TWO: no fourth reader, and none of the three regressed to the brittle spelling. THE
  # POSITIVE CONTROL IS THE DECLARED SITES, read in the same invocation -- each carries the
  # canonical sed extraction, so a scan that is not reading the roots it was handed misses them
  # here rather than reporting a clean fourth copy. A site half one already reported is skipped.
  i104_hits="$(i104_sites "$REPO_ROOT/core" "$REPO_ROOT/scripts" | LC_ALL=C sort)"
  i104_self="$REPO_ROOT/scripts/validate-enforcement-map.sh"
  i104_unseen=''
  while IFS= read -r i104_rel; do
    [ -n "$i104_rel" ] || continue
    case " $i104_missing " in *" $i104_rel "*|*" ${i104_rel}(unreadable) "*) continue ;; esac
    case "$i104_hits" in
      *"$REPO_ROOT/$i104_rel"*) : ;;
      *) i104_unseen="$i104_unseen $i104_rel" ;;
    esac
  done <<EOF
$i104_declared
EOF
  [ -z "$i104_unseen" ] || err "I104's fourth-copy scan did not find the declared reader(s):$i104_unseen, each of which carries the canonical sed extraction. The scan is not reading the roots it was handed, so its silence about a fourth copy means nothing."
  i104_extra=''
  while IFS= read -r i104_hit; do
    [ -n "$i104_hit" ] || continue
    [ "$i104_hit" = "$i104_self" ] && continue
    i104_rel_hit="${i104_hit#$REPO_ROOT/}"
    case "$i104_declared" in
      *"$i104_rel_hit"*) ;;
      *) i104_extra="$i104_extra ${i104_rel_hit}" ;;
    esac
  done <<EOF
$i104_hits
EOF
  [ -z "$i104_extra" ] || err "I104: a FOURTH reader of the snapshot sprint_id field exists at:$i104_extra. Three copies are already the most this field can carry safely; a fourth written the brittle way reproduces the defect in a file no arm names. Add it to i104_declared here in the same change, or route it through one of the three."

# --- I105: every reconcile detector is DRIVEN into the report region or declared exempt ---
# WHAT IT BINDS. `reconcile/emit-report.sh` renders the `reconcile-mechanical` region, and
# SKILL.md step 5 tells the operator that region carries "every mechanical finding, complete,
# from every detector". That was PROSE over a hand-written set of invocations. Measured before
# this arm: the driver invoked eight of the twenty-three scripts in `reconcile/`, and four
# shipped classifiers -- predicate-differential, retired-fixtures, retired-layer-contract,
# retired-layer-passage, each declaring itself "a classifier, not a gate" in its own header --
# sat outside it. `--verify` byte-compares the region, so it could not fail on their omission:
# they were never in the region to be omitted from it.
#
# WHY BOTH SIDES ARE DERIVED. A list of "detectors that belong" maintained in the driver is one
# more hand-list, and the next detector added falls out of it silently -- which is exactly how
# the four above were lost. So the population is `reconcile/*.sh` on disk, and every member must
# resolve to one of two states: INVOKED by the driver, or carrying its own
# `# reconcile-region: exempt — <reason>` line. Neither is a finding (a new detector nobody
# routed) and BOTH is a finding (a file invoked while also claiming exemption, which is how a
# stale marker outlives the change that made it wrong).
#
# THE REASON IS REQUIRED AND IS NOT DECORATION. `.claude/rules/fixture-ship-decl.md` records the
# same lesson one subsystem over: seven `.dist-only` markers were zero bytes until a rule forced
# a reason, and a marker with no reason is a decision nobody can audit. The grammar demands at
# least one non-space character after the em dash.
#
# THE GRAMMAR IS ANCHORED AT COLUMN 0 FOR A REASON MEASURED HERE. The driver's own header
# DESCRIBES the marker -- it has to, to tell the next author how to declare one -- and an
# unanchored `grep -F reconcile-region:` scored that description as a declaration. Text about a
# program is not the program. `^# reconcile-region: exempt — ` cannot match the prose form,
# which embeds the token mid-sentence inside backticks.
#
# FALSE-POSITIVE SET: EMPTY, measured over the real `reconcile/` directory at the commit this
# shipped -- 23 files, 12 invoked, 11 exempt, 0 in neither state and 0 in both.
i105_rec="$REPO_ROOT/core/skills/ai-dlc-update/reconcile"
i105_driver="$i105_rec/emit-report.sh"
# INVOKED means the driver SHELLS to it, keyed on the emission site rather than on the file
# mentioning the name: a comment naming a detector is not a call to it.
i105_invoked() { grep -cF "\"\$SELF/$1\"" "$2" 2>/dev/null || true; }
i105_exempt()  { grep -cE '^# reconcile-region: exempt — .*[^[:space:]]' "$1" 2>/dev/null || true; }


  if [ ! -d "$i105_rec" ] || [ ! -f "$i105_driver" ]; then
    err "I105 found no reconcile/ directory or no emit-report.sh at $i105_rec. A scan over nothing reports clean, which is the shape this check exists to end."
  else
    i105_n=0; i105_neither=""; i105_both=""
    for i105_f in "$i105_rec"/*.sh; do
      [ -f "$i105_f" ] || continue
      i105_n=$((i105_n + 1))
      i105_b="$(basename "$i105_f")"
      i105_d="$(i105_invoked "$i105_b" "$i105_driver")"
      i105_x="$(i105_exempt "$i105_f")"
      if   [ "$i105_d" -ge 1 ] && [ "$i105_x" -ge 1 ]; then i105_both="$i105_both $i105_b"
      elif [ "$i105_d" -eq 0 ] && [ "$i105_x" -eq 0 ]; then i105_neither="$i105_neither $i105_b"
      fi
    done
    [ "$i105_n" -gt 0 ] || err "I105 scanned zero *.sh under $i105_rec — the corpus is empty and the two findings below are vacuous."
    [ -z "$i105_neither" ] || err "I105: these reconcile scripts are neither invoked by emit-report.sh nor declared exempt:$i105_neither. SKILL.md step 5 tells the operator the rendered region carries every detector's mechanical findings, and --verify byte-compares that region — so a detector outside it cannot be reported missing, because it was never there to omit. Either render it in emit-report.sh, or add '# reconcile-region: exempt — <reason>' to its header saying why its output is not a finding the operator reads before approving apply."
    [ -z "$i105_both" ] || err "I105: these reconcile scripts are BOTH invoked by emit-report.sh and marked exempt:$i105_both. The marker says the driver does not render it and the driver does. One of the two is stale, and a reader who believes the marker will not look for the rows."
  fi

# --- I108: the derived-fence grammar is taught in ONE passage, and its EXAMPLE is what the reader accepts ---
# WHAT IT BINDS. Seven files under core/team-roles/ hand an agent the shape of a checkable
# derivation. Five of them -- analyst, architect, pm, sm, tea -- carry one byte-identical
# passage opening **Write it in a `derived` fence, which is what makes it checkable:** and
# closing at the sentence saying where the commentary goes. The other two -- remediator and ops
# -- carry a repair-record template whose fence an agent copies verbatim into a record. None of
# the seven OWNS the grammar: core/scripts/validate-artifact-derivations.sh decides what opens
# a block, and core/hooks/ai-dlc-derivation-capture.sh refuses a write on the same rule.
#
# THE FAILURE IS SILENT IN THE DIRECTION THAT MATTERS. A taught form the reader cannot open
# makes that reader print "0 derivation(s)" and exit 0. An author who fenced a claim precisely
# to make it machine-checkable then gets no check and no error, every later pass reads the
# silence as a pass, and the finding class this whole mechanism exists to remove comes back
# with a green validator beside it. Seven hand-maintained copies of a grammar none of them owns
# is how that arrives.
#
# THREE HALVES, EACH WITH A SUBJECT THE OTHER TWO CANNOT SEE.
#   A  the five taught copies are one byte string, whitespace included.
#   B  no sixth copy of that passage exists outside the five.
#   C  the shipping reader OPENS and CLOSES a block in every role file that teaches the passage
#      or templates a derivation record field.
#
# WHAT HALF C BINDS IS THE EXAMPLE FENCE, NOT THE PROSE AROUND IT, AND THE JOIN IS ONE-
# DIRECTIONAL. Stated because the first version of this header claimed more than the arm does.
# The bound artifact is the fenced block the passage SHOWS: half C asks the reader to open it,
# so an example drifting to a form the reader rejects is caught, in all five at once, where
# half A is silent by construction. The SENTENCES around it are not bound to anything. Measured
# on the shipped arm: inverting the taught indent sentence in all five files to say the fence
# must sit at column 0 and the info string may carry a trailing word, with the example fence
# untouched, leaves this arm reporting ZERO. Prose that contradicts the reader is invisible
# here and no arm below tries to read it -- mechanising the semantics of an English sentence is
# not attempted and is not owed. The join runs the other way instead: half A holds the five
# sentences byte-identical to each other, and the PROBE holds the reader to the two shapes the
# sentence describes, so a reader that stops opening an indented fence or starts opening a
# trailing-word info string refuses the run. Prose against reader is the one edge nothing here
# closes; a human reviewing a change to that sentence is the whole of its enforcement.
#
# A alone is satisfied by five files whose EXAMPLES drift together, which is what an author
# correcting the taught grammar in five places produces; only C notices, because only C asks
# the reader. C alone is satisfied by five files that each open a fence and teach five
# different things around it. And C is the only half that reaches the two record templates at
# all: they carry the fence and not the prose, so B's needle is not in them.
#
# HALF C'S JOIN KEY IS NOT THE TOKEN THAT DRIFTS, and the first cut of this arm got that wrong.
# Keying the population on files carrying a fence opener excludes from the population exactly
# the file the arm exists to catch: rename one template's info string to a word the reader does
# not accept and the file stops matching the key, leaves the population, and the arm reports a
# clean tree. Measured against that first cut, with one template's opener renamed: zero
# findings, exit 0. The key is therefore the two things that do NOT move when the fence does --
# the taught passage's opening sentence, and a record-template line declaring a derivation
# field -- and their union is the population. A role file that says either of those and gives
# the reader nothing to open is the finding.
#
# HALF C READS THE READER'S STDERR IN A SEPARATE CHANNEL, AND THAT IS NOT A DETAIL. `--list`
# reports what it OPENED on stdout and exits 0 whatever its own failure counter says, so a
# block the reader opens and never closes -- a second command/output pair whose closing fence
# is indented deeper than its opener -- prints `FAIL (GRAMMAR): <path>:<line> opens a fence
# that is never closed` on STDERR while stdout still carries a derivation for that file.
# Measured on the shipped arm before this channel existed: that shape applied identically to
# all five teaching files left halves A and C both silent and the whole arm green. The two
# streams must not be merged with `2>&1`: the GRAMMAR line carries `<path>:` and would satisfy
# the very substring test that asks whether the file opened, so merging them makes the arm fail
# OPEN on its own evidence. They are captured apart, and a GRAMMAR line naming a population
# file is its own finding with its own remedy.
#
# WHY A BINDING AND NOT A RENDER, which is the larger mechanism this did not need. Single-
# sourcing the passage and rendering it into the seven, on render-postcompact-digest.sh's
# generated-region pattern, was the alternative on the table. It costs a second program, a
# second gate, and a pair of BEGIN/END markers sitting inside prose an agent reads as
# instruction -- and it does not close the defect, because a render keeps seven copies in step
# with an OWNER that is itself free to drift away from the reader. Half C closes that, and half
# A buys the same byte-equality a render would for the price of one comparison. The smaller
# mechanism is the one that enforces.
#
# COPIES RATHER THAN A SHARED SOURCE, for I25's and I92's reason. These are markdown role files
# handed to an agent whole; markdown has no include, and install.sh copies them into a consumer
# where nothing could resolve a shared source anyway.
#
# NOT A VOCABULARY, so no vocabulary marker. The subject is one passage's BYTES and one
# reader's accept-or-reject over real files, not an enumerated membership a second reader could
# restate.
#
# A LIMIT, STATED RATHER THAN LEFT TO BE FOUND: half C's per-file question is "did the reader
# open ANY block here", not "did it open THE taught one". Breaking the taught info string in all
# five while appending some other working fence to the same file would exit 0. It is
# unreachable today -- each of the seven population files carries exactly one fence, which A00
# of the fixture re-establishes on every run by requiring a green unmutated tree -- and the
# per-block form would need the reader to report which opener produced which row, which it does
# not. If a role file ever grows a second fence, this is the assumption that expired.
#
# THE ROOTS HALF B SCANS, EACH DECIDED RATHER THAN INHERITED. `core/`, `scripts/`, `templates/`,
# `patterns/`, `.claude/rules/` and the repo-root `CLAUDE.md`. Measured plant-and-check over the
# real tree, one seeded sixth copy at a time: caught under templates/, core/skills/, core/rules/
# and core/team-roles/; ACQUITTED, before this list grew, under patterns/, docs/, the repo root,
# .claude/rules/ and core/fixtures/.
#   patterns/ SHIPS and is agent-facing -- scripts/install.sh copies patterns/*.md into a
#     consumer's docs/ai-dlc-patterns/ and core/skills/ai-dlc-setup/SKILL.md sends sessions
#     there -- so a copy of the taught passage in a pattern file reaches an agent in a consumer
#     tree with nothing holding it to the five. It is now scanned.
#   .claude/rules/ is not shipped, but it is the compaction-durable channel this repo's own
#     sessions re-read, which is agent-facing by the same argument. Scanned.
#   The repo root is scanned as ONE FILE, CLAUDE.md, not recursively: recursing the root would
#     drag in docs/, .git/ and every worktree. CLAUDE.md is the other durable channel and is the
#     only root-level file an agent reads as instruction.
#   docs/ is deliberately NOT scanned. docs/backlog.md quotes the opener inside the entry that
#     commissioned this arm, and nothing under docs/ is ever handed to an agent as a role file,
#     so a quotation there is a citation and not a copy.
#
# THE MEASURED FALSE-POSITIVE SET FOR HALF B, RE-MEASURED AFTER THE FIRST VERSION OF THIS
# PARAGRAPH NAMED A MEMBER THE TREE DOES NOT CONTAIN. It claimed the battery under
# core/fixtures/ has to quote the passage it mutates. It does not:
# `grep -rlF "<opener>" core/fixtures` returned ZERO against a control of five under
# core/team-roles/, because the battery anchors its mutations on the passage's BODY line and
# never on its opening sentence. So over the six roots above the scan returns the five declared
# files and exactly ONE other -- THIS file, which spells the needle in its own i108_needle
# assignment and in the paragraphs above -- and that is the whole false-positive set.
#
# THE core/fixtures/ EXCLUSION IS KEPT ANYWAY, ON A REASON THAT IS TRUE. A battery proving this
# arm may legitimately need to seed the opener, and the one below now does: the sixth-copy world
# it builds is written from a literal copy of the opening sentence held in its own run.sh, so
# the exclusion has a live subject rather than a hypothetical one. What makes the exclusion
# scoped rather than a blanket acquittal is asserted, not assumed -- the battery's A00 requires
# the unmutated tree to be GREEN while that file carries the opener, and its A03 requires a
# sixth copy under core/team-roles/ to be REPORTED, in the same run. An exemption needs a probe
# proving it does not cover the arm's own subject, and those two assertions together are it.
i108_needle='**Write it in a `derived` fence, which is what makes it checkable:**'
i108_declared='core/team-roles/analyst.md
core/team-roles/architect.md
core/team-roles/pm.md
core/team-roles/sm.md
core/team-roles/tea.md'

# The passage is the LINE RANGE between two literal sentences of its own text, on the argument
# I25 and I92 use for a function body. It prints only when BOTH delimiters are found: an awk
# range whose closing pattern never matches runs to end of file, and five files each carrying
# their own tail then compare unequal and report as DRIFT when the truth is that the extractor
# lost its subject. Nothing printed is reported below as vacuous, which is the loud answer.
#
# IT DOES NOT NORMALISE ANYTHING, AND LEADING BLANKS ARE THE POINT. The taught example is a
# fence, the reader sheds the opener's indent and compares what is left, and a copy whose fence
# is indented where the other four sit at column 0 teaches a different recorded output for the
# same command. A comparison that stripped leading blanks would call those two copies identical
# and is a wrong fix the battery below builds and scores.
i108_passage() {
  awk '
    /^\*\*Write it in a `derived` fence, which is what makes it checkable:\*\*$/ { on = 1 }
    on { buf = buf $0 "\n" }
    on && /^in the sentence beside the block\.$/ { printf "%s", buf; exit }
  ' "$1" 2>/dev/null
}
# The three scans, as functions taking their roots, so the probe below drives THE SHIPPING CODE
# PATH rather than a second implementation of it.
i108_sites() { i108_sn="$1"; shift; grep -rlF -- "$i108_sn" "$@" 2>/dev/null; }
i108_pop() { { grep -rlF -- "$i108_needle" "$1" 2>/dev/null
                grep -rlE '^[[:blank:]]*- derivation:' "$1" 2>/dev/null; } | LC_ALL=C sort -u; }
# The reader's own --list mode, which parses fences and executes nothing. --list rather than a
# full run because the property here is whether a block opens and closes: a full run would
# execute the placeholder commands the two record templates carry and fail on them for a reason
# this arm does not own.
#
# STDERR GOES TO ITS OWN FILE, TRUNCATED FIRST. The header records why it must not be merged
# into stdout; the truncation is so that a caller reading the file after a run that wrote
# nothing to it reads an empty channel rather than the previous run's.
#
# ONE START READS THE PROBE TREE AND THE CORPUS, PROBE FIRST. The reader takes several targets
# and walks them in argument order, every per-file variable local to check_file, so the probe's
# rows and the corpus's rows are told apart by the PATH each line carries -- which is what
# i108_opened and i108_grammar already key on -- and a corpus fault that aborts the run (a
# REFUSED walk is exit 2) comes after every probe row is already written. The probe still gates
# the corpus: its rows are consulted only when the probe scores 0.
i108_list() { : > "$2"; i108_lr="$1"; i108_le="$2"; shift 2; bash "$i108_lr" --list "$@" 2>"$i108_le"; }
# WHETHER THE READER OPENED A BLOCK IN A FILE is a substring question about its --list output,
# and it is asked once per file in the population. `in_body` answers it with a bash `case` and
# no fork, for the reason recorded at that helper: the forking form measured ~530x the cost,
# and this arm sits in a file the fixture suite's pole re-runs. The needle carries the trailing
# colon --list prints after the path, so a path that is a prefix of another cannot answer for
# it.
i108_opened() { in_body "$1:" "$2"; }
# The same question of the STDERR channel. The needle spans the class name and the path, both
# of which the reader prints on one line, so it cannot be satisfied across a line break.
i108_grammar() { in_body "GRAMMAR): $1:" "$2"; }

# THE READER IS RESOLVED AND REQUIRED BEFORE THE PROBE, NOT INSIDE THE CORPUS BLOCK. Measured on
# the first version of this arm, with the reader deleted: the dedicated refusal below appeared
# ZERO times and the probe's message once, because the probe's own file test left its reader
# output empty, two of its seeds failed on that emptiness, and the branch carrying the refusal
# was never reached. A refusal that cannot fire is worse than none, because the header cited it
# as evidence the arm does not skip a missing subject. Hoisted, the dedicated message is the one
# that fires, and halves A and B still run -- a deleted reader must not also hide a forked
# passage.
i108_reader="$REPO_ROOT/core/scripts/validate-artifact-derivations.sh"
i108_reader_ok=1
if [ ! -f "$i108_reader" ]; then
  i108_reader_ok=0
  err "I108 cannot find core/scripts/validate-artifact-derivations.sh. It is the reader that decides what a derivation fence is, and without it this arm cannot tell a role file teaching a checkable form from one teaching a form that produces zero derivations and exit 0. Half C is not skipped over a missing subject: a role file teaching an unreadable grammar is exactly what ships while nobody is looking. Halves A and B below still run, so a passage that forked in the same change is still reported."
fi

# THE READER PROBE, RUN BEFORE THE CORPUS. Half C's verdict comes from a program read at run time,
# core/scripts/validate-artifact-derivations.sh, so its producer shapes are driven through it in the
# same start as the corpus, and the corpus rows are read only on a 0 score. It fires in BOTH
# directions: a seeded offender must be reported and a seeded near-miss must not.
#
# HALF C'S SEEDS ARE THE PRODUCER'S SHAPES, NOT THE READER'S. The two record templates emit a
# fence at column 0 under a derivation list item; a list item invites the same fence indented to
# the item's own body column. Both are seeded, because the taught passage states that both are
# read, and a seed lifted from the reader's accept-set would prove only that the reader accepts
# its own grammar.
i108_pd="$(mktemp -d "${TMPDIR:-/tmp}/i108-XXXXXX")"
mkdir -p "$i108_pd/c"
i108_ef="$i108_pd/stderr"
#  half C producer shapes.
{ printf '%s\n\n' '- derivation:'
  printf '```derived\n$ echo one\none\n```\n'; } > "$i108_pd/c/col0.md"
{ printf '%s\n\n' '- derivation:'
  printf '  ```derived\n  $ echo one\n  one\n  ```\n'; } > "$i108_pd/c/indented.md"
#  half C NEAR-MISS: an info string with a word after it. The reader must open NOTHING -- this
#  is the shape that produces a silent zero, and an arm that could not tell it from a real
#  fence would score every file as checked.
{ printf '%s\n\n' '- derivation:'
  printf '```derived block\n$ echo one\none\n```\n'; } > "$i108_pd/c/info.md"
#  half C, the STDERR direction: a block whose closing fence is indented deeper than its opener
#  is not read as a closer, so the block runs to end of file and the reader reports GRAMMAR on
#  stderr while stdout still carries a row for the file. The arm must see the stderr line, and
#  must NOT see one for the three well-formed files above.
{ printf '%s\n\n' '- derivation:'
  printf '```derived\n$ echo one\none\n$ echo two\ntwo\n  ```\n'; } > "$i108_pd/c/unclosed.md"

i108_pl=""; i108_pe=""
i108_roles="$REPO_ROOT/core/team-roles"
if [ "$i108_reader_ok" -eq 1 ]; then
  i108_pl="$(i108_list "$i108_reader" "$i108_ef" "$i108_pd/c" "$i108_roles")"
  i108_pe="$(cat "$i108_ef" 2>/dev/null)"
fi
i108_score=0
if [ "$i108_reader_ok" -eq 1 ]; then
  i108_opened "$i108_pd/c/col0.md" "$i108_pl"       || i108_score=$((i108_score + 1))
  i108_opened "$i108_pd/c/indented.md" "$i108_pl"   || i108_score=$((i108_score + 10))
  i108_opened "$i108_pd/c/info.md" "$i108_pl"       && i108_score=$((i108_score + 100))
  i108_grammar "$i108_pd/c/unclosed.md" "$i108_pe"  || i108_score=$((i108_score + 1000))
  i108_grammar "$i108_pd/c/col0.md" "$i108_pe"      && i108_score=$((i108_score + 10000))
fi
rm -rf "$i108_pd"

if [ "$i108_score" -ne 0 ]; then
  err "I108's probe scored $i108_score where 0 is the only correct total, so the corpus below was not read. +1 the shipping reader did not open the record template's own column-0 fence; +10 it did not open that fence INDENTED into a list item, which the taught passage states is read; +100 it opened a fence whose info string carries a trailing word, which must produce nothing; +1000 its STDERR did not name a block that is opened and never closed, so half C would acquit an unclosable taught block on the strength of the stdout row the same file still produces; +10000 its stderr named a well-formed block, so every population file would report as broken. Any non-zero total means half C would report a clean tree for the reason a broken reader does."
else
  # HALF A: the five declared copies are one byte string. Read against the FIRST readable copy
  # rather than pairwise, so N files cost N extractions.
  i108_ref=''; i108_ref_of=''; i108_vac=''; i108_drift=''
  while IFS= read -r i108_rel; do
    [ -n "$i108_rel" ] || continue
    i108_got="$(i108_passage "$REPO_ROOT/$i108_rel")"
    if [ -z "$i108_got" ]; then
      i108_vac="$i108_vac $i108_rel"
    elif [ -z "$i108_ref" ]; then
      i108_ref="$i108_got"; i108_ref_of="$i108_rel"
    elif [ "$i108_got" != "$i108_ref" ]; then
      i108_drift="$i108_drift $i108_rel"
    fi
  done <<EOF
$i108_declared
EOF
  [ -z "$i108_vac" ] || err "I108 cannot find the taught derivation-fence passage in:$i108_vac. It is delimited by its own opening sentence and by the sentence ending 'in the sentence beside the block.', and one of those has moved or been reworded, so nothing was extracted. The check binding the five role files to one grammar just went vacuous -- it must locate all five or fail loudly, never pass by finding nothing. If the passage was rewritten, rewrite both delimiters in i108_passage in the same change."
  [ -z "$i108_drift" ] || err "I108: the taught derivation-fence passage has forked. $i108_ref_of and$i108_drift teach it differently. Every one of these files is handed whole to an agent that then writes derivations into a planning artifact, and the grammar they teach is not theirs -- validate-artifact-derivations.sh owns it and reports a form it cannot open as ZERO derivations with exit 0. Five copies drifting is five chances to teach a shape that gets no check and no error. The comparison is byte-for-byte and LEADING BLANKS COUNT: a fence indented where the others sit at column 0 teaches a different recorded output for the same command. Make the passage byte-identical across all five."

  # HALF B: no sixth copy. The hit list is DERIVED; the five declared paths and the two
  # exclusions are the only things written down. The roots are decided in the header, one by
  # one, on whether an agent is ever handed the file as instruction.
  #
  # THE POSITIVE CONTROL IS THIS FILE, for the reason I92 records at length: asserting the hit
  # list is merely non-empty is a condition that cannot fail while this arm names its own
  # needle, and it reads exactly like a check that passed. What IS constructible is a scan that
  # stops reading one of its roots -- narrow it, or let REPO_ROOT resolve somewhere else -- and
  # the sixth-copy half then goes quiet over a corpus it never opened. So the control is a
  # token already known to be present, read in the same invocation.
  i108_hits="$(i108_sites "$i108_needle" \
      "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" \
      "$REPO_ROOT/patterns" "$REPO_ROOT/.claude/rules" "$REPO_ROOT/CLAUDE.md" | LC_ALL=C sort)"
  i108_self="scripts/validate-enforcement-map.sh"
  if ! in_lines "$REPO_ROOT/$i108_self" "$i108_hits"; then
    err "I108's site scan did not find $i108_self, which carries the taught passage's opening sentence in this arm's own i108_needle assignment and in the paragraphs above it. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed, so its report of no sixth copy would be a zero taken over a corpus it never opened. Fix the roots passed to i108_sites, or the resolution of REPO_ROOT, before reading anything below."
  else
    i108_extra=''
    while IFS= read -r i108_hit; do
      [ -n "$i108_hit" ] || continue
      i108_r="${i108_hit#"$REPO_ROOT"/}"
      case "$i108_r" in
        core/fixtures/*) continue ;;
        scripts/validate-enforcement-map.sh) continue ;;
      esac
      in_lines "$i108_r" "$i108_declared" || i108_extra="$i108_extra $i108_r"
    done <<EOF
$i108_hits
EOF
    [ -z "$i108_extra" ] || err "I108: file(s) outside the five bound role files carry the taught derivation-fence passage:$i108_extra. A sixth copy is an unbound copy -- half A compares only the five it is given, so a sixth drifts in silence and teaches its own grammar to whichever agent reads that file. Every root scanned here is one an agent is handed as instruction, patterns/ included, because install.sh copies it into a consumer. Either point the file at one of the five, or add it to i108_declared here in the same change so it is held byte-identical with them."
  fi

  # HALF C: the shipping reader opens AND closes a block in every role file that anchors on
  # either key. This is the half that RUNS the subject rather than reading its prose, and the
  # only one that can see the taught EXAMPLE drifting away from the grammar that is enforced.
  # It is skipped only when the reader is absent, which was already reported above.
  if [ "$i108_reader_ok" -eq 1 ]; then
    i108_set="$(i108_pop "$i108_roles")"
    i108_missing=''
    while IFS= read -r i108_rel; do
      [ -n "$i108_rel" ] || continue
      in_lines "$i108_roles/${i108_rel##*/}" "$i108_set" || i108_missing="$i108_missing $i108_rel"
    done <<EOF
$i108_declared
EOF
    if [ -n "$i108_missing" ]; then
      err "I108's population scan over core/team-roles/ did not find:$i108_missing. Those five are declared above as carrying the taught passage, which is one of the two keys the scan reads, so their absence is the scan failing rather than a finding about the tree. Every count read below would have been taken over a population missing its own known members."
    else
      # The corpus rows were written by the probe's own start (i108_list above); each lookup
      # below is keyed on a corpus path, so no probe row can answer for one.
      i108_blind=''; i108_broken=''
      while IFS= read -r i108_f; do
        [ -n "$i108_f" ] || continue
        i108_opened "$i108_f" "$i108_pl"  || i108_blind="$i108_blind ${i108_f#"$REPO_ROOT"/}"
        i108_grammar "$i108_f" "$i108_pe" && i108_broken="$i108_broken ${i108_f#"$REPO_ROOT"/}"
      done <<EOF
$i108_set
EOF
      [ -z "$i108_blind" ] || err "I108: role file(s) teach the derivation passage or template a derivation record field, and validate-artifact-derivations.sh opens no block in them:$i108_blind. The reader's --list mode found nothing there, which is the silent shape -- it prints zero derivations and exits 0, so an agent handed this file writes a fence, gets no check and no error, and every later pass reads that silence as a pass. The info string must be exactly the word derived with nothing after it; the fence may sit at column 0 or at any indent, and each recorded line must carry the opener's own indent. Fix the fence in the role file, or fix the reader, but the two must agree."
      [ -z "$i108_broken" ] || err "I108: role file(s) open a derivation fence the reader never sees CLOSED:$i108_broken. The reader reported GRAMMAR on stderr for each of them, and this is the case that reads as green everywhere else -- --list exits 0 whatever its failure counter says, and the same file still prints a derivation row on stdout, so an arm reading only stdout acquits it. A closing fence indented DEEPER than its opener is not a closer, so the block runs to end of file and everything after it inside that role file is swallowed. Align the closing fence with its opener."
    fi
  fi
fi

# --- I110: the In-Flight `status` token set is ONE set across its owner and its readers ---
# vocabulary: In-Flight Teammates row statuses
# vocabulary-invariant: I110
# vocabulary-owner: core/scripts/validate-artifact-budget.sh
# vocabulary-extract: inflight-statuses
# vocabulary-readers: core/skills/ai-dlc/steps/route.md, core/skills/ai-dlc/steps/route-fresh-start.md, core/skills/ai-dlc/steps/gate-validation.md, core/skills/ai-dlc/steps/_gate-procedures.md, core/skills/ai-dlc/steps/implementation.md, core/skills/ai-dlc/steps/handoff.md, core/skills/ai-dlc/SKILL.md, core/hooks/ai-dlc-continue.sh, core/hooks/ai-dlc-recover.sh, core/scripts/snapshot-update.sh
#
# WHAT IT BINDS. The `status` column of the snapshot's `## In-Flight Teammates` section is a
# closed set of three, and `check_inflight_status` in validate-artifact-budget.sh is the only
# thing that enforces it -- a chain of `tok == "<member>"` tests, which is the OWNER. Six other
# core files teach the same set in prose, and two hooks branch on members of it. Nothing joined
# any of them to the whitelist.
#
# THE FAILURE IS THE ONE BL-147 SHIPPED, AND IT HAD ALREADY HAPPENED ONCE BEFORE THAT.
# `core/fixtures/inflight-row-shape/run.sh`'s header records the first: the column was spelled
# `in-flight`/`idle-reusable`, nothing anywhere enforced either spelling, and the rename closed
# the set IN THE VALIDATOR ONLY. BL-147 was the second: route.md and handoff.md named `stopped`
# and carried the handoff exception while gate-validation.md and the whitelist declared a closed
# set of two, so a snapshot written by a lead following route.md literally failed the budget
# check that route.md's own step had told it to satisfy. Every gate in the system was green over
# that contradiction for its whole life, because the two halves were never compared.
#
# THE SET IS DERIVED FROM THE WHITELIST, NEVER HAND-LISTED HERE. A restated set in this arm
# would be a seventh copy, and it would drift the same way the six did. The `sed` below is
# byte-identical to `vocab_extract_inflight_statuses` in scripts/render-vocabulary-index.sh,
# which reads the same owner to render this vocabulary's row -- one expression, two readers.
#
# THE JOIN IS AN EQUALITY, NOT A SUBSET, and both directions have a distinct subject. A member
# the whitelist has and no reader teaches is a token a lead can never learn to write; a member a
# reader teaches and the whitelist lacks is exactly BL-147, where following the step produces a
# snapshot the enforcer rejects. Either alone acquits the case that motivated this.
#
# THE GRAMMAR AND ITS FALSE-POSITIVE SET, MEASURED. A reader "teaches" a member when a backticked
# lowercase-hyphen token appears within six lines of a GOOD In-Flight anchor (below), in a `.md`
# file under core/skills/ai-dlc or a `.sh` file under core/hooks. Two exclusions, both DERIVED:
#   1. the owner set itself, which is what the comparison is about;
#   2. the table's own COLUMN names, read out of the one code span in the window that carries
#      pipes -- `agent | role | deliverable | dispatched-at | status`. Without this the false
#      positive set is 2 (`status`, `dispatched-at`), so the narrowing is load-bearing rather
#      than decorative.
# Measured over the live corpus with today's set and the anchor below: the token set is
# `delivered-reachable dispatched-at in-flight status stopped`, FP 0. Measured with `stopped`
# removed from the whitelist to reconstruct the BL-147 era: the arm reports `stopped` as taught-but-unenforced. The two sides were asserted to differ before
# the null was read, because a scan that reports nothing on every input reads exactly like one
# whose corpus is clean.
#
# THE ANCHOR (BL-697). A window opens only at a GOOD anchor: an `In-Flight` line that carries
# `In-Flight[`*]*[[:blank:]]+Teammates` or `[Ss]tatus`, or a line ENDING in `In-Flight` whose
# next line begins `Teammates` (a heading wrapped across two lines). A bare mention of the row
# opens nothing. The window is the DISTANCE, 0..6 lines, from the last good anchor in the same
# file, never an on/off flag: a flag lets a bare mention two lines into a good window close it
# and drop the status taught below it. The anchor used to be any line containing `In-Flight`,
# and at 0.876.0 that read the role name `ux`, within six lines under "the same value as the
# In-Flight row and the join" in ui-direction.md, as a taught status and failed the pregate.
# HOW THE FALSE-POSITIVE SET REACHED ZERO WITHOUT LOSING A READER, each measured over the corpus
# as (file, token) pairs against the old anchor:
#   A1 anchor line must say status -- keeps 4 of the 8 reader files; recover.sh, SKILL.md,
#      gate-validation.md and route.md lose every owner token, because their windows open on
#      `In-Flight Teammates` headings that never say the word.
#   A2 token line must say status -- loses `stopped` and `in-flight` in route.md, `stopped` in
#      gate-validation.md, and `delivered-reachable` in continue.sh, implementation.md and route.md.
#   A3 the grep group must say status somewhere -- loses `delivered-reachable` in continue.sh
#      and in implementation.md.
#   A4 `In-Flight Teammates` or status on ONE line -- loses implementation.md Rule 26(c), whose
#      `delivered-reachable` sits under a heading that wraps the phrase across two lines.
#   A6 (this one) keeps all 8 reader files and every status pair, and drops only `agent` in
#      ai-dlc-continue.sh, which is a column name, not a status.
# Widening the corpus to every filetype under core/skills/ai-dlc adds one false positive
# (`inflight-row-shape`, a fixture NAME cited in layer-contract.yaml); adding core/scripts adds
# two more from the owner's own shell (`case`, `continue`). Six lines, two subtrees, two
# filetypes, the anchor above: FP 0, all 8 reader files covered.
#
# BACKSLASHES ARE STRIPPED BEFORE THE TOKEN SCAN, and that is not cosmetic. ai-dlc-recover.sh
# writes its guidance inside a DOUBLE-QUOTED heredoc, so every code span in it is spelled
# \`stopped\`. Without the strip the hook half of the corpus contributes three tokens instead of
# four and `dispatched-at` disappears -- the scan cannot spell its own subject there, and the
# zero it returns is a floor of unknown depth rather than a reading.
#
# ONE RECURSIVE GREP PER CORPUS AND ONE `awk` BEHIND IT, NOT A LOOP OVER (subtree x file), AND
# NOT A PIPELINE PER STAGE. CLAUDE.md records what a nested arm did to this validator once --
# +39% on it, and a third onto the suite's pole. Measured here by removal differential inside
# the repo, sides asserted to differ and the file restored under `cmp -s`, both sides spread
# ZERO: a per-site nested loop costs 239 forks; the first pipeline-per-stage spelling of this
# arm cost 25 (7925 against 7900); `i110_tokens` folding six stages into one `awk` costs 11.
# The reduction was taken before the arm shipped, which is the order the fork budget above
# exists to force.
i110_owner="$REPO_ROOT/core/scripts/validate-artifact-budget.sh"
i110_route="$REPO_ROOT/core/skills/ai-dlc/steps/route-fresh-start.md"

# ONE token grammar, called by the probe and by the corpus. A second copy here would be this
# arm disagreeing with itself about what a taught token looks like, which is the defect one
# level up from the one it binds. `-A6` and the `In-Flight` anchor are inside the function for
# the same reason: a probe scanned with a different window proves nothing about the corpus scan.
i110_tokens() { # i110_tokens <dir> [<dir>...] -> one backticked token per line, sorted, unique
  grep -rHn -A6 --include='*.md' --include='*.sh' -F 'In-Flight' "$@" 2>/dev/null | awk '
    # Each line is FILE:N:text (a match) or FILE-N-text (context); the group separator and
    # anything else that does not parse closes every window. g is the line number of the last
    # GOOD anchor in this file and pend a line ending in In-Flight awaiting a Teammates line.
    # A token is read only while N - g is 0..6: a DISTANCE, so a bare In-Flight mention
    # inside a good window neither opens nor closes anything.
    {
      if (!match($0, /\.(md|sh)[-:][0-9]+[-:]/)) { g = -99; pend = -99; next }
      f = substr($0, 1, RSTART + 2)
      if (f != lf) { lf = f; g = -99; pend = -99 }
      ln = substr($0, RSTART + 4, RLENGTH - 5) + 0
      l = substr($0, RSTART + RLENGTH)
      gsub(/\\/, "", l)                    # ai-dlc-recover.sh writes \`token\` in a heredoc
      if (ln == pend + 1 && l ~ /^[[:blank:]*`]*Teammates/) g = pend
      if (l ~ /In-Flight/) {
        if (l ~ /In-Flight[`*]*[[:blank:]]+Teammates|[Ss]tatus/) g = ln
        else if (l ~ /In-Flight[[:blank:]]*$/) pend = ln
      }
      if (ln - g < 0 || ln - g > 6) next
      while (match(l, /`[a-z][a-z0-9-]*`/)) {
        t = substr(l, RSTART + 1, RLENGTH - 2)
        if (!(t in seen)) { seen[t] = 1; n++; out[n] = t }
        l = substr(l, RSTART + RLENGTH)
      }
    }
    END {
      # Insertion-ordered, then sorted by a shell-free pass: `sort -u` here would be a fork
      # for an ordering only the finding text depends on, and this list never exceeds single
      # digits. bash 3.2 has no associative arrays; awk does, which is why the dedupe is here.
      for (i = 1; i <= n; i++) for (j = i + 1; j <= n; j++)
        if (out[j] < out[i]) { s = out[i]; out[i] = out[j]; out[j] = s }
      for (i = 1; i <= n; i++) print out[i]
    }'
}

if [ ! -f "$i110_owner" ]; then
  err "I110: $i110_owner is missing. It carries check_inflight_status, the only enforcer of the In-Flight status column, so there is no owner to compare the readers against and a clean result here would mean nothing."
elif [ ! -f "$i110_route" ]; then
  err "I110: $i110_route is missing. Its row schema is where the table's column names are derived from, and without them `status` and `dispatched-at` read as unenforced status tokens in every reader."
else
  # THE OWNER SET. Keyed on the `tok ==` line the enforcer branches on, not on a comment or a
  # remedy paragraph -- validate-artifact-budget.sh's own error text also names all three, and
  # binding to that would be binding to what the file SAYS rather than to what it DOES.
  i110_set="$(sed -n 's/^[[:space:]]*if (tok == "\([a-z][a-z-]*\)") next$/\1/p' "$i110_owner" \
              | LC_ALL=C sort -u)"
  # THE COLUMN NAMES, read from the row schema route.md hands a lead, by SHAPE: the first code
  # span in the In-Flight window that carries pipes. A hand-listed exclusion here would be the
  # same hand-list this arm exists to refuse, one level down.
  i110_cols="$(awk '
    /In-Flight/ { w = 6 }
    w > 0 {
      w--
      if (!done && match($0, /`[a-z][a-z0-9 |-]*\|[a-z0-9 |-]*`/)) {
        s = substr($0, RSTART + 1, RLENGTH - 2)
        n = split(s, c, "|")
        for (i = 1; i <= n; i++) {
          gsub(/^[[:blank:]]+|[[:blank:]]+$/, "", c[i])
          if (c[i] != "") print c[i]
        }
        done = 1
      }
    }' "$i110_route")"
  i110_n_set=0; i110_n_col=0
  # Counted without a fork: `grep -c .` on a here-string is a process to count single-digit
  # lines, and its zero-exit behaviour is the shape tool-hazards.md records shipping a dead arm.
  while IFS= read -r i110_l; do [ -n "$i110_l" ] && i110_n_set=$((i110_n_set + 1)); done <<EOF
$i110_set
EOF
  while IFS= read -r i110_l; do [ -n "$i110_l" ] && i110_n_col=$((i110_n_col + 1)); done <<EOF
$i110_cols
EOF
  if [ "$i110_n_set" -lt 2 ]; then
    err "I110 could not derive the status set: $i110_n_set member(s) read out of check_inflight_status. Its \`tok == \"<member>\"\` chain changed shape. A set of one or none compares equal to almost anything, so this reports rather than passing."
  elif [ "$i110_n_col" -lt 2 ]; then
    err "I110 could not derive the In-Flight row's column names: $i110_n_col read out of route.md's schema code span. Without them the column headings \`status\` and \`dispatched-at\` are indistinguishable from status TOKENS, and the arm would report two findings that are not drift."
  else
    # THE CORPUS. Set equality, both directions, each with its own remedy.
    i110_taught="$(i110_tokens "$REPO_ROOT/core/skills/ai-dlc" "$REPO_ROOT/core/hooks")"
    i110_extra=""; i110_missing=""
    while IFS= read -r i110_t; do
      [ -n "$i110_t" ] || continue
      in_lines "$i110_t" "$i110_set"  && continue
      in_lines "$i110_t" "$i110_cols" && continue
      i110_extra="$i110_extra $i110_t"
    done <<EOF
$i110_taught
EOF
    while IFS= read -r i110_m; do
      [ -n "$i110_m" ] || continue
      in_lines "$i110_m" "$i110_taught" || i110_missing="$i110_missing $i110_m"
    done <<EOF
$i110_set
EOF
    if [ -n "$i110_extra" ]; then
      # THE FINDING NAMES THE FILE, AND THAT COSTS A FORK ONLY ON THE FAILING PATH. A token
      # alone does not locate a drift: the reader has eight files to open, and the whole point
      # of the arm is that the token is spelled identically in the one that is wrong. This
      # grep runs inside the `if`, so a clean tree pays nothing for it.
      i110_where=''
      for i110_tok in $i110_extra; do
        i110_where="$i110_where $i110_tok=$(grep -rl --include='*.md' --include='*.sh' -F -- "$i110_tok" \
                      "$REPO_ROOT/core/skills/ai-dlc" "$REPO_ROOT/core/hooks" 2>/dev/null \
                      | sed "s|^$REPO_ROOT/||" | tr '\n' ',')"
      done
      err "I110: the In-Flight Teammates \`status\` column is taught with token(s) check_inflight_status does not accept:$i110_extra. A lead following the step writes that value into the snapshot and validate-artifact-budget.sh then fails the row it was told to write -- that is BL-147 exactly, and it was green in every gate for the life of the contradiction. The whitelist in core/scripts/validate-artifact-budget.sh is the owner: either add the member there, or stop teaching it. Taught in:$i110_where"
    fi
    # THE MACHINE WRITER'S COPY. core/scripts/snapshot-update.sh admits a status through its
    # `status_ok` function, a chain of the SAME `if (tok == "<member>") next` lines the owner
    # branches on, so the one sed that reads the owner reads it. Equality both ways: a member the
    # writer lacks refuses a status the validator accepts, and one it adds writes a status the
    # validator then fails. An empty extraction is a finding, not an agreement.
    i110_su="$REPO_ROOT/core/scripts/snapshot-update.sh"
    if [ ! -f "$i110_su" ]; then
      err "I110: $i110_su is missing. It is the machine writer of the In-Flight status column and carries a copy of the status set that this arm binds to the owner."
    else
      i110_su_set="$(sed -n 's/^[[:space:]]*if (tok == "\([a-z][a-z-]*\)") next$/\1/p' "$i110_su" | LC_ALL=C sort -u)"
      if [ -z "$i110_su_set" ]; then
        err "I110 could not derive the status set from $i110_su: its \`if (tok == \"<member>\") next\` chain changed shape, so its copy of the set is unbound."
      elif [ "$i110_su_set" != "$i110_set" ]; then
        err "I110: core/scripts/snapshot-update.sh admits a status set that differs from check_inflight_status. Writer: $(printf '%s' "$i110_su_set" | tr '\n' ' ')| owner: $(printf '%s' "$i110_set" | tr '\n' ' '). Make the \`status_ok\` chain there list exactly the owner's members."
      fi
    fi
    if [ -n "$i110_missing" ]; then
      err "I110: check_inflight_status accepts status token(s) no core file teaches:$i110_missing. A member of the set that appears in no step file, no SKILL.md rule and no hook is one a lead can never learn to write, so the whitelist is enforcing a value nothing produces -- which is how the FIRST spelling of this column (\`idle-reusable\`) survived its own rename. Teach it in the reader that owns the transition, or remove it from the whitelist."
    fi
  fi
fi

# --- I111: the reasoning-effort level set is ONE set across every file that validates it ---
# vocabulary: reasoning effort levels
# vocabulary-invariant: I111
# vocabulary-owner: core/hooks/ai-dlc-dispatch-guard.sh
# vocabulary-extract: effort-levels
# vocabulary-readers: scripts/validate-enforcement-map.sh, core/scripts/render-agent-definitions.sh
#
# WHAT IT BINDS. `low|medium|high|xhigh|max` is a closed set with three consumers now, and
# BL-240 is the release that gave it a third. The dispatch guard validates a configured
# level before stating it to a teammate and DROPS an unrecognised one (`ai-dlc-dispatch-
# guard.sh`, the `case "$PIN_EFFORT"` arm) -- it is the OWNER, because it is the only copy
# that decides what a live dispatch does. I22 validates the same set against
# `templates/settings.json.template` so a fresh install cannot ship a level the guard will
# silently drop. And `render-agent-definitions.sh` now writes the level into
# `.claude/agents/<role>.md` frontmatter, where the HARNESS applies it.
#
# WHY THE SET CANNOT SIMPLY BE SOURCED. Each copy sits in a file that must work when the
# others are absent: the guard is a hook that fails open on a partial install (I25's rule),
# the validator is distribution-only and never ships, and the renderer runs on a consumer
# that has neither. Two of the three cannot see each other at runtime, so the binding is an
# assertion rather than a shared helper -- the same shape as I56 one file over, and for the
# same reason stated in its header.
#
# THE FAILURE IT CATCHES IS ASYMMETRIC AND THAT IS WHY BOTH DIRECTIONS ARE REPORTED. A copy
# that LOSES a member silently drops a legitimately configured level: the guard stops
# stating it, the renderer stops writing it, and the teammate runs at the session default
# with every gate green -- BL-240's own defect, one level down. A copy that GAINS one
# accepts a value the harness does not implement and writes it into frontmatter, where it
# is either ignored or rejected. Neither is visible from reading any single file.
#
# THE POPULATION IS DERIVED, NOT LISTED, IN TWO STAGES. Stage one finds every `case` ARM of
# the shape `<alt>) ;;` at the head of a line; stage two keeps the ones whose alternation
# CONTAINS at least one known level. Two stages rather than one pattern because a grammar
# keyed on the full five-member set cannot see the defect it exists to catch -- a copy that
# lost `xhigh` no longer matches and scores as a non-instance. The SET COMPARISON does the
# work; the grammar only has to find the sites.
#
# THE `) ;;` ANCHOR IS LOAD-BEARING AND ITS ABSENCE WAS MEASURED. Written as a bare
# alternation anywhere on a line, the grammar selected the vocabulary renderer's own
# extractor regex and this arm's own `i111_re` assignment -- lines that MENTION the set
# rather than validate against it. Text about a program is not the program, and both
# happened to carry the canonical five, so the arm passed by accident rather than by
# agreement. Requiring the case-arm punctuation removes both.
#
# FALSE-POSITIVE SET, MEASURED BEFORE THIS SHIPPED, over `core/`, `scripts/` and
# `.githooks/`. Stage one selects 5 files carrying a case arm of this shape; stage two
# keeps 2, and both are genuine members of this vocabulary (`ai-dlc-dispatch-guard.sh` and
# this file). The 3 it correctly drops are real case arms of identical SHAPE whose members
# are not levels -- `allow|forbid`, `confirmed|corrected`, `true|false` -- so the filter is
# demonstrably discriminating rather than selecting everything it reaches. FP set EMPTY,
# with a non-empty rejected set beside it. Negative control in the same run: an impossible
# arm returned 0. Cost: one recursive grep, 0.07s.
i111_re='^[[:space:]]*[a-z]+(\|[a-z]+)+\)[^;]*;;'
i111_canon='high,low,max,medium,xhigh'
# The set a single site declares, normalised: split the alternation, sort, de-duplicate.
# ONE implementation used by the probe and by the corpus, so a probe that passes cannot be
# passing against a different reader than the one the findings come from.
# BYTE-IDENTICAL IN SHAPE TO vocab_extract_effort_levels IN scripts/render-vocabulary-index.sh,
# which renders this row of docs/vocabulary-index.md. Two readers of one grammar, and the
# renderer's own two-way probe is what keeps them from drifting apart silently.
# ONE PIPELINE OVER THE WHOLE POPULATION, NEVER ONE PER FILE. The first cut called a six-stage
# pipeline once per shaped file, twice over, and cost 95 forks -- the fork-budget fixture
# refused it. This runs grep once over every path it is handed and emits `file<TAB>set` rows,
# one per file, with the set comma-joined in C-locale order, so the caller compares strings
# in bash and forks nothing per file. An alternation is kept whole when ANY member is a
# level, so a copy that GAINED a foreign member still renders that member into its set.
i111_sets_in() {  # <path>... -> "file<TAB>member,member,..." one row per file carrying a level arm
  grep -roE "$i111_re" --include='*.sh' "$@" 2>/dev/null \
    | awk -F: '{
        f=$1; alt=$0; sub(/^[^:]*:/,"",alt); sub(/^[[:space:]]*/,"",alt); sub(/\)[^;]*;;$/,"",alt)
        n=split(alt,a,"|"); hit=0
        for(i=1;i<=n;i++) if (a[i]=="low"||a[i]=="medium"||a[i]=="high"||a[i]=="xhigh"||a[i]=="max") hit=1
        if (hit) for(i=1;i<=n;i++) if (a[i]!="") print f "\t" a[i]
      }' \
    | LC_ALL=C sort -u \
    | awk -F'\t' '{ if ($1!=prev) { if (prev!="") print prev "\t" set; prev=$1; set=$2 } else set=set "," $2 }
                  END { if (prev!="") print prev "\t" set }'
}
i111_set_of() {  # file -> that file's set, comma-joined (empty when it declares none)
  i111_sets_in "$1" | awk -F'\t' 'NR==1{print $2}'
}
    # THE CORPUS. Derived in one recursive grep plus the stage-two filter, never
    # hand-listed, so a fourth copy added by a later release is in scope on the push that
    # adds it. Membership is decided by `i111_set_of` -- the same reader the comparison
    # uses -- so a file cannot be IN the population by one grammar and read by another.
    i111_rows="$(cd "$REPO_ROOT" 2>/dev/null && i111_sets_in core scripts .githooks || true)"
    i111_n=0; i111_bad=""
    while IFS="$(printf '\t')" read -r i111_f i111_got; do
      [ -n "$i111_f" ] || continue
      i111_n=$((i111_n+1))
      [ "$i111_got" = "$i111_canon" ] || i111_bad="${i111_bad} ${i111_f}[${i111_got}]"
    done <<EOF_I111
$i111_rows
EOF_I111
    if [ "$i111_n" -lt 2 ]; then
      # A GLOB THAT MATCHES NOTHING MUST NOT REPORT SUCCESS, and here fewer than two sites
      # is the same fault: with one site or none there is no pair to compare and the arm
      # passes having established nothing. The guard's own validation arm is a permanent
      # member, so below two means the grammar stopped matching, not that the tree changed.
      err "I111 found ${i111_n} site(s) declaring the reasoning-effort level set, and a binding needs at least two to compare. The dispatch guard's own \`case \"\$PIN_EFFORT\"\` arm is a permanent member of this population, so this means the population grammar no longer matches it -- the zero is a broken scan, not agreement. Repair the grammar before trusting any verdict from this arm."
    else
      if [ -n "$i111_bad" ]; then
        err "I111 the reasoning-effort level set has FORKED. Canonical is low/medium/high/xhigh/max, owned by core/hooks/ai-dlc-dispatch-guard.sh. Disagreeing site(s):${i111_bad}. A copy that LOST a member silently drops a legitimately configured level -- the guard stops stating it, render-agent-definitions.sh stops writing it into .claude/agents/<role>.md frontmatter, and the teammate runs at the session default with every gate green. A copy that GAINED one accepts a value the harness does not implement. Make every site declare the same five."
      fi
    fi


# --- I112: the code-review verdict set is ONE set across its owner and the gate that reads it ---
# vocabulary: code-review verdicts
# vocabulary-invariant: I112
# vocabulary-owner: core/team-roles/code-reviewer.md
# vocabulary-extract: review-verdicts
# vocabulary-readers: core/skills/ai-dlc/steps/gate-validation.md
# vocabulary: QA verdicts
# vocabulary-invariant: I112
# vocabulary-owner: core/team-roles/qa.md
# vocabulary-extract: review-verdicts
# vocabulary-readers: core/skills/ai-dlc/steps/gate-validation.md
#
# TWO OWNERS, TWO SETS, ONE READER. QA declares its own set, `PASS | NEEDS_REWORK`, under
# `## Verdict` in core/team-roles/qa.md, in the template shape code-reviewer.md uses, so ONE
# owner grammar reads both. Check 1 reads a gate-1 file against the code-review set and a gate-2
# file against the QA set, and carries one bullet per owner, each opening with the owner's name.
# The comparison is PER OWNER, each against its own bullet: a pooled comparison would read a QA
# member written on the code-review bullet as named, and the self-probe's SWAPPED pair exists to
# prove it does not. The span scan's exclusion is the UNION of both sets, because a QA member in
# Check 1's prose is a declared verdict and not a stray. Each owner losing its `## Verdict`
# heading, or reading fewer than two members, is refused separately rather than compared.
#
# WHAT IT BINDS. `APPROVED | NEEDS_REWORK | BLOCKED` is a closed set of three, declared ONCE
# as the template line under `## Verdict` in core/team-roles/code-reviewer.md -- the line a
# reviewer copies into the review file. gate-validation.md's Check 1 is the READER: it
# grep-sources that file's verdict line and decides whether the validation cycle is complete.
# Nothing joined the two.
#
# THE FAILURE WAS SITTING IN THE READER'S OWN PARAGRAPH. Check 1's cautionary sentence about
# a lead asserting a gate claim named `CHANGES-REQUESTED` as the value a review file "still
# read" -- a token the owner has never declared and no reviewer can write. The one paragraph
# in the system about verdict VALUES taught a non-member, while Check 1 validated the SHAPE
# of a verdict line and never once compared its value against the set. A reviewer writing
# `NEEDS_REWORK` and a lead reading Check 1 were working from two different vocabularies, and
# every gate was green over that contradiction for the life of it.
#
# THE JOIN IS AN EQUALITY, NOT A SUBSET, AND BOTH DIRECTIONS HAVE A DISTINCT SUBJECT, which
# is I110's shape one file over. A member the owner declares and the reader does not name is
# a value the gate has no stated behaviour for. A token the reader names and the owner lacks
# is a value the step teaches and no review file can carry.
#
# THE OWNER SET IS DERIVED FROM THE TEMPLATE LINE, NEVER HAND-LISTED HERE. The `awk` below is
# byte-identical to `vocab_extract_review_verdicts` in scripts/render-vocabulary-index.sh,
# which reads the same owner to render this vocabulary's row -- one expression, two readers.
# It is keyed on the template because code-reviewer.md ALSO writes the same three names as a
# parenthesised alternation inside a Communication bullet, and a grammar reading that renders
# a set that stays correct-looking after the template has moved. Text about a program is not
# the program; the template is what a review file is written FROM.
#
# EACH READER SET IS ONE LINE OF FIXED SHAPE, a deliberate narrowing rather than a convenience.
# Check 1 is prose, and a grammar harvesting every screaming token in it as a "named member"
# would read `FAILS` and `APPROVED` alike. The bullets beginning `- **Code-review verdict values (`
# and `- **QA verdict values (` are the only places the step states which values pass, so the
# reader extractor takes the BACKTICKED screaming tokens on each, tagged by bullet. One line per
# owner, one shape, so a bare member like `BLOCKED` is readable without widening to bare words
# anywhere else.
#
# THE SPAN SCAN IS THE THIRD DIRECTION AND IT IS THE ONE THAT CATCHES THE MOTIVATING CASE. A
# non-member does not have to sit on the bullet to do damage -- `CHANGES-REQUESTED` sat in an
# ordinary sentence. So every `\b`-anchored SCREAMING COMPOUND token in Check 1's span that is
# neither an owner member nor a schema enum member is reported.
#
# `/usr/bin/grep -oE`, NEVER `git grep -E`. git's ERE implements neither `\b` nor `\s` and
# returns a CLEAN ZERO rather than an error, so the anchor would silently empty this scan --
# `S9` of scripts/validate-shell-portability.sh is that hazard's arm. The anchor is
# load-bearing and was measured both ways over the real span: ANCHORED it yields exactly
# `CHANGES-REQUESTED` and `EXIT_CONDITION_MET` at the revision before this shipped;
# UNANCHORED it additionally yields `A-Z`, harvested out of the bracket class inside Check 1's
# own quoted grep pattern. That is this arm's false-positive measurement, and the exclusions
# below are what take the anchored two down to zero:
#   1. both owner sets, unioned, which is what the comparison is about;
#   2. HTML-comment lines -- Check 1 opens with `<!-- CHECK_LOADED: 1 -->`, a step-loader
#      marker and not a verdict, and every check in that file carries one;
#   3. the schema enum members, DERIVED by running render-vocabulary-index.sh's own
#      `SCHEMA_PY` walker over core/schemas/, never restated. That set has THREE members
#      today, and the count is stated so the narrowness of the acquittal is visible rather
#      than implied: an exclusion that quietly grew to cover the arm's own subject is the
#      shape mechanism-design.md's "ask what it ACQUITS" exists for. The walker is SOURCED out
#      of the renderer rather than re-implemented, so a schema shape the renderer can read and
#      this arm cannot is unconstructible.
#
# THE RECORDED LIMIT: A BARE SCREAMING NON-MEMBER IN THE SPAN IS INVISIBLE. A sentence
# teaching `REJECTED` carries no hyphen and no underscore, so the compound grammar scores it
# as a non-instance. WIDENING TO BARE WORDS IS REFUTED, not deferred: the span legitimately
# carries `FAIL`, `FAILS` and `CONVERGED`, and `BLOCKED` -- a real member -- appears in more
# than twenty core files, so a bare-word grammar over this span reports false positives on a
# correct tree and an author turns the arm off. The bullet half still catches a bare
# non-member on the line that STATES which values pass, which is where a vocabulary drift
# lands.
#
# ONE PIPELINE PER STAGE OVER ONE SPAN, NEVER A LOOP OVER FILES. The reader is a single file
# and its span is extracted once into a variable; every later stage reads it from memory.
# CLAUDE.md records what a nested arm did to this validator's wall clock once.
i112_owner="$REPO_ROOT/core/team-roles/code-reviewer.md"
i112_qowner="$REPO_ROOT/core/team-roles/qa.md"
i112_reader="$REPO_ROOT/core/skills/ai-dlc/steps/gate-validation.md"
i112_renderer="$REPO_ROOT/scripts/render-vocabulary-index.sh"
# ONE BULLET PER OWNER, each opening with the owner it answers to. The prefixes are matched with
# awk's `index()`, not as regexes, so the `**` and `(` in them are literal characters and there
# is no escaping to get wrong.
i112_cpfx='- **Code-review verdict values ('
i112_qpfx='- **QA verdict values ('

# ONE implementation of each grammar, called by the probe and by the corpus. A second copy for
# the probe would be this arm proving something about a reader other than the one its findings
# come from.
i112_owner_set() {  # <owner-file> -> one member per line
  awk '/^## Verdict$/ { on = 1; next }
       on && /^[A-Z_]+( \| [A-Z_]+)+$/ { n = split($0, m, /[[:blank:]]*\|[[:blank:]]*/)
                                         for (i = 1; i <= n; i++) print m[i]; exit }' "$1" \
    | LC_ALL=C sort -u
}
i112_has_heading() {  # <owner-file> -> 0 when a bare `## Verdict` line is present
  # A SEPARATE REFUSAL FROM THE MEMBER COUNT, because the two say different things to the
  # author. A missing heading means the section is gone; a heading with a short template means
  # the template moved. `$(<file)` is read by bash itself, so this costs no external command.
  case "
$(<"$1")
" in *"
## Verdict
"*) return 0 ;; esac
  return 1
}
i112_prefix_count() {  # <prefix> <span text> -> i112_pc, lines OPENING with the prefix, fork-free
  # COLUMN ONE, NOT ANYWHERE ON THE LINE, for the bullet reader's own reason: a sentence quoting a
  # bullet's prefix is prose about it. The prefix is quoted inside the pattern, so its `**` and
  # `(` are literal characters.
  i112_pc=0
  while IFS= read -r i112_l; do
    case "$i112_l" in "$1"*) i112_pc=$((i112_pc + 1)) ;; esac
  done <<EOF
$2
EOF
}
i112_count() {  # <list> -> i112_cnt, the non-empty lines in it, fork-free
  i112_cnt=0
  while IFS= read -r i112_l; do [ -n "$i112_l" ] && i112_cnt=$((i112_cnt + 1)); done <<EOF
$1
EOF
}
i112_span_of() {  # <reader-file> -> Check 1's span, heading exclusive, to the next `### `
  # THE HTML-COMMENT DROP IS HERE, NOT IN A SECOND PIPELINE BELOW, so the span is filtered
  # once for both readers of it and this arm pays one fork rather than one per scan. It costs
  # the bullet reader nothing: a verdict-values bullet is never inside a comment.
  awk '/^### 1\. Validation cycle complete\?/ { on = 1; next }
       on && /^### / { exit }
       on && /^[[:blank:]]*<!--/ { next }
       on { print }' "$1"
}
i112_reader_sets() {  # <span text> -> `C <token>` / `Q <token>`, the backticked tokens per bullet
  # BOTH BULLETS IN ONE PASS, TAGGED, so the second owner costs this arm no second fork. The tag
  # is what keeps the sets APART: a reader that pooled the two bullets would compare each owner
  # against both, and a QA member written on the code-review bullet would read as named. The
  # first line carrying each prefix is the bullet; a later one is prose. Sorted inside the awk,
  # for I110's reason -- the composite `<tag> <token>` sorts by tag and then by token.
  awk -v c="$i112_cpfx" -v q="$i112_qpfx" '
       { t = "" }
       index($0, c) == 1 && !sc { t = "C"; sc = 1 }
       index($0, q) == 1 && !sq { t = "Q"; sq = 1 }
       t != "" { n = split($0, m, "`")
                 for (i = 2; i <= n; i += 2)
                   if (m[i] ~ /^[A-Z][A-Z_]*$/ && !((t " " m[i]) in s)) {
                     s[t " " m[i]] = 1; k++; o[k] = t " " m[i] } }
       END { for (i = 1; i <= k; i++)
               for (j = i + 1; j <= k; j++)
                 if (o[j] < o[i]) { x = o[i]; o[i] = o[j]; o[j] = x }
             for (i = 1; i <= k; i++) print o[i] }' <<<"$1"
}
i112_pick() {  # <tag> <tagged lines> -> the tokens carrying that tag, one per line, fork-free
  i112_pk_out=""
  while IFS=' ' read -r i112_pk_t i112_pk_v; do
    [ "$i112_pk_t" = "$1" ] || continue
    if [ -z "$i112_pk_out" ]; then i112_pk_out="$i112_pk_v"
    else i112_pk_out="$i112_pk_out
$i112_pk_v"; fi
  done <<EOF
$2
EOF
  [ -z "$i112_pk_out" ] || printf '%s\n' "$i112_pk_out"
}
i112_compare() {  # <owner set> <reader set> -> i112_cu (owner members unnamed), i112_cn (unowned)
  # Set equality in both directions, ONE OWNER AT A TIME. Globals rather than output, so the
  # probe and the corpus both read the two lists without a subshell between them.
  i112_cu=""; i112_cn=""
  while IFS= read -r i112_m; do
    [ -n "$i112_m" ] || continue
    in_lines "$i112_m" "$2" || i112_cu="$i112_cu $i112_m"
  done <<EOF
$1
EOF
  while IFS= read -r i112_m; do
    [ -n "$i112_m" ] || continue
    in_lines "$i112_m" "$1" || i112_cn="$i112_cn $i112_m"
  done <<EOF
$2
EOF
}
i112_in() { case " $2 " in *" $1 "*) return 0 ;; esac; return 1; }  # <token> <space list>
i112_strays() {  # <span text> <owner set> <enum set> -> unowned screaming compound tokens
  # THE EXCLUSIONS ARE INSIDE THIS FUNCTION, NOT BESIDE ITS CALLER, and the first cut of this
  # arm had them outside -- its probe scanned the raw token list and correctly reported that
  # the seeded schema-enum member was NOT excluded, because the only copy of that exclusion
  # lived in the corpus loop the probe never reached. A probe that exercises a grammar the
  # findings do not come from is the shape verification-discipline.md's "run the shipping code"
  # rule refuses; this way the acquittal is proven on every run. The owner set passed here is
  # the UNION of both owners: a QA member in Check 1's prose is a declared verdict, not a stray.
  # THE DEDUPE IS `in_lines` AGAINST THE ACCUMULATING OUTPUT, NOT A `sort -u`. A fork to order
  # a list this size buys an ordering only the finding string depends on, and the fork budget
  # this file declares about itself is measured in exactly these. `grep -oE` emits in document
  # order, which is the order a reader opening Check 1 encounters the tokens in.
  i112_s_out=""
  while IFS= read -r i112_s_t; do
    [ -n "$i112_s_t" ] || continue
    in_lines "$i112_s_t" "$2" && continue
    in_lines "$i112_s_t" "$3" && continue
    in_lines "$i112_s_t" "$i112_s_out" && continue
    if [ -z "$i112_s_out" ]; then i112_s_out="$i112_s_t"
    else i112_s_out="$i112_s_out
$i112_s_t"; fi
  done <<EOF
$(/usr/bin/grep -oE '\b[A-Z]+([-_][A-Z]+)+\b' <<<"$1")
EOF
  [ -z "$i112_s_out" ] || printf '%s\n' "$i112_s_out"
}

if [ ! -f "$i112_owner" ]; then
  err "I112: $i112_owner is missing. It carries the \`## Verdict\` template line, the only declaration of the code-review verdict set, so there is no owner to compare the gate step against and a clean result here would mean nothing."
elif [ ! -f "$i112_qowner" ]; then
  err "I112: $i112_qowner is missing. It carries the \`## Verdict\` template line, the only declaration of the QA verdict set, so Check 1's gate-2 bullet would have no owner to compare against and a clean result here would mean nothing."
elif [ ! -f "$i112_reader" ]; then
  err "I112: $i112_reader is missing. Check 1 is the only reader of both verdict sets, so this arm would have nothing to compare either owner against."
elif [ ! -f "$i112_renderer" ]; then
  err "I112: $i112_renderer is missing. Its SCHEMA_PY walker is where this arm's schema-enum exclusion is derived from, and without it the span scan would report every enum token in Check 1 as an unowned verdict."
else
  i112_set="$(i112_owner_set "$i112_owner")"
  i112_qset="$(i112_owner_set "$i112_qowner")"
  i112_span="$(i112_span_of "$i112_reader")"
  # THE SCHEMA ENUM SET, RUN RATHER THAN RESTATED. The walker is lifted out of the renderer by
  # its own quoting -- the assignment line, its body, a lone closing quote -- so a change to
  # the walker changes this exclusion in the same commit. A hand-copy here would be a second
  # walker drifting from the one that renders the index, and its drift would surface only as
  # this arm acquitting or reporting a token for a reason nobody could locate. The dedupe and
  # the ordering are inside the awk for I110's reason: a `sort -u` here is a fork for an
  # ordering nothing but a finding string depends on, and bash 3.2 has no associative arrays.
  i112_walker="$(awk "/^SCHEMA_PY='\$/ { on = 1; next } on && /^'\$/ { exit } on { print }" \
                   "$i112_renderer")"
  i112_enum="$(python3 -c "$i112_walker" "$REPO_ROOT/core/schemas" 2>/dev/null \
               | awk -F'\t' '{ n = split($3, m, " ")
                               for (i = 1; i <= n; i++)
                                 if (m[i] ~ /^[A-Z]+([-_][A-Z]+)+$/ && !(m[i] in s)) {
                                   s[m[i]] = 1; k++; o[k] = m[i] }
                             }
                             END { for (i = 1; i <= k; i++)
                                     for (j = i + 1; j <= k; j++)
                                       if (o[j] < o[i]) { t = o[i]; o[i] = o[j]; o[j] = t }
                                   for (i = 1; i <= k; i++) print o[i] }')"
  i112_count "$i112_set"; i112_n_set=$i112_cnt
  i112_count "$i112_qset"; i112_n_qset=$i112_cnt
  i112_n_enum=0
  while IFS= read -r i112_l; do
    [ -n "$i112_l" ] || continue
    i112_n_enum=$((i112_n_enum + 1))
  done <<EOF
$i112_enum
EOF
  if ! i112_has_heading "$i112_owner"; then
    err "I112 could not derive the code-review verdict set: 0 member(s) read, because core/team-roles/code-reviewer.md carries no bare \`## Verdict\` heading. The section a reviewer copies the template from is gone or renamed, and two empty sets compare equal, so this reports rather than passing."
  elif ! i112_has_heading "$i112_qowner"; then
    err "I112 could not derive the QA verdict set: 0 member(s) read, because core/team-roles/qa.md carries no bare \`## Verdict\` heading. The section QA writes its verdict from is gone or renamed, and two empty sets compare equal, so this reports rather than passing."
  elif [ "$i112_n_set" -lt 2 ]; then
    err "I112 could not derive the code-review verdict set: $i112_n_set member(s) read out of the \`## Verdict\` template line in core/team-roles/code-reviewer.md. Its heading or its template shape changed. A set of one or none compares equal to almost anything, so this reports rather than passing."
  elif [ "$i112_n_qset" -lt 2 ]; then
    err "I112 could not derive the QA verdict set: $i112_n_qset member(s) read out of the \`## Verdict\` template line in core/team-roles/qa.md. Its template shape changed. A set of one or none compares equal to almost anything, so this reports rather than passing."
  elif [ -z "$i112_span" ]; then
    err "I112 could not locate Check 1's span in core/skills/ai-dlc/steps/gate-validation.md. The \`### 1. Validation cycle complete?\` heading moved or was reworded, and an empty span reports nothing in every direction -- which reads exactly like a step whose verdict vocabulary agrees with the role files'."
  elif [ "$i112_n_enum" -lt 1 ]; then
    err "I112 derived ZERO screaming-compound schema enum members by running render-vocabulary-index.sh's SCHEMA_PY over core/schemas/. That walker is the whole exclusion for the span scan below, and an empty exclusion makes every enum token in Check 1 a finding. Either the walker's quoting in the renderer changed or python3 refused it."
  else
        # THE CORPUS. Each owner's bullet at most once, then per-owner set equality both ways,
        # then the span scan, each with its own remedy. The bullet count is checked first and
        # is not a refusal of the rest: a duplicate bullet is reported, and the comparison still
        # runs against the FIRST bullet, which is the one the reader takes.
        # ZERO IS OWNED BY THE COMPARISON, NOT BY THIS COUNT. With no bullet, the owner's
        # direction 1 already names every declared member as unnamed; reporting the zero here
        # too would put two findings on one subject, and the fixture's bullet-deleted and
        # bullets-merged assertions would score a two-cell flip. So this refuses MORE than one,
        # and together with direction 1 the bullet is held to exactly one.
        i112_prefix_count "$i112_cpfx" "$i112_span"
        [ "$i112_pc" -le 1 ] || \
          err "I112: Check 1's span in core/skills/ai-dlc/steps/gate-validation.md carries $i112_pc lines opening with \`$i112_cpfx\` where exactly one is allowed. The comparison reads the first such line only, so a second one is read by nothing and can teach any value. Merge them into one bullet."
        i112_prefix_count "$i112_qpfx" "$i112_span"
        [ "$i112_pc" -le 1 ] || \
          err "I112: Check 1's span in core/skills/ai-dlc/steps/gate-validation.md carries $i112_pc lines opening with \`$i112_qpfx\` where exactly one is allowed. The comparison reads the first such line only, so a second one is read by nothing and can teach any value. Merge them into one bullet."
        i112_rsets="$(i112_reader_sets "$i112_span")"
        i112_rset="$(i112_pick C "$i112_rsets")"; i112_rqset="$(i112_pick Q "$i112_rsets")"
        i112_toks="$(i112_strays "$i112_span" "$i112_set
$i112_qset" "$i112_enum")"
        i112_stray=""
        while IFS= read -r i112_m; do
          [ -n "$i112_m" ] || continue
          i112_stray="$i112_stray $i112_m"
        done <<EOF
$i112_toks
EOF
        i112_compare "$i112_set" "$i112_rset"
        if [ -n "$i112_cu" ]; then
          err "I112: core/team-roles/code-reviewer.md declares code-review verdict(s) that gate-validation.md's Check 1 never names:$i112_cu. Check 1 is where a lead learns what a verdict value MEANS for the gate, and a member it does not name is a value the step has no stated behaviour for -- the lead meets it at a gate and decides, which is the recollection Check 1's own \`Read each verdict from its review file\` rule exists to delete. Name it on the \`- **Code-review verdict values\` bullet, or stop declaring it in the role file's \`## Verdict\` template."
        fi
        if [ -n "$i112_cn" ]; then
          err "I112: gate-validation.md's Check 1 names code-review verdict value(s) core/team-roles/code-reviewer.md does not declare:$i112_cn. The \`## Verdict\` template is what a reviewer copies into the review file, so a value only the step knows about is one no review file can carry and one the grep in Check 1 can never read back. Add it to the template, or stop teaching it on the code-review bullet."
        fi
        i112_compare "$i112_qset" "$i112_rqset"
        if [ -n "$i112_cu" ]; then
          err "I112: core/team-roles/qa.md declares QA verdict(s) that gate-validation.md's Check 1 never names:$i112_cu. A gate-2 file is read against this set, and a member Check 1 does not name is a value the step has no stated behaviour for. Name it on the \`- **QA verdict values\` bullet, or stop declaring it in qa.md's \`## Verdict\` template."
        fi
        if [ -n "$i112_cn" ]; then
          err "I112: gate-validation.md's Check 1 names QA verdict value(s) core/team-roles/qa.md does not declare:$i112_cn. QA writes its verdict from qa.md's \`## Verdict\` template, so a value only the step knows about is one no QA file can carry. Add it to the template, or stop teaching it on the QA bullet."
        fi
        if [ -n "$i112_stray" ]; then
          err "I112: Check 1's span in core/skills/ai-dlc/steps/gate-validation.md carries screaming compound token(s) that are neither a code-review or QA verdict nor a schema enum member:$i112_stray. That is exactly how \`CHANGES-REQUESTED\` lived in the one paragraph in the system about verdict VALUES -- a token no reviewer can write, taught beside a grep that validates a verdict line's SHAPE and never its value. Use a member of a set core/team-roles/code-reviewer.md or core/team-roles/qa.md declares under \`## Verdict\`, or move the token out of Check 1."
        fi
  fi
fi
# --- I113: the single-valued position-bullet COUNT is one grammar in four copies ----
# =============================================================================
# WHAT IT BINDS. `current_step_file` in the snapshot's `## Pipeline Position` section is
# single-valued and overwritten in place (core/skills/ai-dlc/steps/gate-validation.md states
# the rule). Four readers resolve that field; the first three REFUSE rather than taking whichever
# match came first: ai-dlc-recover.sh drops the post-compact mandate and writes
# `step_file_resolved=0`, ai-dlc-continue.sh resolves empty, and Check 8 of
# validate-mandatory-rules.sh SKIPs. The fourth, ai-dlc-dispatch-guard.sh, reads it to scope THE
# GATE-PLAN DENY: two bullets naming different files resolve EMPTY there too, and EMPTY arms no
# deny. Refusal is only coherent while the four agree on WHAT A
# SECOND LIVE BULLET IS: a grammar that drifted in one copy would have the recovery hook refuse
# a snapshot the retro gate decides on, or the reverse.
#
# COPIES RATHER THAN A SHARED SOURCE, for I104's reason exactly: install.sh lands core/hooks/ at
# .claude/hooks/ and core/scripts/ at scripts/ai-dlc/, I33 fails the build on locating one core
# file by walking up from another, and a hook that sources a missing helper fails OPEN. Three
# hand-written copies are safe only while something asserts they are the same strings.
#
# FOUR STRINGS, NOT ONE, AND THE SET IS THE SUBJECT. The count is three clauses and a
# reduction -- the section range, the bullet-key position, the label exclusion, and the
# basename strip that makes AGREEMENT distinguishable from a duplicate -- and dropping any one
# of them changes which snapshots refuse. Binding only the bullet regex would let the label
# exclusion drift in one copy and report a clean tree.
#
# NOT A VOCABULARY, so no `# vocabulary:` marker: these are executable expressions, not an
# enumerated membership a second reader restates. The LABELS inside the exclusion are a closed
# list, but they are closed by this binding rather than by a separate owner file.
#
# THE FOURTH-COPY HALF AND ITS FALSE-POSITIVE SET. Byte-equality across three declared paths
# cannot see a fourth reader written the pre-fix way in a fourth file, so the site list is
# DERIVED as well as declared. The grammar keys on an EXTRACTION of the key alternation -- a
# grep, sed or awk expression naming it -- which is what separates a reader from a producer:
# the fixtures under core/fixtures/ write snapshot lines carrying this field on purpose, and
# none of them is a member, measured. Over the real tree the scan returns exactly the three
# declared sites, and this file, which carries the bullet expression in i113_bul.
i113_declared='core/hooks/ai-dlc-recover.sh
core/hooks/ai-dlc-continue.sh
core/scripts/validate-mandatory-rules.sh
core/hooks/ai-dlc-dispatch-guard.sh'

# The four canonical strings, spelled here exactly as the three copies assign them. Each is
# compared with `grep -qF` against the assignment line, so a copy that reshapes the expression
# fails rather than being read as equivalent.
i113_sec="AI_DLC_POS_SECTION_AWK='/^## Pipeline Position/{f=1;next} /^## /{f=0} f'"
i113_bul="AI_DLC_POS_BULLET_RE='^[[:space:]]*-[^:]*(current_step_file|current[ _]step|current[ _]phase)[^:]*:'"
i113_lab="AI_DLC_POS_LABEL_RE='^[^:]*(prior|superseded|retained history)'"
i113_bas='AI_DLC_POS_BASE_SED='"'"'s/[`*,.;:)]*$//; s|^.*/||'"'"

# A READER carries the key alternation in its REGEX spelling -- the bracket class in
# `current[ _]step`, which only an expression can carry. That is what separates a reader from a
# file that merely discusses the field: prose and snapshot seeds write `current_step_file` or
# `Current step file`, never the bracket class, so they stay quiet on
# SHAPE alone and no directory exclusion for core/fixtures/ is needed.
#
# AN EARLIER, NARROWER GRAMMAR REQUIRED A `grep|sed|awk` ON THE SAME LINE and this arm's own
# probe refused it: a conforming copy declares the bullet expression on a bare assignment line,
# so the grammar scored its own subject as a non-instance and the fourth-copy half would have
# been silent forever. `\b` is a GNU extension BSD grep does not honour, and `git grep -E`
# honours neither `\b` nor `\s`, so this uses neither.
i113_reader_re='current\[ _\]step'
i113_sites() { grep -rlE -- "$i113_reader_re" "$@" 2>/dev/null; }

# CONTAINMENT IS A `case` GLOB OVER TEXT ALREADY IN MEMORY, NOT A `grep -qF` PER STRING. This
# file declares FORK_BUDGET about itself and core/fixtures/validator-fork-budget/ fails the push
# when a change crosses it; the first draft of this arm forked a grep per string per site and
# measured 15 over. A whole-file read plus a quoted glob answers the same question with no
# process at all, and the quoting is what keeps the needle LITERAL -- the four canonical strings
# carry `*`, `[`, `?` and backticks, every one of which is a glob metacharacter unquoted.
i113_has() { # i113_has <haystack> <needle> -> 0 when the needle occurs verbatim
  case "$1" in *"$2"*) return 0 ;; *) return 1 ;; esac
}
# HALF ONE: every declared site carries all four canonical strings verbatim. Each file is read
# ONCE into memory and the four containments are globs against it, for the fork reason above.
i113_missing=''
while IFS= read -r i113_rel; do
  [ -n "$i113_rel" ] || continue
  if [ ! -r "$REPO_ROOT/$i113_rel" ]; then
    i113_missing="$i113_missing ${i113_rel}(unreadable)"
    continue
  fi
  i113_body="$(cat "$REPO_ROOT/$i113_rel")"
  for i113_s in "$i113_sec" "$i113_bul" "$i113_lab" "$i113_bas"; do
    i113_has "$i113_body" "$i113_s" || { i113_missing="$i113_missing ${i113_rel}"; break; }
  done
done <<EOF
$i113_declared
EOF
[ -z "$i113_missing" ] || err "I113: the single-valued position-bullet count has forked or gone missing at:$i113_missing. All three readers refuse a snapshot whose \`## Pipeline Position\` names two different step files -- the recovery hook drops its mandate and its gate, the stop hook resolves empty, Check 8 skips -- and refusal is only coherent while the three agree on what a second live bullet IS. A copy that narrowed the key alternation un-resolves 94 of the reference consumer's 2218 snapshot revisions; a copy that dropped the label exclusion refuses every correctly-labelled prior; a copy that dropped the basename reduction refuses two bullets naming ONE file, which is the common stale-plus-live state. Make all four strings byte-identical across all three files, or move this arm with them."

# HALF TWO: no fourth reader, and none of the three regressed to the whole-file first-match
# spelling. THE POSITIVE CONTROL IS THIS FILE, read in the same invocation -- it carries the
# canonical bullet expression in i113_bul, so a scan that is not reading
# the roots it was handed shows up here rather than as a clean fourth-copy report.
i113_hits="$(i113_sites "$REPO_ROOT/core" "$REPO_ROOT/scripts" | LC_ALL=C sort)"
i113_self="$REPO_ROOT/scripts/validate-enforcement-map.sh"
case "$i113_hits" in
  *"$i113_self"*) : ;;
  *) err "I113's fourth-copy scan did not find scripts/validate-enforcement-map.sh, which carries the reader grammar in i113_bul. The scan is not reading the roots it was handed, so its silence about a fourth copy means nothing." ;;
esac
i113_extra=''
while IFS= read -r i113_hit; do
  [ -n "$i113_hit" ] || continue
  [ "$i113_hit" = "$i113_self" ] && continue
  i113_rel_hit="${i113_hit#$REPO_ROOT/}"
  case "$i113_declared" in
    *"$i113_rel_hit"*) ;;
    *) i113_extra="$i113_extra ${i113_rel_hit}" ;;
  esac
done <<EOF
$i113_hits
EOF
[ -z "$i113_extra" ] || err "I113: an UNDECLARED reader of the snapshot position field exists at:$i113_extra. The four declared copies are already the most this field can carry safely; a fifth written the pre-fix way takes whichever bullet came first and reproduces the coin-toss in a file no arm names. Add it to i113_declared here in the same change, carrying all four canonical strings, or route it through one of the three."

# --- I114: a shipped skill's frontmatter sets nothing on the session that invokes it ---
#
# WHAT IT BINDS. A skill runs INSIDE the lead session, so any frontmatter key the harness
# applies at invocation -- `effort`, `model`, `allowed-tools` -- overrides a setting the
# operator chose with `/effort`, `/model` or `effortLevel`/`modelSettings`, silently and for
# the whole turn. Operator ruling: ai-dlc binds SUBAGENTS (`aiDlcRoles`, rendered into
# `.claude/agents/<role>.md` by render-agent-definitions.sh) and never the lead.
#
# THE MEASURED FAILURE. All three skills shipped an `effort:` pin. In a consumer session the
# operator ran `/effort medium` and then `/ai-dlc resume`, and every one of the turn's 74
# replies recorded `effort: high`, with no warning. Nothing read the pin -- no validator, no
# fixture -- so removing it broke nothing, and nothing stopped it coming back either.
#
# AN ALLOWLIST, NOT A DENYLIST. A denylist of today's three lead-binding keys scores a key the
# harness adds next release as clean. Every key outside the allowlist fails, and the remedy
# says which way to resolve it: a lead-session setting is removed, and a purely descriptive
# key is added to `i114_allowed` below.
#
# THE POPULATION IS DERIVED: every `core/skills/*/SKILL.md`, globbed from the repo root. A
# glob matching nothing must not report success, so an empty population fails, and the
# orchestrator's own SKILL.md is asserted present so a moved skills directory cannot turn
# this arm into a pass over zero files.
#
# ONLY THE FRONTMATTER IS READ. The parser reads top-level keys between the opening `---` and
# the next one, and nothing after. A body line reading `effort: high`, like the one this
# release's CHANGELOG entry quotes, is prose and not a setting.
#
# FALSE-POSITIVE SET, MEASURED BEFORE THIS SHIPPED, on the release tree: 3 files, 6 keys, all
# `name` or `description`, FP set EMPTY. At the parent commit the same run reports exactly the
# 3 `effort:` lines this release deletes and nothing else. Cost: one awk over three files.
i114_allowed=' name description argument-hint disable-model-invocation user-invocable '
i114_keys_in() {  # <file>... -> "file<TAB>key" for every top-level frontmatter key
  awk 'FNR==1 { inf=0; done=0 }
       done { next }
       FNR==1 && /^---[[:space:]]*$/ { inf=1; next }
       inf && /^---[[:space:]]*$/ { done=1; next }
       inf && /^[A-Za-z][A-Za-z0-9_-]*:/ { k=$0; sub(/:.*/,"",k); print FILENAME "\t" k }' "$@" 2>/dev/null
}
i114_offenders() {  # <file>... -> " file[key]" for every key outside the allowlist
  i114_out=''
  while IFS="$(printf '\t')" read -r i114_f i114_k; do
    [ -n "$i114_k" ] || continue
    case "$i114_allowed" in *" $i114_k "*) ;; *) i114_out="${i114_out} ${i114_f}[${i114_k}]" ;; esac
  done <<EOF_I114
$(i114_keys_in "$@")
EOF_I114
  printf '%s' "$i114_out"
}
    # Relative paths, from a subshell at the root, so a finding names `core/skills/<x>/SKILL.md`
    # and never an absolute path that varies by checkout.
    i114_n="$(cd "$REPO_ROOT" 2>/dev/null && set -- core/skills/*/SKILL.md && { [ -f "$1" ] && echo "$#" || echo 0; })"
    if [ "${i114_n:-0}" -eq 0 ] || [ ! -f "$REPO_ROOT/core/skills/ai-dlc/SKILL.md" ]; then
      err "I114 found ${i114_n:-0} core/skills/*/SKILL.md file(s), and core/skills/ai-dlc/SKILL.md is not among them. The orchestrator skill is a permanent member of this population, so the glob no longer reaches the skills -- the zero is a broken scan, not a clean one."
    else
      i114_bad="$(cd "$REPO_ROOT" 2>/dev/null && i114_offenders core/skills/*/SKILL.md)"
      if [ -n "$i114_bad" ]; then
        err "I114: a shipped skill's frontmatter sets a key outside the allowlist (${i114_allowed# }):${i114_bad}. A skill runs inside the lead session, and a key the harness applies at invocation (effort, model, allowed-tools, ...) silently overrides what the operator set with /effort, /model or settings, for the whole turn. ai-dlc binds subagents through aiDlcRoles and never the lead. If the key sets anything on the session, remove it. If it is purely descriptive, add it to i114_allowed in this arm, with the reason."
      fi
    fi

# --- I115: no file that sources reconcile/lib.sh can take the memo's EXIT cleanup away ---
#
# WHAT IT BINDS. reconcile/lib.sh builds its cross-process memo at SOURCE time and arms the
# cleanup on the sourcing shell's EXIT. bash EXIT traps REPLACE each other, and six sourcers set
# their own after sourcing, so lib.sh defines `trap` as a shell function that composes every
# later `trap X EXIT` with the cleanup first. Measured before that existed: one standalone run
# each left 105 `reconcile-memo.*` directories from unregistered-drift, 7 from preclassify, 4 from
# layer-drift, and this machine's TMPDIR held 433455 of them.
#
# THE SHADOW HAS FOUR EXITS, and every one is a spelling this arm refuses in a sourcer:
# `builtin trap` and `command trap` reach the builtin past the function (measured: `command trap`
# DOES bypass a function named trap on bash 3.2, a leading backslash does NOT), `unset` of `trap`
# deletes the function, and `trap - EXIT` / `trap '' EXIT` read as "drop all EXIT handling" while
# under the shadow they keep the cleanup, so an author relying on the builtin meaning is misled.
#
# THE UNSET SPELLING TAKES ANY FLAGS AND ANY OTHER NAMES BEFORE `trap`. Measured on bash 3.2: a
# plain `unset trap`, with no variable named trap, removes the FUNCTION, as do `unset -f trap`
# and `unset x trap`; only `unset -v trap` keeps it. The grammar was `-f` only and missed the plain
# form. `-v` is refused too, and deliberately: it is harmless today and one flag away from the
# form that is not. FP set of the widened grammar over the 427-file corpus: 1 non-comment line,
# this arm's own remedy message in scripts/validate-enforcement-map.sh, which is no sourcer, so 0
# findings; the old grammar hit that line plus the self-probe message, also 0 findings.
#
# OUT OF SCOPE: an indirect spelling such as `b=builtin; $b trap - EXIT` or an `eval` of one. No
# line grammar can resolve a variable's value, and no sourcer carries the shape.
#
# THE POPULATION IS DERIVED, NOT LISTED. A sourcer is a shell file with a non-comment `.`/`source`
# line naming `/lib.sh` or `$LIB`, which also names `reconcile/lib.sh` or sits in reconcile/.
# lib.sh itself is excluded: it is where `builtin trap` legitimately lives. Scanned: reconcile/,
# scripts/, core/scripts/, core/hooks/ and every fixture's shell files, in ONE awk pass.
#
# FALSE-POSITIVE SET, MEASURED ON THE TREE THAT SHIPPED THIS: 426 files scanned, 18 sourcers,
# 0 findings. The narrowing that got it there is the sourcer filter: without it the line grammar
# reports two real lines, `trap - EXIT` at reconcile/settings-merge.sh and `trap - EXIT INT TERM`
# at core/scripts/validate-mutation-red.sh, neither of which sources lib.sh, plus this arm's own
# probe and message text. The settings-merge line is kept as the IN-CORPUS CONTROL below, so a
# grammar that stopped matching is caught on the real tree and not only in the probe. Injecting
# `builtin trap _carry_cleanup EXIT` into a copy of unregistered-drift.sh yields 1 finding
# against 0 for the unmodified file.
i115_scan() { # <file>... -> "S<TAB>file" per sourcer, "O<TAB>file:line<TAB>text" per offending line
  awk '
    FNR == 1 { if (prev != "") done(prev); prev = FILENAME; src = 0; named = (FILENAME ~ /reconcile\//); n = 0 }
    function done(f,   i) { if (src && named) { print "S\t" f; for (i = 1; i <= n; i++) print O[i] } else for (i = 1; i <= n; i++) print "X" substr(O[i], 2) }
    /^[[:space:]]*#/ { next }
    /reconcile\/lib\.sh/ { named = 1 }
    /^[[:space:]]*(\.|source)[[:space:]]+"?(\$\{?LIB\}?|[^ ]*\/lib\.sh)"?([[:space:]]|$)/ { src = 1 }
    {
      l = $0
      bad = (l ~ /(^|[^A-Za-z0-9_])(builtin|command)[[:space:]]+trap([^A-Za-z0-9_]|$)/) \
         || (l ~ /(^|[^A-Za-z0-9_])unset([[:space:]]+-[a-z]+)*([[:space:]]+[A-Za-z_][A-Za-z0-9_]*)*[[:space:]]+trap([[:space:];&|]|$)/) \
         || (l ~ /(^|[^A-Za-z0-9_])trap[[:space:]]+(--[[:space:]]+)?(-|\047\047|"")[[:space:]]+([^;&|]*[[:space:]])?(EXIT|exit|0)([[:space:];&|]|$)/)
      if (bad) O[++n] = "O\t" FILENAME ":" FNR "\t" l
    }
    END { if (prev != "") done(prev) }
  ' "$@" 2>/dev/null
}
  i115_count() { printf '%s\n' "$1" | awk -F'\t' -v k="$2" -v f="$3" '$1 == k && index($2, f) == 1 { n++ } END { print n + 0 }'; }
    # Relative paths from a subshell at the root, so a finding names `core/...` and never an
    # absolute path that varies by checkout. lib.sh is dropped from the argument list here.
    i115_out="$(cd "$REPO_ROOT" 2>/dev/null && set -- core/skills/ai-dlc-update/reconcile/*.sh scripts/*.sh core/scripts/*.sh core/hooks/*.sh core/fixtures/*/*.sh \
      && for i115_f in "$@"; do shift; [ -f "$i115_f" ] && [ "$i115_f" != core/skills/ai-dlc-update/reconcile/lib.sh ] && set -- "$@" "$i115_f"; done \
      && i115_scan "$@")"
    i115_ns="$(i115_count "$i115_out" S "")"
    i115_ctl="$(i115_count "$i115_out" X core/skills/ai-dlc-update/reconcile/settings-merge.sh:)"
    i115_lr="$(i115_count "$i115_out" S core/skills/ai-dlc-update/reconcile/ledger-reverify.sh)"
    if [ "$i115_ns" -lt 12 ] || [ "$i115_lr" -ne 1 ]; then
      err "I115 found ${i115_ns} lib.sh sourcer(s), and reconcile/ledger-reverify.sh is not among them. Twelve reconcile detectors source lib.sh, so the sourcer grammar no longer reaches them -- a zero here is a broken scan, not a clean one."
    elif [ "$i115_ctl" -lt 1 ]; then
      err "I115 IN-CORPUS CONTROL FAILED: reconcile/settings-merge.sh carries a real trap - EXIT and sources nothing, so the line grammar must see it as a non-sourcer row. It did not, so the zero findings below prove nothing about the real tree."
    else
      i115_bad="$(printf '%s\n' "$i115_out" | awk -F'\t' '$1 == "O" { printf " %s", $2 }')"
      [ -z "$i115_bad" ] || err "I115: a file that sources reconcile/lib.sh reaches the builtin trap past lib.sh's composing shadow, or resets EXIT with a spelling whose builtin meaning no longer holds:${i115_bad}. lib.sh arms the memo cleanup on EXIT and composes every later trap X EXIT with it; builtin trap, command trap and unset -f trap drop it, and the memo directory then leaks on every run. Write an ordinary trap <handler> EXIT, which lib.sh composes, and drop the reset line."
    fi

# --- I116: a SHIPPING fixture that uses a sibling fixture requires that sibling to ship ---
#
# WHAT IT BINDS. `emit-report-refusal` builds its tree from `../reconcile-emit-report/seed.sh`
# and exits 2 `FIXTURE ERROR` without it; `provenance-flagless-default` and
# `retro-compliance-workflow` source `../check-17-bypass/seed.sh`. All of them ship. A packaging
# change adding `.dist-only` to the sibling would leave every consumer's copy of the user
# erroring or silently skipping, and nothing here joined the two ship declarations.
#
# THE SIBLING IS A FIXTURE BY PROPERTY, NOT BY NAME: a directory under core/fixtures/ carrying a
# run.sh. `core/fixtures/lib/` is a shared library with no run.sh and ships unconditionally, so
# it is out of population without being named; a lib that grew a run.sh would come in.
#
# THE GRAMMAR. A non-comment line in `core/fixtures/<src>/*.sh` naming `../<name>`, where the
# text before it does not itself end in `../` -- so `$HERE/../../scripts` is a walk up and not a
# sibling named `scripts`. The file tests are awk `getline` opens (-1 = absent, 0 = empty), so
# the whole arm is ONE awk over the fixture shell files and forks nothing per pair.
#
# FALSE-POSITIVE SET, MEASURED ON THE TREE THAT SHIPPED THIS: 0 findings. Pairs with a sibling
# that has a run.sh, comment lines excluded: shipped -> shipped 4 (the three above plus
# layer-contract-conformance-b -> layer-contract-conformance, a shard), dist-only -> anything 16,
# out of scope because the user itself does not ship. The narrowing that got it to 0 was the
# run.sh property: without it, the 70-odd shipped fixtures sourcing `../lib/` are pairs too,
# all satisfied, and `lib` would have to be exempted by name.
i116_scan() { # <file>... -> "P<TAB>src<TAB>sib" per satisfied pair, "B<TAB>src<TAB>sib<TAB>file:line" per breach
  awk '
    function exists(p,   x, r) { r = (getline x < p); close(p); return r >= 0 }
    FNR == 1 {
      n = split(FILENAME, seg, "/"); src = seg[n - 1]
      base = substr(FILENAME, 1, length(FILENAME) - length(seg[n]) - length(src) - 2)
      shipsrc = !exists(base "/" src "/.dist-only")
    }
    /^[[:space:]]*#/ { next }
    shipsrc {
      l = $0
      while (match(l, /\.\.\/[A-Za-z0-9_-]+/)) {
        pre = substr(l, 1, RSTART - 1); sib = substr(l, RSTART + 3, RLENGTH - 3)
        l = substr(l, RSTART + RLENGTH)
        if (pre ~ /\.\.\/$/ || sib == src || (src SUBSEP sib) in seen) continue
        if (!exists(base "/" sib "/run.sh")) continue
        seen[src, sib] = 1
        if (exists(base "/" sib "/.dist-only")) print "B\t" src "\t" sib "\t" FILENAME ":" FNR
        else print "P\t" src "\t" sib
      }
    }
  ' "$@" 2>/dev/null
}
    i116_out="$(cd "$REPO_ROOT" 2>/dev/null && i116_scan core/fixtures/*/*.sh)"
    # IN-CORPUS CONTROL: the motivating pair must be seen as a pair, shipped or not. A grammar
    # that stopped matching on the real tree would otherwise report zero breaches forever.
    if ! printf '%s\n' "$i116_out" | awk -F'\t' '$2 == "emit-report-refusal" && $3 == "reconcile-emit-report" { f = 1 } END { exit !f }'; then
      err "I116 IN-CORPUS CONTROL FAILED: emit-report-refusal's use of ../reconcile-emit-report/ was not seen as a sibling pair (it is the case this arm exists for, and emit-report-refusal ships). The grammar no longer reaches the real tree, so zero breaches here prove nothing."
    else
      i116_bad="$(printf '%s\n' "$i116_out" | awk -F'\t' '$1 == "B" { printf " %s uses %s (%s);", $2, $3, $4 }')"
      [ -z "$i116_bad" ] || err "I116: a SHIPPING fixture uses a sibling fixture that does not ship:${i116_bad} A consumer receives the user without the sibling, so it errors or skips there while this repo stays green. Remove the sibling's .dist-only, or give the user a .dist-only of its own."
    fi

# --- I117: the `--cite` verdict set is ONE set across its emitter and every reader that compares it ---
# vocabulary: steering-budget --cite verdicts
# vocabulary-invariant: I117
# vocabulary-owner: core/scripts/validate-steering-budget.sh
# vocabulary-extract: cite-verdicts
# vocabulary-readers: core/scripts/validate-adversarial-convergence.sh
#
# WHAT IT BINDS. `validate-steering-budget.sh --cite` answers on stdout with one token from a
# closed set, and the set is DECLARED NOWHERE: it is whatever the `console.log` calls inside
# the `if (CITE) {` block print -- a ternary with two literal arms, a template literal whose
# leading word is the verdict, and two plain literals. Four readers call it; three read the
# exit status only, and validate-adversarial-convergence.sh EXACT-COMPARES one member to decide
# whether a corpus held nothing. Before this arm the set had no row in docs/vocabulary-index.md
# and nothing joined that compare to the emitter, so renaming the member it keys on would have
# turned an acquittal into a deny with every gate green.
#
# THE SET IS DERIVED FROM THE EMITTER, NEVER HAND-LISTED HERE. The grammar is
# `CITE_VERDICTS_AWK` in scripts/render-vocabulary-index.sh, LIFTED out of that file by its own
# quoting and run, the way I112 lifts `SCHEMA_PY`. The set this arm compares readers against
# and the set the index renders are therefore one program, not two copies that agree today.
#
# THREE FINDINGS, EACH WITH ITS OWN SUBJECT:
#   1. an emitter in the block that yields no member -- `console.log(verdict)` from a variable.
#      The grammar cannot spell it, so the set would be short by a member while looking whole.
#   2. a member the READER grammar below cannot spell. The reader scan only sees tokens shaped
#      `MATCH` or `NOMATCH-...`; a member outside that shape is one whose compares this arm is
#      blind to, and the owner states `NOMATCH` stays the prefix so a `case NOMATCH*` reader is
#      unmoved. A new verdict breaking that shape is refused here rather than invisible.
#   3. a QUOTED `MATCH`/`NOMATCH-...` literal anywhere in a core `.sh` that is not a member --
#      a reader comparing stdout against a verdict the emitter no longer prints.
#
# THE READER SCAN'S FALSE-POSITIVE SET WAS MEASURED BEFORE IT SHIPPED: over every core `.sh` the
# quoted-literal grammar matched 15 sites, every one a member -- the emitter's own four
# literals, the convergence validator's compare, and fixture assertions in
# check-24-adversarial-convergence and askuserquestion-citation. Empty with no exclusion list.
# QUOTED is the narrowing: the same tokens appear unquoted in prose and comments by the dozen.
#
# THE RECORDED LIMIT: AN UNQUOTED COMPARE IS INVISIBLE. A `case "$out" in NOMATCH-FOO)` arm
# carries no quote, and widening to bare words would report every comment that mentions a
# verdict. No reader has that shape today; finding 2 keeps every member inside the shape a
# quoted compare of it would have.
#
# ONE AWK OVER THE OWNER AND ONE GREP OVER core/, NEVER A LOOP OVER FILES. Membership is
# `in_lines` against a string already in memory. CLAUDE.md records what a nested arm did to
# this validator's wall clock once.
i117_owner="$REPO_ROOT/core/scripts/validate-steering-budget.sh"
i117_renderer="$REPO_ROOT/scripts/render-vocabulary-index.sh"
i117_tab="$(printf '\t')"
# `<root> <subdir>` -> `<path>:<line>:<quoted token>` for every quoted verdict-shaped literal.
# Status 0 covers grep's 0 and 1 (nothing matched); a failed cd or a grep error returns above 1.
i117_readers() {
  ( cd "$1" 2>/dev/null || exit 2
    /usr/bin/grep -rnoE --include='*.sh' "[\"'](NO)?MATCH(-[A-Z]+)*[\"']" "$2" 2>/dev/null
    i117_rs=$?
    [ "$i117_rs" -le 1 ] || exit "$i117_rs" )
}
# `<emitter awk output> <reader scan> <owner rel path>` -> sets i117_j_set, i117_j_un,
# i117_j_off, i117_j_stray. Pure shell over strings already in memory: no fork per member or
# per site. THE OWNER IS NOT A READER and its sites are skipped: its in-block literals are the
# members, and a quoted verdict-shaped literal outside the block -- a log line, a diagnostic --
# compares nothing. Measured: without the skip, a `console.log` of a non-member appended after
# the block was reported as a reader comparing a dead verdict, which names the wrong remedy.
i117_judge() {
  i117_j_set=""; i117_j_un=""; i117_j_off=""; i117_j_stray=""
  while IFS="$i117_tab" read -r i117_k i117_v i117_w; do
    case "$i117_k" in
      M) in_lines "$i117_v" "$i117_j_set" && continue
         if [ -z "$i117_j_set" ]; then i117_j_set="$i117_v"; else i117_j_set="$i117_j_set
$i117_v"; fi
         case "$i117_v" in
           MATCH|NOMATCH|NOMATCH-*) case "$i117_v" in *[!A-Z-]*|*-|*--*) i117_j_off="$i117_j_off $i117_v" ;; esac ;;
           *) i117_j_off="$i117_j_off $i117_v" ;;
         esac ;;
      U) i117_j_un="$i117_j_un line $i117_v;" ;;
    esac
  done <<EOF
$1
EOF
  while IFS= read -r i117_site; do
    [ -n "$i117_site" ] || continue
    case "$i117_site" in "$3":*) continue ;; esac
    i117_tok="${i117_site##*:}"; i117_tok="${i117_tok#?}"; i117_tok="${i117_tok%?}"
    in_lines "$i117_tok" "$i117_j_set" || i117_j_stray="$i117_j_stray ${i117_site%:*} compares $i117_tok;"
  done <<EOF
$2
EOF
}

if [ ! -f "$i117_owner" ]; then
  err "I117: $i117_owner is missing. Its \`if (CITE) {\` block is the only declaration of the --cite verdict set, so there is nothing to compare readers against and a clean result here would mean nothing."
elif [ ! -f "$i117_renderer" ]; then
  err "I117: $i117_renderer is missing. Its CITE_VERDICTS_AWK is this arm's emitter grammar, lifted rather than copied, so without it the set cannot be derived."
else
  # Each real-file read below refuses a failed read: an empty answer from it is not a finding.
  i117_awk="$(awk "/^CITE_VERDICTS_AWK='\$/ { on = 1; next } on && /^'\$/ { exit } on { print }" "$i117_renderer")" || {
    echo "tool-fail: I117 could not read CITE_VERDICTS_AWK out of $i117_renderer (exit $?)" >&2; exit 2; }
  if [ -z "$i117_awk" ]; then
    err "I117 could not lift CITE_VERDICTS_AWK out of scripts/render-vocabulary-index.sh. Its opening line or its lone closing quote moved, and an empty grammar derives an empty set that every reader then fails against -- or, worse, an empty scan that passes."
  else
    # SELF-PROBE, ALL THREE FINDINGS AND THE QUIET DIRECTION, ON A mktemp TREE BEFORE THE
    # CORPUS. Tokens are ASSEMBLED, never typed: this file is not in the corpus the reader scan
    # walks, but a typed non-member here is one copy-paste from being in one that is.
    i117_probe="$(mktemp -d 2>/dev/null)"
    if [ -z "$i117_probe" ] || [ ! -d "$i117_probe" ]; then
      err "I117 could not create its probe directory, so none of its three findings was proven this run. A scan whose probe did not fire reports a clean corpus it never read; this fails instead."
    else
      i117_q='"'; i117_nm="NO"; i117_nm="${i117_nm}MATCH"
      i117_ma="${i117_nm}-PROBEA"; i117_mb="${i117_nm}-PROBEB"; i117_gone="${i117_nm}-PROBEGONE"
      i117_low="probe-lower"
      mkdir -p "$i117_probe/core/a" "$i117_probe/core/b"
      { printf '%s\n' "console.log(${i117_q}${i117_nm}-PROBEOUTSIDE${i117_q});" 'if (CITE) {'
        printf '%s\n' "  console.log(n ? ${i117_q}${i117_ma}${i117_q} : ${i117_q}${i117_nm}${i117_q});"
        printf '%s\n' "  console.log(${i117_q}${i117_mb}${i117_q});" '  console.log(verdict);'
        printf '%s\n' "  console.log(${i117_q}${i117_low}${i117_q});" '}'
      } > "$i117_probe/owner.js"
      # READERS: a member compare (quiet), a non-member compare (loud), the same non-member
      # UNQUOTED in a comment (quiet -- the narrowing), and a quoted non-member in a file that
      # is not `.sh` (quiet -- the corpus is shell).
      printf '%s\n' "[ \"\$o\" = ${i117_q}${i117_ma}${i117_q} ] && x" > "$i117_probe/core/a/ok.sh"
      printf '%s\n' "[ \"\$o\" = ${i117_q}${i117_gone}${i117_q} ] && x" "# ${i117_gone} in a comment" > "$i117_probe/core/b/bad.sh"
      printf '%s\n' "${i117_q}${i117_gone}${i117_q}" > "$i117_probe/core/b/notes.md"
      # The OWNER's own quoted non-member outside the block: quiet, because the owner is skipped.
      printf '%s\n' "console.log(${i117_q}${i117_gone}${i117_q});" > "$i117_probe/core/a/own.sh"
      i117_pe="$(awk "$i117_awk" "$i117_probe/owner.js")"
      i117_pr="$(i117_readers "$i117_probe" core)"
      rm -rf "$i117_probe" 2>/dev/null || true
      i117_judge "$i117_pe" "$i117_pr" core/a/own.sh
      i117_pf=""
      { in_lines "$i117_ma" "$i117_j_set" && in_lines "$i117_nm" "$i117_j_set" && in_lines "$i117_mb" "$i117_j_set"; } || \
        i117_pf="${i117_pf} the emitter grammar did not read a ternary's two arms and a plain literal back (got '$i117_j_set'), so it cannot spell its own subject."
      in_lines "${i117_nm}-PROBEOUTSIDE" "$i117_j_set" && \
        i117_pf="${i117_pf} the emitter grammar read a console.log OUTSIDE the \`if (CITE) {\` block. The owner prints a finding count and a report there, and neither is a verdict."
      [ "$i117_j_un" = " line 5;" ] || \
        i117_pf="${i117_pf} finding 1 reported '$i117_j_un' where the seed's only unspellable emitter is line 5."
      [ "$i117_j_off" = " $i117_low" ] || \
        i117_pf="${i117_pf} finding 2 reported '$i117_j_off' where exactly one seeded member is outside the verdict shape."
      case "$i117_j_stray" in
        *"core/b/bad.sh:1 compares $i117_gone;") : ;;
        *) i117_pf="${i117_pf} finding 3 reported '$i117_j_stray' where exactly one quoted non-member compare was seeded, at core/b/bad.sh:1." ;;
      esac
      case "$i117_j_stray" in
        *ok.sh*|*notes.md*|*bad.sh:2*|*own.sh*) i117_pf="${i117_pf} finding 3 reported a near-miss -- a member compare, a non-shell file, the same token unquoted in a comment, or the owner itself -- so its false-positive set is not empty." ;;
      esac
      if [ -n "$i117_pf" ]; then
        err "I117 SELF-PROBE FAILED:${i117_pf}"
      else
        i117_e="$(awk "$i117_awk" "$i117_owner")" || {
          echo "tool-fail: I117 could not read the --cite verdicts out of $i117_owner (exit $?)" >&2; exit 2; }
        i117_r="$(i117_readers "$REPO_ROOT" core)" || {
          echo "tool-fail: I117 could not read the shell files under $REPO_ROOT/core (exit $?)" >&2; exit 2; }
        i117_judge "$i117_e" "$i117_r" core/scripts/validate-steering-budget.sh
        i117_n=0
        while IFS= read -r i117_l; do [ -n "$i117_l" ] && i117_n=$((i117_n + 1)); done <<EOF
$i117_j_set
EOF
        # IN-CORPUS CONTROL: the compare this arm exists for must be SEEN, member or not. A scan
        # that stopped reaching the tree would report zero strays forever.
        case "
$i117_r
" in
          *"
core/scripts/validate-adversarial-convergence.sh:"*) i117_ctl=1 ;;
          *) i117_ctl=0 ;;
        esac
        if [ "$i117_n" -lt 2 ]; then
          err "I117 derived $i117_n --cite verdict(s) from the \`if (CITE) {\` block of core/scripts/validate-steering-budget.sh. The block's opening line moved or its emitters changed shape; a set of one or none compares equal to almost anything, so this reports rather than passing."
        elif [ "$i117_ctl" -ne 1 ]; then
          err "I117 IN-CORPUS CONTROL FAILED: the reader scan did not see validate-adversarial-convergence.sh's quoted compare of a --cite verdict, which is the reader this arm exists for. The scan no longer reaches the tree, so zero strays below prove nothing."
        else
          [ -z "$i117_j_un" ] || err "I117: a console.log in the \`if (CITE) {\` block of core/scripts/validate-steering-budget.sh prints no literal verdict:$i117_j_un The set is derived from the literals those calls print, so a verdict built from a variable is a member nothing can see -- not docs/vocabulary-index.md, and not this arm's reader scan. Print a literal, or a template literal whose leading word is the verdict."
          [ -z "$i117_j_off" ] || err "I117: --cite verdict(s) outside the MATCH / NOMATCH-<WORD> shape:$i117_j_off. The reader scan can only see compares of verdicts in that shape, and the owner keeps \`NOMATCH\` as the prefix so a \`case NOMATCH*\` reader is unmoved. Rename the verdict into the shape."
          [ -z "$i117_j_stray" ] || err "I117: a core script compares --cite stdout against a verdict core/scripts/validate-steering-budget.sh does not print:$i117_j_stray That compare can never be true, so whatever branch it guards is dead -- which is how an acquittal becomes a deny with every gate green. Compare against a member of the set in docs/vocabulary-index.md, or restore the emitter."
        fi
      fi
    fi
  fi
fi

# --- I118: a mapped fixture's read-set rows carry every core/hooks/ path its run.sh or seed.sh names on a code line ---
#
# WHAT IT BINDS. `.ai-dlc-fixture-readsets.tsv` decides which fixtures a push runs, and the
# pre-push runner TRUSTS a mapped fixture's rows: it runs that fixture only when a changed path
# is among them. A row set missing a hook the fixture drives skips the fixture on exactly the
# push that edits that hook (BL-127). The motivating instance was `pause-hook-origin`, which
# resolves `core/hooks/ai-dlc-continue.sh` and once did not list it; the map is trace-derived and
# a `--list` re-derivation refreshes only the fixtures it names, so a row set goes stale whenever
# a fixture starts reading a hook between full re-traces.
#
# THE GRAMMAR. A NON-COMMENT line of a MAPPED fixture`s `run.sh` or `seed.sh` naming a
# distribution-rooted hook path -- `core/hooks/<name>.sh`, or `../../hooks/<name>.sh` from the
# fixture directory -- where `<name>.sh` really exists under core/hooks/. The pair is satisfied
# when the fixture has the row `core/hooks/<name>.sh`. `seed.sh` is in the corpus because a
# fixture can resolve the hook there and name it in `run.sh` only inside messages, which is the
# shape `postcompact-rulebook-recovery` had. One awk over the map and every fixture file; the
# existence test is an awk `getline` open, memoised per hook, so nothing forks per pair.
#
# FALSE-POSITIVE SET, MEASURED ON THE TREE THAT SHIPPED THIS: 0 findings, 46 satisfied pairs. The
# narrowings that got it there, each measured on the same tree:
#   - A BASENAME grammar (any line naming `ai-dlc-*.sh`) reads 27 omissions. 22 are comment-only
#     mentions, which the comment rule drops by derivation, not by a list. The other 5 name a
#     hook on a code line without opening the core copy: a consumer `.claude/hooks/` path in
#     core-write-guard and upstream-routing, a bare `hooks/<name>` argument in
#     layer-readopt-gate, a grep for the name in settings-merge-unparseable-template, and prose
#     in gate-repair-record. The PATH grammar drops all five because none of them spells a
#     distribution-rooted path. Gating the basename grammar on "the file names a distribution
#     hook directory somewhere" brought three of the five back, so it was not taken.
#   - Eleven path-shaped names are hooks a fixture SEEDS into its own tree (`ai-dlc-delta.sh`,
#     `guard.sh`, ...) and that do not exist under core/hooks/. The existence test drops them; a
#     row for a file the distribution does not carry would never match a changed path.
#
# THE RECORDED LIMIT: A HOOK REACHED THROUGH A VARIABLE-HELD DIRECTORY IS INVISIBLE. 15 satisfied
# pairs on this tree are spelled `"$hd/ai-dlc-continue.sh"`, `resolve ai-dlc-x.sh` or a `pick`
# list over `$HERE/../../hooks/$n`, and the path grammar cannot see them. Widening to bare
# basenames would bring the five non-openers above back. An omission in that shape stays a
# silent skip until the fixture is re-traced. A DIRECT path split by quotes is invisible too
# (`"$D/core/hooks/"ai-dlc-x.sh`, `"$D/core"/hooks/ai-dlc-x.sh`): the grammar reads one
# unbroken `core/hooks/<h>.sh` token. No mapped fixture spells a row-absent hook that way today.
#
# A SEEDED COPY OF THE DISTRIBUTION HAS NO MAP, AND THAT IS NOT A FINDING. Every fixture driving
# this validator copies `core scripts .githooks templates` into a mktemp root with no `.git`, and
# the map lives at the repository root. So a missing map with no `.git` beside it stands the
# corpus scan down; a missing or empty map in a tree that IS a repository fails. The self-probe
# runs in both cases.
#
# ONE GLOB, FILTERED IN awk, NEVER A SHELL LOOP BUILDING A FILE LIST. `core/fixtures/*/*.sh`
# expands only to files that exist, and the awk program skips every one whose basename is not
# run.sh or seed.sh, so the list is built without a per-fixture `[ -f ]` and append. The first
# draft's loop read 329 forks under a profiler that scored each `+=` append as a command, which
# it no longer does; that reading is not a measurement of what such a loop costs.
i118_scan() { # <root> -> "P<TAB>fx<TAB>hook" per satisfied pair, "B<TAB>fx<TAB>hook<TAB>file:line" per omission
  awk -F'\t' -v root="$1" '
    function exists(p,   x, r) { r = (getline x < p); close(p); return r >= 0 }
    FNR == NR { if ($0 !~ /^#/ && NF >= 2) { mapped[$1] = 1; row[$1, $2] = 1 }; next }
    FNR == 1 {
      n = split(FILENAME, seg, "/"); fx = seg[n - 1]
      use = (seg[n] == "run.sh" || seg[n] == "seed.sh")
      rel = FILENAME; if (index(rel, root "/") == 1) rel = substr(rel, length(root) + 2)
    }
    !use { next }
    /^[[:space:]]*#/ { next }
    (fx in mapped) {
      l = $0
      while (match(l, /(core|\.\.\/\.\.)\/hooks\/[A-Za-z0-9_.-]+\.sh/)) {
        h = substr(l, RSTART, RLENGTH); l = substr(l, RSTART + RLENGTH)
        sub(/^.*\//, "", h)
        if ((fx SUBSEP h) in seen) continue
        if (!(h in real)) real[h] = exists(root "/core/hooks/" h)
        if (!real[h]) continue
        seen[fx, h] = 1
        if ((fx SUBSEP "core/hooks/" h) in row) print "P\t" fx "\t" h
        else print "B\t" fx "\t" h "\t" rel ":" FNR
      }
    }
  ' "$1/.ai-dlc-fixture-readsets.tsv" "$1"/core/fixtures/*/*.sh 2>/dev/null
}
# `<scan output>` -> i118_b, i118_pp: breaches and satisfied pairs as `fx>hook ` strings, in
# scan order, plus the breach detail for the message. Pure shell over a string in memory.
i118_split() {
  i118_b=""; i118_pp=""; i118_detail=""
  while IFS="$(printf '\t')" read -r i118_k i118_x i118_h i118_w; do
    case "$i118_k" in
      B) i118_b="${i118_b}${i118_x}>${i118_h} "; i118_detail="${i118_detail} ${i118_x} omits core/hooks/${i118_h} (named at ${i118_w});" ;;
      P) i118_pp="${i118_pp}${i118_x}>${i118_h} " ;;
    esac
  done <<EOF
$1
EOF
}
    i118_map="$REPO_ROOT/.ai-dlc-fixture-readsets.tsv"
    if [ ! -f "$i118_map" ] && [ ! -e "$REPO_ROOT/.git" ]; then
      : # a seeded copy of the distribution: no map by construction, see the header
    elif [ ! -s "$i118_map" ]; then
      err "I118: $i118_map is missing or empty in a tree that is a repository. The pre-push runner reads it to decide which fixtures a push runs, so nothing here can say whether a mapped fixture's rows carry the hooks it drives."
    else
      # NO "ZERO PAIRS" GUARD HERE, DELIBERATELY. A fixture world whose map maps one synthetic
      # fixture with only a commented mention scans to zero pairs CORRECTLY, and a guard on that
      # failed it. The control below is what proves the scan reaches the real tree.
      i118_split "$(i118_scan "$REPO_ROOT")"
      # IN-CORPUS CONTROL, CONDITIONAL ON THE MAP: when pause-hook-origin is mapped, its use of
      # core/hooks/ai-dlc-continue.sh must be SEEN as a pair, satisfied or not. A grammar that
      # stopped reaching the real tree would otherwise report zero omissions forever. A map
      # that does not map that fixture (a fixture world) has nothing to say about it.
      i118_ctl=1
      if awk -F'\t' '$1 == "pause-hook-origin" { f = 1; exit } END { exit !f }' "$i118_map"; then
        case " $i118_b $i118_pp " in
          *" pause-hook-origin>ai-dlc-continue.sh "*) : ;;
          *) i118_ctl=0 ;;
        esac
      fi
      if [ "$i118_ctl" -ne 1 ]; then
        err "I118 IN-CORPUS CONTROL FAILED: pause-hook-origin is mapped and resolves core/hooks/ai-dlc-continue.sh, but the scan did not see that pair. The grammar no longer reaches the real tree, so zero omissions here prove nothing."
      elif [ -n "$i118_b" ]; then
        err "I118: a mapped fixture's read-set rows omit a core/hooks/ path its own run.sh or seed.sh names on a code line:${i118_detail} The pre-push runner runs a MAPPED fixture only when a changed path is in its rows, so a push touching only that hook skips the fixture that drives it. Re-trace the fixture (bash core/scripts/derive-fixture-readsets.sh --list <fixture> --tracer sandbox) and commit the map; never hand-edit a row, because the next derivation reverts it."
      fi
    fi

# --- I119: no shipped prompt prescribes a whole fan-out "in ONE message" ---------
# The harness runs at most CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS subagents at once and REJECTS
# every spawn past that ("Do not retry") instead of queueing it. A rule telling the lead to
# dispatch a whole part set in one message is therefore an instruction to launch a partial
# round: the reference consumer's sharded party round went out as one message of 72 `Agent`
# calls, 24 launched, 48 were rejected, and the join it was given counted files. Rule 28
# "Split dispatch" now owns the wave rule; every fan-out site CITES it. This arm stops the
# whole-set imperative coming back at a site that never read Rule 28.
#
# NO FILE IS EXEMPT, RULE 28 INCLUDED. The wave paragraph is phrased without the refused
# words ("its spawns go out together as parallel `Agent` calls"), so the owner needs no
# carve-out and the arm acquits nothing by location. An exemption for the owner would be a
# path an offender could be pasted into unseen.
#
# THE GRAMMAR: "in one message" / "in a single message", case-folded, whitespace collapsed,
# markdown emphasis (`*`, `_`, backtick) stripped, the word "in" not preceded by a letter, and
# "message" not followed by one. A match may STRADDLE a line break -- measured, one of the nine
# pre-fix sites (`implementation.md`, "A wave dispatched in one / message") was wrapped, and a
# per-line `grep -rn` over the same tree reported eight. Each line is therefore also tested
# joined to its predecessor, and a straddling match is reported at the line that completes it,
# only when the predecessor alone did not match (so one occurrence is never reported twice).
#
# FALSE-POSITIVE SET MEASURED AT 0 over core/skills/**, core/team-roles, core/rules, core/hooks and the CLAUDE.md template after
# the sites were repointed; the same scan read 9 before (rule-24, rule-28, rule-29,
# implementation, _dispatch-protocol x2, _gate-procedures x3). THE NARROWING: "message" alone
# is everywhere in this corpus (a hook's operator message, "one message each", the SAME
# message a route is sent in), so the grammar requires the preposition AND the cardinal.
# `bug-investigation.md` "in the SAME message" and SKILL.md "IN THE SAME response" are not
# fan-outs and do not match. OUT OF SCOPE, deliberately: "within one message" (the letter
# before "in" refuses it, and no shipped prompt carries it) and any imperative that dispatches
# a whole set without naming the message ("all at once") -- a model reading either is still
# bound by Rule 28's wave paragraph, which is the carrier; this arm guards the one spelling
# that shipped.
#
# THE IN-CORPUS CONTROL is a token known present in the scanned corpus -- Rule 28's own
# "Split dispatch" heading -- counted by the same pass, so a corpus the scan never opened
# cannot read as a clean one, and the scanned-file count is held to a floor.
#
# THE CORPUS ALSO TAKES THE TWO OTHER THINGS A LEAD IS HANDED AS INSTRUCTION: the consumer's
# `templates/CLAUDE.md.template`, and `core/hooks/*.sh`, whose echo/heredoc text is injected
# into the session. A hook is scanned WHOLE, comments and code included -- separating its
# prompt text from its code would need a shell parser, and the measured false-positive set over
# all 24 hooks and the template is 0 with the whole file scanned. Each class carries its own
# listed-count floor (the template exactly 1, the hooks at least 10), because the in-corpus
# control below counts a token only rule-28.md carries and so cannot see a class go missing.
i119_files=(); i119_k=0; i119_nhook=0; i119_ntmpl=0
for i119_f in "$REPO_ROOT"/core/skills/*/*.md "$REPO_ROOT"/core/skills/*/*/*.md \
              "$REPO_ROOT"/core/skills/*/*/*/*.md "$REPO_ROOT"/core/team-roles/*.md \
              "$REPO_ROOT"/core/team-roles/appendix/*.md \
              "$REPO_ROOT"/core/rules/*.md "$REPO_ROOT"/core/hooks/*.sh \
              "$REPO_ROOT"/templates/CLAUDE.md.template; do
  # No size test here (BL-917): a `-s` that gates the read leaves an empty file with no read
  # row in the pre-suite step key, so the key does not move when that file later fills and a
  # push skips the step on a stale pass. Every globbed file goes to awk, empty ones included.
  # awk never reaches FNR == 1 on an empty file, so awk's BEGIN pre-pass counts the empties
  # (E) and flags an unopenable operand (U); the scanned-count check below requires
  # N == listed - E, which an empty file satisfies and an unreadable one still fails.
  # An unmatched glob stays a literal holding `*`; a string match drops it, with no stat of the file.
  case "$i119_f" in *'*'*) continue ;; esac
  i119_files[$i119_k]="$i119_f"; i119_k=$((i119_k + 1))
  case "$i119_f" in
    */core/hooks/*.sh) i119_nhook=$((i119_nhook + 1)) ;;
    */templates/CLAUDE.md.template) i119_ntmpl=$((i119_ntmpl + 1)) ;;
  esac
done
if [ "${#i119_files[@]}" -lt 20 ]; then
  err "I119 found ${#i119_files[@]} prompt file(s) under core/skills, core/team-roles, core/rules, core/hooks and templates; at least 20 are expected. The glob no longer reaches the shipped prompts, so a clean result here would describe an empty corpus."
elif [ "$i119_ntmpl" -ne 1 ] || [ "$i119_nhook" -lt 10 ]; then
  err "I119 listed ${i119_ntmpl} templates/CLAUDE.md.template (exactly 1 expected) and ${i119_nhook} core/hooks/*.sh (at least 10 expected). A class the glob no longer reaches is a class whose silence here means nothing."
else
  i119_out="$(awk '
    function norm(s) { s = tolower(s); gsub(/[*_`]/, "", s); gsub(/[[:blank:]]+/, " ", s); return s }
    function hit(s) { return s ~ /(^|[^a-z])in (one|a single) message([^a-z]|$)/ }
    BEGIN {
      for (i = 1; i < ARGC; i++) {
        r = (getline l < ARGV[i]); close(ARGV[i])
        if (r == 0) nempty++
        else if (r < 0) printf "U %s\n", ARGV[i]
      }
      printf "E %d\n", nempty + 0
    }
    FNR == 1 { prev = ""; nfiles++ }
    {
      line = norm($0)
      if (hit(line) || (prev != "" && !hit(prev) && hit(prev " " line))) {
        printf "H %s:%d\n", FILENAME, FNR
      }
      if (index($0, "**Split dispatch:")) ctl++
      prev = line
    }
    END {
      printf "C %d\nN %d\n", ctl + 0, nfiles + 0
    }' "${i119_files[@]}" 2>&1)"
  i119_c=""; i119_n=""; i119_hits=""; i119_e=0; i119_u=""
  while IFS= read -r i119_l; do
    case "$i119_l" in
      "C "*) i119_c="${i119_l#C }" ;;
      "N "*) i119_n="${i119_l#N }" ;;
      "E "*) i119_e="${i119_l#E }" ;;
      "U "*) i119_u="${i119_u}
  unopenable: ${i119_l#U }" ;;
      "H "*) i119_hits="${i119_hits}
  ${i119_l#H }" ;;
      *) i119_hits="${i119_hits}
  awk: ${i119_l}" ;;
    esac
  done <<<"$i119_out"
  if [ "${i119_n:-0}" != "$((${#i119_files[@]} - i119_e))" ] || [ -n "$i119_u" ]; then
    err "I119 scanned ${i119_n:-0} file(s) of the $((${#i119_files[@]} - i119_e)) listed non-empty (${#i119_files[@]} listed, ${i119_e} empty). A listed prompt the scan never opened reads exactly like a clean one.${i119_u}${i119_hits}"
  elif [ "${i119_c:-0}" -lt 1 ] 2>/dev/null || [ -z "$i119_c" ]; then
    err "I119 IN-CORPUS CONTROL FAILED: the scan did not see Rule 28's '**Split dispatch:' clause in core/skills/ai-dlc/rule-bodies/rule-28.md. Either the clause was renamed (move this control and every citation with it) or the scan no longer reaches the real tree, so zero findings here prove nothing."
  elif [ -n "$i119_hits" ]; then
    err "I119 a shipped prompt tells the lead to dispatch a whole set 'in one message':${i119_hits}
The harness rejects every spawn past CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS rather than queueing it, so a fan-out sent whole launches only part of its round. Cite Rule 28 \"Split dispatch\" (its waves paragraph) at that site instead of restating it."
  fi
fi

# --- I121: every role contract carries the verify-shape paragraph exactly once, byte-identical, and no other file carries it ---
# WHAT IT BINDS. Every file matching core/team-roles/*.md -- the glob scripts/install.sh copies
# whole into a consumer's .claude/team-roles/, and therefore every contract a teammate executes
# -- carries one paragraph opening **Verify with one read-only command per Bash call.** and
# closing at the line ending "until a human approves it.". It tells the teammate to confirm a
# claim with a `derived` fence replayed by one validator call, or with ONE read-only command in
# its own Bash call, and never with compound shell. A compound call matches no command-prefix
# allow rule, so in an unattended sprint it stops on an approval prompt nobody is there to
# answer. The paragraph is the whole fix on the prose side; this arm is what keeps it present.
#
# THE POPULATION IS THE GLOB, NEVER A LIST. A hand list of today's role files goes stale the
# release a role is added, and the new role is exactly the one shipped without the paragraph.
# install.sh copies by the same glob, so the arm and the delivery cannot disagree about which
# files are role contracts. A glob that matches nothing is refused, not read as eighteen passes.
#
# THREE HALVES, EACH WITH A SUBJECT THE OTHER TWO CANNOT SEE.
#   A  every population file carries the paragraph EXACTLY ONCE, as its own paragraph: the
#      opener is a whole line with a blank line above it, the opener sentence appears on no
#      other line, the closing line is reached, and the paragraph ends there. All copies are
#      then compared byte-for-byte, opener to closer, against the MODAL copy, so one drifted
#      file is named alone rather than seventeen good ones being named against it.
#   B  no copy of the opener sentence exists outside the population, across the roots I108
#      scans (core/, scripts/, templates/, patterns/, .claude/rules/, the root CLAUDE.md), with
#      core/fixtures/ excluded and THIS FILE exempted -- see the false-positive set below.
#   C  the validator path the paragraph names, scripts/ai-dlc/<x>, is one path, and <x> is
#      core/scripts/validate-artifact-derivations.sh on disk -- the reader I108 binds. install.sh
#      copies core/scripts/<x> to scripts/ai-dlc/<x>, so a path that does not resolve here
#      resolves nowhere in a consumer, and the teammate is told to run a file that is not there.
#
# THE OPENER IS A WHOLE LINE, NOT A SUBSTRING, AND THAT IS THE KEY. A substring key accepts the
# sentence glued onto the end of some other paragraph, where markdown renders it as the tail of
# a sentence about something else and a reader skims straight past it. Half A therefore counts
# opener-sentence lines and whole-opener lines separately and requires them EQUAL: a sentence
# present only inside another line is reported, not acquitted. The battery builds the
# substring-keyed arm and the probe kills it.
#
# THE COMPARISON IS THE WHOLE BLOCK, NOT THE OPENER. An arm comparing only the first line is
# blind to every edit in the body -- the fence pointer deleted, one prohibition dropped -- and
# those are the edits that change what a teammate does. The probe seeds a one-word body drift.
#
# EIGHTEEN BYTE-IDENTICAL COPIES OF WRONG TEXT PASS, BY DESIGN, as they do under I108. This arm
# binds presence and agreement. It cannot judge whether the paragraph's advice is right, and
# half C is the only half that checks a claim the text makes against the tree.
#
# WHY A BINDING AND NOT A RENDER, and COPIES RATHER THAN A SHARED SOURCE: I108's header states
# both and they hold here unchanged -- markdown has no include, and install.sh copies the role
# files whole into a consumer where nothing could resolve a shared source.
#
# NOT A VOCABULARY, so no vocabulary marker. The subject is one paragraph's BYTES and one path's
# resolution, not an enumerated membership a second reader could restate.
#
# THE MEASURED FALSE-POSITIVE SET FOR HALF B, AND HOW IT REACHED THAT SIZE. Over the six roots
# with nothing excluded, `grep -rlF` on the opener sentence returns the population, THIS file,
# and core/fixtures/derived-fence-binding/run.sh. The fixture carries the sentence because its
# sixth-copy and near-miss worlds are written from a literal copy held in its own run.sh, so
# core/fixtures/ is excluded on I108's reason, and the battery asserts the exclusion is scoped:
# a ninth copy under core/skills/ is REPORTED and a copy under core/fixtures/ is not, in the
# same run. That leaves exactly one non-population hit -- this file, which spells the sentence
# in i121_sn and in this header -- and it is exempted by exact path AFTER a control requires the
# scan to have FOUND it. The exemption without the control would hide a scan that stopped
# reading scripts/ behind the same silence as a clean tree. docs/ is not scanned, on I108's
# reason: the backlog entry that commissioned this arm quotes the opener in its receipt.
i121_sn='**Verify with one read-only command per Bash call.**'
i121_op='**Verify with one read-only command per Bash call.** A check that reads the tree to confirm a'
i121_cl='no command-prefix allow rule and can stop an unattended sprint until a human approves it.'

# The population: every *.md directly under the directory given, by glob. Prints nothing when
# the glob matches nothing; the caller refuses an empty population.
i121_pop() { for i121_pf in "$1"/*.md; do [ -f "$i121_pf" ] && printf '%s\n' "$i121_pf"; done; }

# ONE awk pass over every file given. Per file it prints "<STATUS> <path>", then "N <files
# scanned>", then the modal block with each line prefixed "| ". STATUS is one of
#   OK        one paragraph, matching the modal copy byte-for-byte
#   DRIFT     one paragraph, differing from the modal copy
#   MISSING   the opener sentence appears nowhere in the file
#   INLINE    the opener sentence appears on a line that is not a whole opener line with a
#             blank line above it -- glued into another paragraph or sentence
#   MULTI     more than one whole opener line
#   UNCLOSED  the opener is found and the closing line never is; reported as vacuous, never as
#             drift, because an extractor that ran to end of file would otherwise compare a
#             tail and send the reader to the wrong repair
#   TRAILING  the closing line is followed by more text in the same paragraph
# An EMPTY file produces no FNR == 1 and so no row at all; the caller compares the scanned
# count against the list it passed, which is how an unopened or empty file is reported.
i121_scan() {
  awk -v sn="$i121_sn" -v op="$i121_op" -v cl="$i121_cl" '
    function fin(  s) {
      if (nsub == 0) s = "MISSING"
      else if (nsub != nex) s = "INLINE"
      else if (nex > 1) s = "MULTI"
      else if (!closed) s = "UNCLOSED"
      else if (trail) s = "TRAILING"
      else { s = "OK"; cnt[buf]++ }
      st[f] = s; blk[f] = buf
    }
    FNR == 1 { if (nf) fin(); f = FILENAME; order[++nf] = f
               prev = ""; on = 0; nsub = 0; nex = 0; buf = ""; closed = 0; trail = 0; jc = 0 }
    {
      if (jc) { if ($0 != "") trail = 1; jc = 0 }
      if (index($0, sn)) nsub++
      if ($0 == op && prev == "") { nex++; if (nex == 1) on = 1 }
      if (on) { buf = buf $0 "\n"; if ($0 == cl) { on = 0; closed = 1; jc = 1 } }
      prev = $0
    }
    END {
      if (nf) fin()
      best = -1; modal = ""
      for (b in cnt) if (cnt[b] > best) { best = cnt[b]; modal = b }
      for (i = 1; i <= nf; i++) {
        s = st[order[i]]
        if (s == "OK" && blk[order[i]] != modal) s = "DRIFT"
        printf "%s %s\n", s, order[i]
      }
      printf "N %d\n", nf
      n = split(modal, ml, "\n")
      for (i = 1; i < n; i++) printf "| %s\n", ml[i]
    }' "$@" 2>/dev/null
}

# The sixth-site scan, as a function taking its roots so the probe drives the shipping path.
i121_sites() { grep -rlF -- "$i121_sn" "$@" 2>/dev/null; }

# Half C: every distinct scripts/ai-dlc/<x> token in the block given, one per line.
i121_ptrs() {
  grep -oE 'scripts/ai-dlc/[A-Za-z0-9_.-]+' <<<"$1" 2>/dev/null | sed 's/\.$//' | LC_ALL=C sort -u
}

# Reads i121_scan output into i121_st_<STATUS> lists, i121_nscan and i121_block.
i121_parse() {
  i121_st_OK=''; i121_st_DRIFT=''; i121_st_MISSING=''; i121_st_INLINE=''; i121_st_MULTI=''
  i121_st_UNCLOSED=''; i121_st_TRAILING=''; i121_nscan=0; i121_block=''
  while IFS= read -r i121_l; do
    case "$i121_l" in
      "OK "*)       i121_st_OK="$i121_st_OK ${i121_l#OK }" ;;
      "DRIFT "*)    i121_st_DRIFT="$i121_st_DRIFT ${i121_l#DRIFT }" ;;
      "MISSING "*)  i121_st_MISSING="$i121_st_MISSING ${i121_l#MISSING }" ;;
      "INLINE "*)   i121_st_INLINE="$i121_st_INLINE ${i121_l#INLINE }" ;;
      "MULTI "*)    i121_st_MULTI="$i121_st_MULTI ${i121_l#MULTI }" ;;
      "UNCLOSED "*) i121_st_UNCLOSED="$i121_st_UNCLOSED ${i121_l#UNCLOSED }" ;;
      "TRAILING "*) i121_st_TRAILING="$i121_st_TRAILING ${i121_l#TRAILING }" ;;
      "N "*)        i121_nscan="${i121_l#N }" ;;
      "| "*)        i121_block="$i121_block${i121_l#| }
" ;;
    esac
  done <<EOF
$1
EOF
}

  i121_roles="$REPO_ROOT/core/team-roles"
  i121_set="$(i121_pop "$i121_roles")"
  i121_n="$(printf '%s\n' "$i121_set" | grep -c .)" || i121_n=0
  if [ "$i121_n" -eq 0 ]; then
    err "I121 found no file matching core/team-roles/*.md. That glob is what install.sh copies into a consumer as the role contracts, so an empty population means the arm is looking in the wrong place, not that there are no roles. Nothing below was checked."
  else
    # HALF A.
    # shellcheck disable=SC2086 # the population is newline-separated paths with no blanks
    i121_parse "$(IFS='
'; i121_scan $i121_set)"
    if [ "$i121_nscan" != "$i121_n" ]; then
      err "I121 scanned $i121_nscan of the $i121_n role files the glob listed. A file that was listed and never read -- empty, or unreadable -- produces no row at all and would read as conforming. Every role file must carry the verify-shape paragraph, so an empty one is a finding too."
    fi
    i121_rel() { i121_rl=''; for i121_x in $1; do i121_rl="$i121_rl ${i121_x#"$REPO_ROOT"/}"; done; printf '%s' "$i121_rl"; }
    [ -z "$i121_st_MISSING" ] || err "I121: role file(s) do not carry the verify-shape paragraph:$(i121_rel "$i121_st_MISSING"). Every file in core/team-roles/ is a contract a teammate executes in an unattended sprint, and a teammate never told to keep each check to one read-only call writes compound shell that matches no allow rule and stops the sprint on an approval prompt. Copy the paragraph opening '$i121_sn' byte-for-byte from any other role file, as its own paragraph."
    [ -z "$i121_st_INLINE" ] || err "I121: the verify-shape opener sentence appears inside another line or paragraph in:$(i121_rel "$i121_st_INLINE"). The opener must be a whole line with a blank line above it. Glued onto another sentence, or with no blank line above, markdown renders it as the tail of a paragraph about something else, and a reader skims past it. Put a blank line before it and start the line with the opener."
    [ -z "$i121_st_MULTI" ] || err "I121: role file(s) carry the verify-shape paragraph more than once:$(i121_rel "$i121_st_MULTI"). Half A compares the first copy only, so a second one is unbound and free to drift. Keep one."
    [ -z "$i121_st_UNCLOSED" ] || err "I121 cannot find the end of the verify-shape paragraph in:$(i121_rel "$i121_st_UNCLOSED"). It is delimited by its opener line and by the line ending 'until a human approves it.', and the second was not reached, so nothing was compared for this file. If the paragraph was reworded in every file, reword i121_op and i121_cl here in the same change."
    [ -z "$i121_st_TRAILING" ] || err "I121: the verify-shape paragraph continues past its closing line in:$(i121_rel "$i121_st_TRAILING"). Text appended to the same paragraph is outside the compared block, so it would differ between copies unreported. Put a blank line after 'until a human approves it.'."
    [ -z "$i121_st_DRIFT" ] || err "I121: the verify-shape paragraph has forked. It differs from the copy the other role files agree on, byte-for-byte from opener to closing line, in:$(i121_rel "$i121_st_DRIFT"). Every role file is handed whole to a teammate, and two wordings of the same rule are two rules. Make the paragraph byte-identical in every file under core/team-roles/."

    # HALF C: the validator path the modal paragraph names resolves to the derivations reader.
    if [ -n "$i121_block" ]; then
      i121_p="$(i121_ptrs "$i121_block")"
      i121_pn="$(printf '%s\n' "$i121_p" | grep -c .)" || i121_pn=0
      if [ "$i121_pn" -ne 1 ]; then
        err "I121: the verify-shape paragraph names $i121_pn distinct scripts/ai-dlc/ path(s) where exactly one is expected:$(printf ' %s' $i121_p). It tells the teammate which validator replays a derived fence, and it must name one."
      elif [ "${i121_p#scripts/ai-dlc/}" != "validate-artifact-derivations.sh" ] || [ ! -f "$REPO_ROOT/core/scripts/${i121_p#scripts/ai-dlc/}" ]; then
        err "I121: the verify-shape paragraph tells the teammate to run $i121_p, which must be core/scripts/validate-artifact-derivations.sh as install.sh copies it into a consumer. It names a different file, or that file is not on disk, so a teammate following the paragraph runs a validator that is not there and its claims go unchecked."
      fi
    fi

    # HALF B: no copy outside the population. The control is THIS file: the scan must find it
    # before it is exempted, or a scan that stopped reading scripts/ would read as clean.
    i121_hits="$(i121_sites \
        "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" \
        "$REPO_ROOT/patterns" "$REPO_ROOT/.claude/rules" "$REPO_ROOT/CLAUDE.md" | LC_ALL=C sort)"
    i121_self="scripts/validate-enforcement-map.sh"
    if ! in_lines "$REPO_ROOT/$i121_self" "$i121_hits"; then
      err "I121's site scan did not find $i121_self, which carries the opener sentence in i121_sn and in this arm's header. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed, so its report of no extra copy would be a zero taken over a corpus it never opened."
    else
      i121_extra=''
      while IFS= read -r i121_hit; do
        [ -n "$i121_hit" ] || continue
        i121_r="${i121_hit#"$REPO_ROOT"/}"
        case "$i121_r" in
          core/fixtures/*) continue ;;
          scripts/validate-enforcement-map.sh) continue ;;
        esac
        in_lines "$i121_hit" "$i121_set" || i121_extra="$i121_extra $i121_r"
      done <<EOF
$i121_hits
EOF
      [ -z "$i121_extra" ] || err "I121: file(s) outside core/team-roles/*.md carry the verify-shape opener sentence:$i121_extra. Half A binds only the role files, so a copy anywhere else drifts unbound and teaches its own version of the rule to whichever agent reads it. Point that file at the role contract instead of copying the paragraph."
    fi
  fi

# --- I122: every role contract carries the advisor paragraph exactly once, byte-identical, and no other file carries it ---
# WHAT IT BINDS. Every file matching core/team-roles/*.md carries one paragraph opening
# **Consult the `advisor` tool when it is available.** and closing at the line ending "If the
# tool is absent or returns an error, continue without it.". It tells a teammate to call the
# advisor tool, when the harness gives it one, before its first edit or write and again before
# its deliverable or verdict, and to continue without it when the tool is absent or errors.
# The role contract is the carrier because the rendered agent definition already tells every
# teammate to read it FIRST; a line rendered into the definition instead would make every
# consumer that keeps .claude/agents/ report DRIFTED on every role at its self-update gate,
# whose bare probe cannot clear that state. So the prose lives here and this arm keeps it.
#
# BUILT AS I121 IS, AND FOR I121's REASONS, which its header states and which are not restated:
# the population is the glob install.sh copies, never a list, and an empty glob is refused; the
# opener is keyed as a WHOLE LINE with a blank line above it, never as a substring; the whole
# block is compared byte-for-byte against the MODAL copy, never the opener alone; eighteen
# identical copies of wrong text pass by design; a binding rather than a render, and copies
# rather than a shared source, because markdown has no include.
#
# TWO HALVES, NOT THREE. I121's half C resolves the validator path its paragraph names. This
# paragraph names no scripts/ai-dlc/ path, so there is no claim against the tree to resolve.
#   A  every population file carries the paragraph EXACTLY ONCE, as its own paragraph, and
#      every copy matches the modal copy byte-for-byte, opener to closer.
#   B  no copy of the opener sentence exists outside the population, over I121's six roots,
#      with core/fixtures/ excluded and THIS FILE exempted after a control finds it.
#
# I121 AND I122 MUST NOT SATISFY EACH OTHER. The two paragraphs sit side by side in every role
# file, so a scan keyed on the wrong opener or closer would read the neighbour and report a
# clean tree. derived-fence-binding drops each paragraph in turn and requires the OTHER arm to
# stay green while this one names the file.
#
# NOT A VOCABULARY, so no vocabulary marker. The subject is one paragraph's BYTES.
#
# THE MEASURED FALSE-POSITIVE SET FOR HALF B, AND HOW IT REACHED THAT SIZE. Over the six roots
# with nothing excluded, `grep -rlF` on the opener sentence returns the eighteen role files,
# THIS file, and core/fixtures/derived-fence-binding/run.sh, which holds the sentence to plant
# its sixth-copy worlds. core/fixtures/ is excluded on I108's reason and the battery asserts
# the exclusion is scoped (a copy under core/skills/ REPORTED, one under core/fixtures/ not).
# THIS file spells the sentence in i122_sn and in this header and is exempted by exact path
# after a control requires the scan to have FOUND it. Rule 32 in SKILL.md, rule-29.md and the
# recover hook name the advisor tool in plain prose and never in the bold opener, so they are
# not hits; docs/ is not scanned, on I108's reason -- the backlog entry quotes the opener.
i122_sn='**Consult the `advisor` tool when it is available.**'
i122_op='**Consult the `advisor` tool when it is available.** If an `advisor` tool is available to you,'
i122_cl='switching silently. If the tool is absent or returns an error, continue without it.'

# The population: every *.md directly under the directory given, by glob.
i122_pop() { for i122_pf in "$1"/*.md; do [ -f "$i122_pf" ] && printf '%s\n' "$i122_pf"; done; }

# ONE awk pass over every file given; the same row grammar as i121_scan (OK, DRIFT, MISSING,
# INLINE, MULTI, UNCLOSED, TRAILING; then "N <files scanned>"; then the modal block, "| "-led).
i122_scan() {
  awk -v sn="$i122_sn" -v op="$i122_op" -v cl="$i122_cl" '
    function fin(  s) {
      if (nsub == 0) s = "MISSING"
      else if (nsub != nex) s = "INLINE"
      else if (nex > 1) s = "MULTI"
      else if (!closed) s = "UNCLOSED"
      else if (trail) s = "TRAILING"
      else { s = "OK"; cnt[buf]++ }
      st[f] = s; blk[f] = buf
    }
    FNR == 1 { if (nf) fin(); f = FILENAME; order[++nf] = f
               prev = ""; on = 0; nsub = 0; nex = 0; buf = ""; closed = 0; trail = 0; jc = 0 }
    {
      if (jc) { if ($0 != "") trail = 1; jc = 0 }
      if (index($0, sn)) nsub++
      if ($0 == op && prev == "") { nex++; if (nex == 1) on = 1 }   # i122 opener key
      if (on) { buf = buf $0 "\n"; if ($0 == cl) { on = 0; closed = 1; jc = 1 } }   # i122 block
      prev = $0
    }
    END {
      if (nf) fin()
      best = -1; modal = ""
      for (b in cnt) if (cnt[b] > best) { best = cnt[b]; modal = b }
      for (i = 1; i <= nf; i++) {
        s = st[order[i]]
        if (s == "OK" && blk[order[i]] != modal) s = "DRIFT"
        printf "%s %s\n", s, order[i]
      }
      printf "N %d\n", nf
      n = split(modal, ml, "\n")
      for (i = 1; i < n; i++) printf "| %s\n", ml[i]
    }' "$@" 2>/dev/null
}

i122_sites() { grep -rlF -- "$i122_sn" "$@" 2>/dev/null; }

i122_parse() {
  i122_st_OK=''; i122_st_DRIFT=''; i122_st_MISSING=''; i122_st_INLINE=''; i122_st_MULTI=''
  i122_st_UNCLOSED=''; i122_st_TRAILING=''; i122_nscan=0
  while IFS= read -r i122_l; do
    case "$i122_l" in
      "OK "*)       i122_st_OK="$i122_st_OK ${i122_l#OK }" ;;
      "DRIFT "*)    i122_st_DRIFT="$i122_st_DRIFT ${i122_l#DRIFT }" ;;
      "MISSING "*)  i122_st_MISSING="$i122_st_MISSING ${i122_l#MISSING }" ;;
      "INLINE "*)   i122_st_INLINE="$i122_st_INLINE ${i122_l#INLINE }" ;;
      "MULTI "*)    i122_st_MULTI="$i122_st_MULTI ${i122_l#MULTI }" ;;
      "UNCLOSED "*) i122_st_UNCLOSED="$i122_st_UNCLOSED ${i122_l#UNCLOSED }" ;;
      "TRAILING "*) i122_st_TRAILING="$i122_st_TRAILING ${i122_l#TRAILING }" ;;
      "N "*)        i122_nscan="${i122_l#N }" ;;
    esac
  done <<EOF
$1
EOF
}

  i122_roles="$REPO_ROOT/core/team-roles"
  i122_set="$(i122_pop "$i122_roles")"
  i122_n="$(printf '%s\n' "$i122_set" | grep -c .)" || i122_n=0
  if [ "$i122_n" -eq 0 ]; then
    err "I122 found no file matching core/team-roles/*.md. That glob is what install.sh copies into a consumer as the role contracts, so an empty population means the arm is looking in the wrong place, not that there are no roles. Nothing below was checked."
  else
    # HALF A.
    # shellcheck disable=SC2086 # the population is newline-separated paths with no blanks
    i122_parse "$(IFS='
'; i122_scan $i122_set)"
    if [ "$i122_nscan" != "$i122_n" ]; then
      err "I122 scanned $i122_nscan of the $i122_n role files the glob listed. A file that was listed and never read -- empty, or unreadable -- produces no row at all and would read as conforming. Every role file must carry the advisor paragraph, so an empty one is a finding too."
    fi
    i122_rel() { i122_rl=''; for i122_x in $1; do i122_rl="$i122_rl ${i122_x#"$REPO_ROOT"/}"; done; printf '%s' "$i122_rl"; }
    [ -z "$i122_st_MISSING" ] || err "I122: role file(s) do not carry the advisor paragraph:$(i122_rel "$i122_st_MISSING"). Every file in core/team-roles/ is a contract a teammate executes, and a teammate never told to consult the advisor tool when it has one ships its first edit and its verdict unreviewed. Copy the paragraph opening '$i122_sn' byte-for-byte from any other role file, as its own paragraph."
    [ -z "$i122_st_INLINE" ] || err "I122: the advisor opener sentence appears inside another line or paragraph in:$(i122_rel "$i122_st_INLINE"). The opener must be a whole line with a blank line above it. Glued onto another sentence, or with no blank line above, markdown renders it as the tail of a paragraph about something else, and a reader skims past it. Put a blank line before it and start the line with the opener."
    [ -z "$i122_st_MULTI" ] || err "I122: role file(s) carry the advisor paragraph more than once:$(i122_rel "$i122_st_MULTI"). Half A compares the first copy only, so a second one is unbound and free to drift. Keep one."
    [ -z "$i122_st_UNCLOSED" ] || err "I122 cannot find the end of the advisor paragraph in:$(i122_rel "$i122_st_UNCLOSED"). It is delimited by its opener line and by the line ending 'continue without it.', and the second was not reached, so nothing was compared for this file. If the paragraph was reworded in every file, reword i122_op and i122_cl here in the same change."
    [ -z "$i122_st_TRAILING" ] || err "I122: the advisor paragraph continues past its closing line in:$(i122_rel "$i122_st_TRAILING"). Text appended to the same paragraph is outside the compared block, so it would differ between copies unreported. Put a blank line after 'continue without it.'."
    [ -z "$i122_st_DRIFT" ] || err "I122: the advisor paragraph has forked. It differs from the copy the other role files agree on, byte-for-byte from opener to closing line, in:$(i122_rel "$i122_st_DRIFT"). Every role file is handed whole to a teammate, and two wordings of the same rule are two rules. Make the paragraph byte-identical in every file under core/team-roles/."

    # HALF B: no copy outside the population. The control is THIS file.
    # The same six roots as I121, laid out on different lines so a mutation anchored on either
    # arm's root line edits that arm alone.
    i122_hits="$(i122_sites "$REPO_ROOT/core" "$REPO_ROOT/scripts" \
        "$REPO_ROOT/templates" "$REPO_ROOT/patterns" "$REPO_ROOT/.claude/rules" "$REPO_ROOT/CLAUDE.md" | LC_ALL=C sort)"
    i122_self="scripts/validate-enforcement-map.sh"
    if ! in_lines "$REPO_ROOT/$i122_self" "$i122_hits"; then
      err "I122's site scan did not find $i122_self, which carries the opener sentence in i122_sn and in this arm's header. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed, so its report of no extra copy would be a zero taken over a corpus it never opened."
    else
      i122_extra=''
      while IFS= read -r i122_hit; do
        [ -n "$i122_hit" ] || continue
        i122_r="${i122_hit#"$REPO_ROOT"/}"
        case "$i122_r" in
          core/fixtures/*) continue ;;
          scripts/validate-enforcement-map.sh) continue ;;
        esac
        in_lines "$i122_hit" "$i122_set" || i122_extra="$i122_extra $i122_r"
      done <<EOF
$i122_hits
EOF
      [ -z "$i122_extra" ] || err "I122: file(s) outside core/team-roles/*.md carry the advisor opener sentence:$i122_extra. Half A binds only the role files, so a copy anywhere else drifts unbound and teaches its own version of the rule to whichever agent reads it. Point that file at the role contract instead of copying the paragraph."
    fi
  fi

# --- I123: every role contract carries the chunked-write paragraph once, byte-identical, directly after the advisor paragraph, and no other file carries it ---
# WHAT IT BINDS. Every file matching core/team-roles/*.md carries one paragraph whose first line
# opens **Write your deliverable in chunks and iteratively, never in one write at the end.** It
# tells a teammate to create its result file first and grow it after each finding, that the file
# is a draft until its own deliverable section's completion signal, and to consult the advisor
# tool before the first chunk and the final rewrite. The paragraph CITES the advisor paragraph
# ("the paragraph above"), so its position is part of its meaning: it must sit directly after
# I122's closing line with exactly one blank line between.
#
# BUILT AS I121 AND I122 ARE, AND FOR THEIR REASONS, which I121's header states and which are not
# restated: the population is the glob install.sh copies, the opener is a WHOLE LINE with a blank
# line above it, the whole block is compared against the MODAL copy, and eighteen identical copies
# of wrong text pass by design.
#
# FOUR DIFFERENCES FROM I122, EACH FOR A MEASURED REASON.
#   1  THE BLOCK ENDS AT THE FIRST BLANK LINE, not at a closing sentence. Its last line is one
#      short word, which is a weak key, and removing the advisor sentence would take a closing
#      key with it and score UNCLOSED rather than DRIFT. A blank-line end makes every body edit,
#      including an appended sentence, a DRIFT, so there is no TRAILING or UNCLOSED state.
#   2  POSITION. The line two above the opener must be I122's closing line, spelled here rather
#      than read from i122_cl because `--arms I123` runs this unit alone. A copy anywhere else
#      in the file is MISPLACED, a state distinct from MISSING.
#   3  FENCED. An opener inside a ``` or ~~~ fence is a quotation, not an instruction, and is
#      reported as such. Measured before this was keyed: every role file has an even count of
#      fence-marker lines, and the opener sits outside a fence in all eighteen, so the fence
#      tracker cannot mis-score a real copy on the shipped tree.
#   4  THE EMPTY POPULATION IS REFUSED BY A FUNCTION THE PROBE ALSO CALLS, so the refusal is
#      proven able to fire rather than asserted in prose.
#   5  THE OPENER KEY IS A LINE THAT BEGINS WITH THE BOLD SENTENCE, not a whole fixed first line.
#      The words after the sentence on that line belong to the body, which half A already
#      compares; keying on them too would score a rewrapped body MISSING instead of DRIFT.
#
# TWO HALVES, NOT THREE. I121's half C resolves the validator path its paragraph names. This
# paragraph names no script path, so there is no claim against the tree to resolve.
#   A  every population file carries the paragraph EXACTLY ONCE, unfenced, as its own paragraph,
#      directly after the advisor paragraph, and every copy matches the modal copy byte-for-byte.
#   B  no copy of the opener sentence exists outside the population, over I121's six roots, with
#      core/fixtures/ excluded and THIS FILE exempted after a control finds it.
#
# I121, I122 AND I123 MUST NOT SATISFY EACH OTHER. derived-fence-binding drops each paragraph
# from every role file in turn. Dropping I121's or I123's leaves the other two arms green.
# Dropping I122's CANNOT leave this arm green, by construction: the position this arm requires
# is defined by I122's closing line, which that drop deletes. That cell instead requires this arm
# to report MISPLACED and NOT MISSING -- which proves the arm found its paragraph by its own
# opener rather than by reading the advisor paragraph's text.
#
# NOT A VOCABULARY, so no vocabulary marker. The subject is one paragraph's BYTES.
#
# THE MEASURED FALSE-POSITIVE SET FOR HALF B, AND HOW IT REACHED THAT SIZE. Over the six roots
# with nothing excluded, `grep -rlF` on the opener sentence returned the eighteen role files and
# nothing else before this arm was written; this file and core/fixtures/derived-fence-binding/
# run.sh now spell it too. core/fixtures/ is excluded on I108's reason and the probe asserts the
# exclusion is scoped (a copy under core/skills/ REPORTED, one under core/fixtures/ not); this
# file is exempted by exact path after a control requires the scan to have FOUND it. docs/ is
# not scanned, on I108's reason -- the backlog entry quotes the opener.
i123_sn='**Write your deliverable in chunks and iteratively, never in one write at the end.**'
i123_op='**Write your deliverable in chunks and iteratively, never in one write at the end.** The'
i123_pc='switching silently. If the tool is absent or returns an error, continue without it.'

i123_pop() { for i123_pf in "$1"/*.md; do [ -f "$i123_pf" ] && printf '%s\n' "$i123_pf"; done; }
# The population, refusing an empty one. The corpus and the probe both call this.
i123_population() { i123_ps="$(i123_pop "$1")"; [ -n "$i123_ps" ] || return 1; printf '%s\n' "$i123_ps"; }
i123_count() { i123_c=0; while IFS= read -r i123_cl; do [ -n "$i123_cl" ] && i123_c=$((i123_c + 1)); done <<EOF
$1
EOF
  printf '%s' "$i123_c"; }

# ONE awk pass over every file given. Rows: OK, DRIFT, MISSING, FENCED, INLINE, MULTI, MISPLACED;
# then "N <files scanned>"; then the modal block, "| "-led.
i123_scan() {
  awk -v sn="$i123_sn" -v pc="$i123_pc" '
    function fin(  s) {
      if (nsub == 0) s = "MISSING"
      else if (nfen) s = "FENCED"
      else if (nsub != nex) s = "INLINE"
      else if (nex > 1) s = "MULTI"
      else if (!placed) s = "MISPLACED"
      else { s = "OK"; cnt[buf]++ }
      st[f] = s; blk[f] = buf
    }
    FNR == 1 { if (nf) fin(); f = FILENAME; order[++nf] = f
               p1 = ""; p2 = ""; on = 0; fen = 0; nsub = 0; nex = 0; nfen = 0; buf = ""; placed = 0 }
    {
      if ($0 ~ /^ ? ? ?(```|~~~)/) fen = !fen
      if (on && $0 == "") on = 0
      if (index($0, sn)) { nsub++; if (fen) nfen++ }
      if (!fen && index($0, sn) == 1 && p1 == "") { nex++; if (nex == 1) { on = 1; placed = (p2 == pc) } }   # i123 opener key
      if (on) buf = buf $0 "\n"   # i123 block
      p2 = p1; p1 = $0
    }
    END {
      if (nf) fin()
      best = -1; modal = ""
      for (b in cnt) if (cnt[b] > best) { best = cnt[b]; modal = b }
      for (i = 1; i <= nf; i++) {
        s = st[order[i]]
        if (s == "OK" && blk[order[i]] != modal) s = "DRIFT"
        printf "%s %s\n", s, order[i]
      }
      printf "N %d\n", nf
      n = split(modal, ml, "\n")
      for (i = 1; i < n; i++) printf "| %s\n", ml[i]
    }' "$@" 2>/dev/null
}

i123_sites() { grep -rlF -- "$i123_sn" "$@" 2>/dev/null; }

# i123_outside <root> <hits> <population> -- the hits outside the population, root-relative,
# with core/fixtures/ and this file excluded.
i123_outside() {
  i123_ox=''
  while IFS= read -r i123_h; do
    [ -n "$i123_h" ] || continue
    i123_r="${i123_h#"$1"/}"
    case "$i123_r" in
      core/fixtures/*) continue ;;
      scripts/validate-enforcement-map.sh) continue ;;
    esac
    in_lines "$i123_h" "$3" || i123_ox="$i123_ox $i123_r"
  done <<EOF
$2
EOF
  printf '%s' "$i123_ox"
}

i123_parse() {
  i123_st_OK=''; i123_st_DRIFT=''; i123_st_MISSING=''; i123_st_FENCED=''; i123_st_INLINE=''
  i123_st_MULTI=''; i123_st_MISPLACED=''; i123_nscan=0
  while IFS= read -r i123_l; do
    case "$i123_l" in
      "OK "*)        i123_st_OK="$i123_st_OK ${i123_l#OK }" ;;
      "DRIFT "*)     i123_st_DRIFT="$i123_st_DRIFT ${i123_l#DRIFT }" ;;
      "MISSING "*)   i123_st_MISSING="$i123_st_MISSING ${i123_l#MISSING }" ;;
      "FENCED "*)    i123_st_FENCED="$i123_st_FENCED ${i123_l#FENCED }" ;;
      "INLINE "*)    i123_st_INLINE="$i123_st_INLINE ${i123_l#INLINE }" ;;
      "MULTI "*)     i123_st_MULTI="$i123_st_MULTI ${i123_l#MULTI }" ;;
      "MISPLACED "*) i123_st_MISPLACED="$i123_st_MISPLACED ${i123_l#MISPLACED }" ;;
      "N "*)         i123_nscan="${i123_l#N }" ;;
    esac
  done <<EOF
$1
EOF
}

  if ! i123_set="$(i123_population "$REPO_ROOT/core/team-roles")"; then
    err "I123 found no file matching core/team-roles/*.md. That glob is what install.sh copies into a consumer as the role contracts, so an empty population means the arm is looking in the wrong place, not that there are no roles. Nothing below was checked."
  else
    i123_n="$(i123_count "$i123_set")"
    # HALF A.
    # shellcheck disable=SC2086 # the population is newline-separated paths with no blanks
    i123_parse "$(IFS='
'; i123_scan $i123_set)"
    [ "$i123_nscan" = "$i123_n" ] || err "I123 scanned $i123_nscan of the $i123_n role files the glob listed. A file that was listed and never read produces no row at all and would read as conforming."
    i123_rel() { i123_rl=''; for i123_x in $1; do i123_rl="$i123_rl ${i123_x#"$REPO_ROOT"/}"; done; printf '%s' "$i123_rl"; }
    [ -z "$i123_st_MISSING" ] || err "I123: role file(s) do not carry the chunked-write paragraph:$(i123_rel "$i123_st_MISSING"). A teammate never told to write its deliverable in chunks writes it once at the end, and a join that polls the file reads nothing until then. Copy the paragraph opening '$i123_sn' byte-for-byte from any other role file, directly after the advisor paragraph."
    [ -z "$i123_st_FENCED" ] || err "I123: the chunked-write opener sits inside a code fence in:$(i123_rel "$i123_st_FENCED"). A fenced copy renders as a quotation, not an instruction. Put the paragraph outside every fence."
    [ -z "$i123_st_INLINE" ] || err "I123: the chunked-write opener sentence appears inside another line or paragraph in:$(i123_rel "$i123_st_INLINE"). The opener must be a whole line with a blank line above it, or markdown renders it as the tail of a paragraph about something else."
    [ -z "$i123_st_MULTI" ] || err "I123: role file(s) carry the chunked-write paragraph more than once:$(i123_rel "$i123_st_MULTI"). Half A compares the first copy only, so a second one is unbound and free to drift. Keep one."
    [ -z "$i123_st_MISPLACED" ] || err "I123: the chunked-write paragraph is not directly after the advisor paragraph's closing line, with exactly one blank line between, in:$(i123_rel "$i123_st_MISPLACED"). The paragraph refers to 'the paragraph above' for the advisor calls, so anywhere else it points at the wrong text. Move it to follow the line ending 'continue without it.'."
    [ -z "$i123_st_DRIFT" ] || err "I123: the chunked-write paragraph has forked. It differs from the copy the other role files agree on, byte-for-byte from opener to the next blank line, in:$(i123_rel "$i123_st_DRIFT"). Two wordings of the same rule are two rules. Make the paragraph byte-identical in every file under core/team-roles/."

    # HALF B: no copy outside the population. The control is THIS file.
    i123_hits="$(i123_sites "$REPO_ROOT/core" "$REPO_ROOT/scripts" "$REPO_ROOT/templates" \
        "$REPO_ROOT/patterns" "$REPO_ROOT/.claude/rules" "$REPO_ROOT/CLAUDE.md")"
    if ! in_lines "$REPO_ROOT/scripts/validate-enforcement-map.sh" "$i123_hits"; then
      err "I123's site scan did not find scripts/validate-enforcement-map.sh, which carries the opener sentence in i123_sn. That is the control failing, not a finding about the tree: the scan is not reading the roots it was handed."
    else
      i123_extra="$(i123_outside "$REPO_ROOT" "$i123_hits" "$i123_set")"
      [ -z "$i123_extra" ] || err "I123: file(s) outside core/team-roles/*.md carry the chunked-write opener sentence:$i123_extra. Half A binds only the role files, so a copy anywhere else drifts unbound. Point that file at the role contract instead of copying the paragraph."
    fi
  fi

# --- I124: the party-seat section is byte-identical across exactly architect, dev, pm and tea, and no other file carries it ---
# WHAT IT BINDS. Four role contracts carry a section headed
# "## As a party seat — write early, close with one marker", from that heading line through the
# line before the next level-two heading: the seat writes its findings header first, appends per
# finding, and closes with one seat-complete line the lead's join keys on. The four copies are
# the standing copy of an instruction the lead's brief also carries, so a fork among them is two
# protocols for one join.
#
# THE CARRIER SET IS A LIST HERE, AND THAT IS CORRECT, unlike I121's W7 where a hand-listed
# population is a killed wrong arm. I121's population is EVERY role, so a list goes stale the
# release a role is added. This section's population is the four roles the lead seats in a party
# round, a design choice and not a property of the directory, so no glob can derive it. The list
# is bound in BOTH directions instead: every listed file carries the section exactly once, and
# every file carrying the heading at any level is listed.
#
# TWO HALVES.
#   A  each listed file exists, carries the exact heading line exactly once, and its section
#      matches the modal section byte-for-byte, trailing blank lines included. With four copies a
#      two-against-two split has no majority; the arm then names two of them as forked, which
#      still fires.
#   B  no file under the six roots outside the list carries a heading, at any level, opening
#      "As a party seat"; core/fixtures/ excluded on I108's reason.
#
# HALF B CARRIES ITS OWN CONTROL ON THE REAL CORPUS. An absence scan that reads nothing reports
# no EXTRA, which is the same output as a clean tree. So every listed file that half A read
# carrying the exact heading must also be among half B's hits; one that is not is reported as
# CONTROL. On a conforming tree that is all four, so a half-B scan that lost its core/ root, its
# regex or its grep names every carrier. NARROWING: the control set is the files half A scored
# OK, DRIFT or MULTI, never MISSING -- a listed file without the heading is half A's finding and
# is not a hit half B could have produced, so including it would double-report every MISSING as
# CONTROL.
#
# NOT A VOCABULARY, so no vocabulary marker. The subject is one section's BYTES.
#
# THE MEASURED FALSE-POSITIVE SET FOR HALF B. The heading regex over the six roots with nothing
# excluded returns exactly the four listed files, against a control (the same regex with an
# impossible tail) returning 0. No other file mentions the phrase even in prose. This file needs
# no exemption: the regex is anchored at line start on a markdown heading, and no line here opens
# that way, which the corpus run proves by naming no extra.
i124_hd='## As a party seat — write early, close with one marker'
i124_names='architect dev pm tea'
i124_pop() { for i124_nm in $i124_names; do printf '%s\n' "$1/$i124_nm.md"; done; }
i124_sites() { grep -rlE -- '^#+[[:blank:]]+As a party seat' "$@" 2>/dev/null; }

# ONE awk pass. Rows: OK, DRIFT, MISSING, MULTI; then "N <files scanned>".
i124_scan() {
  awk -v hd="$i124_hd" '
    function fin(  s) {
      if (nh == 0) s = "MISSING"
      else if (nh > 1) s = "MULTI"
      else { s = "OK"; cnt[buf]++ }
      st[f] = s; blk[f] = buf
    }
    FNR == 1 { if (nf) fin(); f = FILENAME; order[++nf] = f; nh = 0; on = 0; buf = "" }
    {
      if (on && $0 ~ /^## /) on = 0
      if ($0 == hd) { nh++; if (nh == 1) on = 1 }
      if (on) buf = buf $0 "\n"
    }
    END {
      if (nf) fin()
      best = -1; modal = ""
      for (b in cnt) if (cnt[b] > best) { best = cnt[b]; modal = b }
      for (i = 1; i <= nf; i++) {
        s = st[order[i]]
        if (s == "OK" && blk[order[i]] != modal) s = "DRIFT"
        printf "%s %s\n", s, order[i]
      }
      printf "N %d\n", nf
    }' "$@" 2>/dev/null
}

# i124_check <root> -- run both halves against <root>, printing one finding per line and nothing
# when the tree conforms. The probe and the corpus both call this.
i124_check() {
  i124_set="$(i124_pop "$1/core/team-roles")"
  i124_exist=''; i124_want=0; i124_carry=''
  while IFS= read -r i124_f; do
    if [ -f "$i124_f" ]; then i124_exist="$i124_exist
$i124_f"; i124_want=$((i124_want + 1))
    else printf 'MISSING %s\n' "${i124_f#"$1"/}"; fi
  done <<EOF
$i124_set
EOF
  if [ "$i124_want" -gt 0 ]; then
    # shellcheck disable=SC2086 # newline-separated paths with no blanks
    i124_rows="$(IFS='
'; i124_scan $i124_exist)"
    while IFS= read -r i124_l; do
      case "$i124_l" in
        "N "*) [ "${i124_l#N }" = "$i124_want" ] || printf 'UNREAD %s\n' "${i124_l#N }" ;;
        "OK "*) i124_carry="$i124_carry
${i124_l#OK }" ;;
        "MISSING "*) printf '%s %s\n' "${i124_l%% *}" "${i124_l#* "$1"/}" ;;
        *) i124_carry="$i124_carry
${i124_l#* }"; printf '%s %s\n' "${i124_l%% *}" "${i124_l#* "$1"/}" ;;
      esac
    done <<EOF
$i124_rows
EOF
  fi
    i124_hits="$(i124_sites "$1/core" "$1/scripts" "$1/templates" "$1/patterns" "$1/.claude/rules" "$1/CLAUDE.md")"
  while IFS= read -r i124_h; do
    [ -n "$i124_h" ] || continue
    case "${i124_h#"$1"/}" in core/fixtures/*) continue ;; esac
    in_lines "$i124_h" "$i124_set" || printf 'EXTRA %s\n' "${i124_h#"$1"/}"
  done <<EOF
$i124_hits
EOF
  # HALF B's CONTROL: every listed file half A read carrying the heading must be a half-B hit.
  while IFS= read -r i124_c; do
    [ -n "$i124_c" ] || continue
    in_lines "$i124_c" "$i124_hits" || printf 'CONTROL %s\n' "${i124_c#"$1"/}"
  done <<EOF
$i124_carry
EOF
}

  i124_out="$(i124_check "$REPO_ROOT")"
  if [ -n "$i124_out" ]; then
    err "I124: the party-seat section is not bound across architect, dev, pm and tea. Findings, one per line (MISSING: a listed file lacks the exact heading line; MULTI: it carries the heading twice; DRIFT: its section differs from the copy the others agree on, heading through the line before the next '## '; EXTRA: a file outside the four carries a heading opening 'As a party seat'; UNREAD: a listed file was not read; CONTROL: a listed file carrying the heading was not among half B's hits, so half B did not read the tree it reports on):
$i124_out
The four copies are the standing copy of one join protocol, so a fork among them is two protocols. Make the section byte-identical in the four files, and keep it out of every other file -- if a fifth role becomes a party seat, add it to i124_names in the same change."
  fi


# --- I125: the shardable-role set is ONE set across Check 22's validator and the dispatch guard ---
# vocabulary: shardable roles
# vocabulary-invariant: I125
# vocabulary-owner: core/scripts/validate-spawn-ledger.sh
# vocabulary-extract: shard-roles
# vocabulary-readers: core/hooks/ai-dlc-dispatch-guard.sh
#
# WHAT IT BINDS. `SHARD_ROLES` in validate-spawn-ledger.sh names the fixed roles Check 22's arm S3
# judges for an invented Rule 28 exception; the party seats are added to it at run time, derived
# from the role files. The dispatch guard's adjudicator-waiver arm refuses a gate-adjudicator over
# an uncovered `invalid-exception` row, and it must refuse over EXACTLY the rows S3 fails -- so it
# carries the same fixed list as `_dg_shardable`, framed by one space each side for its
# `contains(" " + $role + " ")` test. The validator is the OWNER: it is what decides the gate.
#
# WHY A COPY AND NOT A READ. A consumer-layout read is constructible -- ai-dlc-foreground-budget.sh
# reads `$PROJECT_DIR/scripts/ai-dlc/validate-steering-budget.sh` and is not an I33 walk -- but
# that hook's subject is a LIMIT, where a missing file harmlessly means no limit. Here a missing
# or unparseable validator would collapse the set to the party seats alone and the deny arm would
# go quiet on seven roles while printing nothing: I104's fail-open, in the direction that loses a
# refusal. So the guard keeps its literal, and this arm is what makes the duplicate safe.
#
# THE FAILURE IS ASYMMETRIC AND BOTH DIRECTIONS ARE ONE FINDING. A guard copy that LOSES a role
# lets an adjudicator run over a waiver Check 22 will discard; one that GAINS a role refuses a
# dispatch over a row S3 never judges, which is the false positive the arm's scoping was built to
# remove (the reference consumer's S316 `dev-escalated` row). The comparison is of the inner token
# list, byte for byte and in order, so a reorder is reported too: two copies that are meant to be
# one are kept literally one.
#
# ONE GREP PER FILE. Each line is lifted by a pattern anchored on its whole shape and counted;
# exactly one hit per file is required, so a lost anchor reports MISSING and a second assignment
# reports MULTI rather than either reading as agreement. The guard pattern requires the literal
# space after the opening quote: the guard's next line, `_dg_shardable="${_dg_shardable}...`,
# appends the party seats and opens with the same nine characters. Measured on the real tree:
# 2 lines in the guard carry `_dg_shardable="`, 1 matches the pattern; 1 line in the validator
# matches `^SHARD_ROLES=` (SHARD_SET does not).
#
# FALSE-POSITIVE SET: EMPTY, measured on the real tree before this shipped -- both lines carry
# `adversary remediator gate-adjudicator analyst code-reviewer code-reviewer-escalated qa`.
i125_check() { # i125_check <validator> <guard> -> one finding per line, nothing on agreement
  local v g nl='
'
  if [ ! -r "$1" ] || [ ! -r "$2" ]; then printf 'UNREAD %s %s\n' "$1" "$2"; return; fi
  v="$(grep -E '^SHARD_ROLES="[a-z -]*"$' "$1")" || v=''
  g="$(grep -E '^  _dg_shardable=" [a-z -]* "$' "$2")" || g=''
  case "$v" in '') printf 'MISSING SHARD_ROLES in %s\n' "$1"; return ;; *"$nl"*) printf 'MULTI SHARD_ROLES in %s\n' "$1"; return ;; esac
  case "$g" in '') printf 'MISSING _dg_shardable in %s\n' "$2"; return ;; *"$nl"*) printf 'MULTI _dg_shardable in %s\n' "$2"; return ;; esac
  v="${v#SHARD_ROLES=\"}"; v="${v%\"}"
  g="${g#  _dg_shardable=\" }"; g="${g% \"}"
  [ "$v" = "$g" ] || printf 'DRIFT validator=[%s] guard=[%s]\n' "$v" "$g"
}

  i125_out="$(i125_check "$REPO_ROOT/core/scripts/validate-spawn-ledger.sh" "$REPO_ROOT/core/hooks/ai-dlc-dispatch-guard.sh")"
  if [ -n "$i125_out" ]; then
    err "I125: the shardable-role set has forked between Check 22's validator and the dispatch guard:
$i125_out
SHARD_ROLES in core/scripts/validate-spawn-ledger.sh decides which rows arm S3 fails; _dg_shardable in core/hooks/ai-dlc-dispatch-guard.sh decides which of those rows refuse a gate-adjudicator dispatch. A role in one and not the other either lets an adjudicator run over a waiver the gate will discard, or refuses one over a row the gate never judges. Make the guard's inner list byte-identical to SHARD_ROLES (the guard keeps one framing space each side), on the single line each file carries."
  fi

# --- I129: the finding-class set is ONE set across code-reviewer.md, qa.md, the merge's grammar (both gates) and the record-only route ---
# vocabulary: finding classes
# vocabulary-invariant: I129
# vocabulary-owner: core/team-roles/code-reviewer.md
# vocabulary-extract: finding-classes
# vocabulary-readers: core/scripts/merge-review-shards.sh, core/scripts/partition-review-diff.sh, core/team-roles/qa.md
#
# WHAT IT BINDS. code-reviewer.md's review template declares the finding classes ONCE, as the
# column-0 `Class: CODE | TEST | EVIDENCE | BOOKKEEPING` line under each Critical/Important finding
# heading; qa.md's `## Finding Class` section declares the SAME set in the same line shape for gate
# 2. merge-review-shards.sh lifts the set from the gate's own role file (ROLE_MD) with CLASS_SET_AWK
# and refuses a finding whose `Class:` value is outside it; partition-review-diff.sh --route routes
# a re-review or re-validation record-only only when every prior class is in ROUTE_CLASSES. Five
# findings, each with its own subject:
#   1. CLASS_SET_AWK in the merge is not byte-identical to the renderer's (or either is missing or
#      doubled): the set the merge refuses against and the set the index renders would be two
#      grammars that agree today.
#   2. the owner declares fewer than two members (the template line moved or lost its shape): the
#      merge would check nothing, and this arm would compare nothing.
#   3. a ROUTE_CLASSES member the owner does not declare: the route would key on a class no
#      reviewer can write, which reads as a route that never fires.
#   4. qa.md's set (sorted) is not the owner's (sorted), qa.md declaring NONE included: gate 2 would
#      refuse a class gate 1 accepts, or -- with no template -- check nothing at all and route on
#      unchecked spellings. FAIL-CLOSED on purpose: a qa.md with no template is a finding here,
#      though the merge itself fails OPEN on one (a consumer's legacy qa.md must not wedge).
#   5. THE PER-GATE ACTIVATION: the merge does not carry exactly one column-0 unconditional lift
#      `CLASS_SET="$(awk "$CLASS_SET_AWK" "$ROLE_MD"`, or a non-comment line of it names both `GATE`
#      and `CLASS_SET` (a lift or a class_gate guard keyed on the gate, which is how B1 shipped
#      broken: code review only). Either way the set qa.md declares would be read by nothing.
# THE ROUTE IS FAIL-CLOSED ON ITS OWN, so a CODE member in ROUTE_CLASSES is not this arm's subject:
# the route's delta guard and its fixture own the safety property; this arm owns the spelling.
# FALSE-POSITIVE SET: EMPTY on the tree finding 1-3 shipped on -- one CLASS_SET_AWK line in each
# file, byte-identical; four owner members; ROUTE_CLASSES EVIDENCE BOOKKEEPING, both members.
# Graph's three prose `Class: a ...` lines (s315 reviews) are lower case and do not match the owner
# grammar. Finding 5's FP set on the merge after B1: one lift line, and 0 non-comment lines naming
# GATE and CLASS_SET together (the two that did were the defect). Finding 4 fires on every tree
# whose qa.md does not yet carry the template, which is the state it exists to refuse.
# ONE PASS PER CHECK, AND ONE CHECK FOR EVERY SEED. i129_check takes any number of tuples, and ONE
# awk (I129_AWK) reads each renderer, merge and partition once (cached by path, so eight seeds naming
# one merge read it once) and emits every finding, the set normalisation and comparison included --
# no sort or tr pipeline. The owner and qa.md sets are the ONE thing it cannot compute itself: the
# arm EXECUTES the renderer's CLASS_SET_AWK, the program the merge runs, rather than carry a second
# parser of the `Class:` grammar. That costs one `awk "$prog" <file>` per distinct (renderer, file)
# pair, its output framed into the stream on stdin. Corpus: 4 forks; probe: 9 for all eight seeds.
# The c3 shape (one call per seed, sort/tr substitutions) measured I129 at 92 forks against 23 before
# it, TOTAL 3494 over FORK_BUDGET=3465.
I129_AWK='
function out(lb, s) { print (lb == "" ? "" : lb " ") s }
function rd(f,   l) {
  if (f in seen) return
  seen[f] = 1
  while ((getline l < f) > 0) {
    if (l ~ /^CLASS_SET_AWK=\047/) { if (!nR[f]++) R1[f] = l; continue }
    if (l ~ /^ROUTE_CLASSES="[A-Z_ ]*"$/) { if (!nC[f]++) C1[f] = l }
    if (l ~ /^[ \t]*#/) continue
    if (index(l, "CLASS_SET=\"$(awk \"$CLASS_SET_AWK\" \"$ROLE_MD\"") == 1) nL[f]++
    if (index(l, "GATE") && index(l, "CLASS_SET")) nG[f]++
  }
  close(f)
}
function srt(a, n,   i, j, t) {
  for (i = 2; i <= n; i++) { t = a[i]; for (j = i - 1; j >= 1 && (a[j] "") > (t ""); j--) a[j + 1] = a[j]; a[j + 1] = t }
}
function jn(a, n,   i, s) { s = ""; for (i = 1; i <= n; i++) s = s a[i] " "; return s }
function t1(s) { return substr(s, length(s)) == " " ? substr(s, 1, length(s) - 1) : s }
function chk(i,   lb, rn, mg, ow, pt, qa, k, n, j, set, tmp, q, o, no, nt, rc) {
  lb = L[i]; rn = TR[i]; mg = TM[i]; ow = TO[i]; pt = TP[i]; qa = TQ[i]
  rd(rn); rd(mg); rd(pt)
  if (!nR[rn]) { out(lb, "MISSING CLASS_SET_AWK in " rn); return }
  if (nR[rn] > 1) { out(lb, "MULTI CLASS_SET_AWK in " rn); return }
  if (!nR[mg]) { out(lb, "MISSING CLASS_SET_AWK in " mg); return }
  if (nR[mg] > 1) { out(lb, "MULTI CLASS_SET_AWK in " mg); return }
  if ((R1[rn] "") != (R1[mg] "")) { out(lb, "FORK CLASS_SET_AWK differs between " rn " and " mg); return }
  if (!(nL[mg] == 1 && nG[mg] == 0))
    out(lb, "GATE " mg " does not lift CLASS_SET from ROLE_MD for both gates (" (nL[mg] + 0) " unconditional lift line(s), want 1; " (nG[mg] + 0) " non-comment line(s) naming GATE and CLASS_SET, want 0)")
  k = rn SUBSEP ow; n = SN[k]; set = ""
  for (j = 1; j <= n; j++) set = set SL[k, j] " "
  tmp = set
  if (gsub(/ /, " ", tmp) < 2) { out(lb, "OWNER " ow " declares [" t1(set) "]; the template line carries at least two members"); return }
  split("", Q); k = rn SUBSEP qa; n = SN[k]
  for (j = 1; j <= n; j++) Q[j] = SL[k, j]
  srt(Q, n); q = jn(Q, n)
  split("", A); split("", O); no = 0; nt = split(set, A, / /)
  for (j = 1; j <= nt; j++) if (A[j] != "") O[++no] = A[j]
  srt(O, no); o = jn(O, no)
  if ((q "") != (o "")) out(lb, "QA " qa " declares [" t1(q) "], not " ow "\047s [" t1(o) "]; qa.md carries the same column-0 `Class:` template line")
  if (!nC[pt]) { out(lb, "MISSING ROUTE_CLASSES in " pt); return }
  if (nC[pt] > 1) { out(lb, "MULTI ROUTE_CLASSES in " pt); return }
  rc = C1[pt]; sub(/^ROUTE_CLASSES="/, "", rc); sub(/"$/, "", rc)
  split("", A); nt = split(rc, A, / /)
  for (j = 1; j <= nt; j++) if (A[j] != "" && !index(" " set, " " A[j] " ")) out(lb, "ROUTE " pt " routes on " A[j] ", which " ow " does not declare")
}
BEGIN { FS = "\t" }
index($0, "\001U\t") == 1 { nI++; U[nI] = 1; L[nI] = $2; UP[nI] = $3; next }
index($0, "\001T\t") == 1 { nI++; L[nI] = $2; TR[nI] = $3; TM[nI] = $4; TO[nI] = $5; TP[nI] = $6; TQ[nI] = $7; next }
index($0, "\001B\t") == 1 { cur = $2 SUBSEP $3; SN[cur] = 0; inb = 1; next }
$0 == "\001E" { inb = 0; next }
inb { SL[cur, ++SN[cur]] = $0 }
END { for (i = 1; i <= nI; i++) if (U[i]) out(L[i], "UNREAD " UP[i]); else chk(i) }'
i129_check() { # i129_check {<label> <renderer> <merge> <owner> <partition> <qa.md>}... -> "<label> <finding>" per line (bare finding for an empty label), nothing on agreement
  local ok p f r prog ren='' pairs='' nl='
'
  {
    while [ "$#" -ge 6 ]; do
      ok=1
      for p in "$2" "$3" "$4" "$5" "$6"; do [ -r "$p" ] || { printf '\001U\t%s\t%s\n' "$1" "$p"; ok=0; break; }; done
      if [ "$ok" = 1 ]; then
        printf '\001T\t%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" "$5" "$6"
        if [ "$2" != "$ren" ]; then ren="$2"; r="$(grep -E "^CLASS_SET_AWK='" "$2")" || r=''; fi
        case "$r" in ''|*"$nl"*) ;; *)
          prog="${r#CLASS_SET_AWK=\'}"; prog="${prog%\'}"
          for f in "$4" "$6"; do
            case "$nl$pairs" in *"$nl$ren|$f$nl"*) continue ;; esac
            pairs="$pairs$ren|$f$nl"
            printf '\001B\t%s\t%s\n' "$ren" "$f"; awk "$prog" "$f"; printf '\001E\n'
          done ;;
        esac
      fi
      shift 6
    done
  } | LC_ALL=C awk "$I129_AWK"
}
  i129_out="$(i129_check '' "$REPO_ROOT/scripts/render-vocabulary-index.sh" "$REPO_ROOT/core/scripts/merge-review-shards.sh" "$REPO_ROOT/core/team-roles/code-reviewer.md" "$REPO_ROOT/core/scripts/partition-review-diff.sh" "$REPO_ROOT/core/team-roles/qa.md")"
  if [ -n "$i129_out" ]; then
    err "I129: the finding-class set is not one set:
$i129_out
code-reviewer.md's template \`Class:\` line declares it and qa.md's \`## Finding Class\` section carries the same line; merge-review-shards.sh lifts it from the gate's role file for BOTH gates (one unconditional CLASS_SET line, no gate condition on the lift or on class_gate) with a CLASS_SET_AWK line byte-identical to scripts/render-vocabulary-index.sh's; partition-review-diff.sh's ROUTE_CLASSES must name only declared members. Change the owner, then make qa.md's set equal, the two CLASS_SET_AWK lines equal and ROUTE_CLASSES a subset."
  fi

# --- I130: every core/skills/ai-dlc/rule-bodies/rule-N.md is named by exactly one READ AND FOLLOW pointer sentence in SKILL.md ---
# The other direction (a pointer names an existing file) is core/scripts/audit-rule-files.sh's tier-1
# relocation-pointer resolution, run at pre-push with --fail-on=deterministic; not restated here.
# Keyed on the pointer sentence (`READ AND FOLLOW` + backticked rule-bodies path), not a bare filename.
# Control: the pointer count must be non-zero, or the scan saw nothing.
# The sentence grammar is reconcile/lib.sh's rule_body_pointers(), loaded here, never restated: the pull's
# pointer-stub detectors (layer-drift.sh, readopt-override.sh) read the same function. The arm loads it itself,
# never through I40's la_fn/LA_LIB, so it runs when selected alone.
i130_skill="$REPO_ROOT/core/skills/ai-dlc/SKILL.md"
i130_dir="$REPO_ROOT/core/skills/ai-dlc/rule-bodies"
i130_lib="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/lib.sh"
i130_ptrs=""
eval "$(awk '/^rule_body_pointers\(\) \{/,/^\}/' "$i130_lib" 2>/dev/null)"
if ! command -v rule_body_pointers >/dev/null 2>&1; then
  err "I130 cannot load rule_body_pointers() from reconcile/lib.sh; the pointer grammar has no home, so this check would scan nothing."
else
  i130_ptrs="$(rule_body_pointers < "$i130_skill")" || i130_ptrs=""
fi
if [ -z "$i130_ptrs" ]; then
  err "I130 found no 'READ AND FOLLOW \`rule-bodies/rule-N.md\`' pointer sentence in SKILL.md; the scan saw nothing, so a zero here proves nothing."
else
  for i130_f in "$i130_dir"/rule-*.md; do
    [ -f "$i130_f" ] || { err "I130 rule-bodies/ holds no rule-*.md file; the glob matched nothing."; break; }
    i130_b="${i130_f##*/}"
    i130_n="$(printf '%s\n' "$i130_ptrs" | grep -cx "$i130_b")" || i130_n=0
    [ "$i130_n" -eq 1 ] || err "I130 rule-bodies/$i130_b is named by $i130_n READ AND FOLLOW pointer sentence(s) in SKILL.md, not exactly one: an orphan body is unread, a doubled one is two stubs for one rule."
  done
fi

# --- I131: the Rule 8 intensity table in the SKILL.md stub is byte-identical to the one in rule-bodies/rule-8.md ---
# The stub's table is the owner (I80 and the vocabulary index read it there); rule-8.md carries a copy because its
# body moved verbatim. Table found as I80 finds it: the line opening `| Intensity | Trigger` and every
# following line that opens with `|`. In-process read, no fork per row. Control: an empty extraction from either
# file is an error, since two empties compare equal.
# The read continues past the first table: a later line opening `| Intensity | Trigger` or an intensity row in rule-8.md is a
# second table, an error (I19 excludes rule-8.md's `|` rows from its scan, so this is the only check that sees one).
i131_tbl() {
  I131_T=""; I131_ON=0; I131_DONE=0; I131_X=0
  while IFS= read -r i131_l; do
    if [ "$I131_DONE" -eq 1 ]; then
      case "$i131_l" in '| Intensity | Trigger'*|'| `full` |'*|'| `standard` |'*|'| `carry-over-single` |'*|'| `lightweight` |'*) I131_X=1 ;; esac
      continue
    fi
    case "$i131_l" in '| Intensity | Trigger'*) I131_ON=1 ;; esac
    if [ "$I131_ON" -eq 1 ]; then
      case "$i131_l" in '|'*) I131_T="$I131_T$i131_l"$'\n' ;; *) I131_DONE=1 ;; esac
    fi
  done <"$1"
}
i131_tbl "$REPO_ROOT/core/skills/ai-dlc/SKILL.md"; i131_a="$I131_T"
i131_tbl "$REPO_ROOT/core/skills/ai-dlc/rule-bodies/rule-8.md"; i131_b="$I131_T"
i131_x="$I131_X"
if [ -z "$i131_a" ] || [ -z "$i131_b" ]; then
  err "I131 extracted no intensity table from $([ -z "$i131_a" ] && echo SKILL.md)$([ -z "$i131_a" ] && [ -z "$i131_b" ] && echo ' or ')$([ -z "$i131_b" ] && echo rule-bodies/rule-8.md); two empty extractions compare equal, so nothing was checked."
elif [ "$i131_x" -eq 1 ]; then
  err "I131 rule-bodies/rule-8.md carries a second intensity table (a line after the first table opens with \`| Intensity | Trigger\` or an intensity row). The SKILL.md stub table is the owner and rule-8.md holds exactly one copy; delete the extra table."
elif [ "$i131_a" != "$i131_b" ]; then
  err "I131 the Rule 8 intensity table in SKILL.md differs from the copy in rule-bodies/rule-8.md. The SKILL.md stub table is the owner; make rule-8.md's table byte-identical to it."
fi

# --- I132: the ai-dlc-protect.sh matcher in templates/settings.json.template matches every tool name the hook dispatches on ---
# The hook holds its dispatch set as data, the CTX_PREFIXES and CTX_TOOLS lines of core/hooks/ai-dlc-protect.sh. A
# name the matcher misses never reaches the hook, so the hook's arm for it blocks nothing. Every prefix x tool is
# tested against the matcher as an UNANCHORED regex, the harness's own matcher semantics. The matcher is the last
# `"matcher":` line before the protect command line, cleared after every `"command":` line, so a protect block with
# no matcher of its own reads empty and errs. In-process reads, no fork. Controls: an empty data line, a protect
# command count other than one, and an empty matcher each err.
i132_hook="$REPO_ROOT/core/hooks/ai-dlc-protect.sh"; i132_tpl="$REPO_ROOT/templates/settings.json.template"
i132_pre=""; i132_tools=""; i132_m=""; i132_last=""; i132_n=0
if [ -f "$i132_hook" ] && [ -f "$i132_tpl" ]; then
  while IFS= read -r i132_l; do
    case "$i132_l" in
      'CTX_PREFIXES="'*) i132_pre="${i132_l#CTX_PREFIXES=\"}"; i132_pre="${i132_pre%\"}" ;;
      'CTX_TOOLS="'*)    i132_tools="${i132_l#CTX_TOOLS=\"}"; i132_tools="${i132_tools%\"}" ;;
    esac
  done <"$i132_hook"
  while IFS= read -r i132_l; do
    case "$i132_l" in
      *'"matcher": "'*) i132_last="${i132_l#*\"matcher\": \"}"; i132_last="${i132_last%%\"*}" ;;
      *'"command":'*)
        case "$i132_l" in *'/.claude/hooks/ai-dlc-protect.sh"'*) i132_m="$i132_last"; i132_n=$((i132_n + 1)) ;; esac
        i132_last="" ;;
    esac
  done <"$i132_tpl"
fi
if [ -z "$i132_pre" ] || [ -z "$i132_tools" ]; then
  err "I132 read no CTX_PREFIXES or no CTX_TOOLS line from core/hooks/ai-dlc-protect.sh; with no dispatch set there is nothing to bind the matcher to, so nothing was checked."
elif [ "$i132_n" -ne 1 ]; then
  err "I132 templates/settings.json.template carries $i132_n command line(s) naming ai-dlc-protect.sh, not exactly one; the protect matcher cannot be identified."
elif [ -z "$i132_m" ]; then
  err "I132 the templates/settings.json.template block running ai-dlc-protect.sh has no \"matcher\": line of its own; an empty matcher binds nothing."
else
  i132_miss=""
  for i132_p in $i132_pre; do
    for i132_t in $i132_tools; do
      i132_f="$i132_p$i132_t"
      [[ $i132_f =~ $i132_m ]] || i132_miss="$i132_miss $i132_f"
    done
  done
  [ -z "$i132_miss" ] || err "I132 the ai-dlc-protect.sh matcher in templates/settings.json.template does not match:$i132_miss. The hook dispatches on these names (CTX_PREFIXES x CTX_TOOLS in core/hooks/ai-dlc-protect.sh), so a call under one never reaches it. Add each name to that matcher."
fi

# --- I133: the update skill's pull.sh subcommand names agree across SKILL.md's list, pull.sh's usage header and pull.sh's dispatch ---
# Three copies of the subcommand names: the `- `pull.sh <name> ...`` list lines of core/skills/ai-dlc-update/SKILL.md, the
# `#   pull.sh <name>` lines of pull.sh's header between `# Usage:` and `# STDOUT`, and the two-space-indent `label)`
# lines of pull.sh's one `case "$cmd" in` ... `esac` dispatch (label split on `|`, `*` dropped). A name in one set and
# missing from another errs, naming the name and the side. Control: an empty extraction from any side errs, since a
# grammar that reads nothing would compare equal to nothing. In-process while-read loops, no fork per line.
i133_pull="$REPO_ROOT/core/skills/ai-dlc-update/reconcile/pull.sh"
i133_skill="$REPO_ROOT/core/skills/ai-dlc-update/SKILL.md"
i133_d=" "; i133_s=" "; i133_u=" "
if [ -f "$i133_pull" ] && [ -f "$i133_skill" ]; then
  i133_st=0; i133_h=0
  while IFS= read -r i133_l; do
    if [ "$i133_h" -eq 0 ]; then
      case "$i133_l" in '# Usage:'*) i133_h=1 ;; esac
    elif [ "$i133_h" -eq 1 ]; then
      case "$i133_l" in
        '# STDOUT'*) i133_h=2 ;;
        '#   pull.sh '*) i133_r="${i133_l#'#   pull.sh '}"; i133_u="$i133_u${i133_r%%[[:space:]]*} " ;;
      esac
    fi
    if [ "$i133_st" -eq 0 ]; then
      case "$i133_l" in 'case "$cmd" in') i133_st=1 ;; esac
    elif [ "$i133_st" -eq 1 ]; then
      case "$i133_l" in
        'esac') i133_st=2 ;;
        '  '[!\ ]*')'*)
          i133_r="${i133_l#  }"; i133_r="${i133_r%%)*}"
          case "$i133_r" in *[[:space:]]*) ;; *)
            i133_r="$i133_r|"
            while [ -n "$i133_r" ]; do
              i133_n="${i133_r%%|*}"; i133_r="${i133_r#*|}"
              case "$i133_n" in ''|'*') ;; *) i133_d="$i133_d$i133_n " ;; esac
            done ;; esac ;;
      esac
    fi
  done <"$i133_pull"
  while IFS= read -r i133_l; do
    case "$i133_l" in
      '- `pull.sh '*) i133_r="${i133_l#'- `pull.sh '}"; i133_s="$i133_s${i133_r%%[[:space:]\`]*} " ;;
    esac
  done <"$i133_skill"
fi
if [ "$i133_d" = " " ] || [ "$i133_s" = " " ] || [ "$i133_u" = " " ]; then
  err "I133 extracted no subcommand names from$([ "$i133_d" = " " ] && echo ' the pull.sh case dispatch')$([ "$i133_s" = " " ] && echo ' the SKILL.md pull.sh list')$([ "$i133_u" = " " ] && echo ' the pull.sh usage header'); an empty extraction proves nothing, so nothing was checked."
else
  for i133_a in "d:pull.sh dispatch:$i133_d" "s:SKILL.md list:$i133_s" "u:pull.sh usage header:$i133_u"; do
    i133_an="${i133_a%%:*}"; i133_a="${i133_a#*:}"; i133_al="${i133_a%%:*}"; i133_as="${i133_a#*:}"
    for i133_b in "d:pull.sh dispatch:$i133_d" "s:SKILL.md list:$i133_s" "u:pull.sh usage header:$i133_u"; do
      i133_bn="${i133_b%%:*}"; i133_b="${i133_b#*:}"; i133_bl="${i133_b%%:*}"; i133_bs="${i133_b#*:}"
      [ "$i133_an" != "$i133_bn" ] || continue
      for i133_n in $i133_as; do
        case "$i133_bs" in *" $i133_n "*) ;; *) err "I133 subcommand '$i133_n' is in the $i133_al but missing from the $i133_bl. The dispatch, SKILL.md's \`- \`pull.sh <name>\`\` list and pull.sh's usage header name one set; add or remove '$i133_n' in the side that lacks it." ;; esac
      done
    done
  done
fi

# --- I136: nothing under core/ or templates/ reads AI_DLC_STATE_DIR except wait-for-deliverable.sh ---
# The state directory is <root>/_bmad-output for every program; the variable is the wait beat's per-command override
# and moves beat records only. A second program that reads it splits the pipeline's state across two directories.
# core/fixtures/ is out of the population, and no other directory named `fixtures` is: a fixture may export the
# variable to prove it is ignored. Two shapes pass: a full-line `#` comment in a .sh or .py file, and a .md line whose
# every occurrence is `AI_DLC_STATE_DIR=<`, the beat's command prefix. Control: wait-for-deliverable.sh's own reads
# must be among the hits. One grep, then in-process reads.
i136_tok='AI_DLC_STATE_DIR'; i136_own=0; i136_bad=""
i136_hits="$(cd "$REPO_ROOT" && { set -- templates
  for i136_p in core/* core/.[!.]*; do
    [ "$i136_p" = core/fixtures ] || [ ! -e "$i136_p" ] || set -- "$@" "$i136_p"
  done; grep -rnIF -e "$i136_tok" "$@"; })"; i136_rc=$?
while IFS= read -r i136_l; do
  [ -n "$i136_l" ] || continue
  i136_f="${i136_l%%:*}"; i136_t="${i136_l#*:}"; i136_n="${i136_t%%:*}"; i136_t="${i136_t#*:}"
  case "$i136_f" in
    *.sh|*.py) case "${i136_t#"${i136_t%%[![:blank:]]*}"}" in '#'*) continue ;; esac ;;
    *.md)      case "${i136_t//"$i136_tok=<"/}" in *"$i136_tok"*) ;; *) continue ;; esac ;;
  esac
  if [ "$i136_f" = core/scripts/wait-for-deliverable.sh ]; then i136_own=1; else i136_bad="$i136_bad $i136_f:$i136_n"; fi
done <<<"$i136_hits"
if [ "$i136_rc" -gt 1 ]; then
  err "I136's scan of core/ and templates/ exited $i136_rc, so part of the population was not read and its report is unread."
elif [ "$i136_own" -eq 0 ]; then
  err "I136 found no non-comment $i136_tok line in core/scripts/wait-for-deliverable.sh, the one program that reads it. The scan saw nothing it had to see, so a zero here proves nothing; if the beat override was removed, remove this arm with it."
fi
[ -z "$i136_bad" ] || err "I136: line(s) outside core/scripts/wait-for-deliverable.sh use $i136_tok:$i136_bad. State lives at <root>/_bmad-output for every program and only the wait beat's records follow the variable. Write _bmad-output literally, or pass the directory as an argument."

# --- Verdict ------------------------------------------------------------------
# Refuses a run that lost a finding's text: exit 1 without its FAIL line names nothing.
if [ "$err_lost" -ne 0 ]; then
  echo "tool-fail: at least one finding could not be written to stderr, so this output is incomplete" >&2
  exit 2
fi
if [ "$fail" -eq 0 ]; then
  n="$(printf '%s\n' "$map_ids" | grep -c .)"
  # THE ENUMERATION IS DERIVED, and this line is why the renderer exists. It used to carry a
  # hand-typed list of the invariants considered live, 12,243 characters of it. Measured when
  # that list was replaced: it named 71 IDs while 93 arms in this file could fire, so 22
  # invariants were enforcing the tree while absent from the only enumeration that claimed to
  # cover them -- including I1 and I2, the catalog joins everything here is built on. Nothing
  # read the sentence but a human, and a human cannot audit a 12,000-character sentence.
  #
  # The list now lives in docs/invariant-index.md, rendered by scripts/render-invariant-index.sh
  # from THIS file's own arm headers and byte-compared at pre-push. It is not restated here:
  # a second copy is a second thing to go stale, which is what this replaced.
  echo "OK: enforcement-map.yaml in sync with gate-validation.md ($n catalog checks), all bindings live, core_manifest copies match. The live invariant enumeration is docs/invariant-index.md, rendered from this file and gated at pre-push."
  exit 0
fi
exit 1
