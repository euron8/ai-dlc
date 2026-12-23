#!/usr/bin/env bash
# gen-round-briefs.sh -- write the member briefs of one adversarial round, and the join command that waits on them.
#
# Usage: gen-round-briefs.sh --round review|elicitation|repair --axis files|sections --sprint <N> --artifact <name>
#          --pass <M> --shard-dir <dir> --map <file> --out-dir <dir> [--role-file <path>] [--focus <file>]
#          [--gated <file>] [--subject-dir <dir>] [--doc <path>] [--findings-dir <dir>] [--step-label <step file>]
#          [--procedures-file <path>] [--prior <path>]...
#        gen-round-briefs.sh --round review|elicitation --axis subject --sprint <N> --artifact <name> --pass <M>|elicitation
#          --shard-dir <dir> --map <file> --out-dir <dir> --focus <file> [--gated <file>] [--role-file <path>]
#          [--step-label <step file>] [--procedures-file <path>] [--prior <path>]... (SUBJECT AXIS REVIEW below)
#        gen-round-briefs.sh --round repair --axis subject --sprint <N> --artifact <name> --pass <M>|party|elicitation
#          --shard-dir <split dir> --map <file> --findings-dir <dir> --out-dir <dir> [--gated <file>] [--role-file <path>]
#          [--plan-file <path>] (the requirements subject's part briefs; SUBJECT AXIS REPAIR below)
#        gen-round-briefs.sh --round repair-single ... (the one serial remediator's brief; SINGLE REMEDIATOR below)
#        gen-round-briefs.sh --round party ... (the seat briefs of a sharded party round; PARTY ROUND below)
#
# The lead used to write this program fresh every sprint; one hand-written line carried the wrong header flag into a
# repair round and stalled it. The round KIND decides the flag, here, and nowhere else:
#   review       adversary briefs;  join flag `--shard-header convergence`
#   elicitation  adversary briefs;  join flag `--shard-header elicitation`
#   repair       remediator briefs; NO header flag (a repair record carries no provenance block, so the header check can
#                never pass and `--complete` would loop its whole beat budget)
#
# INPUTS
#   --map FILE       files axis: one `<ordinal><TAB><basename>` per line (`merge-adversarial-shards.sh --map|--derived-map <dir>`).
#                    sections axis: `<ordinal><TAB><first-line><TAB><last-line><TAB><heading>` (`partition-document.sh --map`).
#                    subject axis: `<ordinal><TAB><file><TAB><first><TAB><last><TAB><stem heading>`
#                    (`partition-subject.sh --map <N>`). A later review pass takes the rows of `merge-adversarial-shards.sh
#                    [--document <path> | --subject <N>] --derived-map <shard dir>`. On a review or elicitation round a
#                    line opening with `#` is no row.
#                    Sections and subject axes, review and elicitation: one brief per --map row, but <K>, the cross cover and
#                    the ordinals the cross brief may cite are the FULL map's, read once from the sibling
#                    `partition-document.sh --map <--doc>` or `partition-subject.sh --map <N> --manifest <subject manifest>`
#                    (the merge's own calls). Exit 3, nothing written: a sibling absent, a subject that does not partition
#                    (SERIAL), or a --map row that is not byte for byte a row of the full map.
#   --shard-dir DIR  the pass directory `partition-document.sh --shard-dir` printed; each shard's deliverable is DIR/<ordinal>.md.
#                    A trailing `/` is dropped once, at parse, so no path the run writes carries `//`. It ends in
#                    `planning-artifacts/s<--sprint>/shards/<one name>`, has no `..` segment and no second `planning-artifacts/`
#                    above that one; a relative one starts at `_bmad-output/planning-artifacts/`. Any other
#                    is exit 2 before anything is read or written, on every round that takes the option.
#   --subject-dir D  files axis: the directory the map's basenames live in (stories/).   --doc P  sections axis: the document.
#   --focus FILE     review and elicitation: the round's declared focus, copied verbatim into every brief (required).
#   --gated FILE     optional locked-facts block, copied verbatim into every review or elicitation brief and every subject-axis
#                    repair brief.
#   --findings-dir D repair: D/<ordinal>.txt holds that shard's finding tokens, one `<seat-file>#<id> (<severity>)` per line;
#                    a shard with no file has no findings and gets no brief.
#   --role-file P   the role contract the brief tells the member to read (default `.claude/team-roles/adversary.md`, or
#                    `.claude/team-roles/remediator.md` for repair). Every adversary and remediator part brief carries a
#                    `role: <r>` line beside its `shard:` line, <r> being this file's basename without `.md`. The sentence telling the
#                    member to read the role file is omitted when BOTH hold: this path is literally `.claude/team-roles/<r>.md`, and
#                    the sibling `render-agent-definitions.sh --check --role <r> --root "$PWD"` exits 0 (the bound definition already
#                    embeds the current role file); that is decided once per run, and the sentence is kept when the renderer is absent or not executable.
#                    It is also kept in any one brief whose embedded text (focus, gated text, prior records, findings, subject)
#                    contains `team-roles/`: the dispatch guard binds the first such path in the prompt, so the brief's own sentence
#                    must come first.
#                    Review briefs copy the generated
#                    `provenance-block/adversary-pass` region out of the adversary role file, never a retyped field list.
#   --procedures-file P  elicitation only: the file holding the generated `provenance-block/elicitation` region (default
#                    `.claude/skills/ai-dlc/steps/_gate-procedures.md`). Elicitation briefs copy that region, which carries
#                    the sub-skill's `skill:` and no `verdict:`, and name that skill as the shard's method.
#   --step-label S   `lead_role:` value (default requirements.md for a review or elicitation round on the subject axis,
#                    stories-test-strategy.md for any other).
#   --prior P        pass 2+ review: a prior pass's findings or a repair record the member must read (repeatable).
#   --plan-file P    repair, SECOND run: the `PLAN-FILE:` path the parallel join printed (`<shard dir>/.join-plan`). This run
#                    checks that every `--findings-dir`/cross.txt token is the key of EXACTLY ONE `CROSS:` item of the plan (a
#                    LANE-ITEM or a FANIN line, which is how the join already deals a routed finding) and writes `cross.brief`, a
#                    note for the lane and fan-in briefs that carry such an item; it exits 3 on a token with no or two owners. The
#                    FIRST run (no --plan-file) adds a `serial<TAB><token><TAB>-` row to `<shard dir>/.findings-partition` for each
#                    cross.txt token the lead's own route file does not already name, so a cross finding is owned in every shape
#                    and the join's CROSS-OPEN report sees it. No cross.md is dispatched: a file a cross shard and a lane part both
#                    wrote is refused ("written by more than one agent").
#
# OUTPUT (--out-dir): one `<ordinal>.brief` per --map row, `cross.brief` for a review or elicitation round, `join.cmd` holding the
# beat-join command with every deliverable path and the flag the round kind owns; the join command is also printed, then one
# dispatch prompt per brief for the rounds the lead dispatches itself: the Rule 19(b) role-contract line (only when the role-file
# sentence above is kept for the run), `role: <r>`, `Brief: <path>` and the instruction to read it. A brief the dispatch guard would
# not read (outside _bmad-output/planning-artifacts/, or over 16384 bytes) gets one `no prompt for <path>: ...` line instead. A repair
# run without --plan-file never briefs cross; with a non-empty cross.txt it routes it and prints `cross: ...` naming the second run.
# The --plan-file run writes `cross.brief` (the CROSS NOTE; no deliverable, no `lane.cmd`) and, only when the plan has a
# `LANE-ITEM:` line, prints the lane join with its `--artifact`, `--pass` and `--artifact-path`.
# Loadable: the body is grb_main, behind a column-0 BASH_SOURCE guard, so sourcing defines functions and runs nothing.
# PARTY REPAIR SEAT CHECK (--round repair --artifact <artifact>-party, or --axis subject --pass party): before any brief or out dir
#   is written it runs the sibling join's `--seat-round <step> --sprint <N>`, <step> the word on the `seat-complete:` line of each
#   seat file the --findings-dir tokens cite (the party round's --step) that names a `<step>-*.md` seat file, else the
#   --artifact minus `-party`. Exit 3, nothing written, when a sharded seat of that step
#   has no role-bound spawn-ledger row (or the round's rows disagree on K): stderr carries the join's REFUSED lines, each naming the
#   seat file, its role and shard and the ledger it was looked up in. The remedy is to re-dispatch those seats as role-bound Agent
#   spawns, then run this again. A step with no sharded seat file, a legacy or undatable round, a missing jq, an older join with
#   no --seat-round and any join verdict other than 0 or 2 are NOTE lines on stderr and leave the exit as it was.
# An adversary brief's closing `--mark` names the shard by its KEY, `<ordinal>` or `cross`, the shard file's basename without `.md`;
# the `shard:` line alone carries the part's heading.
# Exit: 0 written, 2 usage or an unreadable input, 3 a refusal (empty map, repeated ordinal, provenance region absent or naming no skill; a repair
# run whose cross.txt token is also listed in a part's <ordinal>.txt; with --plan-file: no LANE-ARTIFACT line in the plan,
# no cross.txt findings, or a cross.txt token with no or two CROSS items in the plan).
#
# REPAIR PART BRIEFS close with the part's `wait-for-deliverable.sh --mark <shard dir>/<ordinal>.md <step> remediator <ordinal>
# findings=<n>`, <step> derived from the shard dir's name as --mark derives it. A sections-axis part names its section copy
# `<shard dir>/sections/<ordinal>.md`, its map row joined by the exact ordinal to `<shard dir>/sections/.manifest`
# (partition-document.sh --split), and edits only that copy. Exit 3, no brief and no join.cmd written: no manifest; a
# findings-bearing ordinal with no manifest row; first/last lines that differ from the manifest's; a section file not on disk.
#
# SUBJECT AXIS REPAIR (--round repair --axis subject): --shard-dir is the directory `partition-subject.sh --split <N>` wrote;
#   every part comes from its `.subject` record (stem, file, lines, section copy in column 7 or `-` for a whole-file part).
#   --pass is the subject join's own set, <M>|party|elicitation. --doc and --subject-dir are not taken. A section part edits
#   only its section copy; a whole-file part edits its file in place; the SPEC part repairs through `.memlog.md` and
#   re-renders SPEC.md before its --mark. --out-dir must lie under _bmad-output/planning-artifacts/ and each brief is at most
#   16384 bytes, as on a party round. The --plan-file second run is the files/sections one. Exit 3, no brief written: no
#   `.subject`; a --map row (ordinal, file, first, last) that differs from its part row; a column-7 copy not on disk; a
#   findings file other than cross.txt named by no map ordinal (padding included); a SPEC part with no `.memlog.md` beside
#   SPEC.md; an --out-dir outside the brief area; a brief over 16384 bytes.
#
# SUBJECT AXIS REVIEW (--round review|elicitation --axis subject): the requirements subject's adversary briefs.
#   --pass is numeric for review and the word `elicitation` for elicitation (anything else is exit 2); the --shard-dir name is
#   `requirements-p<--pass>` or `requirements-elicitation`, the only two `merge-adversarial-shards.sh --subject` reads (exit 3).
#   --doc and --subject-dir are not taken. The subject manifest is `requirements-subject.md` in the sprint directory above
#   --shard-dir. Every brief states the shard's whole notarization: `artifact:` the manifest's project-relative path and
#   `artifact_sha:` one `<stem><sep><sha256>` pair per `file:` row of the manifest, hashed from disk at generation, <sep> being `@`
#   only when the sibling `merge-adversarial-shards.sh --pair-sep` prints exactly `@`, else `=`. A part brief names the real file
#   and its line range, read-only; the cross brief carries the full map. --out-dir must lie under
#   _bmad-output/planning-artifacts/ and each brief is at most 16384 bytes, as on a party round. Exit 3, nothing written: no
#   manifest, a listed file missing, an --out-dir outside the brief area, a brief over 16384 bytes.
#
# SINGLE REMEDIATOR (--round repair-single): the brief of the ONE remediator of a serial, unsharded or J3 repair, rendered by
# the sibling render-brief.sh so it closes with `--mark-repair <record> <pass>`, never `--mark`.
#   gen-round-briefs.sh --round repair-single --sprint <N> --artifact <name> --pass <M> --deliverable <dir>/<name>-repair-p<M>.md
#     --findings <file> --subject <path>... --out-dir <dir> [--role-file <path>]
# --findings holds one finding token per line; --subject is repeatable. A subject `<dir>/SPEC.md` with a `<dir>/.memlog.md`
# beside it adds the render clause: the remediator re-derives SPEC.md and appends its Render line before its --mark-repair
# (_gate-procedures.md "Join"). Prints its dispatch prompt as OUTPUT above. Exit 2 usage, 3 a deliverable that is not a serial repair record
# of --pass, or render-brief.sh's own exit.
#
# PARTY ROUND (--round party): the member briefs of a SHARDED party round (_gate-procedures.md "Validation cycle" item 1),
# one per (seat, ordinal) plus one cross per seat. Run from the project root.
#   gen-round-briefs.sh --round party --axis files|sections|subject --sprint <N> --step <step-word> --seats "<seat> <seat>..."
#     --map <file> --out-dir <dir> --cited-paths <file> --since <round epoch> [--focus <file>] [--subject-dir <dir> | --doc <path>]
# INPUTS: --map is the axis's own map (files: merge-adversarial-shards.sh --map, part key column 2; sections:
#   partition-document.sh --map, column 4; subject: partition-subject.sh --map, column 5); its ordinals must be exactly 1..K.
#   --subject-dir is required on the files axis, --doc on the sections axis. --step is the deliverables' step prefix and the
#   `--mark` step word. --cited-paths is resolve-cited-paths.sh's whole output and --focus the round's focus; both are pasted
#   verbatim. Each seat's role file is `.claude/team-roles/<seat>.md`, and its read sentence follows --role-file's rule above.
# OUTPUT (--out-dir, which must lie under _bmad-output/planning-artifacts/): `<seat>-<ordinal>.brief` per (seat, ordinal) and
#   `<seat>-cross.brief` per seat, each carrying `Deliverable: _bmad-output/party-mode/s<N>/<step>-<seat>-<ordinal|cross>.md`,
#   ONE `shard:` line (`<i>/<K> <part-key>`, or `cross/<K> g1/1 1,...,K`), `role: <seat>`, the seat finding grammar, the focus,
#   the cited paths, and the write-early instruction closing with `--mark <deliverable> <step> <seat> <ordinal|cross> findings=<n>`;
#   `members.tsv`, one `<role>\t<brief>\t<deliverable>` row per member, every cross member first; `join.cmd`, the
#   `--complete --since <epoch>` beat-join over every deliverable. Prints the join and one `role: <seat>` / `Brief: <brief>`
#   dispatch prompt per member, in members.tsv order, opened by the Rule 19(b) role-contract line when the seat's definition is not current.
# Exit: 0 written, 2 usage or an unreadable input, 3 a refusal with no brief written (an --out-dir outside
#   _bmad-output/planning-artifacts/, an empty map, a repeated or non-numeric ordinal, an ordinal gap, a row with no part key,
#   a brief over 16384 bytes).

# The sentences below are single-sourced: each repair brief that carries one calls the function, never a copy.
# grb_render_clause <spec dir> <pass> <closing verb>: the SPEC render rule, closing BEFORE that verb's call.
grb_render_clause() {
  GRB_RC="Render before you mark: a finding whose fix lies in \`$1/SPEC.md\` is repaired by appending a \`(decision)\` entry to \`$1/.memlog.md\`, never by an Edit to SPEC.md. When \`$1/.memlog.md\` carries a \`(decision)\` entry after its last \`(event) Render\` line (yours or an earlier dispatch's), re-derive \`$1/SPEC.md\` WHOLE from \`$1/.memlog.md\` under the instructions you Read from \`.claude/skills/bmad-spec/SKILL.md\` with the native Read, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB covering the whole file, then append \`- (event) Render $2: re-derived from memlog through <last decision>\` to \`$1/.memlog.md\`, both BEFORE your $3; the lead dispatches no render agent; a lead re-render is its own whole-file Write of \`$1/SPEC.md\` plus its own Render line. A Render is one whole-file write of \`$1/SPEC.md\` with the Write tool, by the writer that appends the Render line, made after walking every \`(decision)\` since the last true Render against the whole file; reading \`$1/SPEC.md\` is allowed, a Render line whose writer made no Write of \`$1/SPEC.md\` is a Hand-edit, a Bash write onto \`$1/SPEC.md\` (redirect, \`cp\`, a script) is a Hand-edit, and when a finding, or a \`SPEC-RENDER: DEFERRED\` line, names a Render line, whether or not a \`(decision)\` follows it, you append \`- (event) Correction $2: line <n> \"<false Render line>\" was a Hand-edit\` to \`$1/.memlog.md\` (\`<n>\` is the memlog's whole-file line number, frontmatter included), walk every \`(decision)\` since the last true Render, Write \`$1/SPEC.md\` whole, and append \`- (event) Render $2-render: re-derived from memlog through <last decision>\`, a pass label not already in \`$1/.memlog.md\`, all before your $3. A \`(decision)\` that changes a \`CAP-<m>\` carries the same change, in this dispatch, to every \`prd.md\` FR that cites \`(CAP-<m>)\`; in a sharded repair, where \`prd.md\` is another part's file, you do not edit it: the hand-off to the \`prd.md\` part's owner is a second entry of your record, disposition \`escalated\`, carrying the same \`source:\` token and listing each such FR."
}
# grb_cap_clause <edit|escalate>: the reverse of the render rule's closing sentences, a PRD change that the SPEC must
# follow. edit: SPEC.md is a subject of the same single repair, so that remediator changes it. escalate: another owner's.
grb_cap_clause() {
  GRB_CC="A change you make to a \`prd.md\` FR that cites \`(CAP-<m>)\` and alters what that CAP states, and that was not itself made to match a CAP change, is owed to the SPEC too:"
  case "$1" in
    edit) GRB_CC="$GRB_CC \`SPEC.md\` is a subject of this repair, so you make the \`CAP-<m>\` change in this dispatch, by a \`(decision)\` entry in its \`.memlog.md\` and the Render, never by an Edit to SPEC.md." ;;
    *) GRB_CC="$GRB_CC you do not edit \`SPEC.md\` or its \`.memlog.md\`; the hand-off to the SPEC owner is a second entry of your record, disposition \`escalated\`, carrying the same \`source:\` token and naming the FR, the \`CAP-<m>\` and what it must now state, which the lead reads with \`join-remediator-shards.sh --escalations\`." ;;
  esac
}
# grb_step_of <shard dir>: the <step> word `wait-for-deliverable.sh --mark` derives for a remediator part (its term 5):
# the directory's name without `-repair-p<M>` or `-repair`; any other name is the caller's word, kept as spelled.
grb_step_of() {
  GRB_STEP="$1"
  while :; do case "$GRB_STEP" in ?*/) GRB_STEP="${GRB_STEP%/}" ;; *) break ;; esac; done
  GRB_STEP="${GRB_STEP##*/}"
  case "$GRB_STEP" in
    *-repair-p[0-9]*) case "${GRB_STEP##*-repair-p}" in *[!0-9]*) ;; *) GRB_STEP="${GRB_STEP%-repair-p*}" ;; esac ;;
    *-repair) GRB_STEP="${GRB_STEP%-repair}" ;;
  esac
}
# grb_mark_close <deliverable> <step> <ordinal>: a remediator part's write-early rule and closing --mark call.
grb_mark_close() {
  GRB_MC="Write your part record EARLY and grow it as you work: its header first, then each entry as soon as that finding is applied; the lead's \`--complete\` beat reads a part that never grows as not delivered.
When you have finished, and only then, close your record with ONE Bash call: \`scripts/ai-dlc/wait-for-deliverable.sh --mark $1 $2 remediator $3 findings=<n>\`, where <n> is the number of entries in your record. Never write its closing line yourself and never edit the record after that call."
}
# grb_section_part <document> <first> <last> <section file>: a section part edits only its section copy.
grb_section_part() {
  GRB_SP="Your part: lines $2-$3 of $1, split into your section file $4. Edit ONLY that section file, never $1. A finding's document line L is line L-$2+1 of your section file. Every \`edit:\` line cites $4 by that full path; a \`derivation:\` fence names $1, never the section file."
}
GRB_FIND_HEAD="Apply ALL of these findings; read each finding's full text in its source file, in \`offset\`/\`limit\` chunks of at most 16 KB; when a chunk is refused for size, halve its limit (the token is \`<file>#<id>\`):"
# THE BRIEF AREA: the dispatch guard's brief_expand reads a `Brief:` file only under <root>/_bmad-output/planning-artifacts/
# and only up to 16384 bytes; any other brief leaves its shard, Deliverable and --mark readers blind. Judged on the path as
# given before anything is created (grb_area_pre <out dir>), then on the created directory's physical path (grb_area_post).
grb_area_pre() {
  GRB_AR="$(pwd -P)"; ga_o="$1"
  GRB_AMSG="--out-dir '$1' is outside _bmad-output/planning-artifacts/ of the project root $GRB_AR; the dispatch guard reads a brief nowhere else; run from the project root and pass _bmad-output/planning-artifacts/s$SPRINT/rounds/<round>"
  case "$ga_o" in "$PWD"/*) ga_o="${ga_o#"$PWD"/}" ;; "$GRB_AR"/*) ga_o="${ga_o#"$GRB_AR"/}" ;; /*) grb_die "$GRB_AMSG" 3 ;; esac
  while :; do case "$ga_o" in ./*) ga_o="${ga_o#./}" ;; *) break ;; esac; done
  case "/$ga_o/" in */../*) grb_die "$GRB_AMSG" 3 ;; esac
  case "$ga_o" in _bmad-output/planning-artifacts/?*) ;; *) grb_die "$GRB_AMSG" 3 ;; esac
}
grb_area_post() {
  ga_c="$(cd "$1" && pwd -P)" || grb_die "cannot enter $1"
  case "$ga_c" in "$GRB_AR/_bmad-output/planning-artifacts/"?*) ;; *) grb_die "$GRB_AMSG (it resolves to $ga_c)" 3 ;; esac
}
# grb_sdir_ok: --shard-dir is a directory the merge and the join read, `planning-artifacts/s<--sprint>/shards/<one name>`.
grb_sdir_ok() {
  gd_p="$SDIR"; gd_s="_bmad-output"
  while :; do case "$gd_p" in ./*) gd_p="${gd_p#./}" ;; *) break ;; esac; done
  while :; do case "$gd_s" in ./*) gd_s="${gd_s#./}" ;; ?*/) gd_s="${gd_s%/}" ;; *) break ;; esac; done
  gd_n="${gd_p##*/}"; gd_h="${gd_p%"planning-artifacts/s$SPRINT/shards/$gd_n"}"; gd_bad=0
  case "$gd_n" in ''|.) gd_bad=1 ;; esac
  [ "$gd_h" != "$gd_p" ] || gd_bad=1
  case "/$gd_p/" in */../*) gd_bad=1 ;; esac
  case "/$gd_h" in */planning-artifacts/*) gd_bad=1 ;; esac
  case "$gd_p" in /*) case "$gd_h" in */) ;; *) gd_bad=1 ;; esac ;; "$gd_s"/planning-artifacts/*) ;; *) gd_bad=1 ;; esac
  [ "$gd_bad" -eq 0 ] || grb_die "--shard-dir '$SDIR' is not [<project root>/]$gd_s/planning-artifacts/s$SPRINT/shards/<name>, the only shape the merge and the join read; pass the directory scripts/ai-dlc/partition-document.sh --shard-dir <artifact path> <M> --sprint $SPRINT printed, or for an elicitation or repair round a directory beside it"
}
# grb_size_ok <brief name> <brief text> <remedy>: the text is written with one trailing newline.
grb_size_ok() {
  ga_sz=$(( ${#2} + 1 ))
  [ "$ga_sz" -le 16384 ] || grb_die "brief $1 would be $ga_sz bytes, over the 16384 the dispatch guard's brief_expand reads, so its shard, Deliverable and --mark readers would read nothing; $3" 3
}
# THE DISPATCH PROMPT of a brief the lead dispatches: `role:`, `Brief:` and, when the dispatch does not select the role's
# current rendered definition, the Rule 19(b) role-contract line first (the dispatch guard refuses a declared role without one).
# grb_contract <role file>: that line.
grb_contract() { GRB_CL="Your operating contract is \`$1\`. Read it and follow it as your FIRST action before any other work, reading it with native Read in consecutive \`offset\`/\`limit\` chunks of at most 16 KB covering the whole file, never \`ctx_*\`."; }
# grb_role_sent <role file> <role>: ROLE_SENT=0 when the path is the role's own and the sibling renderer says its definition is current.
grb_role_sent() {
  ROLE_SENT=1
  [ "$1" = ".claude/team-roles/$2.md" ] || return 0
  RAD="$(dirname "${BASH_SOURCE[0]:-$0}")/render-agent-definitions.sh"
  if [ -x "$RAD" ] && grb_rad_check "$RAD" "$2"; then ROLE_SENT=0; fi
}
# grb_prompt <brief path> <its bytes> <role file> <role>: the prompt and an empty line; for a brief the guard's brief_expand
# would not read, one line in its place saying how to dispatch that brief. Reads ROLE_SENT. Builtins only.
grb_prompt() {
  gq_p="$1"; while :; do case "$gq_p" in *//*) gq_p="${gq_p//\/\///}" ;; *) break ;; esac; done
  gq_p="${gq_p#"$PWD"/}"
  while :; do case "$gq_p" in ./*) gq_p="${gq_p#./}" ;; *) break ;; esac; done
  gq_in=0
  case "/$gq_p/" in */../*) ;; /_bmad-output/planning-artifacts/?*) gq_in=1 ;; esac
  if [ "$gq_in" -eq 0 ]; then
    printf 'no prompt for %s: it is outside _bmad-output/planning-artifacts/, where the dispatch guard reads no brief; re-run from the project root with an --out-dir under _bmad-output/planning-artifacts/\n\n' "$1"
  elif [ "$2" -gt 16384 ]; then
    printf 'no prompt for %s: it is %s bytes, over the 16384 the dispatch guard reads from a Brief: line; send the bytes of that file as the prompt\n\n' "$1" "$2"
  else
    if [ "$ROLE_SENT" -eq 1 ]; then grb_contract "$3"; printf '%s\n' "$GRB_CL"; fi
    printf 'role: %s\nBrief: %s\nRead that brief file whole and follow it.\n\n' "$4" "$1"
  fi
}
grb_single() {
  [ -n "$SPRINT" ] && [ -n "$ART" ] && [ -n "$PASS" ] && [ -n "$OUTD" ] || grb_die "--round repair-single needs --sprint, --artifact, --pass and --out-dir"
  case "$SPRINT$PASS" in *[!0-9]*) grb_die "--sprint and --pass are numeric" ;; esac
  case "/$SDELIV" in
    */shards/*) grb_die "--deliverable '$SDELIV' is a shard part, not the serial repair record" 3 ;;
    *-repair-p"$PASS".md) ;;
    *) grb_die "--deliverable '$SDELIV' is not a serial repair record <dir>/<artifact>-repair-p$PASS.md" 3 ;;
  esac
  [ -s "$SFIND" ] || grb_die "--findings FILE (one finding token per line) is required and non-empty"
  [ -n "$SSUBJ" ] || grb_die "--subject PATH is required"
  [ -n "$ROLE" ] || ROLE=".claude/team-roles/remediator.md"
  gs_rn="${ROLE##*/}"; gs_rn="${gs_rn%.md}"
  gs_rb="$(dirname "${BASH_SOURCE[0]:-$0}")/render-brief.sh"
  [ -f "$gs_rb" ] || grb_die "render-brief.sh is not installed beside gen-round-briefs.sh ($gs_rb)"
  gs_sl=""; gs_rc=""; gs_cc=""; gs_prd=0
  while IFS= read -r gs_s; do
    [ -n "$gs_s" ] || continue
    gs_sl="${gs_sl:+$gs_sl, }$gs_s"
    case "/$gs_s" in
      */SPEC.md)
        gs_d="${gs_s%SPEC.md}"; gs_d="${gs_d%/}"; [ -n "$gs_d" ] || gs_d=.
        [ -f "$gs_d/.memlog.md" ] || continue
        grb_render_clause "$gs_d" "$PASS" --mark-repair
        gs_rc="${gs_rc:+$gs_rc }$GRB_RC" ;;
      */prd.md) gs_prd=1 ;;
    esac
  done <<GRB_SUBJ
$SSUBJ
GRB_SUBJ
  if [ "$gs_prd" -eq 1 ]; then grb_cap_clause "$([ -n "$gs_rc" ] && echo edit || echo escalate)"; gs_cc="$GRB_CC"; fi
  gs_fl=""
  while IFS= read -r gs_t; do [ -z "$gs_t" ] || gs_fl="${gs_fl:+$gs_fl; }$gs_t"; done < "$SFIND"
  set -- --role remediator --step "$ART-p$PASS" --shard "none (serial-document)" --deliverable "$SDELIV" --mark-step repair \
    --field "role=$gs_rn" \
    --field "task=You are the single remediator of the AI/DLC $ART repair (sprint $SPRINT, pass $PASS). FIRST action: Read $ROLE (whole file, consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it exactly." \
    --field "subject=$gs_sl" \
    --field "findings=$gs_fl (apply ALL; read each finding's full text in its source file, in \`offset\`/\`limit\` chunks of at most 16 KB, halving the limit when one is refused for size; the token is \`<file>#<id>\`)"
  [ -z "$gs_rc" ] || set -- "$@" --field "render=$gs_rc"
  [ -z "$gs_cc" ] || set -- "$@" --field "cap=$gs_cc"
  set -- "$@" --field "edit=Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path." --out "$OUTD"
  gs_out="$(bash "$gs_rb" "$@")" || { gs_x=$?; grb_die "render-brief.sh refused the single brief (exit $gs_x)" "$gs_x"; }
  gs_t=""; IFS= read -r -d '' gs_t < "$gs_out" || true
  grb_role_sent "$ROLE" "$gs_rn"
  grb_prompt "$gs_out" "${#gs_t}" "$ROLE" "$gs_rn"
}

# grb_rad_check <renderer> <role>: 0 when the sibling renderer's --check --role says the bound definition is current. A renderer
# that defines rad_main at a line start sits behind a BASH_SOURCE guard and is asked in process (a subshell, read with builtins); one
# that does not is run as a process, as it always was.
grb_rad_check() {
  local gr_t=""
  IFS= read -r -d '' gr_t < "$1" || true
  if [[ "$gr_t" == *$'\n'"rad_main() {"* ]]; then
    ( . "$1" && rad_main --check --role "$2" --root "$PWD" ) >/dev/null 2>&1
  else
    "$1" --check --role "$2" --root "$PWD" >/dev/null 2>&1
  fi
}
# grb_seat_round_check <step>: the seat-record check of a PARTY repair, before any brief is written. A party repair is the
# one event that says a sharded party round goes on to a repair join (a round whose findings dispatch no repair is never
# joined), so the join's own `--seat-round <step> --sprint <N>` runs here, once, in process (a subshell, as the renderer is
# asked), and a refusal (exit 2) refuses this generator (exit 3) with the join's REFUSED lines and writes nothing. The state dir is
# the one the shard dir sits in (`<state>/planning-artifacts/s<N>/shards/<dir>`, the shape grb_sdir_ok holds), passed as `--state-dir`; an older
# join with no --state-dir, or a join that gives no verdict (any exit but 0 or 2) leaves the generator as it was, the
# last with a NOTE on stderr. The join's SKIP lines are relayed on stderr.
# The <step> it checks is the party round's own step word (grb_party's --step), read by the join's own seat_marked (last
# non-blank line, no CR, outside an open fence) from each seat file the repair's --findings-dir tokens cite (`[<dir>/]<seat
# file>#<id>`, the directory stripped as the join strips it), and kept only when a `<step>-*.md` seat file exists; the
# argument (the --artifact minus `-party`) is used only when no cited seat file yields one. An artifact is not its round's
# step word (`stories` is `stories-test-strategy`, `coe` is `carry-over-evaluation`), and a marker's word need not name a
# seat file (`stories-party` over `stories-*` seats).
grb_seat_round_check() {
  local sr_st="$1" sr_sp="$SPRINT" sr_state sr_js sr_t="" sr_out sr_rc sr_ln sr_f sr_k sr_cited=""
  sr_state="$(cd "${SDIR%/planning-artifacts/s*}" 2>/dev/null && pwd)" || return 0
  sr_js="$(dirname "${BASH_SOURCE[0]:-$0}")/join-remediator-shards.sh"
  [ -f "$sr_js" ] || return 0
  IFS= read -r -d '' sr_t < "$sr_js" || true
  [[ "$sr_t" == *"--state-dir) "* ]] || return 0
  for sr_f in "$FIND"/*.txt; do
    [ -f "$sr_f" ] || continue
    while read -r sr_k _; do
      case "$sr_k" in *.md#*) sr_k="${sr_k%%#*}" ;; *) continue ;; esac
      sr_k="${sr_k##*/}"; [ -n "$sr_k" ] || continue
      [ -f "$sr_state/party-mode/s$SPRINT/$sr_k" ] || continue
      case "
$sr_cited
" in *"
$sr_k
"*) ;; *) sr_cited="${sr_cited:+$sr_cited
}$sr_k" ;; esac
    done < "$sr_f"
  done
  if [[ "$sr_t" == *$'\n'"join_main() {"* ]]; then
    sr_out="$( ( set --; . "$sr_js" || exit 1; grb_seat_round_join ) 2>&1 )"; sr_rc=$?
  else
    sr_out="$(bash "$sr_js" --seat-round "$sr_st" --sprint "$sr_sp" --state-dir "$sr_state" 2>&1)"; sr_rc=$?
  fi
  sr_ln="${sr_out%%$'\n'*}"
  case "$sr_ln" in "SEAT-STEPS: "*) sr_st="${sr_ln#SEAT-STEPS: }"; sr_out="${sr_out#"$sr_ln"}" ;; esac
  case "$sr_rc" in
    0) while IFS= read -r sr_ln; do case "$sr_ln" in "SEAT-ROWS: SKIP"*) echo "NOTE: $sr_ln" >&2 ;; esac; done <<SRGEOF
$sr_out
SRGEOF
       ;;
    2) while IFS= read -r sr_ln; do case "$sr_ln" in "REFUSED: "*) echo "$sr_ln" >&2 ;; esac; done <<SRGEOF
$sr_out
SRGEOF
       grb_die "the party repair of ${sr_st} (sprint ${SPRINT}) has a seat the join would refuse; no brief was written. Re-dispatch the unrecorded seats as role-bound Agent spawns, then generate the repair briefs" 3 ;;
    *) echo "NOTE: gen-round-briefs: join-remediator-shards.sh --seat-round ${sr_st} gave no verdict (exit ${sr_rc}), so the round's seat records were not checked; the join still checks them." >&2 ;;
  esac
  return 0
}
# grb_seat_round_join: inside grb_seat_round_check's subshell, the join sourced. Prints `SEAT-STEPS: <steps>` first, then
# runs join_main --seat-round once per step (the last in this subshell, any earlier in its own); exit 2 on a refusal.
grb_seat_round_join() {
  local sj_f sj_w sj_steps="" sj_rc=0 sj_r
  while IFS= read -r sj_f; do
    [ -n "$sj_f" ] || continue
    sj_w="$(seat_marked "$sr_state/party-mode/s$sr_sp/$sj_f")" || continue
    case "$sj_w" in ''|-*|*[!a-z0-9-]*) continue ;; esac
    case " $sj_steps " in *" $sj_w "*) continue ;; esac
    set -- "$sr_state/party-mode/s$sr_sp/$sj_w"-*.md
    [ -f "$1" ] || continue
    sj_steps="${sj_steps:+$sj_steps }$sj_w"
  done <<SRCEOF
$sr_cited
SRCEOF
  set -- ${sj_steps:-$sr_st}
  echo "SEAT-STEPS: $*"
  while [ "$#" -gt 1 ]; do
    ( join_main --seat-round "$1" --sprint "$sr_sp" --state-dir "$sr_state" ); sj_r=$?
    [ "$sj_r" != 2 ] || exit 2
    [ "$sj_r" = 0 ] || sj_rc="$sj_r"
    shift
  done
  [ "$sj_rc" = 0 ] || { ( join_main --seat-round "$1" --sprint "$sr_sp" --state-dir "$sr_state" ); sj_r=$?; [ "$sj_r" != 2 ] || exit 2; exit "$sj_rc"; }
  join_main --seat-round "$1" --sprint "$sr_sp" --state-dir "$sr_state"
}
grb_party() {
  case "$AXIS" in files|sections|subject) ;; *) grb_die "--round party needs --axis files, sections or subject" ;; esac
  case "$SPRINT" in ''|*[!0-9]*) grb_die "--sprint <N> is required and numeric" ;; esac
  case "$PSTEP" in ''|-*|*[!a-z0-9-]*) grb_die "--step <step-word> is required: lower-case letters, digits and '-', the step prefix of every deliverable" ;; esac
  case "$PSEATS" in *[!a-z\ -]*|'') grb_die "--seats \"<seat> <seat>...\" is required: blank-separated seat names, each matching [a-z][a-z-]*" ;; esac
  gp_seats=""
  for gp_s in $PSEATS; do
    case "$gp_s" in [a-z]*) ;; *) grb_die "--seats: seat '$gp_s' does not match [a-z][a-z-]*" ;; esac
    case " $gp_seats " in *" $gp_s "*) grb_die "--seats names '$gp_s' twice" ;; esac
    gp_seats="${gp_seats:+$gp_seats }$gp_s"
  done
  [ -n "$gp_seats" ] || grb_die "--seats names no seat"
  [ -f "$MAP" ] || grb_die "--map '$MAP' is not a file; pass the map the axis's own --map printed (merge-adversarial-shards.sh, partition-document.sh or partition-subject.sh)"
  [ -s "$PCITED" ] || grb_die "--cited-paths FILE is required and non-empty: the whole output of scripts/ai-dlc/resolve-cited-paths.sh <every subject file>, run once"
  [ -z "$FOCUS" ] || [ -f "$FOCUS" ] || grb_die "--focus '$FOCUS' is not a file"
  case "$PSINCE" in ''|*[[:space:]]*) grb_die "--since <round epoch> is required (one word, the epoch recorded before wave 1)" ;; esac
  [ -n "$OUTD" ] || grb_die "--out-dir DIR is required"
  case "$AXIS" in
    files) [ -d "$SUBJ" ] || grb_die "--subject-dir DIR is required on the files axis; pass the directory the map's basenames live in (stories/)" ;;
    sections) [ -f "$DOC" ] || grb_die "--doc FILE is required on the sections axis; pass the document the map was partitioned from" ;;
  esac
  grb_area_pre "$OUTD"
  # The map: ordinals unique and exactly 1..K (numerically; a padded spelling names the deliverable as printed).
  gp_k=0; gp_set=","
  while IFS="$(printf '\t')" read -r o a b c d; do
    [ -n "$o" ] || continue
    case "$o" in *[!0-9]*) grb_die "--map $MAP: ordinal '$o' is not a number; pass the map the axis's own --map printed" 3 ;; esac
    gp_n=$((10#$o))
    case "$gp_set" in *",$gp_n,"*) grb_die "--map $MAP repeats ordinal $o; regenerate it with the axis's own --map" 3 ;; esac
    gp_set="$gp_set$gp_n,"; gp_k=$((gp_k + 1))
  done < "$MAP"
  [ "$gp_k" -gt 0 ] || grb_die "--map $MAP has no row; regenerate it with the axis's own --map" 3
  gp_cov=""; i=1
  while [ "$i" -le "$gp_k" ]; do
    case "$gp_set" in *",$i,"*) ;; *) grb_die "--map $MAP has an ordinal gap: $gp_k rows but no ordinal $i; a party round covers 1..K, so regenerate the map with the axis's own --map" 3 ;; esac
    gp_cov="${gp_cov:+$gp_cov,}$i"; i=$((i + 1))
  done
  gp_rd="in consecutive \`offset\`/\`limit\` Read chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit"
  gp_cited="$(cat "$PCITED")"
  gp_foc=""; [ -z "$FOCUS" ] || gp_foc="$(cat "$FOCUS")"
  gp_map="$(cat "$MAP")"
  case "$AXIS" in
    files) gp_cs="Subject: EVERY story file under $SUBJ (the whole map below). Read them all ($gp_rd)." ;;
    sections) gp_cs="Subject: the whole document $DOC (read it $gp_rd)." ;;
    subject) gp_cs="Subject: every subject file the map below names, whole (read each $gp_rd)." ;;
  esac
  gp_cs="$gp_cs Raise cross-part defects only: every finding cites two or more of the map ordinals ($gp_cov) on its \`sections:\` line.
The map ($gp_k parts):
$gp_map"
  gp_cnt=0
  # gp_add <name> <seat> <deliverable> <shard value> <mark token> <role sentence> <subject text> <own ordinal or empty>
  gp_add() {
    gp_cite="citing the map ordinals it rests on"
    [ -z "$8" ] || gp_cite="citing the map ordinals it rests on, your own ordinal ($8) among them"
    gp_b="Deliverable: $3
shard: $4
role: $2

$7

You edit nothing: not the subject and not any other file; your one write is your deliverable, with Write or Edit, never Bash. Every finding in it opens a \`##\` heading whose first token is the finding's id (\`## F-1 (major) sections: 2\`), carrying one \`sections:\` line $gp_cite. Ids collide across seats, so a finding is named by your file and its id together. That \`##\` form is the seat grammar; never write a finding as a \`### \` heading."
    [ -z "$gp_foc" ] || gp_b="$gp_b

Review focus:
$gp_foc"
    gp_b="$gp_b

The subject's cited paths, resolved. A path the subject cites that has no line below resolves as cited; a \`SUFFIX <cited> <path>\` line names the path to read in its place; an \`AMBIGUOUS\` path is listed with \`git ls-files\` before it is read; an \`ABSENT\` path does not exist and is not read.
$gp_cited

Write your deliverable EARLY: Write its header first (a title line naming the step, your seat and your part), then append each finding as soon as it is verified. When you have finished, and only then, close it with ONE Bash call, \`scripts/ai-dlc/wait-for-deliverable.sh --mark $3 $PSTEP $2 $5 findings=<n>\`, where <n> is the number of \`##\` findings in the file (0 when it carries none). Never write its closing line yourself and never edit the file after that call."
    # The role-file sentence: kept unless the bound definition is current, and kept in a brief whose own text names a team-roles/ path.
    gp_l1="You are the $2 seat of the AI/DLC party round of step $PSTEP (sprint $SPRINT, $AXIS axis)."
    case "$gp_b" in *team-roles/*) gp_l1="$gp_l1$6" ;; *) [ "$gp_sent" -eq 0 ] || gp_l1="$gp_l1$6" ;; esac
    gp_t="$gp_l1

$gp_b"
    grb_size_ok "$1" "$gp_t" "shorten the focus or the cited-paths text, or split the round"
    GP_N[$gp_cnt]="$1"; GP_R[$gp_cnt]="$2"; GP_D[$gp_cnt]="$3"; GP_T[$gp_cnt]="$gp_t"; gp_cnt=$((gp_cnt + 1))
  }
  gp_pass() { # <seat> <pass: cross|parts>
    gp_role=".claude/team-roles/$1.md"; gp_sent=1
    case " $gp_bound " in *" $1 "*) gp_sent=0 ;; esac
    gp_full=" FIRST read your full role contract: $gp_role (whole file, $gp_rd) and follow it."
    if [ "$2" = cross ]; then
      gp_add "$1-cross.brief" "$1" "_bmad-output/party-mode/s$SPRINT/$PSTEP-$1-cross.md" "cross/$gp_k g1/1 $gp_cov" cross "$gp_full" "You are this seat's ONE cross agent: you read the WHOLE subject.
$gp_cs" ""
      return 0
    fi
    while IFS="$(printf '\t')" read -r o a b c d; do
      [ -n "$o" ] || continue
      case "$AXIS" in
        files) gp_key="$a"; gp_sub="Subject: ONE story file, $SUBJ/$a. Read it fully ($gp_rd)." ;;
        sections) gp_key="$c"; gp_sub="Your span: lines $a-$b of the REAL document $DOC (read that range of the real file, read-only; you may read the whole document for context, $gp_rd, but raise findings only on your span)." ;;
        subject) gp_key="$d"; gp_sub="Your span: lines $b-$c of $a, part $o of the subject (read that range read-only; you may read the whole file for context, $gp_rd, but raise findings only on your span)." ;;
      esac
      gp_key="${gp_key#"${gp_key%%[![:blank:]]*}"}"
      [ -n "$gp_key" ] || grb_die "--map $MAP row $o has no part key in the $AXIS axis's column; regenerate it with the axis's own --map" 3
      gp_add "$1-$o.brief" "$1" "_bmad-output/party-mode/s$SPRINT/$PSTEP-$1-$o.md" "$((10#$o))/$gp_k $gp_key" "$o" "$gp_full" "$gp_sub" "$((10#$o))"
    done < "$MAP"
  }
  # The seats whose bound definition is current (render-agent-definitions.sh --check exits 0): decided once per seat.
  gp_bound=""; gp_rad="$(dirname "${BASH_SOURCE[0]:-$0}")/render-agent-definitions.sh"
  if [ -x "$gp_rad" ]; then
    for gp_s in $gp_seats; do grb_rad_check "$gp_rad" "$gp_s" && gp_bound="$gp_bound $gp_s"; done
  fi
  # Cross members first: they go out first in wave 1.
  for gp_s in $gp_seats; do gp_pass "$gp_s" cross; done
  for gp_s in $gp_seats; do gp_pass "$gp_s" parts; done
  mkdir -p "$OUTD" || grb_die "cannot create $OUTD"
  grb_area_post "$OUTD"
  : > "$OUTD/members.tsv" || grb_die "cannot write $OUTD/members.tsv"
  gp_join="scripts/ai-dlc/wait-for-deliverable.sh --complete --since $PSINCE"; gp_pr=""
  i=0
  while [ "$i" -lt "$gp_cnt" ]; do
    printf '%s\n' "${GP_T[$i]}" > "$OUTD/${GP_N[$i]}"
    printf '%s\t%s\t%s\n' "${GP_R[$i]}" "$OUTD/${GP_N[$i]}" "${GP_D[$i]}" >> "$OUTD/members.tsv"
    gp_join="$gp_join ${GP_D[$i]}"
    case " $gp_bound " in *" ${GP_R[$i]} "*) ;; *) grb_contract ".claude/team-roles/${GP_R[$i]}.md"; gp_pr="$gp_pr$GRB_CL
" ;; esac
    gp_pr="${gp_pr}role: ${GP_R[$i]}
Brief: $OUTD/${GP_N[$i]}

"
    i=$((i + 1))
  done
  printf '%s\n' "$gp_join" > "$OUTD/join.cmd"
  echo "gen-round-briefs: wrote $gp_cnt party brief(s), members.tsv and join.cmd under $OUTD"
  echo "join: $gp_join"
  echo "dispatch prompts, one per member in members.tsv order:"
  printf '%s' "$gp_pr"
}

grb_main() {
set -u
LC_ALL=C; export LC_ALL

ROUND=""; AXIS=""; SPRINT=""; ART=""; PASS=""; SDIR=""; MAP=""; OUTD=""; ROLE=""; FOCUS=""; GATED=""; SUBJ=""; DOC=""; FIND=""
STEP=""; PRIOR=""; PLANF=""; PROCF=".claude/skills/ai-dlc/steps/_gate-procedures.md"
SDELIV=""; SFIND=""; SSUBJ=""; PSTEP=""; PSEATS=""; PCITED=""; PSINCE=""
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --round) ROUND="${2:-}"; shift 2 ;;
    --axis) AXIS="${2:-}"; shift 2 ;;
    --sprint) SPRINT="${2:-}"; shift 2 ;;
    --artifact) ART="${2:-}"; shift 2 ;;
    --pass) PASS="${2:-}"; shift 2 ;;
    --shard-dir) SDIR="${2:-}"; while :; do case "$SDIR" in ?*/) SDIR="${SDIR%/}" ;; *) break ;; esac; done; shift 2 ;;
    --map) MAP="${2:-}"; shift 2 ;;
    --out-dir) OUTD="${2:-}"; shift 2 ;;
    --role-file) ROLE="${2:-}"; shift 2 ;;
    --focus) FOCUS="${2:-}"; shift 2 ;;
    --gated) GATED="${2:-}"; shift 2 ;;
    --subject-dir) SUBJ="${2:-}"; shift 2 ;;
    --doc) DOC="${2:-}"; shift 2 ;;
    --findings-dir) FIND="${2:-}"; shift 2 ;;
    --step-label) STEP="${2:-}"; shift 2 ;;
    --plan-file) PLANF="${2:-}"; shift 2 ;;
    --procedures-file) PROCF="${2:-}"; shift 2 ;;
    --prior) PRIOR="$PRIOR
${2:-}"; shift 2 ;;
    --deliverable) SDELIV="${2:-}"; shift 2 ;;
    --findings) SFIND="${2:-}"; shift 2 ;;
    --subject) SSUBJ="$SSUBJ
${2:-}"; shift 2 ;;
    --step) PSTEP="${2:-}"; shift 2 ;;
    --seats) PSEATS="${2:-}"; shift 2 ;;
    --cited-paths) PCITED="${2:-}"; shift 2 ;;
    --since) PSINCE="${2:-}"; shift 2 ;;
    -h|--help) awk 'NR == 1 { next } !/^#/ { exit } { print }' "${BASH_SOURCE[0]:-$0}"; exit 0 ;;
    *) echo "gen-round-briefs: unknown argument '$1' (see --help)" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "gen-round-briefs: $1 needs a value" >&2; exit 2; }
done
grb_die() { echo "gen-round-briefs: $1" >&2; exit "${2:-2}"; }
[ "$ROUND" != repair-single ] || { grb_single; exit $?; }
[ "$ROUND" != party ] || { grb_party; exit $?; }
case "$ROUND" in review|elicitation) KIND=adv ;; repair) KIND=rep ;; *) grb_die "--round must be review, elicitation, repair, repair-single or party" ;; esac
case "$AXIS" in
  files|sections|subject) ;;
  *) grb_die "--axis must be files, sections or subject" ;;
esac
case "$SPRINT" in ''|*[!0-9]*) grb_die "--sprint <N> is required and numeric" ;; esac
if [ "$AXIS" = subject ] && [ "$ROUND" = elicitation ]; then
  [ "$PASS" = elicitation ] || grb_die "--pass elicitation is required for an elicitation round on the subject axis"
elif [ "$AXIS" = subject ] && [ "$KIND" = rep ]; then
  # The subject join's own pass set (join-remediator-shards.sh --subject --pass <M>|party|elicitation).
  case "$PASS" in party|elicitation) ;; ''|*[!0-9]*) grb_die "--pass <M>|party|elicitation is required on the subject axis (the join's --subject --pass set)" ;; esac
else
  case "$PASS" in ''|*[!0-9]*) grb_die "--pass <M> is required and numeric" ;; esac
fi
[ -n "$ART" ] && [ -n "$SDIR" ] && [ -n "$OUTD" ] || grb_die "--artifact, --shard-dir and --out-dir are required"
grb_sdir_ok
[ -n "$STEP" ] || { [ "$AXIS" = subject ] && STEP="requirements.md" || STEP="stories-test-strategy.md"; }
if [ "$KIND" = adv ] && [ "$AXIS" = subject ]; then
  if [ "$ROUND" = elicitation ]; then SDN=requirements-elicitation; SDA=an; else SDN="requirements-p$PASS"; SDA=a; fi
  [ "${SDIR##*/}" = "$SDN" ] || grb_die "--shard-dir '$SDIR' is not named $SDN; merge-adversarial-shards.sh --subject $SPRINT merges $SDA $ROUND round's shards from no other directory" 3
fi
if [ "$KIND" = rep ]; then
  if [ "$AXIS" = subject ]; then [ "$PASS" != party ] || grb_seat_round_check "${ART%-party}"
  else case "$ART" in ?*-party) grb_seat_round_check "${ART%-party}" ;; esac
  fi
fi
[ -f "$MAP" ] || grb_die "--map '$MAP' is not a file; pass the map merge-adversarial-shards.sh --map <shard dir> (files axis), partition-document.sh --map (sections axis) or partition-subject.sh --map (subject axis) printed"
[ -n "$ROLE" ] || { [ "$KIND" = adv ] && ROLE=".claude/team-roles/adversary.md" || ROLE=".claude/team-roles/remediator.md"; }
if [ "$KIND" = adv ]; then
  [ -f "$FOCUS" ] || grb_die "--focus FILE is required for a $ROUND round; write the round's declared focus to a file and pass it"
  [ -f "$ROLE" ] || grb_die "--role-file '$ROLE' is not a file; run from the project root, where .claude/team-roles/ resolves, or pass --role-file <path>"
  [ "$ROUND" != elicitation ] || [ -f "$PROCF" ] || grb_die "--procedures-file '$PROCF' is not a file; run from the project root, where .claude/skills/ai-dlc/steps/ resolves, or pass --procedures-file <path>"
else
  [ -d "$FIND" ] || grb_die "--findings-dir DIR is required for a repair round; pass the directory holding <ordinal>.txt finding tokens per shard"
fi
[ -z "$PLANF" ] || [ "$KIND" = rep ] || grb_die "--plan-file belongs to a repair round; drop it, or pass --round repair"
if [ "$AXIS" = files ]; then [ -d "$SUBJ" ] || grb_die "--subject-dir DIR is required on the files axis; pass the directory the map's basenames live in (stories/)"; elif [ "$AXIS" = sections ]; then [ -f "$DOC" ] || grb_die "--doc FILE is required on the sections axis; pass the document the map was partitioned from"; fi
# The subject axis's first run writes briefs the dispatch guard expands: judged before --out-dir is created.
[ "$AXIS" != subject ] || [ -n "$PLANF" ] || grb_area_pre "$OUTD"
# A review or elicitation round creates --out-dir only when its briefs are written, after the last refusal.
grb_mkout() { mkdir -p "$OUTD" || grb_die "cannot create $OUTD; pass an --out-dir under a writable directory"; }
[ "$KIND" = adv ] || grb_mkout
ROLE_NAME="${ROLE##*/}"; ROLE_NAME="${ROLE_NAME%.md}"
grb_role_sent "$ROLE" "$ROLE_NAME"
ADV_FULL=" FIRST read your full role contract: $ROLE (whole file, in consecutive \`offset\`/\`limit\` Read chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it."
REP_FULL=" FIRST action: Read $ROLE (whole file, consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit) and follow it exactly."
ADV_SENT=""; REP_SENT=""
if [ "$ROLE_SENT" -eq 1 ]; then ADV_SENT="$ADV_FULL"; REP_SENT="$REP_FULL"; fi
TAB="$(printf '\t')"; NL='
'

# The map: ordinals in file order, K = their count; ordinals must be unique.
ORD="$(awk -F'\t' 'NF >= 2 && $1 != "" && $1 !~ /^#/ { print $1 }' "$MAP")"
K="$(printf '%s\n' "$ORD" | grep -c .)" || K=0
[ "$K" -gt 0 ] || grb_die "--map $MAP has no row; regenerate it with merge-adversarial-shards.sh --map <shard dir>, partition-document.sh --map or partition-subject.sh --map" 3
dup="$(printf '%s\n' "$ORD" | sort | uniq -d | head -1)"
[ -z "$dup" ] || grb_die "--map $MAP repeats ordinal $dup; regenerate it with merge-adversarial-shards.sh --map <shard dir>, partition-document.sh --map or partition-subject.sh --map" 3
ALLORD="$(printf '%s\n' "$ORD" | paste -sd, - | sed 's/,/, /g')"
# SUBJECT AXIS REVIEW: the manifest above --shard-dir, its files (the `file:` rows of its REQUIREMENTS_SUBJECT block) and their
# shas. SMF is the manifest's physical path, SMR its project-relative one, SFL the files' paths, SNOT the notarization lines.
grb_subject() {
  gb_d="${SDIR%/shards/*}"
  SMF="$(cd "$gb_d" 2>/dev/null && pwd -P)/requirements-subject.md"
  [ -f "$gb_d/requirements-subject.md" ] || grb_die "no subject manifest at $gb_d/requirements-subject.md; the subject's first partition-subject.sh --map $SPRINT writes it" 3
  gb_in=0; gb_n=0; SFL=""
  while read -r gb_k gb_st gb_rel || [ -n "$gb_k" ]; do
    case "$gb_k $gb_st $gb_rel" in *"REQUIREMENTS_SUBJECT v1"*) gb_in=1; continue ;; *REQUIREMENTS_SUBJECT_END*) gb_in=0 ;; esac
    [ "$gb_in" -eq 1 ] && [ "$gb_k" = "file:" ] || continue
    GB_S[$gb_n]="$gb_st"; GB_R[$gb_n]="$gb_rel"; gb_n=$((gb_n + 1)); SFL="${SFL:+$SFL, }$gb_rel"
  done < "$SMF"
  [ "$gb_n" -gt 0 ] || grb_die "$SMF lists no subject file" 3
  gb_r="${SMF%/*}"
  while [ -n "$gb_r" ] && [ ! -f "$gb_r/${GB_R[0]}" ]; do gb_r="${gb_r%/*}"; done
  [ -n "$gb_r" ] || grb_die "no directory above $SMF holds ${GB_R[0]}, which it lists as a subject file" 3
  SMR="${SMF#"$gb_r"/}"
  set --; i=0
  while [ "$i" -lt "$gb_n" ]; do
    [ -f "$gb_r/${GB_R[$i]}" ] || grb_die "$SMF lists ${GB_R[$i]}, which is not a file under $gb_r" 3
    set -- "$@" "$gb_r/${GB_R[$i]}"; i=$((i + 1))
  done
  gb_m="$(dirname "${BASH_SOURCE[0]:-$0}")/merge-adversarial-shards.sh"
  [ -f "$gb_m" ] || grb_die "merge-adversarial-shards.sh is not installed beside gen-round-briefs.sh ($gb_m)" 3
  gb_sep="$(bash "$gb_m" --pair-sep 2>/dev/null)" || gb_sep="="
  [ "$gb_sep" = "@" ] || gb_sep="="
  if command -v shasum >/dev/null 2>&1; then gb_o="$(shasum -a 256 "$@")"; else gb_o="$(sha256sum "$@")"; fi || grb_die "cannot hash the subject files $SFL" 3
  gb_l=""; i=0
  while read -r gb_h _; do gb_l="$gb_l ${GB_S[$i]}$gb_sep${gb_h#\\}"; i=$((i + 1)); done <<GRB_SHAS
$gb_o
GRB_SHAS
  SNOT="Your provenance block notarizes the whole subject. Write these two lines in it exactly as they stand here, both values whole, whatever file your findings cite:
artifact: $SMR
artifact_sha:$gb_l"
}
# THE FULL MAP of a sections or subject review or elicitation round, from the partitioner the merge asks, once: K and the
# ordinals a cross finding may cite are its rows, and every --map row must be one of them.
grb_full_map() {
  if [ "$AXIS" = subject ]; then fm_p=partition-subject.sh; fm_w="the sprint $SPRINT requirements subject"; set -- --map "$SPRINT" --manifest "$SMF"
  else fm_p=partition-document.sh; fm_w="$DOC"; set -- --map "$DOC"; fi
  fm_b="$(dirname "${BASH_SOURCE[0]:-$0}")/$fm_p"
  [ -f "$fm_b" ] || grb_die "$fm_p is not installed beside gen-round-briefs.sh ($fm_b)" 3
  FULLM="$(bash "$fm_b" "$@")"; fm_x=$?
  [ "$fm_x" -ne 3 ] || grb_die "$fm_w does not partition (${FULLM%%"$NL"*}); it is reviewed by one adversary with \`shard: none (serial-document)\`, never by round briefs" 3
  [ "$fm_x" -eq 0 ] && [ -n "$FULLM" ] || grb_die "$fm_p --map gave no full map of $fm_w (exit $fm_x)" 3
  while IFS= read -r fm_l || [ -n "$fm_l" ]; do
    case "$fm_l" in ''|'#'*) continue ;; esac
    case "$NL$FULLM$NL" in *"$NL$fm_l$NL"*) ;; *) grb_die "--map $MAP row '$fm_l' is not a row of the full map $fm_p --map prints for $fm_w now; the map is of other bytes: regenerate it" 3 ;; esac
  done < "$MAP"
  K=0; ALLORD=""
  while IFS="$TAB" read -r o _; do K=$((K + 1)); ALLORD="${ALLORD:+$ALLORD, }$o"; done <<GRB_FULLM
$FULLM
GRB_FULLM
}
if [ "$KIND" = adv ] && [ "$AXIS" != files ]; then
  [ "$AXIS" != subject ] || grb_subject
  grb_full_map
fi
# The cross shard line's cover is POSITIONAL, 1..K (rule-28 <ordinals>); a files-axis derived map's own ordinals are not.
COVER=""; i=1
while [ "$i" -le "$K" ]; do COVER="${COVER:+$COVER, }$i"; i=$((i + 1)); done

PROV=""; METHOD=""
if [ "$KIND" = adv ]; then
  if [ "$ROUND" = elicitation ]; then PREG="elicitation"; PSRC="$PROCF"; else PREG="adversary-pass"; PSRC="$ROLE"; fi
  PROV="$(awk -v r="<!-- BEGIN GENERATED: provenance-block/$PREG " 'index($0, r) == 1 { on = 1 } on { print } /<!-- END GENERATED: provenance-block/ { if (on) exit }' "$PSRC")"
  case "$PROV" in *"SKILL_INVOCATION_PROVENANCE v1"*"<!-- END GENERATED"*) ;; *) grb_die "no generated provenance-block/$PREG region in $PSRC; reinstall ai-dlc, or render it with sync-taught-schema.sh" 3 ;; esac
  if [ "$ROUND" = elicitation ]; then
    ESKILL="$(printf '%s\n' "$PROV" | sed -n 's/^skill:[[:space:]]*\([^[:space:]#]*\).*/\1/p' | head -1)"
    [ -n "$ESKILL" ] || grb_die "the provenance-block/elicitation region in $PSRC names no skill; reinstall ai-dlc, or render it with sync-taught-schema.sh" 3
    # An absent skill file never refuses the round: the brief says what its member does then, and stderr names the remedy.
    ESKF=".claude/skills/$ESKILL/SKILL.md"; EMISS=""
    if [ ! -f "$ESKF" ]; then
      EMISS=" That file was missing when this brief was written: if it does not exist when you Read it, write in your deliverable that the skill file \`$ESKF\` is missing, record no findings, keep the provenance block below with zero counts (the join needs it; with that sentence in the deliverable it is not a forged block), close the deliverable as this brief says, and stop."
      echo "gen-round-briefs: WARNING: $ESKF is missing, so this elicitation round's members have no method to follow; install the $ESKILL skill before dispatching them" >&2
    fi
    METHOD="Method: Read \`$ESKF\` whole (consecutive \`offset\`/\`limit\` chunks of at most 16 KB), treat \`${ESKF%SKILL.md}\` as the skill root for the bare paths it names, and follow it, scoped to your part; it supplies the method. Record findings and edit nothing.$EMISS"
  fi
  FOCUS_TXT="$(cat "$FOCUS")"
  [ "$AXIS" != subject ] || [ -z "$GATED" ] || [ -f "$GATED" ] || grb_die "--gated '$GATED' is not a file"
  GATED_TXT=""; [ -z "$GATED" ] || GATED_TXT="$(cat "$GATED")"
fi

if [ "$ROUND" = elicitation ]; then HDR="elicitation"; else HDR="convergence"; fi
SUBJ_LABEL="$ART"; STEPWORD="$HDR"
PRIORBLK=""; PRIORHEAD="Pass $PASS reviews the REPAIR, not the document again. "; [ "$PASS" != elicitation ] || PRIORHEAD=""
[ -z "$PRIOR" ] || PRIORBLK="${PRIORHEAD}Read these prior records first:$PRIOR"
# A files-axis PART shard of a later pass reviews its story WHOLE when the story is unchanged since the previous pass.
# The previous pass record is taken from the --prior paths themselves: the one whose basename is *-adversarial-p<k>.md
# with the highest k below --pass (the engine's predecessor is the highest existing k < M, never literal M-1). With no
# such prior there is no sentence.
PREDREC=""; PREDK=-1
[ "$AXIS" != files ] || while IFS= read -r grb_p; do
  grb_b="${grb_p##*/}"
  case "$grb_b" in *-adversarial-p*.md) ;; *) continue ;; esac
  grb_k="${grb_b##*-adversarial-p}"; grb_k="${grb_k%.md}"
  case "$grb_k" in ''|*[!0-9]*) continue ;; esac
  if [ $((10#$grb_k)) -lt $((10#$PASS)) ] && [ $((10#$grb_k)) -gt "$PREDK" ]; then PREDK=$((10#$grb_k)); PREDREC="$grb_p"; fi
done <<GRB_PRIOR
$PRIOR
GRB_PRIOR
WHOLEBLK=""
[ -z "$PREDREC" ] || WHOLEBLK="Your story is reviewed WHOLE, not only the repair, when it is unchanged since the previous pass. Decide it this way: read the previous pass record \`$PREDREC\` (one of the prior records above) and its \`artifact_sha:\` line, a list of \`<stem>@<sha>\` or \`<stem>=<sha>\` pairs; take the pair whose \`<stem>\` is your story file's basename without \`.md\`; run \`shasum -a 256 <your story file>\` as one read-only Bash call. When the two shas match, the story is unchanged: review the WHOLE story, not only the repair. When they differ, or your stem has no pair, review the repair."

# Every brief of a run is built in memory (BR_O its name, BR_T its text) and every refusal is judged before the first one is
# written: a refused run writes no brief and no join.cmd.
n=0; RD="$SDIR"
# The closing --mark passes the shard's KEY, $1, never the `shard:` value: a heading on a shell line is shell syntax.
grb_adv_add() { # $1 ordinal-or-cross, $2 shard value, $3 subject text
  aa_b="Deliverable: $SDIR/$1.md${NL}shard: $2${NL}role: $ROLE_NAME$NL$NL$3$NL${NL}Review focus: $FOCUS_TXT"
  [ -z "$PRIORBLK" ] || aa_b="$aa_b$NL$NL$PRIORBLK"
  [ -z "$PRIORBLK" ] || [ -z "$WHOLEBLK" ] || [ "$1" = cross ] || aa_b="$aa_b$NL$NL$WHOLEBLK"
  [ -z "$GATED_TXT" ] || aa_b="$aa_b$NL$NL$GATED_TXT"
  aa_b="$aa_b

Record shape: the merge's grammar is the contract (\`merge-adversarial-shards.sh\` header: FINDING GRAMMAR and THE FINDING ID). Write the header EARLY: the title line, the \`shard:\` line, then the provenance block without its \`verdict:\` value. Each finding is a \`### \` heading inside \`## Findings\` with an UPPERCASE severity word; on the convergence axis each CRITICAL or MAJOR finding carries its id. You are a SHARD: write the literal \`NOT_ACCESSIBLE\` for tool_use_id, \`mode: subagent\`, \`lead_role: $STEP\`; delete each line's trailing \` #\` comment because the merge reads every value literally. Fill \`invoked_at\` with the real UTC time and the counts truthfully.

$PROV

Write the deliverable with Write or Edit, never Bash. Once you have finished, and only then, close with ONE Bash call: \`scripts/ai-dlc/wait-for-deliverable.sh --mark $SDIR/$1.md $STEPWORD adversary $1 findings=<n>\` where <n> is the number of \`### \` findings you wrote."
  aa_l="You are an AI/DLC ADVERSARIAL $ROUND shard for sprint $SPRINT's $SUBJ_LABEL ($AXIS axis, pass $PASS).$ADV_SENT"
  # A brief whose embedded text names a `team-roles/` path keeps the role-file sentence: the dispatch guard binds the FIRST such
  # path in the prompt, so the brief's own sentence must come first.
  [ "$ROLE_SENT" -eq 1 ] || case "$aa_b" in *team-roles/*) aa_l="$aa_l$ADV_FULL" ;; esac
  aa_t="$aa_l$NL$NL${METHOD:+$METHOD$NL$NL}$aa_b"
  [ "$AXIS" != subject ] || grb_size_ok "$1.brief" "$aa_t" "shorten the --focus or --gated text, or pass fewer --prior records"
  BR_O[$n]="$1"; BR_T[$n]="$aa_t"; n=$((n + 1))
}

# ONE OWNER PER FINDING: a cross.txt token must not also sit in a part's <ordinal>.txt (compared by `<file>.md#<id>`), or
# a part remediator and the lane or fan-in both repair it. Both runs judge it.
if [ "$KIND" = rep ] && [ -s "$FIND/cross.txt" ]; then
  XDUP=""
  for o in $ORD; do
    [ -s "$FIND/$o.txt" ] || continue
    while IFS= read -r ln; do
      tok="${ln%% *}"; tb="${tok##*/}"; [ -n "$tb" ] || continue
      c="$(sed 's/ .*//; s@.*/@@' "$FIND/$o.txt" | grep -cxF -- "$tb")" || c=0
      [ "$c" -eq 0 ] || XDUP="${XDUP}${XDUP:+; }$tok in $o.txt"
    done < "$FIND/cross.txt"
  done
  XFIX="delete it from the part's file"
  [ -z "$PLANF" ] || XFIX="delete the token from the part's file, or from cross.txt if the part already repaired it"
  [ -z "$XDUP" ] || grb_die "a cross.txt finding is also listed in a part's findings file: $XDUP; a cross finding is routed to one lane or the fan-in, never to a part: $XFIX" 3
fi

if [ -n "$PLANF" ]; then
  # The CROSS NOTE for the lane and fan-in briefs: name, pass and path copied from the parallel join's plan, never inferred.
  [ -f "$PLANF" ] || grb_die "--plan-file '$PLANF' is not a file; pass the PLAN-FILE: path the parallel join printed (<shard dir>/.join-plan)"
  LA="$(awk '$1 == "LANE-ARTIFACT:" && $3 == "--pass" && NF == 4 { print $2 " " $4; exit }' "$PLANF")"
  [ -n "$LA" ] || grb_die "--plan-file $PLANF has no 'LANE-ARTIFACT: <name> --pass <M>' line (a lane round's own join or a record-mode join opens no lane round)" 3
  LNAME="${LA% *}"; LPASS="${LA#* }"
  case "$LPASS" in ''|*[!0-9]*) grb_die "--plan-file $PLANF: LANE-ARTIFACT pass '$LPASS' is not numeric; pass the .join-plan the parallel join wrote, unedited" 3 ;; esac
  LPATH="$(awk '$1 == "LANE-ARTIFACT-PATH:" { print $2; exit }' "$PLANF")"
  [ -s "$FIND/cross.txt" ] || grb_die "no cross shard findings: $FIND/cross.txt is absent or empty; a round with no cross findings needs no --plan-file run" 3
  # EXACTLY ONE OWNER: every cross.txt token must be the key of exactly one CROSS item of the plan (a LANE-ITEM or a FANIN line),
  # compared by `<file>.md#<id>` so a bare route key and a path-qualified token are one finding.
  OWN="$(awk '$1 == "LANE-ITEM:" && $3 == "CROSS:" { print $4 } $1 == "FANIN:" && $2 == "CROSS:" { print $3 }' "$PLANF" | sed 's@.*/@@')"
  BADOWN=""
  while IFS= read -r ln; do
    tok="${ln%% *}"; [ -n "$tok" ] || continue
    tb="${tok##*/}"
    c="$(printf '%s\n' "$OWN" | grep -cxF -- "$tb")" || c=0
    [ "$c" -eq 1 ] || BADOWN="${BADOWN}${BADOWN:+; }$tok has $c owner line(s)"
  done < "$FIND/cross.txt"
  [ -z "$BADOWN" ] || grb_die "--plan-file $PLANF: a cross finding needs exactly one CROSS item in the plan (a LANE-ITEM or FANIN line): $BADOWN; the route file the first run wrote was overwritten or deleted before the join: re-run the FIRST gen-round-briefs run (without --plan-file) and the join, or brief each cross finding by hand as _gate-procedures.md 'Adversarial repair dispatch' says for a lead-written route file" 3
  # The lane join is printed only for a plan that lists a lane item: a plan of itemless LANE: lines names no lane part to join.
  LITEM="$(awk '$1 == "LANE-ITEM:" { print 1; exit }' "$PLANF")"
  if [ -n "$LITEM" ]; then STALE_WHO="the bytes from BEFORE the parallel part repairs, and the lane remediators' edits come after those: they are two rounds of edits stale"
  else STALE_WHO="the bytes from BEFORE the parallel part repairs: they are at least one round of edits stale (the plan lists no lane item)"; fi
  {
    echo "CROSS NOTE of the AI/DLC $ART repair (sprint $SPRINT, $AXIS axis, pass $LPASS): append this text to the brief of every lane remediator and of the fan-in remediator whose plan lines carry a \`CROSS:\` item. The plan line owns each cross finding; no cross.md repair deliverable exists and no separate agent writes one (each token's source is the adversary pass's cross shard record, \`shards/<stem>-p<M>/cross.md\`, the token's directory)."
    echo
    echo "Each \`CROSS:\` item's key is a finding token \`<file>#<id>\`; read its full text in its source file (in \`offset\`/\`limit\` chunks of at most 16 KB, halving the limit when one is refused for size). These cross findings are listed in $FIND/cross.txt:"
    cat "$FIND/cross.txt"
    echo
    echo "The cross findings were written against $STALE_WHO. Before applying a CROSS item, run \`scripts/ai-dlc/validate-artifact-derivations.sh\` on each source file from the project root and re-derive every finding it reports STALE; re-read every finding's cited text in the current files before editing on it."
    echo "Each entry you write for a CROSS item carries a \`source:\` line naming that finding's token, so the join's CROSS-OPEN report closes it."
  } > "$OUTD/cross.brief"
  echo "gen-round-briefs: wrote cross.brief (the CROSS NOTE for the lane and fan-in briefs of the round $LNAME --pass $LPASS) under $OUTD"
  [ -z "$LITEM" ] || echo "lane join: scripts/ai-dlc/round-run.sh join -- --sprint $SPRINT --artifact $LNAME --pass $LPASS --artifact-path ${LPATH:-<LANE-ARTIFACT-PATH>} --since <ISO> --until <ISO>"
  exit 0
fi

PATHS=""
if [ "$KIND" = adv ]; then
  while IFS="$TAB" read -r o a b c d || [ -n "$o" ]; do
    case "$o" in ''|'#'*) continue ;; esac
    if [ "$AXIS" = files ]; then
      grb_adv_add "$o" "$o/$K $a" "Subject: ONE story file, $SUBJ/$a. Read it fully (in one Read; a file over 16 KB in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit), plus the locked-requirements block and the sources it cites. Cite ONLY your own ordinal in \`stories:\` lines; cross-story defects are the cross shard's job."
    elif [ "$AXIS" = subject ]; then
      # Column 5 is `<stem> <heading>`, the part key as the map spells it.
      if [ "${d#* }" = "(whole file)" ]; then AS="Your part: the WHOLE file $a, lines $b-$c, part $o of the requirements subject"; else AS="Your span: lines $b-$c of the REAL file $a, part $o of the requirements subject"; fi
      grb_adv_add "$o" "$o/$K $d" "$AS (read that range of the real file, read-only, never a copy, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit; you may read the subject's files whole for context, but raise findings only on your span). Every finding carries exactly one \`sections:\` line citing ONLY your own ordinal ($o).$NL$NL$SNOT"
    else
      grb_adv_add "$o" "$o/$K $c" "Your span: lines $a-$b of the REAL document $DOC (read that range of the real file, read-only, never a copy; you may read the whole document for context, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit, but raise findings only on your span). Every finding carries exactly one \`sections:\` line citing ONLY your own ordinal ($o)."
    fi
  done < "$MAP"
  if [ "$AXIS" = files ]; then CS="Subject: EVERY story file under $SUBJ (the whole map). Read them all (each in one Read; a file over 16 KB in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit). Raise cross-story defects only; every finding carries one \`stories:\` line citing two or more of the map ordinals ($ALLORD)."
  elif [ "$AXIS" = subject ]; then CS="Subject: the whole requirements subject, every file of it: $SFL (read each whole and read-only, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit). Raise cross-part defects only, within one file or across files; every finding carries one \`sections:\` line citing two or more of the map ordinals ($ALLORD).
The map ($K parts; ordinal, file, first line, last line, part):
$FULLM

$SNOT"
  else CS="Subject: the whole document $DOC (read it in consecutive \`offset\`/\`limit\` chunks of at most 16 KB through its last line, and when a chunk is refused for size, halve its limit). Raise cross-section defects only; every finding carries one \`sections:\` line citing two or more of the map ordinals ($ALLORD)."; fi
  grb_adv_add cross "cross/$K g1/1 $COVER" "$CS"
  FLAG="--shard-header $HDR"
else
  grb_step_of "$SDIR"; RSTEP="$GRB_STEP"
  grb_rep_add() { # $1 ordinal, $2 shard value, $3 part text, $4 closing text; reads $FIND/$1.txt and RGATED
    ra_f=""; IFS= read -r -d '' ra_f < "$FIND/$1.txt" || true
    while :; do case "$ra_f" in *"$NL") ra_f="${ra_f%"$NL"}" ;; *) break ;; esac; done
    ra_b="Deliverable: $RD/$1.md${NL}shard: $2${NL}role: $ROLE_NAME${NL}${NL}$3${NL}$ra_f"
    [ -z "$RGATED" ] || ra_b="$ra_b${NL}${NL}$RGATED"
    ra_b="$ra_b${NL}${NL}$4"
    ra_l="You are one shard of the AI/DLC $ART repair (sprint $SPRINT, $AXIS axis, pass $PASS).$REP_SENT"
    # The role-file sentence follows grb_adv_add's rule: kept in a brief whose own text names a team-roles/ path.
    [ "$ROLE_SENT" -eq 1 ] || case "$ra_b" in *team-roles/*) ra_l="$ra_l$REP_FULL" ;; esac
    ra_t="$ra_l${NL}${NL}$ra_b"
    [ "$AXIS" != subject ] || grb_size_ok "$1.brief" "$ra_t" "shorten the --gated text, or route some of this part's findings to the serial remediator"
    BR_O[$n]="$1"; BR_T[$n]="$ra_t"; n=$((n + 1))
  }
  RGATED=""
  if [ "$AXIS" = subject ]; then
    # THE SUBJECT AXIS: every row comes from <shard dir>/.subject, the record partition-subject.sh --split wrote and the
    # subject join reads; the section copy's path is its column 7, never computed (copies are named by a per-file ordinal).
    SREC="$RD/.subject"
    SPLITFIX="run scripts/ai-dlc/partition-subject.sh --split $SPRINT $RD --base <base sha> --expect-sha \"<stem>=<sha> ...\" (_gate-procedures.md \"Shard the requirements subject's repair\" step 1), then rerun"
    [ -f "$SREC" ] || grb_die "no subject split record at $SREC; $SPLITFIX" 3
    SROWS=""; SKEY=""; MKEY=""
    while IFS="$TAB" read -r kw so sst sf sa sz ssec sh; do
      [ "$kw" = part ] || continue
      SROWS="$SROWS$so$TAB$sst$TAB$sf$TAB$sa$TAB$sz$TAB$ssec$TAB$sh$NL"; SKEY="$SKEY$so$TAB$sf$TAB$sa$TAB$sz$NL"
    done < "$SREC"
    # Five fields: a subject map row is <ordinal> <file> <first> <last> <stem heading>.
    while IFS="$TAB" read -r o a b c d; do
      [ -n "$o" ] || continue
      MKEY="$MKEY$o$TAB$a$TAB$b$TAB$c$NL"
    done < "$MAP"
    [ "$MKEY" = "$SKEY" ] || grb_die "--map $MAP and $SREC disagree on the parts (ordinal, file, first line, last line, row for row); the map is not of the split bytes: pass the map partition-subject.sh --map $SPRINT printed for the pass being repaired, or re-split" 3
    BADF=""
    for f in "$FIND"/*.txt; do
      [ -e "$f" ] || continue
      fb="${f##*/}"; fb="${fb%.txt}"
      [ "$fb" != cross ] || continue
      case "$NL$ORD$NL" in *"$NL$fb$NL"*) ;; *) BADF="${BADF:+$BADF, }$fb.txt" ;; esac
    done
    [ -z "$BADF" ] || grb_die "$FIND holds $BADF, named by no map ordinal ($ALLORD, spelled as the map pads them); rename each to its part's <ordinal>.txt, or move a cross-part finding to cross.txt" 3
    if [ -n "$GATED" ]; then
      [ -f "$GATED" ] || grb_die "--gated '$GATED' is not a file"
      IFS= read -r -d '' RGATED < "$GATED" || true
      while :; do case "$RGATED" in *"$NL") RGATED="${RGATED%"$NL"}" ;; *) break ;; esac; done
    fi
    while IFS="$TAB" read -r o st f a z sec h; do
      [ -n "$o" ] || continue
      [ "$sec" = - ] || [ -f "$sec" ] || grb_die "part $o's section copy $sec ($SREC column 7) is not on disk; the split is incomplete or was moved: $SPLITFIX" 3
      [ -s "$FIND/$o.txt" ] || continue
      grb_mark_close "$RD/$o.md" "$RSTEP" "$o"
      cc=""; [ "$st" != prd ] || { grb_cap_clause escalate; cc="$NL$GRB_CC"; }
      if [ "$st" = SPEC ]; then
        sd="${f%/*}"; [ "$sd" != "$f" ] || sd=.
        [ -f "$sd/.memlog.md" ] || grb_die "the SPEC part $o ($f) has no $sd/.memlog.md beside it; a SPEC part repairs through its memlog and re-renders, so restore the memlog, or repair the SPEC through one serial remediator" 3
        grb_render_clause "$sd" "$PASS" --mark
        grb_rep_add "$o" "$o/$K SPEC (whole file)" "$GRB_RC Every \`edit:\` line for a SPEC fix cites \`$sd/.memlog.md\`. Cite \`$sd/SPEC.md\` on an \`edit:\` line exactly when you re-rendered it in this dispatch, and never otherwise. Append to \`.memlog.md\` with Edit and write \`SPEC.md\` with Write, never through Bash or a script.$NL$NL$GRB_FIND_HEAD" "Edit with Write or Edit, never Bash. Write your repair record to the deliverable path.$NL$GRB_MC"
      elif [ "$sec" = - ]; then
        grb_rep_add "$o" "$o/$K $st (whole file)" "Your part: the WHOLE file $f, edited in place (a whole-file part: no section copy). Every \`edit:\` line cites it by that path.$cc$NL$NL$GRB_FIND_HEAD" "Edit with Write or Edit, never Bash. Write your repair record to the deliverable path.$NL$GRB_MC"
      else
        grb_section_part "$f" "$a" "$z" "$sec"
        grb_rep_add "$o" "$o/$K $st $h" "$GRB_SP$cc$NL$NL$GRB_FIND_HEAD" "Edit with Write or Edit, never Bash. Write your repair record to the deliverable path.$NL$GRB_MC"
      fi
    done <<GRB_SROWS
$SROWS
GRB_SROWS
  else
    SECM=""
    if [ "$AXIS" = sections ]; then
      # A section part edits only its copy from the split: rows joined to <shard dir>/sections/.manifest by the exact ordinal.
      MF="$SDIR/sections/.manifest"
      SPLITFIX="run scripts/ai-dlc/partition-document.sh --split $DOC $SDIR --expect-sha <artifact_sha> (the sha the pass being repaired reviewed), then rerun"
      [ -f "$MF" ] || grb_die "no section split at $MF; $SPLITFIX" 3
      while IFS="$TAB" read -r kw mo mf ml mh; do [ "$kw" != part ] || SECM="$SECM$mo$TAB$mf$TAB$ml$NL"; done < "$MF"
    fi
    while IFS="$TAB" read -r o a b c; do
      [ -n "$o" ] || continue
      [ -s "$FIND/$o.txt" ] || continue
      grb_mark_close "$SDIR/$o.md" "$RSTEP" "$o"
      if [ "$AXIS" = files ]; then
        grb_rep_add "$o" "$o/$K $a" "Subject: ONE story file, $SUBJ/$a. $GRB_FIND_HEAD" "Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path.$NL$GRB_MC"
      else
        sf=""; sl=""
        while IFS="$TAB" read -r mo mf ml; do [ "$mo" = "$o" ] && { sf="$mf"; sl="$ml"; break; }; done <<GRB_SECM
$SECM
GRB_SECM
        [ -n "$sf" ] || grb_die "$MF has no part row for map ordinal $o (joined by the exact ordinal string); the map and the split differ: $SPLITFIX" 3
        [ "$sf-$sl" = "$a-$b" ] || grb_die "map ordinal $o spans lines $a-$b but $MF records $sf-$sl; the map and the split are not of the same bytes: $SPLITFIX" 3
        [ -f "$SDIR/sections/$o.md" ] || grb_die "the section file $SDIR/sections/$o.md of map ordinal $o is not on disk: $SPLITFIX" 3
        grb_section_part "$DOC" "$sf" "$sl" "$SDIR/sections/$o.md"
        grb_rep_add "$o" "$o/$K $c" "$GRB_SP$NL$NL$GRB_FIND_HEAD" "Edit with Write or Edit, never Bash. Write your repair record to the deliverable path.$NL$GRB_MC"
      fi
    done < "$MAP"
  fi
  [ "$n" -gt 0 ] || grb_die "no shard has a findings file under $FIND; write <ordinal>.txt for each shard with findings, then rerun" 3
  FLAG=""
fi
[ "$KIND" = rep ] || grb_mkout
[ "$AXIS" != subject ] || grb_area_post "$OUTD"
i=0
while [ "$i" -lt "$n" ]; do
  printf '%s\n' "${BR_T[$i]}" > "$OUTD/${BR_O[$i]}.brief"
  PATHS="$PATHS $RD/${BR_O[$i]}.md"; i=$((i + 1))
done
if [ "$KIND" = rep ]; then
  if [ -s "$FIND/cross.txt" ]; then
    # The cross findings are never a part of this join: each becomes a `serial` row of the route file (join header 4d) with files `-`
    # unless the lead's own row already names the finding, so the join deals it to exactly one lane or to the fan-in.
    RF="$SDIR/.findings-partition"; RADD=0
    mkdir -p "$SDIR" || grb_die "cannot create $SDIR; pass a --shard-dir under a writable directory" 2
    if [ -f "$RF" ]; then [ "$(sed -n 1p "$RF")" = "# findings-partition v1" ] || grb_die "$RF exists and is not a findings-partition v1 file; its first line must read '# findings-partition v1'; fix the route file's header, or move it aside and rerun" 3
    else printf '# findings-partition v1\n' > "$RF" || grb_die "cannot write $RF; make --shard-dir writable and rerun" 2; fi
    while IFS= read -r ln; do
      tok="${ln%% *}"; [ -n "$tok" ] || continue
      tb="${tok##*/}"
      c="$(awk -F'\t' '$1 == "serial" { print $2 }' "$RF" | sed 's@.*/@@' | grep -cxF -- "$tb")" || c=0
      [ "$c" -eq 0 ] || continue
      printf 'serial\t%s\t-\n' "$tok" >> "$RF"; RADD=$((RADD + 1))
    done < "$FIND/cross.txt"
    echo "cross: $FIND/cross.txt is routed through $RF ($RADD row(s) added, files -); after this join prints PLAN-FILE, run again with --plan-file $SDIR/.join-plan"
  fi
fi

JOIN="scripts/ai-dlc/wait-for-deliverable.sh --complete${FLAG:+ $FLAG}$PATHS"
printf '%s\n' "$JOIN" > "$OUTD/join.cmd"
echo "gen-round-briefs: wrote $(ls "$OUTD"/*.brief | wc -l | tr -d ' ') brief(s) under $OUTD"
echo "join: $JOIN"
echo "dispatch prompts, one per brief:"
i=0
while [ "$i" -lt "$n" ]; do
  grb_prompt "$OUTD/${BR_O[$i]}.brief" "$(( ${#BR_T[$i]} + 1 ))" "$ROLE" "$ROLE_NAME"; i=$((i + 1))
done
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
grb_main "$@"
