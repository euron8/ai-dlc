# gate_adjudication.py -- every decision validate-gate-adjudication.sh makes. The shell
# script parses the CLI, resolves the schema, map and siblings, exports the GA_* values, and
# runs this file with the same argv the heredoc it replaces received. Importable: the
# top-level flow is main(), and the functions are module attributes.
import calendar
import fnmatch
import glob
import hashlib
import json
import os
import re
import shlex
import subprocess
import sys
import time


# ---------------------------------------------------------------- derive the escalated set
# Optional per-gate-type override: `adjudication_by_gate: {<gate_type>: <class>}` on a check entry.
# `adjudication` is the class for every gate type not named. cid -> [(gate_type, class)] in file order.
BY_GATE = {}


def parse_map(path):
    """Regex block-parse enforcement-map.yaml's `checks:` section (no PyYAML). Returns a list
    of (check_id, adjudication, [gate_types]) in file order, and the id of any check whose
    adjudication value is outside the closed class set."""
    checks = []
    in_checks = False
    cur_id = None
    cur_adj = None
    cur_gts = None
    BY_GATE.clear()
    CARRY_BY_GATE.clear()
    READ_ROOTS.clear()
    CARRY_EXCLUDE[:] = []
    in_roots = False

    def flush():
        if cur_id is not None:
            checks.append((cur_id, cur_adj, cur_gts if cur_gts is not None else []))

    with open(path, "r", encoding="utf-8") as fh:
        for raw in fh:
            line = raw.rstrip("\n")
            if re.match(r"^checks:\s*$", line):
                in_checks = True
                continue
            if re.match(r"^non_catalog_units:\s*$", line):
                flush()
                in_checks = False
                cur_id = None
                break
            m = re.match(r"^carry_exclude:\s*\[(.*)\]\s*$", line)
            if m:
                CARRY_EXCLUDE[:] = [t.strip().strip("\"'") for t in m.group(1).split(",") if t.strip()]
                in_roots = False
                continue
            if re.match(r"^read_roots:\s*$", line):
                in_roots = True
                continue
            if in_roots:
                m = re.match(r"^  ([A-Za-z0-9_-]+):\s*\[(.*)\]\s*$", line)
                if m:
                    READ_ROOTS[m.group(1)] = [t.strip().strip("\"'") for t in m.group(2).split(",") if t.strip()]
                    continue
                if line.strip() and not line.startswith("#"):
                    in_roots = False
            if not in_checks:
                continue
            m = re.match(r'^  - id:\s*"?([^"\n]+?)"?\s*$', line)
            if m:
                flush()
                cur_id = m.group(1)
                cur_adj = None
                cur_gts = None
                continue
            m = re.match(r"^    adjudication:\s*([A-Za-z0-9_]+)", line)
            if m and cur_id is not None:
                cur_adj = m.group(1)
                continue
            m = re.match(r"^    adjudication_by_gate:\s*\{(.*)\}\s*$", line)
            if m and cur_id is not None:
                BY_GATE[cur_id] = [tuple(x.strip().strip("\"'") for x in kv.split(":", 1))
                                   for kv in m.group(1).split(",") if kv.strip()]
                continue
            m = re.match(r"^    carry_by_gate:\s*\[(.*)\]\s*$", line)
            if m and cur_id is not None:
                CARRY_BY_GATE[cur_id] = [t.strip() for t in m.group(1).split(",") if t.strip()]
                continue
            m = re.match(r"^    gate_types:\s*\[(.*)\]\s*$", line)
            if m and cur_id is not None:
                cur_gts = [t.strip() for t in m.group(1).split(",") if t.strip()]
                continue
        else:
            flush()
    return checks


def escalated_for(gt):
    out = []
    for cid, adj, gts in checks:
        for k, v in BY_GATE.get(cid, []):
            if k == gt:
                adj = v
        if adj != ESCALATED_CLASS:
            continue
        if gt in gts or "universal" in gts:
            out.append(cid)
    return out


# ------------------------------------------------------------------ the stall rung (--series)
# Dispatched BEFORE escalated_for(): a series scan spans passes and has no single gate_type to
# derive an escalated set against. Coverage was already adjudicated per pass, at the pass; what
# this reads is the shape ACROSS passes, which no single verdict can see.
#
# It is dispatched AFTER the map enum guard on purpose, so a map with an unknown adjudication
# value exits 2 here too. This mode does not consume the derived set, but a corpus adjudicated
# against a broken taxonomy is a corpus whose FAILs may be missing checks nobody judged, and a
# run computed over it would be short. Fail closed rather than count it.
# --- THE WAIVER JOIN, one definition for Check 26's carve-out and for the stall rung ---------
# rules.waiver_id: a FAIL_WAIVED's waiver_id, trailing whitespace stripped, equals the header key
# of a row the sibling's `--waivers` listed (first row wins); the entry's header carries the
# verdict's sprint as `S<N>` (the `-s<N>-` of gate_series_id, S40 never matching 401); and the
# entry is OVERRIDDEN, or SUPPRESSED naming this check in this catalog. Whether the rows were
# CITE-VERIFIED is the caller's business: Check 26 hands in verified rows, the rung does not
# verify. The sprint grammar is the one validate-escalation-resolution.sh applies to its
# current-sprint scope (its RECORDS awk: header ~ "[Ss]<N>([^0-9]|$)"); not single-sourced with
# it, that one is awk in a different program.
def load_waivers(raw):
    out = {}
    # "\n"-only split, matching the remediation guard's split of the same rows: splitlines() also breaks on U+2028/U+2029, \x1c-\x1e, \x85, \x0b, \x0c inside a header.
    for line in raw.split("\n"):
        parts = line.split("\t", 5)
        if len(parts) < 6:
            continue
        w_status, w_cat, w_cid, _exp, _auth, w_key = parts
        out.setdefault(w_key.rstrip(), (w_status, w_cat or "core", w_cid))
    return out


def verdict_sprint(V):
    m = re.search(r"-s([0-9]+)-", str(V.get("gate_series_id", "")))
    return m.group(1) if m else None


def waiver_sprint_ok(wid, vsprint):
    return vsprint is not None and re.search(r"[Ss]%s(?![0-9])" % vsprint, wid) is not None


def waiver_covers(w, wid, vsprint, catalog, cid):
    return bool(w) and waiver_sprint_ok(wid, vsprint) and (
        w[0] == "OVERRIDDEN" or (w[0] == "SUPPRESSED" and (w[1], w[2]) == (catalog, cid)))


def run_series():
    # THE THRESHOLD IS A HARD CONSTANT, and deliberately not a schema field or an env var.
    # K is the one dial that turns this rung off: set it to 99 and a stalled gate reports
    # clean forever. A tunable threshold is an opt-out shipped inside the mechanism, which is
    # the defect class this whole release exists to remove — so it is not consumer-editable,
    # exactly like arm E's STALL_THRESHOLD in validate-adversarial-convergence.sh. The WHY,
    # with the backtest, is in this file's header. Shape lives in the schema; the number that
    # decides whether a stall is visible does not.
    K = 3
    # The waiving entries the shell prelude asked the sibling for: only when a verdict in scope
    # carries FAIL_WAIVED, never cite-verified here. Empty means no FAIL_WAIVED can resolve.
    series_waivers = load_waivers(os.environ.get("GA_SERIES_WAIVERS", ""))
    # --sprint <N>: the shell prelude validated the form and exports it; empty means UNSCOPED, and
    # an unscoped run is byte-identical to the mode before the flag existed. Scoping is by
    # verdict_sprint() alone, the one definition of a verdict's sprint (the waiver join uses it).
    # It narrows GROUPING only: which passes enter `series`. Three things it never narrows --
    #   F1  the legacy stripped-id reference point is the first pass of EVERY well-formed series
    #       of the gate_type, out-of-scope sprints included (ref_extra below), exactly as unscoped;
    #   F2  a legacy verdict whose nonce cannot be placed is exempt only when its generated_at
    #       sorts strictly before that same reference point; otherwise it stays a nonce defect;
    #   F3  a series id carrying no -s<N>- cannot be placed in a sprint, so it is a DEFECT and is
    #       never scoped out.
    sprint = os.environ.get("GA_SERIES_SPRINT", "") or None
    ref_extra = []          # (gate_type, nonce) of well-formed OUT-OF-SCOPE series passes (F1)
    out_series = 0          # series-carrying verdicts of another sprint
    unplaceable_legacy = []  # (path, gate_type, nonce, generated_at) awaiting the F2 decision

    # --- collect ---
    files = []
    for p in series_paths:
        if os.path.isdir(p):
            for dirpath, _, names in os.walk(p):
                for n in sorted(names):
                    if n.endswith(".json"):
                        files.append(os.path.join(dirpath, n))
        elif os.path.isfile(p):
            files.append(p)
        else:
            # An unreadable path is not an empty series. A typo'd directory that scanned zero
            # files and exited 0 is the canonical check-that-cannot-fire.
            sys.stderr.write(
                f"VALIDATE-GATE-ADJUDICATION: FAIL — --series path does not exist: {p}\n"
                "  A path that cannot be read is not a series with no stalls.\n"
            )
            sys.exit(2)
    files = sorted(set(files))

    passes = []      # (series_id, gate_type, gate_nonce, path, {check_id: verdict})
    legacy = []      # (path, gate_type, gate_nonce) — verdicts predating gate_series_id
    defects = []
    placed_sids = set()
    incomplete_sids = set()   # series that lost a pass to a malformed nonce
    for path in files:
        try:
            with open(path, "r", encoding="utf-8") as fh:
                V = json.load(fh)
        except (ValueError, OSError) as exc:
            sys.stderr.write(
                f"VALIDATE-GATE-ADJUDICATION: FAIL — {path} is not parseable JSON ({exc}). "
                "MALFORMED == ABSENT: an unreadable verdict in a series is a pass this rung "
                "cannot count, so it blocks rather than counting a shorter run.\n"
            )
            sys.exit(2)
        if not isinstance(V, dict) or V.get("schema_id") != MARKER:
            # A .json in scope that this rung cannot interpret. Same class as unparseable:
            # the scan cannot certify it saw every pass, so it does not get to report a
            # clean series. Measured FP set on the reference consumer's 94-file corpus: 0.
            sys.stderr.write(
                f"VALIDATE-GATE-ADJUDICATION: FAIL — {path} is JSON but not a {MARKER}.\n"
                "  A file this rung cannot read is a pass it cannot count. Point --series at "
                "the verdicts, or move the file out of scope.\n"
            )
            sys.exit(2)

        sid = V.get("gate_series_id")
        is_legacy = sid is None or (isinstance(sid, str) and not sid.strip())
        if sprint is not None and not is_legacy:
            sp = verdict_sprint(V)
            if sp is not None and sp != sprint:
                # OUT OF SCOPE: another sprint's series. A series id carries exactly one sprint,
                # so no in-scope series loses a pass here. Kept only as an F1 reference point,
                # and only when it is well-formed enough to be one.
                out_series += 1
                o_gt, o_nonce = V.get("gate_type"), V.get("gate_nonce")
                if (isinstance(o_gt, str) and isinstance(o_nonce, str)
                        and re.match(PATTERNS["gate_nonce"], o_nonce)
                        and o_nonce.rsplit("-", 1)[0] == o_gt):
                    ref_extra.append((o_gt, o_nonce))
                continue
        for f in ("gate_type", "gate_nonce"):
            val = V.get(f)
            if val is None or (isinstance(val, str) and not val.strip()):
                sys.stderr.write(
                    f"VALIDATE-GATE-ADJUDICATION: FAIL ({path})\n"
                    f"  - required envelope field '{f}' is missing or empty, so this pass "
                    f"cannot be placed in time or in a series.\n"
                )
                sys.exit(1)
        gt, nonce = V["gate_type"], str(V["gate_nonce"])

        # THE SORT KEY MUST BE SORTABLE. This is not a restatement of the per-pass nonce
        # check — here the nonce ORDERS the series, and a nonce outside the pattern sorts
        # wherever its bytes fall. DEMONSTRATED: five byte-identical verdicts in one series,
        # one PASS re-nonced to "<ts>-arch" (the exact shape of the one non-conforming file
        # in the reference corpus), and a 4-pass FAIL run splits into 2+2 — the rung goes
        # from exit 1 to exit 0 with no verdict value changed. Blocking, legacy or not.
        if not re.match(PATTERNS["gate_nonce"], nonce):
            # Remember which series lost a pass here. The repair-record arm joins pass N to
            # pass N+1, and "N+1" means the next pass IN THE SERIES — if a pass between them
            # was excluded, that join is over a gap and would read a repair as missing when
            # the truth is a pass could not be placed.
            if not is_legacy:
                incomplete_sids.add(str(sid))
            elif sprint is not None:
                unplaceable_legacy.append((path, gt, nonce, V.get("generated_at")))
                continue
            defects.append(
                f"{path}: gate_nonce {nonce!r} does not match the required "
                f"<gate_type>-<UTC-timestamp> shape. The nonce ORDERS the passes of a series; "
                f"one that cannot be ordered silently re-sequences the run, and a re-sequenced "
                f"run is a shorter run. This blocks whether or not the file carries a series id."
            )
            continue
        # rsplit, not the pattern's capture group: 'sprint-review' contains the delimiter, and
        # the timestamp never does. With this holding, lexicographic nonce order == chronological
        # order within a gate_type, which is what makes the sort above sound.
        if nonce.rsplit("-", 1)[0] != gt:
            defects.append(
                f"{path}: gate_nonce {nonce!r} is prefixed {nonce.rsplit('-', 1)[0]!r} but "
                f"gate_type is {gt!r}. The prefix is what makes nonce order chronological "
                f"within a gate; a mismatched one sorts this pass into another gate's run."
            )
            continue

        if is_legacy:
            legacy.append((path, gt, nonce))
            continue
        if sid is not None:
            placed_sids.add(str(sid))
        entry = {}
        v_catalog = str(V.get("catalog", ""))
        v_sprint = verdict_sprint(V)
        if sprint is not None and v_sprint is None:
            defects.append(
                f"{path}: gate_series_id {sid!r} carries no -s<N>- sprint field, so --sprint "
                f"{sprint} cannot place it in or out of scope. It is counted in scope AND blocks: "
                f"a pass whose sprint cannot be read is never scoped out."
            )
        for e in V.get("verdicts", []) or []:
            if isinstance(e, dict) and e.get("check_id") is not None:
                vd = e.get("verdict")
                cid_s = str(e["check_id"])
                # A FAIL_WAIVED leaves the stall run only under a waiver that RESOLVES, by the
                # one join Check 26 uses. Every other FAIL_WAIVED -- unresolved, wrong sprint,
                # or no waiver rows at all because the sibling or the escalations file was not
                # there -- is recorded as FAIL and continues the run. The repair-record arm
                # reads FAIL and FAIL_WAIVED alike, so this changes nothing there.
                if vd == "FAIL_WAIVED":
                    wid = str(e.get("waiver_id", "")).rstrip()
                    if not waiver_covers(series_waivers.get(wid), wid, v_sprint, v_catalog, cid_s):
                        vd = "FAIL"
                entry[cid_s] = vd
        passes.append((str(sid), gt, nonce, path, entry))

    # LEGACY POSTURE — fail-open ONLY for a verdict that provably cannot be a pass of a live
    # series, fail-closed otherwise, and no flag to override either way.
    #
    # Fail-closed everywhere would kill the mode at the moment it is meant to run: a gate reset
    # retains the prior series on disk beside the new one (nothing is ever deleted), so the
    # first scan after a reset always sees legacy files. Fail-open everywhere would hand over
    # the opt-out — delete one field from one verdict and its pass leaves the count.
    #
    # The discriminator needs no new data. A reset mints a new id going FORWARD, so a genuinely
    # retained prior series sorts strictly before the live series' first pass. A legacy verdict
    # at or after that point is not a retained series; it is a pass of the live one that lost
    # its id, and it is exactly the shape that shortens a run.
    live_first = {}
    # F1: under --sprint the reference point still spans every sprint's series (ref_extra), so a
    # stripped pass is judged against the same first pass an unscoped run would judge it against.
    for gt, nonce in [(t[1], t[2]) for t in passes] + ref_extra:
        if gt not in live_first or nonce < live_first[gt]:
            live_first[gt] = nonce
    benign_legacy = []
    for path, gt, nonce in sorted(legacy):
        if gt in live_first and nonce >= live_first[gt]:
            defects.append(
                f"{path}: carries no gate_series_id but its nonce {nonce!r} falls at or after "
                f"the first pass of a live {gt} series ({live_first[gt]}). A retained prior "
                f"series sorts strictly earlier; this is a pass of the live series with its "
                f"series id missing, and counting the series without it reports a short run."
            )
        else:
            benign_legacy.append(path)
    # F2: an UNPLACEABLE legacy verdict (no series id, nonce outside the pattern) is exempt under
    # --sprint only when its generated_at, in the nonce's own UTC timestamp form, sorts strictly
    # before the first pass of every series of its gate_type. Anything else -- a recent write, a
    # missing or unparseable generated_at, no series of that gate_type to order it against -- is
    # the malformed-nonce defect it is in an unscoped run.
    exempt_unplaceable = []
    for path, gt, nonce, gen in sorted(unplaceable_legacy, key=lambda t: t[0]):
        m = re.match(r"^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(\.\d+)?Z$", str(gen or ""))
        gen_ts = "%s%s%sT%s%s%sZ" % m.groups()[:6] if m else None
        first = live_first.get(gt)
        if gen_ts is not None and first is not None and gen_ts < first.rsplit("-", 1)[1]:
            exempt_unplaceable.append((path, gen))
            continue
        defects.append(
            f"{path}: gate_nonce {nonce!r} does not match the required "
            f"<gate_type>-<UTC-timestamp> shape. The nonce ORDERS the passes of a series; "
            f"one that cannot be ordered silently re-sequences the run, and a re-sequenced "
            f"run is a shorter run. This blocks whether or not the file carries a series id. "
            f"Under --sprint {sprint} it is exempt only when its generated_at ({gen!r}) is a "
            f"UTC timestamp sorting strictly before the first {gt} series pass "
            f"({first or 'none on disk'})."
        )
    if sprint is None:
        for p in benign_legacy:
            print(f"  counted, not grouped (no gate_series_id, predates every live series): {p}")
    else:
        for p in benign_legacy:
            print(f"  not in scope (legacy, no gate_series_id, predates every series of its "
                  f"gate_type): {p}")
        for p, gen in exempt_unplaceable:
            print(f"  not in scope (legacy, unplaceable nonce, generated_at {gen} predates every "
                  f"series of its gate_type): {p}")
    n_out = out_series + len(benign_legacy) + len(exempt_unplaceable)
    n_out_text = (f"{n_out} file(s) out of scope ({out_series} of another sprint's series, "
                  f"{len(benign_legacy) + len(exempt_unplaceable)} legacy)")
    scope = "" if sprint is None else f" Sprint {sprint}: {n_out_text}."

    if not passes:
        if defects:
            sys.stderr.write("VALIDATE-GATE-ADJUDICATION: FAIL (--series)\n")
            for d in defects:
                sys.stderr.write(f"  - {d}\n")
            sys.exit(1)
        # AFFIRMATIVE, never silent. Zero series is a legitimate state (a fresh gate, or a
        # corpus entirely predating gate_series_id) and it is also what a mis-aimed scan looks
        # like, so the counts that produced it are printed rather than implied.
        if sprint is not None:
            # A wrong sprint id reads as this line, so it names the sprint and what it left out.
            print(
                f"VALIDATE-GATE-ADJUDICATION: PASS — sprint {sprint}: 0 in-scope series across "
                f"{len(files)} .json file(s); {n_out_text}. EXAMINED NOTHING — nothing to count; "
                f"nothing counted."
            )
            sys.exit(0)
        print(
            f"VALIDATE-GATE-ADJUDICATION: PASS — 0 series carrying a gate_series_id across "
            f"{len(files)} .json file(s) in scope, all {len(benign_legacy)} of them legacy. "
            f"EXAMINED NOTHING — nothing to count; nothing counted."
        )
        sys.exit(0)

    # --- group; order by gate_nonce (gate ENTRY), never generated_at (write completion) ---
    series = {}
    for sid, gt, nonce, path, entry in passes:
        series.setdefault(sid, []).append((nonce, gt, path, entry))
    for sid in series:
        series[sid].sort(key=lambda t: (t[0], t[2]))

    # rules.series_single_gate
    for sid in sorted(series):
        gts = sorted({gt for _, gt, _, _ in series[sid]})
        if len(gts) > 1:
            defects.append(
                f"series {sid!r} spans gate_types {gts}. A gate_series_id is ONE gate entry; "
                f"an id copied across gates makes every series-level count a union of "
                f"unrelated loops."
            )
        seen_nonce = {}
        for nonce, _, path, _ in series[sid]:
            if nonce in seen_nonce:
                defects.append(
                    f"series {sid!r} has two passes sharing gate_nonce {nonce!r} "
                    f"({seen_nonce[nonce]}, {path}). One pass overwrote the other's path, so a "
                    f"pass is missing from the count and every run in this series is short."
                )
            seen_nonce[nonce] = path

    def scan_runs(entries):
        """THE one definition of a consecutive-FAIL run, for every arm that needs one. Returns
        (peak, first_at): peak[cid] is the longest run; first_at[cid] is (pass_index, run_start
        nonce, nonce) at which it first reached K. Two implementations of 'consecutive' would
        drift, and the boundary arm below exists precisely to compare two of these."""
        run, run_from, peak, first_at = {}, {}, {}, {}
        for i, (nonce, gt, path, entry) in enumerate(entries, 1):
            for cid in list(run):
                if cid not in entry:
                    # A check absent from a pass BREAKS its run. The conservative direction:
                    # absence is not evidence of another FAIL. Never exercised on real data —
                    # the reference corpus's check set is constant across all 38 series — so
                    # this is a stated choice, not a measured one.
                    run[cid] = 0
            for cid, vd in sorted(entry.items()):
                # A FAIL_WAIVED pass BREAKS the check's run: the operator has taken the check
                # out of the remediation loop, so a check waived on every pass is not a loop
                # failing to converge and must not stall. A later FAIL starts a new run at 1.
                # The repair-record arm below still counts it as failing on both sides.
                if vd == "FAIL":
                    run[cid] = run.get(cid, 0) + 1
                    if run[cid] == 1:
                        run_from[cid] = nonce
                    if run[cid] > peak.get(cid, 0):
                        peak[cid] = run[cid]
                    if run[cid] >= K and cid not in first_at:
                        first_at[cid] = (i, run_from[cid], nonce)
                else:
                    run[cid] = 0
        return peak, first_at

    # rules.series_stall_run
    for sid in sorted(series):
        entries = series[sid]
        _, first_at = scan_runs(entries)
        for cid in sorted(first_at):
            i, first, last = first_at[cid]
            defects.append(
                f"STALLED: series {sid!r} ({entries[i - 1][1]}) — check '{cid}' has held FAIL "
                f"across {K} consecutive passes, {first} → {last} (pass {i} of {len(entries)} "
                f"in scope). Remediation is not converging on this check. Escalate as "
                f"HARD_BLOCK per Rule 12 and hand it to the operator; another pass of the same "
                f"loop is what this rung exists to stop."
            )

    # rules.repair_record — the repair between two passes was DELEGATED and recorded.
    #
    # The gate-side analogue of arm H in validate-adversarial-convergence.sh, and it exists
    # for the same reason: a lead that repairs the artifact inline and writes no record
    # produces a verdict series BYTE-IDENTICAL to a delegated one. The FAILs fall either way,
    # and every arm above passes over it. Measured on the reference consumer's stalled gate —
    # 104 main-thread edits, zero remediator dispatches, and nothing on disk could tell the
    # difference.
    #
    # WHAT THIS PROVES, AND WHAT IT DOES NOT. It proves a STRUCTURED repair record exists for
    # every pass whose FAILs a later pass shows were repaired. It does NOT prove a remediator
    # subagent rather than the lead authored it: a subagent leaves no transcript on disk.
    # Existence + structure is the honest floor, and it is exactly what separates "repaired
    # inline, no record" from "delegated". Authorship attribution is a separate mechanism.
    #
    # A REPAIR IS PROVABLE ONLY WHEN THE FAILS FELL. Pass N recorded >=1 FAIL and pass N+1
    # records fewer. No fall, nothing to demand a record for: a plateau is the stall rung's
    # business and a rise is a regression, not a repair. Firing only on the provable case is
    # the conservative floor.
    #
    # THE FIELD READER IS ARM H'S OWN, EXECUTED, NOT RE-TRANSCRIBED. The one-line definition
    # is read out of validate-adversarial-convergence.sh at runtime and run — the same bind
    # check-24-adversarial-convergence uses when it EVALs that line. A regex restated here in
    # Python could be right in one file and wrong in the other, and the version of that bug
    # that already shipped had the taught template and the reader disagreeing for nine
    # releases while both looked correct. Fail closed if the sibling or its definition is
    # missing: no built-in copy, same posture as the schema loader.
    #
    # NOT FOLDED, DELIBERATELY. A wrapped-sentence blind spot is real where the unit is a
    # record or a paragraph; here the unit genuinely IS a line. Arm H's anchor is what keeps
    # it able to fire — an unanchored predicate matches ordinary prose mentioning the word —
    # and a soft-wrapped field VALUE cannot hide its label, because the label opens the field.
    # Folding would also break the bind, since it would no longer be arm H's reader running.
    def repair_field_reader():
        if sibling_path and os.path.isfile(sibling_path):
            with open(sibling_path, "r", encoding="utf-8") as fh:
                for line in fh:
                    if line.startswith("repair_field() {"):
                        return sibling_path, line.rstrip("\n")
        return None, None

    def check_repair_records():
        _, defn = repair_field_reader()
        if defn is None:
            sys.stderr.write(
                "VALIDATE-GATE-ADJUDICATION: FAIL — cannot find arm H's repair_field() "
                "definition in validate-adversarial-convergence.sh. This arm runs that "
                "reader rather than a copy of it, and it will not guess a regex: a "
                "re-transcribed one can be right in one file and wrong in the other.\n"
            )
            sys.exit(2)

        for sid in sorted(series):
            if sid in incomplete_sids:
                continue    # a pass of this series could not be placed; N->N+1 spans a gap
            entries = series[sid]
            gt = entries[0][1]
            for n in range(len(entries) - 1):
                # FAIL -> FAIL_WAIVED is no repair (the check still failed and was waived), so a
                # waived check counts as failing on both sides and owes no repair record.
                cur_fails = {c for c, v in entries[n][3].items() if v in ("FAIL", "FAIL_WAIVED")}
                nxt_fails = {c for c, v in entries[n + 1][3].items() if v in ("FAIL", "FAIL_WAIVED")}
                if not cur_fails or len(nxt_fails) >= len(cur_fails):
                    continue
                M = n + 1
                # THE RECORD IS NOT BESIDE THE VERDICTS, and assuming it was is the one bug
                # this arm shipped with. Verdicts live at
                # _bmad-output/gate-adjudication/<nonce>.verdict.json
                # (_gate-procedures.md:143); the gate repair record lives at
                # _bmad-output/planning-artifacts/s<N>/gate-<type>-repair-p<M>.md (:426).
                # Two different subtrees, and nothing writes into gate-adjudication/ except
                # the adjudicator — so dirname(verdict) fires on every CORRECTLY delegated
                # repair, which is the failure mode that gets a check switched off.
                #
                # The transplant from arm H is right up to exactly this caller. Arm H's
                # dirname(pass_file) is CORRECT for the adversarial caller, because there the
                # pass artifacts and the repair records co-locate in planning-artifacts/s<N>/.
                # The gate caller is the one place that stops being true.
                state = os.path.dirname(os.path.dirname(entries[n][2])) or "."
                pa = os.path.join(state, "planning-artifacts")
                # ONE glob, and `gate-*` rather than `*-repair-p<M>.md`. The ADVERSARIAL record
                # for the same pass number, `<artifact>-repair-p<M>.md`, sits in the SAME
                # sprint directory and is usually well-structured — adopting one would pass
                # this arm with no gate record written at all. A false pass here is worse than
                # a false miss: it is the inline-repair hole, reopened by the check meant to
                # close it. Measured on the reference consumer, widening to `*-repair-p<M>.md`
                # takes the finding count from 18 to 0 on a tree holding ZERO gate records.
                #
                # It is ONE glob because `gate-*` is a strict superset of `gate-<gt>-`, so a
                # second lookup for the exact name found nothing the first did not — it only
                # made a PARTIAL path regression survivable: point one of the two at the wrong
                # directory and the other still finds the record, so the delegated case stays
                # green and only a same-name-wrong-place fixture case notices. One expression
                # cannot half-regress. Exact name first, so the message names the right file
                # when a wrong-gate-type record is also present.
                #
                # TWO SUFFIXES, ONE EXPRESSION, AND THE `gate-` ANCHOR SURVIVES BOTH. Not every
                # FAIL closes by a remediator repair. A check whose input is a file the
                # remediation guard leaves LEAD-editable — `docs/escalations/**` and
                # `*-resolution-p*.md`, ai-dlc-gate-remediation-guard.sh:1110-1111 — closes by a
                # lead-authored RESOLUTION, and no remediator dispatch is warranted or possible
                # for it. With one accepted suffix the lead's only ways out were to file the
                # record under a name asserting a dispatch that did not happen, or to take a
                # MISSING finding for work correctly done. `gate-<gt>-resolution-p<M>.md` is the
                # truthful name and is now accepted.
                #
                # THE ANCHOR IS WHAT MAKES THAT SAFE, and dropping it repeats the measured
                # mistake above one suffix over. `<artifact>-resolution-p<M>.md` is the
                # ADVERSARIAL resolution record (_gate-procedures.md:324) and sits in the same
                # sprint directory, exactly as `<artifact>-repair-p<M>.md` does. Measured on the
                # reference consumer, at depth 2 under planning-artifacts: `gate-*-repair-p<M>`
                # 15 files, `*-repair-p<M>` 113, `*-resolution-p<M>` 17 of which 16 are
                # adversarial and ONE is a gate record. So the unanchored form would pull in 16
                # foreign records; `gate-*` pulls in one, the one meant.
                #
                # STRUCTURE IS UNCHANGED, which is why this widens the accepted NAME and not the
                # standard. A candidate still has to carry `disposition:`, `edit:` and
                # `derivation:` under arm H's executed reader, so MISSING REPAIR RECORD keeps its
                # subject: a FAIL repaired with no record on disk still fires. Measured against
                # the same 16 adversarial resolution records, ZERO are structured under that
                # reader — so even the unanchored form could not have produced a false PASS here,
                # only a foreign file misreported as a malformed gate record. That is the reason
                # a marker check rejecting ADVERSARIAL_RESOLUTION is NOT here: it would change no
                # verdict on any tree measured, and a guard whose removal changes nothing is not
                # load-bearing.
                #
                # It is still ONE expression. The comprehension takes one `pa` and one pattern
                # TEMPLATE, so a path regression breaks both suffixes together — the half-regress
                # this comment warns about needs two independently written lookups, which is not
                # what a loop over a suffix tuple is.
                want = f"gate-{gt}-repair-p{M}.md"
                alt = f"gate-{gt}-resolution-p{M}.md"
                cands = sorted(
                    (p for kind in ("repair", "resolution")
                     for p in glob.glob(os.path.join(pa, "*", f"gate-*-{kind}-p{M}.md"))),
                    key=lambda p: (os.path.basename(p) not in (want, alt),
                                   os.path.basename(p) != want, p))
                named = next((p for p in cands if os.path.basename(p) in (want, alt)),
                             os.path.join(pa, "s<N>", want))
                structured = None
                unstructured = None
                for cand in cands:
                    if not (os.path.isfile(cand) and os.path.getsize(cand) > 0):
                        continue
                    rc = subprocess.call(
                        ["bash", "-c",
                         defn + '\nrepair_field disposition "$1" && repair_field edit "$1" '
                                '&& repair_field derivation "$1"', "_", cand],
                        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                    )
                    if rc == 0:
                        structured = cand
                        break
                    unstructured = cand
                if structured:
                    continue
                fell = f"{len(cur_fails)} FAIL(s) -> {len(nxt_fails)}"
                if unstructured:
                    defects.append(
                        f"UNSTRUCTURED REPAIR RECORD: series {sid!r} ({gt}) pass {M} was "
                        f"repaired before pass {M + 1} ({fell}), and {unstructured} exists but "
                        f"is not a structured record — it lacks one of 'disposition:', "
                        f"'edit:', 'derivation:' (remediator.md; a lead-authored "
                        f"'gate-<type>-resolution-p<M>.md' carries the same three fields). "
                        f"The label is read literally "
                        f"and must open a line with the colon immediately after; emphasis "
                        f"(**, _, backticks) is fine, RENAMING is not ('edit sites:' is not "
                        f"'edit:'; a '### Derivation' heading is not the field)."
                    )
                else:
                    defects.append(
                        f"MISSING REPAIR RECORD: series {sid!r} ({gt}) pass {M} recorded "
                        f"{len(cur_fails)} FAIL(s) that pass {M + 1} shows repaired ({fell}), "
                        f"but no record exists at {named}. The lead does not repair the "
                        f"artifact itself — one dispatched remediator per pass writes the "
                        f"record the next pass verifies against. A missing record is the lead "
                        f"having repaired inline, and the verdict series alone cannot tell "
                        f"that from a delegated repair, which is why this arm reads the "
                        f"record and not the series. Where the FAIL closed WITHOUT a "
                        f"remediator — a lead-authored escalation resolution on a file the "
                        f"remediation guard leaves lead-editable — write "
                        f"{os.path.join(pa, 's<N>', alt)} instead, carrying the same "
                        f"'disposition:', 'edit:', 'derivation:'. Do not file a repair record "
                        f"for a dispatch that did not happen."
                    )

    check_repair_records()

    # rules.series_boundary_run — a gate RESET must not launder a live stall.
    #
    # Splitting one gate across two gate_series_ids defeats the rung above: every run looks
    # short. Detecting "a split" is undecidable — it is byte-for-byte what B4 defines a
    # legitimate reset to be (mint a new id, pass count restarts at zero). So this does not
    # try. It fires only on the version that MATTERS: two temporally adjacent series of the
    # same gate_type whose concatenation produces a run >= K that NEITHER half produces alone.
    # A reset that clears the stall stays silent and B4's semantics survive intact; a reset
    # that changes no answer is invisible here. Only a reset that hides a live run is caught.
    by_type = {}
    for sid in series:
        by_type.setdefault(series[sid][0][1], []).append(
            (series[sid][0][0], series[sid][-1][0], sid)
        )
    for gt, lst in sorted(by_type.items()):
        lst.sort()
        for (a_first, a_last, a), (b_first, b_last, b) in zip(lst, lst[1:]):
            if not b_first > a_last:
                continue    # overlapping in time; concatenation would not be chronological
            peak_a, _ = scan_runs(series[a])
            peak_b, _ = scan_runs(series[b])
            peak_ab, _ = scan_runs(series[a] + series[b])
            for cid in sorted(peak_ab):
                if peak_ab[cid] >= K > max(peak_a.get(cid, 0), peak_b.get(cid, 0)):
                    defects.append(
                        f"SPLIT SERIES: check '{cid}' holds FAIL across {peak_ab[cid]} "
                        f"consecutive {gt} passes spanning the boundary between series "
                        f"{a!r} (ends {a_last}) and {b!r} (starts {b_first}), but only "
                        f"{peak_a.get(cid, 0)} and {peak_b.get(cid, 0)} within each. A new "
                        f"gate_series_id restarts the pass count; it does not repair the "
                        f"artifact. This reset did not clear the stall, and counting the two "
                        f"halves separately is what makes a live run look short."
                    )

    if defects:
        sys.stderr.write("VALIDATE-GATE-ADJUDICATION: FAIL (--series)\n")
        for d in defects:
            sys.stderr.write(f"  - {d}\n")
        sys.exit(1)

    shape = ", ".join(
        f"{sid}={len(series[sid])}p" for sid in sorted(series, key=lambda s: (-len(series[s]), s))[:6]
    )
    print(
        f"VALIDATE-GATE-ADJUDICATION: PASS (--series) — {len(series)} series / {len(passes)} "
        f"pass(es), no check_id held FAIL across {K} consecutive passes. Longest: {shape}. "
        f"{len(benign_legacy)} legacy verdict(s) named above, each predating every live series."
        + scope
    )
    sys.exit(0)


def refuse(msg):
    sys.stderr.write(f"REFUSED: {msg}\n")
    sys.exit(2)


# One JSON-lines reader for every ledger this program reads; defined here, ahead of its first caller
# (merge_seal), and read again by the dispatch binding below.
def _rows(path):
    out = []
    try:
        with open(path, "r", encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                try:
                    row = json.loads(line)
                except ValueError:
                    continue
                if isinstance(row, dict):
                    out.append(row)
    except OSError:
        pass
    return out


def _merge_state_dir(vp):
    return os.path.dirname(os.path.dirname(os.path.abspath(vp)))


def merge_seal_reads(parts, vp):
    """merge_seal's four reads, in its order; none when merge_seal would read nothing."""
    state = _merge_state_dir(vp)
    try:
        with open(os.path.join(state, "planning-artifacts", ".artifact-writes.jsonl"), "r", encoding="utf-8") as fh:
            body = fh.read()
    except OSError:
        body = ""
    if not SEAL_LIB or "content-seal" not in body:
        return []
    return [("--agent-ere",), ("--check", state) + tuple(parts), ("--row", state) + tuple(parts),
            ("--first-tool-ts", state)]


def merge_seal(parts, vp):
    """{part path: derived agent_id} for every part carrying a seal row; refuses on a broken seal."""
    global SEAL_AGENT_RE
    state = _merge_state_dir(vp)
    ledger = os.path.join(state, "planning-artifacts", ".artifact-writes.jsonl")
    try:
        with open(ledger, "r", encoding="utf-8") as fh:
            body = fh.read()
    except OSError:
        body = ""
    if not SEAL_LIB:
        # Only a TOOL seal row (only seal rows carry `actor`) is something the merge could have
        # compared; a program row alone is record-only.
        if re.search(r'"actor":\s*"(agent|session)"', body):
            refuse(f"--merge: {ledger} carries content-seal rows but content-seal.sh is not beside "
                   f"this script, so no part's bytes can be compared with its seal; reinstall ai-dlc.")
        return {}
    if "content-seal" not in body:
        return {}
    _seal_prefetch(merge_seal_reads(parts, vp))
    r = _seal("--agent-ere")
    if r.returncode != 0 or not r.stdout.strip():
        refuse(f"--merge: {SEAL_LIB} --agent-ere printed no agent-id grammar (exit {r.returncode}).")
    SEAL_AGENT_RE = re.compile(r.stdout.strip())
    r = _seal("--check", state, *parts)
    if r.returncode == 1:
        lines = [l for l in r.stdout.splitlines() if l.strip()]
        refuse("--merge: " + "\n  REFUSED: --merge: ".join(lines))
    if r.returncode != 0:
        refuse(f"--merge: the content-seal check did not run (exit {r.returncode}): "
               f"{(r.stderr.strip().splitlines() or [''])[0]}")
    r = _seal("--row", state, *parts)
    rows = r.stdout.splitlines()
    if r.returncode != 0 or len(rows) != len(parts):
        refuse(f"--merge: the content-seal rows for the parts could not be read (exit {r.returncode}).")
    spawns = _rows(os.path.join(state, "spawn-ledger.jsonl"))
    # THE RECORDER WAS LIVE BEFORE THIS GATE BEGAN (D2). The earliest TOOL seal row in this tree
    # (content-seal.sh --first-tool-ts, the same root filter --check uses) against the part's nonce
    # time: a part with no seal row whose nonce is AFTER that row was written while the recorder was
    # running, so its Write would have left a row -- it was written through Bash. A gate whose nonce
    # predates the first seal still merges.
    r = _seal("--first-tool-ts", state)
    if r.returncode != 0:
        refuse(f"--merge: content-seal.sh --first-tool-ts did not run (exit {r.returncode}): "
               f"{(r.stderr.strip().splitlines() or [''])[0]}")
    first_ts = r.stdout.strip()
    try:
        first_t = calendar.timegm(time.strptime(first_ts, "%Y-%m-%dT%H:%M:%SZ")) if first_ts else None
    except ValueError:
        first_t = None
    stem = os.path.basename(vp)[: -len(".verdict.json")]
    try:
        nonce_t = calendar.timegm(time.strptime(stem[-16:], "%Y%m%dT%H%M%SZ"))
    except ValueError:
        nonce_t = None
    out = {}
    for p, raw in zip(parts, rows):
        try:
            sr = json.loads(raw)
        except ValueError:
            refuse(f"--merge: the content-seal row for {p} is not JSON.")
        if sr is None:
            if first_t is not None and nonce_t is not None and first_t < nonce_t:
                refuse(f"--merge: {p} carries no content-seal row, but this tree's recorder sealed a "
                       f"Write or Edit at {first_ts}, before this gate's nonce {stem}; a part written "
                       f"with Write after that leaves a row, so this one was written through Bash (or "
                       f"its seal append failed, or a Write/Edit whose seal has not landed yet; "
                       f"re-run). Re-dispatch the gate-adjudicator for that slice, writing the part "
                       f"with Write.")
            continue
        aid = str(sr.get("agent_id") or "")
        who = sr.get("actor") or "?"
        if not aid:
            refuse(f"--merge: {p} was last written by {who} with no agent_id (the top-level session); "
                   f"a part is a gate-adjudicator's own write. Re-dispatch the adjudicator for that "
                   f"slice, which rewrites the part with Write.")
        tp = str(sr.get("transcript_path") or "")
        meta = (tp[:-len(".jsonl")] if tp.endswith(".jsonl") else tp) + f"/subagents/agent-{aid}.meta.json"
        tuid = ""
        try:
            with open(meta, "r", encoding="utf-8") as fh:
                m = json.load(fh)
            tuid = str(m.get("toolUseId") or "") if isinstance(m, dict) else ""
        except (OSError, ValueError):
            refuse(f"--merge: {p} was last written by agent {aid}, whose meta file {meta} is absent "
                   f"or unreadable; its dispatch cannot be derived.")
        if not tuid:
            refuse(f"--merge: {p} was last written by agent {aid}, whose meta file {meta} carries no "
                   f"toolUseId; its dispatch cannot be derived.")
        roles = [str(s.get("role") or "") for s in spawns if s.get("tool_use_id") == tuid]
        if not roles:
            refuse(f"--merge: {p} was last written by agent {aid}, dispatch {tuid}, which has no row in "
                   f"spawn-ledger.jsonl; a dispatch the guard never recorded is not a gate-adjudicator.")
        bad = [x for x in roles if x != "gate-adjudicator"]
        if bad:
            refuse(f"--merge: {p} was last written by agent {aid}, dispatch {tuid}, dispatched as role "
                   f"{bad[0] or '<none>'}; only a gate-adjudicator writes a part.")
        out[p] = aid
    return out


def waiver_rule(vd, entry):
    """rules.waiver_id in gate-adjudication-verdict.json: present and non-empty on a FAIL_WAIVED
    verdict, absent on every other. Returns the defect sentence, or '' when the rule holds."""
    wid = entry.get("waiver_id")
    if vd == "FAIL_WAIVED":
        if not isinstance(wid, str) or not wid.strip():
            return ("has verdict 'FAIL_WAIVED' and no non-empty waiver_id. rules.waiver_id: the id "
                    "names the waiving escalation entry's header after its '## '; a waiver that "
                    "names no entry waives nothing.")
    elif "waiver_id" in entry:
        return (f"has verdict {vd!r} and carries a waiver_id. rules.waiver_id: the field exists "
                f"only on a FAIL_WAIVED verdict, and on any other it is a claim the verdict does "
                f"not make.")
    return ""


def part_name(p, label, nonce=None):
    """(nonce, i, N) from a part's filename. With `nonce` given (--merge) the stem must be it;
    without (--check-part) the stem must be a gate_nonce, and IS the nonce the lines carry."""
    pm = PART_NAME_RE.match(os.path.basename(p))
    if nonce is None:
        if not pm or not re.match(PATTERNS["gate_nonce"], pm.group(1)):
            refuse(f"{label}: part {p} is not named <gate_nonce>.part-<i>of<N>.jsonl.")
    elif not pm or pm.group(1) != nonce:
        refuse(f"{label}: part {p} is not named {nonce}.part-<i>of<N>.jsonl — a part "
               f"carrying another nonce is another gate pass's work.")
    return pm.group(1), int(pm.group(2)), int(pm.group(3))


def part_lines(p, label):
    """(line number, text) for every non-blank line of a part; refuses an unreadable one."""
    try:
        with open(p, "r", encoding="utf-8") as fh:
            lines = fh.read().splitlines()
    except (OSError, ValueError) as exc:
        refuse(f"{label}: part {p} cannot be read ({exc}).")
    for n, raw in enumerate(lines, 1):
        if raw.strip():
            yield n, raw


def part_row(p, n, raw, nonce, label, aid_derived, shared=None):
    """One part line checked against the per-row contract; returns the row. `aid_derived`: the
    merge derives this part's adjudicator_agent_id from its content seal, so the self-report need
    only be a string. `shared` is the merge's accumulator for gate_series_id/catalog agreement
    ACROSS lines and parts -- a cross-part check, so --check-part passes None and skips it."""
    try:
        row = json.loads(raw)
    except ValueError as exc:
        refuse(f"{label}: {p}:{n} is not a JSON object ({exc}).")
    if not isinstance(row, dict):
        refuse(f"{label}: {p}:{n} is not a JSON object.")
    if "carried" in row or "carried_from" in row:
        refuse(f"{label}: {p}:{n} carries a `carried` field. CARRY-PART-FIELD: a carried check is recorded "
               f"in the merged verdict's envelope by --merge alone, never by a part.")
    if set(row) - PART_OPT_KEYS != PART_LINE_KEYS:
        refuse(f"{label}: {p}:{n} carries fields {sorted(row)}, not exactly "
               f"{sorted(PART_LINE_KEYS)} (plus {sorted(PART_OPT_KEYS)} where rules.waiver_id requires it).")
    if row["gate_nonce"] != nonce:
        refuse(f"{label}: {p}:{n} carries gate_nonce {row['gate_nonce']!r}, not this "
               f"verdict's {nonce!r} — it is another gate pass's work.")
    # A part whose id is DERIVED (seal_ids) carries a self-report that is never written, so
    # an empty one is not a defect. A part with no seal row reaches here only from a gate
    # older than the recorder, a ledger with no tool seal row, or a tree without
    # content-seal.sh (merge_seal refused the rest), and keeps the requirement.
    for k in PART_ENV_KEYS[1:]:
        if k == "adjudicator_agent_id" and aid_derived:
            if not isinstance(row[k], str):
                refuse(f"{label}: {p}:{n} has a non-string {k}.")
            continue
        if not isinstance(row[k], str) or not row[k].strip():
            refuse(f"{label}: {p}:{n} has a missing or empty {k}.")
    if shared is not None:
        for k in ("gate_series_id", "catalog"):
            if shared.setdefault(k, row[k]) != row[k]:
                refuse(f"{label}: {p}:{n} carries {k} {row[k]!r} where an earlier line "
                       f"carries {shared[k]!r}; the parts are not one gate pass.")
    for f in PART_ITEM_FIELDS:
        if f["name"] not in row:
            continue    # only an optional field can be absent here; the key-set test above
        val = row[f["name"]]
        if f.get("non_empty") and (val is None or not str(val).strip()):
            refuse(f"{label}: {p}:{n} has an empty {f['name']}.")
        if "enum" in f and val not in f["enum"]:
            refuse(f"{label}: {p}:{n} has {f['name']} {val!r}, not one of {f['enum']}.")
    _wv = waiver_rule(row.get("verdict"), row)
    if _wv:
        refuse(f"{label}: {p}:{n} {_wv}")
    return row


# --------------------------------------------------------------------- adjudicate a verdict
def block(exit_code, msg):
    sys.stderr.write(f"VALIDATE-GATE-ADJUDICATION: FAIL ({verdict_path})\n")
    sys.stderr.write(f"  - {msg}\n")
    sys.exit(exit_code)


# --- the verdicts/coverage join, as ONE function with TWO callers ------------------------
# `--coverage` is this arm and the envelope arms above, and nothing below. It is a FUNCTION
# rather than a hoist because a hoist reorders the adjudicate mode: with the arm lifted above
# the dispatch binding, a verdict that is both unbound AND short reports the coverage gap
# where it reports the binding failure today, and the gate's message changes for a reason
# that has nothing to do with this mode. Called here, the adjudicate path below runs in the
# order it always ran, and the two modes cannot drift because there is one body and one set
# of block() texts.
#
# IT READS NOTHING THE BINDING ARM PRODUCES, which is what makes it safe to call before that
# arm in one mode and after it in the other. Measured over the extracted function body:
# `_binding` 0, `_window` 0, `BINDING_STATUSES` 0, `dispatch_binding` 0, against controls
# `block(` 8 and `set(E)` 1 in the same extraction. Its free names are V, E, gate_type and
# block(), every one of them resolved above the binding arm.
def coverage_arms():
    """Shape + coverage of the verdicts array. Returns the FAIL check_ids, in file order."""
    verdicts = V.get("verdicts")
    if not isinstance(verdicts, list):
        block(1, "required field 'verdicts' is missing or not an array.")

    seen = []
    fails = []
    for i, entry in enumerate(verdicts):
        if not isinstance(entry, dict):
            block(1, f"verdicts[{i}] is not an object.")
        cid = entry.get("check_id")
        if cid is None or (isinstance(cid, str) and not cid.strip()):
            block(1, f"verdicts[{i}] has a missing or empty check_id.")
        cid = str(cid)
        if cid in seen:
            block(1, f"check_id {cid!r} appears more than once — a duplicated verdict is ambiguous.")
        seen.append(cid)
        vd = entry.get("verdict")
        if vd not in ("PASS", "FAIL", "FAIL_WAIVED"):
            block(1, f"check_id {cid!r} has verdict {vd!r}, not PASS, FAIL or FAIL_WAIVED. A check "
                     f"you cannot evaluate is FAIL-with-reason.")
        _wv = waiver_rule(vd, entry)
        if _wv:
            block(1, f"check_id {cid!r} {_wv}")
        ev = entry.get("evidence")
        if ev is None or (isinstance(ev, str) and not ev.strip()):
            block(1, f"check_id {cid!r} has empty evidence. An unjustified verdict — even a PASS — "
                     f"is the failure this path exists to prevent.")
        # A FAIL_WAIVED is a FAIL here. Whether its waiver lets the gate proceed is the carve-out's
        # question, below; this function only says which checks failed.
        if vd in ("FAIL", "FAIL_WAIVED"):
            fails.append(cid)

    expected = set(E)
    got = set(seen)
    missing = sorted(expected - got, key=lambda x: (len(x), x))
    extra = sorted(got - expected, key=lambda x: (len(x), x))
    if missing:
        block(1, f"escalated check(s) NOT adjudicated: {missing}. Every escalated check must carry "
                 f"a verdict — an omitted check is an unadjudicated check, which reads as clean.")
    if extra:
        block(1, f"verdict names check(s) {extra} that are not in the escalated set for "
                 f"'{gate_type}'. The adjudicator evaluates exactly the derived worklist.")
    return fails


def _ep(s, fmt):
    try:
        return calendar.timegm(time.strptime(s, fmt))
    except (ValueError, TypeError):
        return None



def dispatch_binding(stem, gate_dir, window_s):
    """One of BINDING_STATUSES for `stem`, from records no lead writes from its own input."""
    nonce_t = _ep(stem[-16:], "%Y%m%dT%H%M%SZ") if len(stem) >= 16 else None
    state_dir = os.path.dirname(os.path.abspath(gate_dir))
    writes = _rows(os.path.join(gate_dir, ".verdict-writes.jsonl"))
    spawns = _rows(os.path.join(state_dir, "spawn-ledger.jsonl"))
    w_ts = [t for t in (_ep(r.get("ts"), "%Y-%m-%dT%H:%M:%SZ") for r in writes) if t is not None]
    s_ts = [t for t in (_ep(r.get("ts"), "%Y-%m-%dT%H:%M:%SZ") for r in spawns) if t is not None]
    epoch = min(w_ts + s_ts) if (w_ts or s_ts) else None
    if nonce_t is None:
        return "unbound-malformed"
    if epoch is None:
        return "nocorpus"
    if nonce_t < epoch:
        return "exempt"
    for r in writes:
        if r.get("stem") != stem or not str(r.get("agent_id") or "").strip():
            continue
        t = _ep(r.get("ts"), "%Y-%m-%dT%H:%M:%SZ")
        if t is not None and t >= nonce_t:
            return "bound-write"
    for r in spawns:
        if (r.get("role") or "") != "gate-adjudicator":
            continue
        t = _ep(r.get("ts"), "%Y-%m-%dT%H:%M:%SZ")
        if t is not None and nonce_t <= t <= nonce_t + window_s:
            return "bound-dispatch"
    return "unbound"


PART_NAME_RE = re.compile(r"^(.*)\.part-([1-9][0-9]*)of([1-9][0-9]*)\.jsonl$")
SEAL_LIB = ""


# ---------------------------------------------------------------- carry-forward (BL-819 4b)
# A re-adjudication of a non-implementation gate re-judges only the checks whose subject moved. A check's
# PASS at the prior pass of the same gate is carried when every file the check was judged over, every file
# a `derived` block in them names, and the spec that judged it hash the same at the prior nonce, at the
# prior merge and now. Each file below is written once (O_EXCL) by this program and attested by the
# content seal's program rows; the seal is tamper evidence against an edit through Bash, not a trust root
# against the lead. A check with no `carry_by_gate` declaration is never carried, and Check 3 never is.
# The files a check is judged over are the gate's `read_roots` (enforcement-map.yaml, one list per gate type,
# the same list the adjudicator brief is rendered from by `--read-roots`) and what their derived blocks name.
CARRY_BY_GATE = {}
READ_ROOTS = {}
CARRY_EXCLUDE = []
# Directory names no subject walk descends into: a repository's own store and an installed dependency tree.
PRUNED_DIRS = (".git", "node_modules")
ROOTS_EXT = "gate-read-roots.json"
NEVER_CARRY = {"3", "3a"}
CARRY_GATES = ("planning", "story", "sprint-review")
ACT_SUBJECTS = "gate-adjudication-subjects"
ACT_MERGE_SUBJECTS = "gate-adjudication-merge-subjects"
ACT_CARRY = "gate-adjudication-carry"
ACT_VERDICT = "validate-gate-adjudication"
CARRY_EVIDENCE = "carried from %s, subjects unchanged: "


def _sha_file(p):
    h = hashlib.sha256()
    with open(p, "rb") as fh:
        for chunk in iter(lambda: fh.read(65536), b""):
            h.update(chunk)
    return h.hexdigest()


# ONE content-seal.sh START PER RUN OF READS. A read answer is cached by its exact argv until this program next
# writes (`_seal_forget`: write_once, the merged verdict, its --record), so a repeated read costs no start, and
# `_seal_prefetch` answers the reads a step is about to make in one `--batch` start. A write mode is never cached.
_SEAL_READ = ("--check", "--row", "--last-tool-row", "--program-row", "--first-tool-ts", "--agent-ere")
_SEAL_CACHE = {}


def _seal_forget():
    _SEAL_CACHE.clear()


def _seal(*args):
    k = tuple(args)
    if k in _SEAL_CACHE:
        return _SEAL_CACHE[k]
    r = subprocess.run(["bash", SEAL_LIB] + list(args), capture_output=True, text=True)
    if args and args[0] in _SEAL_READ:
        _SEAL_CACHE[k] = r
    else:
        _seal_forget()
    return r


def _seal_prefetch(reqs):
    """Answer several READ calls in one `content-seal.sh --batch` start and cache them for _seal. A caller passes
    first a read it is about to make anyway, so a prefetch never adds a start. A request the batch cannot frame (an
    empty, `-`, newline or US argument) is left to run alone; an answer that does not parse is not cached, and every
    call then runs alone as it did before the batch existed."""
    todo = []
    for a in reqs:
        k = tuple(a)
        if (not k or k[0] not in _SEAL_READ or k in _SEAL_CACHE or k in todo
                or not all(x and x != "-" and "\n" not in x and "\x1f" not in x for x in k)):
            continue
        todo.append(k)
    if not SEAL_LIB or len(todo) < 2:
        return
    b = subprocess.run(["bash", SEAL_LIB, "--batch"], input="".join("\x1f".join(k) + "\n" for k in todo),
                       capture_output=True, text=True)
    if b.returncode != 0:
        return
    res, o, e = [], [], []
    for line in b.stdout.split("\n")[:-1] if b.stdout.endswith("\n") else [None]:
        if line is None:
            return
        tag, rest = line[:1], line[1:]
        if tag == "o" and not e:
            o.append(rest)
        elif tag == "e":
            e.append(rest)
        elif tag == "r" and rest.isdigit():
            res.append((int(rest), "".join(x + "\n" for x in o), "".join(x + "\n" for x in e)))
            o, e = [], []
        else:
            return
    if len(res) != len(todo) or o or e:
        return
    for k, (rc, so, se) in zip(todo, res):
        _SEAL_CACHE[k] = subprocess.CompletedProcess(["bash", SEAL_LIB] + list(k), rc, so, se)


def origin_reads(gd, state, origin):
    """The seal reads _origin_load makes for one origin pass: its verdict's attestation, its parts' --check and --row."""
    vp = os.path.join(gd, origin + ".verdict.json")
    reqs = [("--program-row", state, ACT_VERDICT, vp)] if os.path.isfile(vp) else []
    ps = origin_parts(gd, origin)
    return reqs + ([("--check", state) + tuple(ps), ("--row", state) + tuple(ps)] if ps else [])


def carry_reads(gd, state, nonce, origins):
    """The seal reads a carry record leads to: its own attestation first, then each origin's merge-subjects
    attestation and, with `origins`, origin_reads. The record is read here only to name its origins; load_carry
    still decides whether it is attested."""
    p = os.path.join(gd, nonce + ".carry.tsv")
    reqs = [("--program-row", state, ACT_CARRY, p)]
    try:
        with open(p, "r", encoding="utf-8") as fh:
            text = fh.read()
    except OSError:
        return reqs
    seen = []
    for line in text.split("\n"):
        f = line.split("\t")
        if len(f) == 3 and f[1] and f[1] not in seen:
            seen.append(f[1])
    for o in seen:
        om = os.path.join(gd, o + ".merge-subjects.tsv")
        if os.path.isfile(om):
            reqs.append(("--program-row", state, ACT_MERGE_SUBJECTS, om))
        if origins:
            reqs += origin_reads(gd, state, o)
    return reqs


def carry_prefetch(gd, state, nonce, origins, more=()):
    """Prefetch carry_reads (and `more`) when load_carry is about to attest the record, which is a start it makes anyway."""
    p = os.path.join(gd, nonce + ".carry.tsv")
    if SEAL_LIB and p not in _CARRY_MEMO and os.path.isfile(p):
        _seal_prefetch(carry_reads(gd, state, nonce, origins) + list(more))


def seal_attested(state, name, path):
    """True when the newest `program:<name>` row for `path` records the bytes on disk."""
    if not SEAL_LIB or not os.path.isfile(path):
        return False
    r = _seal("--program-row", state, name, path)
    lines = r.stdout.splitlines()
    return r.returncode == 0 and bool(lines) and lines[-1].split("\t")[-1] == "attested"


def seal_parts_ok(state, parts):
    """The parts' bytes equal their newest seal row AND each part carries one (a part with no row is
    unattested here, however the merge treats a gate older than the recorder)."""
    if not SEAL_LIB or not parts:
        return False
    if _seal("--check", state, *parts).returncode != 0:
        return False
    r = _seal("--row", state, *parts)
    rows = r.stdout.splitlines()
    return r.returncode == 0 and len(rows) == len(parts) and all(x.strip() not in ("", "null") for x in rows)


def program_row_ts(state, actor_name, rel_suffix):
    last = None
    for r in _rows(os.path.join(state, "planning-artifacts", ".artifact-writes.jsonl")):
        if (r.get("kind") == "content-seal" and r.get("actor") == "program:" + actor_name
                and str(r.get("path", "")).endswith("/" + rel_suffix)):
            last = r
    return str(last.get("ts")) if last else None


def _nonce_iso(nonce):
    t = _ep(nonce[-16:], "%Y%m%dT%H%M%SZ")
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t)) if t is not None else None


def _root():
    return os.path.abspath(os.environ.get("GA_PROJECT_ROOT") or os.getcwd())


def load_arms(state, nonce):
    try:
        with open(os.path.join(state, "gate-run", nonce + ".json"), "r", encoding="utf-8") as fh:
            d = json.load(fh)
    except (OSError, ValueError):
        return None
    return d if isinstance(d, dict) else None


def walk_files(top):
    """Every file under `top`, descending into no child directory named in PRUNED_DIRS; `top` itself is walked
    whatever its name."""
    for dp, dns, fns in os.walk(top):
        dns[:] = [d for d in dns if d not in PRUNED_DIRS]
        for fn in fns:
            yield os.path.join(dp, fn)


_NAMES_MEMO = {}


def _same_file(a, b):
    try:
        return os.path.samefile(a, b)
    except OSError:
        return False


def _vanished(p):
    """True only when the path itself is gone. A dangling link still has an entry, and a path that cannot be
    looked up (a directory that denies search) is not known to be gone; neither is vanished."""
    try:
        os.lstat(p)
    except FileNotFoundError:
        return True
    except OSError:
        return False
    return False


def disk_spelling(root, rel):
    """`rel` with each component spelled as its directory lists it, so one file on a disk that ignores case has
    one path. A component listed exactly is kept; else a listed name that differs only in case and is the same
    file replaces it; else (no such name, a directory that cannot be listed, a name the disk matches by another
    rule) it keeps its own spelling. It drops nothing and raises nothing. Each directory is listed once a run."""
    out, d = [], root
    for c in os.path.normpath(rel).split("/"):
        if d not in _NAMES_MEMO:
            try:
                _NAMES_MEMO[d] = frozenset(os.listdir(d))
            except OSError:
                _NAMES_MEMO[d] = frozenset()
        names = _NAMES_MEMO[d]
        if c not in names:
            low = c.casefold()
            c = next((n for n in sorted(names) if n.casefold() == low
                      and _same_file(os.path.join(d, n), os.path.join(d, c))), c)
        out.append(c)
        d = os.path.join(d, c)
    return "/".join(out)


def fill_template(tmpl, sprint, fail):
    """The template with its sprint in, or a CARRY-BAD-TEMPLATE refusal."""
    if (os.path.isabs(tmpl) or ".." in tmpl.split("/") or "{" in tmpl.replace("{sprint}", "")
            or "}" in tmpl.replace("{sprint}", "")):
        fail(f"CARRY-BAD-TEMPLATE: subject template {tmpl!r} must be project-root-relative, hold no '..' "
             f"and use no token but {{sprint}}.")
    if "**" in (tmpl[:-3] if tmpl.endswith("/**") else tmpl):
        fail(f"CARRY-BAD-TEMPLATE: subject template {tmpl!r} uses `**` other than as a trailing `/**`, which "
             f"the read walks recursively and a glob does not.")
    return tmpl.replace("{sprint}", str(sprint))


def expand_template(root, tmpl, sprint, fail):
    """The files a template names, each under the spelling the disk holds (a walk below its top already has it)."""
    t = fill_template(tmpl, sprint, fail)
    out = set()
    if t.endswith("/**"):
        for p in walk_files(os.path.join(root, disk_spelling(root, t[:-3]))):
            out.add(os.path.relpath(p, root))
    else:
        for p in glob.glob(os.path.join(root, t)):
            if os.path.isfile(p):
                out.add(disk_spelling(root, os.path.relpath(p, root)))
    return out


def _find_first(root, rels):
    for r in rels:
        if os.path.isfile(os.path.join(root, r)):
            return os.path.join(root, r)
    return None


def spec_inputs(root, schema_path, map_path):
    """The files that decide HOW a check is judged: the rendered spec, the map, the schema, the role, and both
    version stamps, VERSION (the distribution) and .claude/.ai-dlc-version (the installed engine), each one that exists."""
    found = [_find_first(root, [".claude/skills/ai-dlc/steps/gate-validation.md",
                                "core/skills/ai-dlc/steps/gate-validation.md"]),
             map_path, schema_path,
             _find_first(root, [".claude/team-roles/gate-adjudicator.md", "core/team-roles/gate-adjudicator.md"]),
             _find_first(root, ["VERSION"]), _find_first(root, [".claude/.ai-dlc-version"])]
    out = set()
    for p in found:
        if p and os.path.isfile(p):
            ap = os.path.abspath(p)
            out.add(os.path.relpath(ap, root) if ap.startswith(root + os.sep) else ap)
    return out


def _deriv_script():
    here = os.path.dirname(os.path.abspath(__file__))
    for c in (os.path.join(here, "validate-artifact-derivations.sh"),
              os.path.join(_root(), "scripts", "ai-dlc", "validate-artifact-derivations.sh")):
        if os.path.isfile(c):
            return c
    return None


_OPS_MEMO = {}
# The operand bytes one validate-artifact-derivations.sh start may carry: far under ARG_MAX (1 MiB on macOS,
# 2 MiB on Linux, both shared with the environment), so a corpus of any size is chunked and a small one is one start.
DERIV_ARGV_BYTES = 128 * 1024


def _argv_chunks(paths):
    chunk, size = [], 0
    for p in paths:
        n = len(os.fsencode(p)) + 1
        if chunk and size + n > DERIV_ARGV_BYTES:
            yield chunk
            chunk, size = [], 0
        chunk.append(p)
        size += n
    if chunk:
        yield chunk


def run_derivations(root, sc, lead, paths, fail):
    """validate-artifact-derivations.sh <lead> over <paths>, one start per DERIV_ARGV_BYTES of operands; returns
    (the first non-zero exit or 0, the starts' stdout joined). A start the OS refuses (E2BIG) is a named fail."""
    rc, out = 0, []
    for ch in _argv_chunks(paths):
        try:
            r = subprocess.run(["bash", sc] + list(lead) + ch, capture_output=True, text=True, cwd=root,
                               env=dict(os.environ, AI_DLC_PROJECT_ROOT=root), stdin=subprocess.DEVNULL)
        except OSError as exc:
            fail(f"DERIVATION-START: validate-artifact-derivations.sh could not be started over {len(ch)} "
                 f"file(s) ({exc}); the files the subjects' derivations name cannot be derived.")
        out.append(r.stdout)
        if r.returncode != 0 and rc == 0:
            rc = r.returncode
    return rc, "".join(out)


def run_derivations_present(root, sc, lead, md_files, fail):
    """run_derivations over `md_files`, asked again without the files that have vanished since they were listed: the
    validator exits non-zero on a missing operand. It asks again only after a failure that a vanished file can
    explain, so the set shrinks each time and a failure for any other cause is returned; only the last ask's
    stdout is."""
    md = sorted(md_files)
    while True:
        rc, out = run_derivations(root, sc, lead, md, fail)
        left = [f for f in md if not _vanished(os.path.join(root, f))] if rc != 0 else md
        if len(left) == len(md):
            return rc, out
        md = left


def derived_operands(root, md_files, fail):
    """{file: {path operands of its `derived` commands}} from `validate-artifact-derivations.sh --list`,
    asked once per file set in a run. A file operand is itself; a directory operand is the files under it,
    except that a token resolving to the project root (`.`, `''`, `./`, which are as often a grep pattern)
    and a directory named by or inside a PRUNED_DIRS name are no operand. A path is recorded, and its names
    compared with PRUNED_DIRS, in the spelling the disk holds (disk_spelling)."""
    key = (root, tuple(sorted(md_files)))
    if key not in _OPS_MEMO:
        _OPS_MEMO[key] = _derived_operands(root, md_files, fail)
    return _OPS_MEMO[key]


def _derived_operands(root, md_files, fail):
    ops = {}
    if not md_files:
        return ops
    sc = _deriv_script()
    if not sc:
        fail("CARRY-NO-DERIVATION-VALIDATOR: validate-artifact-derivations.sh is not beside this script, so "
             "the files a subject's `derived` blocks name cannot be hashed.")
    lrc, lout = run_derivations_present(root, sc, ["--list"], md_files, fail)
    if lrc != 0:
        fail(f"CARRY-DERIVATION-LIST: validate-artifact-derivations.sh --list exited {lrc}; the "
             f"files the subjects' derivations name cannot be derived.")
    for line in lout.splitlines():
        m = re.match(r"^  (.*?):([0-9]+)  (.*)$", line)
        if not m:
            continue
        f, cmd = m.group(1), m.group(3)
        try:
            toks = shlex.split(cmd)
        except ValueError:
            toks = cmd.split()
        for tk in toks:
            if tk.startswith("-") or os.path.isabs(tk) or ".." in tk.split("/"):
                continue
            ap = os.path.join(root, tk)
            if os.path.isfile(ap):
                ops.setdefault(f, set()).add(disk_spelling(root, tk))
            elif os.path.isdir(ap) and not _same_file(ap, root):
                rel = disk_spelling(root, tk)
                if not any(c in PRUNED_DIRS for c in rel.split("/")):
                    for p in walk_files(os.path.join(root, rel)):
                        ops.setdefault(f, set()).add(os.path.relpath(p, root))
    return ops


ROOTS_SOFT = False
_ROOTS_MEMO = {}


def _soft_roots():
    """--read-roots, --subjects and --carry-plan degrade on a malformed root declaration; merge and close refuse."""
    global ROOTS_SOFT
    ROOTS_SOFT = True


def gate_roots(gt, map_path, fail):
    """The gate type's read_roots: a consumer's extensions/gate-read-roots.json entry for it, else the map's
    list (core ships none), else []: the brief names its own roots and nothing carries. A malformed
    extension file, or a root with a `**` other than a trailing `/**`, refuses (merge, close) or, in the
    modes that only plan, is named on stderr and reads as no roots."""
    key = (gt, os.path.abspath(map_path))
    if key in _ROOTS_MEMO:
        return _ROOTS_MEMO[key]
    ext = os.path.join(os.path.dirname(os.path.abspath(map_path)), "extensions", ROOTS_EXT)
    roots = READ_ROOTS.get(gt)
    bad = ""
    if os.path.isfile(ext):
        try:
            with open(ext, "r", encoding="utf-8") as fh:
                d = json.load(fh)
        except (OSError, ValueError):
            d = None
        ok = isinstance(d, dict) and all(isinstance(v, list) and v and all(isinstance(t, str) and t for t in v)
                                         for v in d.values())
        if not ok:
            bad = f"READ-ROOTS-EXTENSION: {ext} is not an object of non-empty string lists keyed by gate type."
        elif gt in d:
            roots = d[gt]
    if not bad:
        for t in roots or []:
            if "**" in (t[:-3] if t.endswith("/**") else t):
                bad = (f"READ-ROOTS-GLOB: root {t!r} for {gt} uses `**` other than as a trailing `/**`; "
                       f"the adjudicator reads a root recursively and a glob does not.")
                break
    if bad:
        if not ROOTS_SOFT:
            fail(bad)
        sys.stderr.write(f"NOTE: {bad} It reads as no read_roots here.\n")
        roots = []
    _ROOTS_MEMO[key] = roots or []
    return _ROOTS_MEMO[key]


def roots_files(root, gt, sprint, map_path, fail):
    """The files under the gate's read_roots (the excluded ones included; check_subjects drops them)."""
    files = set()
    for t in gate_roots(gt, map_path, fail):
        files |= expand_template(root, t, sprint, fail)
    return files


def carry_excluded(root, files, sprint, fail):
    """The members of `files` a `carry_exclude` template names, matched on the PATH and never on what the disk holds
    now: a run-state file deleted since the roots were listed is still excluded. `files` are in the disk's spelling, so
    the template is read in it too, and a name the disk does not hold keeps its own. A template reads as expand_template reads it: a
    trailing `/**` is every path under the directory, anything else a glob whose `*` crosses no `/` and matches no
    leading dot."""
    under, globs, out = [], [], set()
    for tmpl in CARRY_EXCLUDE:
        t = fill_template(tmpl, sprint, fail)
        if t.endswith("/**"):
            d = disk_spelling(root, t[:-3])
            under.append("" if d == "." else d + "/")
        elif not t.endswith("/"):
            globs.append(disk_spelling(root, t).split("/"))
    for p in files:
        q = p.split("/")
        if p.startswith(tuple(under)) or any(
                len(g) == len(q) and all(fnmatch.fnmatchcase(b, a) and (a[:1] == "." or b[:1] != ".")
                                         for a, b in zip(g, q)) for g in globs):
            out.add(p)
    return out


_SUBJ_MEMO = {}


def check_subjects(root, gt, c, sprint, schema_path, map_path, ops, fail):
    """(rows, combined) for check `c`: rows are sorted (path, sha256); combined is the sha256 of
    `path NUL sha256 LF` lines, or the word EMPTY when the declared templates expand to no file that is still there
    to hash. The file set
    is the gate's, not the check's, so one pass computes it once."""
    key = (root, gt, str(sprint), schema_path, map_path, tuple(sorted((k, tuple(sorted(v))) for k, v in ops.items())))
    if key not in _SUBJ_MEMO:
        _SUBJ_MEMO[key] = _check_subjects(root, gt, c, sprint, schema_path, map_path, ops, fail)
    return _SUBJ_MEMO[key]


def _check_subjects(root, gt, c, sprint, schema_path, map_path, ops, fail):
    # The hash covers the read_roots less `carry_exclude`, the gate's own run-written state and the session's run
    # state (the brief's roots, `--read-roots`, keep the excluded ones); the derived-block operands are dropped the same way.
    files = roots_files(root, gt, sprint, map_path, fail)
    for f in list(files):
        files |= ops.get(f, set())
    # A listed file that has vanished by its hash is no member of the set: a record that held it then compares unequal.
    # One that is there and cannot be read refuses, and so does any spec input.
    files -= carry_excluded(root, files, sprint, fail)
    if not files:
        return [], "EMPTY"
    rows = []
    spec = spec_inputs(root, schema_path, map_path)
    for p in sorted(files | spec):
        ap = p if os.path.isabs(p) else os.path.join(root, p)
        try:
            rows.append((p, _sha_file(ap)))
        except OSError:
            if p not in spec and _vanished(ap):
                continue
            fail(f"CARRY-UNREADABLE: subject {p} of check {c} cannot be read.")
    if not any(p in files for p, _ in rows):
        return [], "EMPTY"
    blob = "".join(f"{p}\0{s}\n" for p, s in rows)
    return rows, hashlib.sha256(blob.encode("utf-8")).hexdigest()


def subject_md_files(root, gt, cids, sprint, map_path, fail):
    if not cids:
        return set()
    return {f for f in roots_files(root, gt, sprint, map_path, fail) if f.endswith(".md")}


def read_tsv(path):
    """{row key: {path: sha}} from a subjects tsv; a check's `*` is its combined hash, the one row a decision reads.
    A record whose file rows stand under each check id, not once under FILE_ROWS, gives the same `*` rows."""
    out = {}
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh.read().split("\n"):
            f = line.split("\t")
            if len(f) == 3:
                out.setdefault(f[0], {})[f[1]] = f[2]
    return out


def write_once(path, text, state, actor_name, fail, code):
    try:
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644)
    except OSError as exc:
        fail(f"{code}: {path} cannot be created ({exc}).")
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        fh.write(text)
    _seal_forget()
    if SEAL_LIB:
        r = _seal("--record-expect", state, "program:" + actor_name,
                  hashlib.sha256(text.encode("utf-8")).hexdigest(), path)
        if r.returncode != 0:
            sys.stderr.write(f"NOTE: the program seal row for {path} was not appended "
                             f"({(r.stderr.strip().splitlines() or [''])[0]}); it will not read as attested\n")


# The row key of a record's file rows. A check id is a number, a number and a letter, `H1`/`H2` or a kebab word: none
# holds `@`, so no check's rows are read as these.
FILE_ROWS = "@"


def tsv_text(per_check):
    """per_check: {check: (rows, combined)} -> the file text: each file once, then one combined row a check. The file
    set is the gate's (check_subjects), so every check holds the same rows."""
    order = sorted(per_check, key=lambda x: (len(x), x))
    lines = [f"{FILE_ROWS}\t{p}\t{s}" for p, s in next((per_check[c][0] for c in order), [])]
    lines += [f"{c}\t*\t{per_check[c][1]}" for c in order]
    return "".join(l + "\n" for l in lines)


_CARRY_MEMO = {}


def load_carry(gd, state, nonce, fail):
    """{check: (origin, combined)} from <nonce>.carry.tsv, or None when there is no record. A record that
    is present and not attested refuses: a hand-written one is exactly what the attestation is for."""
    p = os.path.join(gd, nonce + ".carry.tsv")
    if not os.path.lexists(p):
        return None
    if p in _CARRY_MEMO:
        return _CARRY_MEMO[p]
    if not seal_attested(state, ACT_CARRY, p):
        fail(f"CARRY-UNATTESTED: {p} is not the file `--carry-plan` wrote (its program row is absent or "
             f"records other bytes). Delete it and adjudicate every check of this pass.")
    out = {}
    with open(p, "r", encoding="utf-8") as fh:
        for line in fh.read().split("\n"):
            f = line.split("\t")
            if len(f) == 3:
                out[f[0]] = (f[1], f[2])
    _CARRY_MEMO[p] = out
    return out


def origin_parts(gd, origin):
    """The origin pass's part files when they are exactly 1..N of one N, else []."""
    ps = sorted(glob.glob(os.path.join(gd, origin + ".part-*of*.jsonl")))
    idx, cnt = [], set()
    for p in ps:
        m = PART_NAME_RE.match(os.path.basename(p))
        if m and m.group(1) == origin:
            idx.append(int(m.group(2)))
            cnt.add(int(m.group(3)))
    if not ps or len(cnt) != 1 or sorted(idx) != list(range(1, cnt.copy().pop() + 1)):
        return []
    return ps


_ORIGIN_MEMO = {}


def _origin_load(gd, state, gt, origin):
    """What an origin pass says, read once per run: `pre` is the refusal that holds for every check, `post` the
    one that holds for every check not named carried, and `rows` the origin's sealed part rows by check id."""
    k = (gd, gt, origin)
    if k in _ORIGIN_MEMO:
        return _ORIGIN_MEMO[k]
    o = {"pre": "", "ov": None, "post": "", "series": set(), "rows": {}}
    vp = os.path.join(gd, origin + ".verdict.json")
    try:
        with open(vp, "r", encoding="utf-8") as fh:
            ov = json.load(fh)
    except (OSError, ValueError):
        o["pre"] = "CARRY-PRIOR-NO-VERDICT"
        ov = None
    if not o["pre"]:
        if not isinstance(ov, dict) or ov.get("gate_type") != gt or ov.get("gate_nonce") != origin:
            o["pre"] = "CARRY-PRIOR-MISMATCH"
        elif not seal_attested(state, ACT_VERDICT, vp):
            o["pre"] = "CARRY-PRIOR-UNATTESTED"
    o["ov"] = ov
    if not o["pre"]:
        ps = origin_parts(gd, origin)
        if not ps:
            o["post"] = "CARRY-PRIOR-UNSHARDED"
        elif not seal_parts_ok(state, ps):
            o["post"] = "CARRY-PART-UNSEALED"
        else:
            o["series"] = {str(r.get("gate_series_id")) for p in ps for r in map(json_line, part_raw(p))}
            for p in ps:
                for r in map(json_line, part_raw(p)):
                    if isinstance(r.get("check_id"), str):
                        o["rows"][r["check_id"]] = r
    _ORIGIN_MEMO[k] = o
    return o


def origin_row(gd, state, gt, origin, c):
    """(row, series, catalog, reason): check c's row from the origin pass's SEALED part. The merged
    verdict is RECORD-ONLY, so a row is never read from it."""
    o = _origin_load(gd, state, gt, origin)
    if o["pre"]:
        return None, None, None, o["pre"]
    ov = o["ov"]
    if isinstance(ov.get("carried"), dict) and c in ov["carried"]:
        return None, None, None, "CARRY-CHAINED"
    if o["post"]:
        return None, None, None, o["post"]
    series = o["series"]
    row = o["rows"].get(c)
    if row is None:
        return None, None, None, "CARRY-NOT-IN-PRIOR"
    if row.get("gate_nonce") != origin or len(series) != 1 or str(ov.get("gate_series_id")) not in series:
        return None, None, None, "CARRY-SERIES-MOVED"
    vrow = next((e for e in ov.get("verdicts", []) if isinstance(e, dict) and str(e.get("check_id")) == c), None)
    if (vrow is None or vrow.get("verdict") != row.get("verdict") or vrow.get("evidence") != row.get("evidence")
            or "waiver_id" in row or "carried" in row or "carried_from" in row):
        return None, None, None, "CARRY-PRIOR-ROW-MISMATCH"
    if row.get("verdict") != "PASS":
        return None, None, None, "CARRY-NOT-PASS"
    return row, str(ov.get("gate_series_id")), str(row.get("catalog")), ""


def part_raw(p):
    try:
        with open(p, "r", encoding="utf-8") as fh:
            return [l for l in fh.read().splitlines() if l.strip()]
    except OSError:
        return []


def json_line(raw):
    try:
        d = json.loads(raw)
    except ValueError:
        return {}
    return d if isinstance(d, dict) else {}


def find_prior(state, gd, gt, nonce, cur):
    """The newest earlier arms record of the same gate, gate type, sprint and stories, or None. When that
    pass has no verdict nothing is carried: an older pass is not the one the lead just re-ran."""
    d = os.path.join(state, "gate-run")
    best = None
    for fn in sorted(os.listdir(d)) if os.path.isdir(d) else []:
        n = fn[:-5] if fn.endswith(".json") else None
        if not n or not re.match(PATTERNS["gate_nonce"], n) or n.rsplit("-", 1)[0] != gt or n[-16:] >= nonce[-16:]:
            continue
        a = load_arms(state, n)
        if (a and a.get("gate_type") == gt and a.get("gate") == cur.get("gate") and a.get("sprint") == cur.get("sprint")
                and a.get("stories") == cur.get("stories")):
            best = n
    return best


def mode_subjects(gt, nonce, verdict_path, schema_path, map_path, E, fail):
    _soft_roots()
    state = _merge_state_dir(verdict_path)
    gd = os.path.dirname(os.path.abspath(verdict_path))
    if gt == "implementation":
        fail("SUBJECTS-IMPLEMENTATION: an implementation gate's subject moves on every remediation and "
             "carries nothing.")
    if not re.match(PATTERNS["gate_nonce"], nonce) or nonce.rsplit("-", 1)[0] != gt:
        fail(f"SUBJECTS-NONCE: {nonce!r} is not a {gt} gate_nonce.")
    arms = load_arms(state, nonce)
    if arms is None or arms.get("gate_type") != gt:
        fail(f"SUBJECTS-NO-ARMS: {os.path.join(state, 'gate-run', nonce + '.json')} is absent or names another "
             f"gate type; run `gate-run.sh arms` first.")
    out = os.path.join(gd, nonce + ".subjects.tsv")
    if os.path.lexists(out):
        # A re-run after a lead compaction or resume: the record is written once and left as it is.
        print(f"VALIDATE-GATE-ADJUDICATION: SUBJECTS ({out}, already recorded; left as is, "
              f"{'attested' if seal_attested(state, ACT_SUBJECTS, out) else 'NOT attested, so it will not serve as a prior'})")
        sys.exit(0)
    if not SEAL_LIB:
        fail("SUBJECTS-NO-SEAL: content-seal.sh is not beside this script, so the record cannot be attested.")
    root = _root()
    decl = [c for c in E if gt in CARRY_BY_GATE.get(c, {})]
    ops = derived_operands(root, subject_md_files(root, gt, decl, arms.get("sprint"), map_path, fail), fail)
    per = {c: check_subjects(root, gt, c, arms.get("sprint"), schema_path, map_path, ops, fail) for c in decl}
    os.makedirs(gd, exist_ok=True)
    write_once(out, tsv_text(per), state, ACT_SUBJECTS, fail, "SUBJECTS-EXISTS")
    print(f"VALIDATE-GATE-ADJUDICATION: SUBJECTS ({out}, {len(per)} declared check(s) for {gt}, "
          f"{sum(1 for v in per.values() if v[1] == 'EMPTY')} empty)")
    sys.exit(0)


def mode_carry_plan(gt, nonce, verdict_path, schema_path, map_path, E, fail):
    _soft_roots()
    state = _merge_state_dir(verdict_path)
    gd = os.path.dirname(os.path.abspath(verdict_path))
    # EVERY STATE THE PLAN CANNOT ACT ON DEGRADES TO "CARRY NOTHING, ADJUDICATE EVERYTHING". A lead that
    # compacts and re-runs, skips a step, or runs this on a gate that cannot carry loses the saving and
    # never the gate.
    def none(why):
        sys.stderr.write(f"NOTE: {why}; nothing is carried and every check is adjudicated.\n")
        print("CARRY none")
        print(f"UNCARRIED-COUNT {len(E)}")
        sys.exit(0)
    if gt not in CARRY_GATES:
        none(f"CARRY-GATE: {gt} is not one of {list(CARRY_GATES)}")
    if not gate_roots(gt, map_path, fail):
        none(f"CARRY-NO-ROOTS: {gt} declares no read_roots (no core list, no extensions/{ROOTS_EXT} entry)")
    if not re.match(PATTERNS["gate_nonce"], nonce) or nonce.rsplit("-", 1)[0] != gt:
        none(f"CARRY-NONCE: {nonce!r} is not a {gt} gate_nonce")
    cur = load_arms(state, nonce)
    if cur is None or cur.get("gate_type") != gt:
        none(f"CARRY-NO-ARMS: gate-run/{nonce}.json is absent or names another gate type")
    out = os.path.join(gd, nonce + ".carry.tsv")
    if os.path.lexists(out):
        # A re-run: the record the first run wrote is the plan, re-printed. An unattested one is a hand-written
        # record; `--expected --nonce` and `--merge` refuse it by name, with the remedy.
        rec = load_carry(gd, state, nonce, fail)
        for c in E:
            print(f"CARRY {c} {rec[c][0]}" if c in rec else f"ADJUDICATE {c} CARRY-RECORDED")
        print(f"UNCARRIED-COUNT {len([c for c in E if c not in rec])}")
        sys.exit(0)
    if os.path.lexists(verdict_path) or glob.glob(os.path.join(gd, nonce + ".part-*")):
        none(f"CARRY-LATE: pass {nonce} already has a verdict or a part and no carry record, so none can be written now")
    if not SEAL_LIB:
        none("CARRY-NO-SEAL: content-seal.sh is not beside this script, so no record can be attested")
    prior = find_prior(state, gd, gt, nonce, cur)
    if prior is None or not os.path.isfile(os.path.join(gd, prior + ".verdict.json")):
        print("CARRY none")
        print(f"UNCARRIED-COUNT {len(E)}")
        sys.exit(0)
    root = _root()
    sprint = cur.get("sprint")
    reasons = {}
    for c in E:
        if c in NEVER_CARRY:
            reasons[c] = "CARRY-REFUSED-CHECK"
        elif gt not in CARRY_BY_GATE.get(c, {}):
            reasons[c] = "NOT-DECLARED"
    cand = [c for c in E if c not in reasons]
    carried = {}
    plevel = ""
    ptsv = os.path.join(gd, prior + ".subjects.tsv")
    pmerge = os.path.join(gd, prior + ".merge-subjects.tsv")
    if cand:
        if os.path.isfile(ptsv):    # the ptsv attestation below is a start this step makes anyway
            _seal_prefetch([("--program-row", state, ACT_SUBJECTS, ptsv)]
                           + ([("--program-row", state, ACT_MERGE_SUBJECTS, pmerge)] if os.path.isfile(pmerge) else [])
                           + origin_reads(gd, state, prior))
        if not seal_attested(state, ACT_SUBJECTS, ptsv) or not os.path.isfile(ptsv):
            plevel = "CARRY-SUBJECTS-UNATTESTED"
        elif not seal_attested(state, ACT_MERGE_SUBJECTS, pmerge) or not os.path.isfile(pmerge):
            plevel = "CARRY-MERGE-RECORD-UNATTESTED"
    spawn_min = None
    if cand and not plevel:
        t0 = _ep(prior[-16:], "%Y%m%dT%H%M%SZ")
        ts_sp = [t for t in (_ep(r.get("ts"), "%Y-%m-%dT%H:%M:%SZ") for r in _rows(os.path.join(state, "spawn-ledger.jsonl"))
                             if (r.get("role") or "") == "gate-adjudicator") if t is not None and t0 is not None
                 and t0 <= t <= t0 + 900]
        rts = program_row_ts(state, ACT_SUBJECTS, "gate-adjudication/" + prior + ".subjects.tsv")
        rt = _ep(rts, "%Y-%m-%dT%H:%M:%SZ") if rts else None
        if not ts_sp or rt is None:
            plevel = "CARRY-NO-DISPATCH-WINDOW"
        elif rt > min(ts_sp):
            plevel = "CARRY-SUBJECTS-LATE"
    if cand and not plevel:
        mdset = subject_md_files(root, gt, cand, sprint, map_path, fail)
        ops = derived_operands(root, mdset, fail)
        drc = run_derivations_present(root, _deriv_script(), [], mdset, fail)[0] if mdset else 0
        if drc != 0:
            plevel = "CARRY-DERIVATIONS-FAIL"
    if plevel:
        for c in cand:
            reasons[c] = plevel
        cand = []
    pt, pm = (read_tsv(ptsv), read_tsv(pmerge)) if cand else ({}, {})
    ledger = _rows(os.path.join(state, "planning-artifacts", ".artifact-writes.jsonl"))
    win_lo = _nonce_iso(prior)
    for c in cand:
        row, series, catalog, why = origin_row(gd, state, gt, prior, c)
        if why:
            reasons[c] = why
            continue
        win_hi = str(_origin_load(gd, state, gt, prior)["ov"].get("generated_at"))
        rows, comb = check_subjects(root, gt, c, sprint, schema_path, map_path, ops, fail)
        if comb == "EMPTY":
            reasons[c] = "CARRY-EMPTY-SUBJECT"
        elif not (pt.get(c, {}).get("*") == comb == pm.get(c, {}).get("*")):
            reasons[c] = "CARRY-SUBJECT-MOVED"
        elif any(r.get("kind") == "artifact-write" and (r.get("agent_id") or "") != ""
                 and r.get("path") in {p for p, _ in rows}
                 and win_lo <= str(r.get("ts")) <= win_hi for r in ledger):
            reasons[c] = "CARRY-WRITTEN-IN-WINDOW"
        else:
            carried[c] = (prior, comb)
    if carried and len(carried) == len(E):
        none("CARRY-ALL: every check of this pass is carryable, which leaves nothing to adjudicate")
    if carried:
        text = "".join(f"{c}\t{o}\t{s}\n" for c, (o, s) in sorted(carried.items(), key=lambda kv: (len(kv[0]), kv[0])))
        write_once(out, text, state, ACT_CARRY, fail, "CARRY-EXISTS")
    for c in E:
        print(f"CARRY {c} {carried[c][0]}" if c in carried else f"ADJUDICATE {c} {reasons[c]}")
    print(f"UNCARRIED-COUNT {len(E) - len(carried)}")
    sys.exit(0)


def carried_envelope_ok(gd, state, nonce, gt, V_carried, E, schema_path, map_path, fail):
    """Re-hash every carried check now; returns {check: origin}. Used by --merge and by the adjudicate mode."""
    carry_prefetch(gd, state, nonce, False)
    carry = load_carry(gd, state, nonce, fail)
    if carry is None:
        fail(f"CARRY-UNATTESTED: the verdict names carried checks and {nonce}.carry.tsv is absent.")
    arms = load_arms(state, nonce)
    if arms is None:
        fail(f"CARRY-NO-ARMS: gate-run/{nonce}.json is absent; the carried subjects cannot be re-hashed.")
    root = _root()
    if V_carried is not None and {c: o for c, (o, _) in carry.items()} != V_carried:
        fail("CARRY-ENVELOPE-MISMATCH: the verdict's `carried` map is not the one the attested carry record holds.")
    if not set(carry) <= set(E) or set(carry) & NEVER_CARRY:
        fail(f"CARRY-NOT-EXPECTED: carried check(s) {sorted(set(carry) - set(E))} are not escalated here, or are never carried.")
    if set(carry) >= set(E):
        fail("CARRY-ALL: every check of this pass is carried; nothing was adjudicated.")
    ops = derived_operands(root, subject_md_files(root, gt, list(carry), arms.get("sprint"), map_path, fail), fail)
    for c, (o, s) in sorted(carry.items(), key=lambda kv: (len(kv[0]), kv[0])):
        if gt not in CARRY_BY_GATE.get(c, {}):
            fail(f"CARRY-NOT-DECLARED: check {c} declares no subject for {gt} but is carried.")
        _, comb = check_subjects(root, gt, c, arms.get("sprint"), schema_path, map_path, ops, fail)
        if comb != s:
            fail(f"CARRY-SUBJECT-MOVED: check {c}'s subject files no longer hash as they did when the carry "
                 f"was planned (origin {o}). Take a fresh nonce (`gate-run.sh arms`) and adjudicate the pass again.")
        # The origin's own merge-time record is the second reading: the plan's equality is re-asked here, so a
        # plan that carried over a moved subject is refused at the merge and again at the close.
        om = os.path.join(gd, o + ".merge-subjects.tsv")
        if not os.path.isfile(om) or not seal_attested(state, ACT_MERGE_SUBJECTS, om):
            fail(f"CARRY-MERGE-RECORD-UNATTESTED: {om} is absent or not the file the origin's merge wrote.")
        if read_tsv(om).get(c, {}).get("*") != comb:
            fail(f"CARRY-SUBJECT-MOVED: check {c}'s subject files do not hash as they did at origin {o}'s merge; "
                 f"take a fresh nonce (`gate-run.sh arms`) and adjudicate the pass again.")
    return carry


def write_merge_subjects(gd, state, nonce, gt, E, schema_path, map_path):
    """<nonce>.merge-subjects.tsv: every declared check's combined hash at merge time, written BEFORE the verdict.
    A merge with no arms record to read the sprint from, or with no declared check, writes none; any other
    failure to derive or write it refuses the merge (MERGE-SUBJECTS-UNWRITTEN), so no verdict stands without it."""
    decl = [c for c in E if gt in CARRY_BY_GATE.get(c, {})]
    arms = load_arms(state, nonce)
    if gt == "implementation" or not decl or arms is None:
        return
    root = _root()
    out = os.path.join(gd, nonce + ".merge-subjects.tsv")
    if os.path.lexists(out):
        return    # a re-merge after the verdict was removed: the first record stands, and a stale one only ever fails safe

    def fail(m):
        refuse(f"--merge: MERGE-SUBJECTS-UNWRITTEN: {out} cannot be produced, so no verdict is written: {m}")
    ops = derived_operands(root, subject_md_files(root, gt, decl, arms.get("sprint"), map_path, fail), fail)
    per = {c: check_subjects(root, gt, c, arms.get("sprint"), schema_path, map_path, ops, fail) for c in decl}
    write_once(out, tsv_text(per), state, ACT_MERGE_SUBJECTS, fail, "MERGE-SUBJECTS-EXISTS")


def main():
    global BINDING_STATUSES, CLASSES, DERIV, E, ESCALATED_CLASS, MARKER, PART_ENV_KEYS, \
        PART_ITEM_FIELDS, PART_LINE_KEYS, PART_NAME_RE, PART_OPT_KEYS, PATTERNS, S, SEAL_AGENT_RE, \
        SEAL_LIB, SERIES_FORM_FROM, V, _, _auth, _binding, _cov_fails, _gt, _hs, _m, _nonce_ts, _sid, \
        _slug, _sn, _sts, _vs, _window, adj, agents, aid, blocking, by_id, cat, catalog, checks, cid, \
        cid_s, counts, cp_n, cp_nonce, cp_part, e, elapsed, entry, exc, expires, extra, f, fails, fd, \
        fh, gate_type, got, header, hit, idx, in_force, in_force_status, indices, m, map_path, \
        merge_parts, merged, mnonce, mode, n, p, parts, pcount, pi, pn, raw, reason, row, rows, \
        schema_path, seal_ids, seen_at, series_paths, shared, si, sibling_path, sn, spec, sprint_ok, \
        stem, suffix, suppressed, twice, unbounded_cites, unknown, unverified_cites, unwaived, val, \
        vbase, verdict_of, verdict_path, verifier_errors, vsprint, w, waived, waivers, want, wid

    mode = sys.argv[1]
    gate_type = sys.argv[2]
    verdict_path = sys.argv[3]
    schema_path = sys.argv[4]
    map_path = sys.argv[5]
    sibling_path = sys.argv[6]
    series_paths = sys.argv[7:]

    with open(schema_path, "r", encoding="utf-8") as fh:
        S = json.load(fh)

    DERIV = S["derivation"]
    CLASSES = set(DERIV["adjudication_classes"])
    ESCALATED_CLASS = DERIV["escalated_class"]
    MARKER = S["envelope"]["marker"]
    PATTERNS = S["patterns"]


    checks = parse_map(map_path)

    # Enum / coverage guard — runs over EVERY check, independent of gate_type: a typo anywhere is
    # a hole in the taxonomy, and the honest failure is at the derivation layer, exit 2.
    unknown = [(cid, adj) for cid, adj, _ in checks if adj is None or adj not in CLASSES]
    if unknown:
        for cid, adj in unknown:
            sys.stderr.write(
                f"FAIL (derivation): check '{cid}' has adjudication '{adj}', which is not one of "
                f"{sorted(CLASSES)}. An unknown value is not a fourth class — it is a hole the "
                f"escalation predicate falls through, so a check that should be judged is judged by "
                f"no one. Fix the enforcement-map value.\n"
            )
        sys.exit(2)


    _known_gts = {g for _, _, gts in checks for g in gts if g != "universal"}
    _bad = [(c, k, v) for c, kv in BY_GATE.items() for k, v in kv
            if k not in _known_gts or v not in CLASSES]
    if _bad:
        for c, k, v in _bad:
            sys.stderr.write(
                f"FAIL (derivation): check '{c}' adjudication_by_gate names '{k}: {v}'; the key must be a "
                f"gate_type some check declares ({sorted(_known_gts)}) and the value one of "
                f"{sorted(CLASSES)}. Fix the enforcement-map entry.\n"
            )
        sys.exit(2)

    if mode == "series":
        run_series()

    if mode == "read-roots":
        # The adjudicator brief's artifact roots, one per line: the gate type's `read_roots` (or a consumer's
        # extensions/gate-read-roots.json entry) with {sprint} filled when a sprint is given.
        sp = os.environ.get("GA_SPRINT", "")
        _soft_roots()
        rts = gate_roots(gate_type, map_path, refuse)
        if not rts:
            print(f"NONE: {gate_type} declares no read_roots; the brief names the artifact roots by the lead's choice")
        for t in rts:
            expand_template(os.getcwd(), t, sp or "0", refuse)
            print(t.replace("{sprint}", sp) if sp else t)
        sys.exit(0)


    E = escalated_for(gate_type)
    SEAL_LIB = os.environ.get("GA_SEAL", "")

    if mode == "subjects":
        mode_subjects(gate_type, os.environ.get("GA_NONCE", ""), verdict_path, schema_path, map_path, E, refuse)
    if mode == "carry-plan":
        mode_carry_plan(gate_type, os.environ.get("GA_NONCE", ""), verdict_path, schema_path, map_path, E, refuse)

    # --------------------------------------------------------------- one shard of the worklist
    # A CONTIGUOUS, BALANCED SLICE of the list the bare mode prints, in that list's order: shard i
    # of N is E[(i-1)*L//N : i*L//N]. Every shard runs this same line over the same E, so the N
    # slices are disjoint and their concatenation in index order IS the bare output — no shard
    # depends on another having run. N above L is refused rather than answered with an empty
    # slice: an empty shard dispatches an adjudicator with nothing to judge, and its empty part
    # is exactly what a non-delivered part looks like.
    if mode == "expected" and os.environ.get("GA_SHARD", ""):
        spec = os.environ["GA_SHARD"]
        m = re.match(r"^([1-9][0-9]*)/([1-9][0-9]*)$", spec)
        if not m:
            refuse(f"--shard {spec!r} is not <i>/<N> with 1 <= i <= N.")
        si, sn = int(m.group(1)), int(m.group(2))
        if si > sn:
            refuse(f"--shard {spec!r}: index {si} is above the shard count {sn}.")
        # WITH --nonce, THE SLICE IS OVER THE CHECKS THE PASS'S CARRY RECORD LEAVES TO JUDGE. The record is
        # read only when it exists and only when it is attested; a pass with none slices E as ever.
        W = E
        if os.environ.get("GA_NONCE", ""):
            _nn = os.environ["GA_NONCE"]
            if not re.match(PATTERNS["gate_nonce"], _nn) or _nn.rsplit("-", 1)[0] != gate_type:
                refuse(f"--nonce {_nn!r} is not a {gate_type} gate_nonce.")
            _st = "_bmad-output"
            _st = _st if os.path.isabs(_st) else os.path.join(_root(), _st)
            _carry = load_carry(os.path.join(_st, "gate-adjudication"), _st, _nn, refuse)
            if _carry:
                if not set(_carry) <= set(E) or set(_carry) & NEVER_CARRY:
                    refuse(f"CARRY-NOT-EXPECTED: {_nn}.carry.tsv names check(s) outside the escalated set or never carried.")
                W = [c for c in E if c not in _carry]
                if not W:
                    refuse("CARRY-ALL: the carry record leaves nothing to adjudicate.")
        if sn > len(W):
            refuse(f"--shard {spec!r}: {sn} shard(s) over {len(W)} check(s) to judge for "
                   f"{gate_type} leaves a shard with nothing to judge. Use N <= {len(W)}.")
        for cid in W[(si - 1) * len(W) // sn: si * len(W) // sn]:
            print(cid)
        sys.exit(0)

    if mode == "expected":
        if not E:
            print(f"0 escalated checks for {gate_type}")
        else:
            for cid in E:
                print(cid)
        sys.exit(0)


    # ------------------------------------------------------- merge shard parts into one verdict
    # THE JOIN THAT MAKES A SHARDED GATE READ AS ONE VERDICT. Every shard writes
    # <nonce>.part-<i>of<N>.jsonl beside the verdict path, one JSON object per line and one line
    # per check it judged. A line is the v1 per-check object plus the four envelope values a
    # merged file needs and a shard is the only one to know:
    #   {"gate_nonce", "gate_series_id", "catalog", "adjudicator_agent_id",
    #    "check_id", "verdict", "evidence"}
    # `.jsonl` and never `.json`: --series walks gate-adjudication/ recursively and exits 2 on any
    # `.json` that is not a verdict, so a part named `.json` would stop the stall rung on every
    # sharded pass.
    #
    # EVERY REFUSAL IS EXIT 2 AND WRITES NOTHING. The union is checked before the file exists, so a
    # refused merge leaves the nonce path empty and the gate reads it as non-delivery, exactly as
    # it reads a dispatch that never returned. The refusals: a verdict path that is not
    # <nonce>.verdict.json for this gate type, or that already exists (a merge never overwrites a
    # verdict — overwriting is the hand-assembled-verdict shape the binding arm exists for); a part
    # whose filename does not carry this nonce, or a part set whose indices are not exactly 1..N
    # under one N; any line whose gate_nonce is not the verdict path's stem; gate_series_id or
    # catalog differing between lines; a line missing a field; any check_id appearing twice; and a
    # union that is not exactly `--expected <gate_type>`. The per-check fields are read against
    # the schema's own item_fields, so the part cannot pass a shape the coverage arms then refuse.
    #
    # THEN IT IS --coverage. The merged file is written with O_EXCL and this program falls through
    # into the envelope arms and `coverage_arms()` as `--coverage` runs them, and returns their
    # verdict. The dispatch binding is not run here, for the reason the coverage mode gives; the
    # lead's full run decides the gate.
    # THE CONTENT SEAL AND THE DERIVED ADJUDICATOR ID (BL-530 claims b and c). `content-seal.sh`, beside
    # this script, owns the sealed set (a `<nonce>.part-<i>of<N>.jsonl` is in it), the seal row and the
    # comparison; the PostToolUse recorder `ai-dlc-content-seal.sh` appends a row after every Write or
    # Edit of a part. Here:
    #   1. every part whose bytes differ from its newest seal row is REFUSED, naming that row's writer and
    #      the remedy -- a part amended through Bash (`python3` open-for-write, `printf >>`) after its
    #      last Write or Edit;
    #   2. a part WITH a seal row has its adjudicator_agent_id DERIVED, never read: the newest row's
    #      `agent_id` -> `<transcript_path minus .jsonl>/subagents/agent-<id>.meta.json` `toolUseId` ->
    #      every spawn-ledger row carrying that id names role `gate-adjudicator`. A row with no agent_id
    #      (the top-level session wrote the part last), no readable meta, no toolUseId, no spawn row, or a
    #      spawn row of another role REFUSES. The self-report is then compared only when it is
    #      real-shaped (AGENT_ID_ERE) and refused when it differs (BL-536's rule); `gate-adjudicator`,
    #      a descriptive label or empty is ignored, and the merged id is the derived one;
    #   3. a part with NO seal row is REFUSED when this tree's ledger holds a TOOL seal row (actor `agent`
    #      or `session`, `content-seal.sh --first-tool-ts`, the --check root filter) dated BEFORE the
    #      part's nonce: the recorder was live when the gate began, so a Write would have left a row and
    #      the part came through Bash. Remedy: re-dispatch the adjudicator, writing with Write. The
    #      recorder's append is silent on failure, so a lost row is refused the same way, toward
    #      re-dispatch -- the conservative direction. A gate whose nonce predates the first tool seal
    #      (or a ledger with none) keeps today's behaviour: its self-reported id is required non-empty
    #      and merged as written, so nothing already on a consumer's disk moves.
    # An UNSHARDED verdict is not a part and is untouched here: it keeps the `.verdict-writes.jsonl`
    # binding the guard records and the dispatch-binding arm below reads.
    SEAL_LIB = os.environ.get("GA_SEAL", "")
    SEAL_AGENT_RE = None


    # --------------------------------------------- THE PER-PART CONTRACT (--merge, --check-part)
    # ONE SITE for the part line's key set and for every check on a part that needs no other part:
    # the filename shape, a readable file, each line a JSON object with EXACTLY these keys, a
    # gate_nonce equal to the part's nonce, non-empty envelope values, and the schema's non_empty /
    # enum item checks. --merge calls these per row, in its own order, so its refusals are the text
    # it always printed; --check-part calls the same functions on one part, so a shard self-checking
    # its part is checked against the merge's own contract rather than a copy of it (BL-743: a
    # shard wrote 10 keys per row, envelope fields included, and only the merge found out).
    if mode in ("merge", "check-part"):
        PART_ITEM_FIELDS = next(f for f in S["fields"] if f["name"] == "verdicts")["item_fields"]
        PART_ENV_KEYS = ("gate_nonce", "gate_series_id", "catalog", "adjudicator_agent_id")
        # The REQUIRED key set; an item field the schema marks `required: false` (waiver_id) may also
        # appear, and nothing else may. rules.waiver_id decides when it must.
        PART_OPT_KEYS = {f["name"] for f in PART_ITEM_FIELDS if f.get("required") is False}
        PART_LINE_KEYS = set(PART_ENV_KEYS) | {f["name"] for f in PART_ITEM_FIELDS} - PART_OPT_KEYS
    PART_NAME_RE = re.compile(r"^(.*)\.part-([1-9][0-9]*)of([1-9][0-9]*)\.jsonl$")


    # --check-part <part>: THE SHARD'S SELF-CHECK. The per-row contract above on one part, before the
    # shard returns its path. It does NOT check what needs the other parts or the state tree -- the
    # shard count and indices, a duplicate check_id, the union against --expected, series/catalog
    # agreement, the content seal -- and so the merge can still refuse a part this passes.
    # adjudicator_agent_id is held non-empty, as the merge holds a part with no seal row: the shard
    # can always write its own id, and the merge replaces it with the derived one where a seal exists.
    if mode == "check-part":
        cp_part = sys.argv[7]
        cp_nonce, _, _ = part_name(cp_part, "--check-part")
        cp_n = 0
        for n, raw in part_lines(cp_part, "--check-part"):
            part_row(cp_part, n, raw, cp_nonce, "--check-part", False)
            cp_n += 1
        if cp_n == 0:
            refuse(f"--check-part: part {cp_part} carries no line; --expected --shard never "
                   f"derives an empty slice, so an empty part is a non-delivered one.")
        print(f"VALIDATE-GATE-ADJUDICATION: PART-OK ({cp_part}, {cp_n} line(s)) -- the per-row "
              f"contract only; the merge checks the parts against each other")
        sys.exit(0)


    if mode == "merge":
        merge_parts = sys.argv[7:]
        vbase = os.path.basename(verdict_path)
        if not vbase.endswith(".verdict.json"):
            refuse(f"--merge: verdict path {verdict_path} does not end in .verdict.json.")
        mnonce = vbase[: -len(".verdict.json")]
        if not re.match(PATTERNS["gate_nonce"], mnonce) or mnonce.rsplit("-", 1)[0] != gate_type:
            refuse(f"--merge: verdict path stem {mnonce!r} is not a {gate_type} gate_nonce.")
        if os.path.lexists(verdict_path):
            refuse(f"--merge: {verdict_path} already exists. A merge writes a verdict once and "
                   f"never overwrites one.")
        if not os.path.isdir(os.path.dirname(os.path.abspath(verdict_path))):
            refuse(f"--merge: the directory of {verdict_path} does not exist.")
        gdm = os.path.dirname(os.path.abspath(verdict_path))
        stm = _merge_state_dir(verdict_path)
        carry_prefetch(gdm, stm, mnonce, True, merge_seal_reads(merge_parts, verdict_path))
        carry = load_carry(gdm, stm, mnonce, lambda m: refuse(f"--merge: {m}")) or {}
        if carry and (not set(carry) <= set(E) or set(carry) & NEVER_CARRY):
            refuse("--merge: CARRY-NOT-EXPECTED: carry record names check(s) outside the escalated set, or never carried.")
        if carry and set(carry) >= set(E):
            refuse("--merge: CARRY-ALL: the carry record covers every escalated check.")
        TU = [c for c in E if c not in carry]
        counts, indices = set(), []
        for p in merge_parts:
            _, pi, pcount = part_name(p, "--merge", mnonce)
            indices.append(pi)
            counts.add(pcount)
        if len(counts) != 1:
            refuse(f"--merge: parts disagree on the shard count: {sorted(counts)}.")
        pn = counts.pop()
        if sorted(indices) != list(range(1, pn + 1)):
            refuse(f"--merge: part indices {sorted(indices)} are not exactly 1..{pn} — a slice is "
                   f"missing or named twice.")
        if pn > (len(E) if carry else len(TU)):
            refuse(f"--merge: {pn} part(s) over {len(E) if carry else len(TU)} check(s) to judge for {gate_type}; "
                   f"--expected --shard refuses that count, so no shard derived its worklist.")
        seal_ids = merge_seal(merge_parts, verdict_path)
        rows, agents, shared = [], [], {}
        for idx, p in sorted(zip(indices, merge_parts)):
            for n, raw in part_lines(p, "--merge"):
                row = part_row(p, n, raw, mnonce, "--merge", p in seal_ids, shared)
                # THE BL-536 RULE, for the adjudicator: the self-report is compared only when it is
                # REAL-SHAPED (AGENT_ID_ERE, owned by content-seal.sh) and then must equal the derived id;
                # any other value -- `gate-adjudicator`, a descriptive label, empty -- is ignored.
                aid = row["adjudicator_agent_id"]
                if p in seal_ids:
                    if SEAL_AGENT_RE is not None and SEAL_AGENT_RE.match(aid) and aid != seal_ids[p]:
                        refuse(f"--merge: {p}:{n} self-reports adjudicator_agent_id {aid!r}, but the content "
                               f"seal derives {seal_ids[p]!r} for the gate-adjudicator dispatch that wrote "
                               f"the part; the id was written by someone else.")
                    aid = seal_ids[p]
                if aid not in agents:
                    agents.append(aid)
                rows.append((str(row["check_id"]), p,
                             {f["name"]: row[f["name"]] for f in PART_ITEM_FIELDS if f["name"] in row}))
        seen_at = {}
        for cid, p, _ in rows:
            seen_at.setdefault(cid, []).append(p)
        twice = sorted((c for c in seen_at if len(seen_at[c]) > 1), key=lambda x: (len(x), x))
        if twice:
            refuse(f"--merge: check_id(s) {twice} appear more than once across the parts "
                   f"({', '.join(f'{c}: {seen_at[c]}' for c in twice)}).")
        got, want = set(seen_at), set(TU)
        if carry and got == set(E):
            # Every check was judged (the lead dispatched the whole set after a refusal): the carry record is
            # not acted on, and the verdict carries nothing.
            carry, TU, want = {}, list(E), set(E)
        elif carry and pn > len(TU):
            refuse(f"--merge: {pn} part(s) over {len(TU)} check(s) to judge for {gate_type}; "
                   f"--expected --shard refuses that count, so no shard derived its worklist.")
        if got != want:
            refuse(f"--merge: the parts' union is not --expected {gate_type}: missing "
                   f"{sorted(want - got, key=lambda x: (len(x), x))}, unexpected "
                   f"{sorted(got - want, key=lambda x: (len(x), x))}.")
        by_id = {cid: entry for cid, _, entry in rows}
        if carry:
            carried_envelope_ok(gdm, stm, mnonce, gate_type, None, E, schema_path, map_path,
                                lambda m: refuse(f"--merge: {m}"))
            for c, (o, _s) in carry.items():
                orow, oseries, ocatalog, why = origin_row(gdm, stm, gate_type, o, c)
                if why:
                    refuse(f"--merge: {why}: check {c} cannot be carried from {o}.")
                if oseries != shared["gate_series_id"]:
                    refuse(f"--merge: CARRY-SERIES-MOVED: check {c} was judged in series {oseries!r}, these parts are {shared['gate_series_id']!r}.")
                if ocatalog != shared["catalog"]:
                    refuse(f"--merge: CARRY-CATALOG-MOVED: check {c} was judged against catalog {ocatalog!r}, these parts carry {shared['catalog']!r}.")
                by_id[c] = {f["name"]: orow[f["name"]] for f in PART_ITEM_FIELDS if f["name"] in orow}
                by_id[c]["evidence"] = (CARRY_EVIDENCE % o) + str(orow["evidence"])
        merged = {
            "schema_id": MARKER,
            "gate_type": gate_type,
            "gate_series_id": shared["gate_series_id"],
            "gate_nonce": mnonce,
            "generated_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            "adjudicator_agent_id": ", ".join(agents),
            "catalog": shared["catalog"],
            "verdicts": [by_id[cid] for cid in E],
        }
        if carry:
            merged["carried"] = {c: o for c, (o, _s) in sorted(carry.items(), key=lambda kv: (len(kv[0]), kv[0]))}
        write_merge_subjects(gdm, stm, mnonce, gate_type, E, schema_path, map_path)
        try:
            fd = os.open(verdict_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644)
        except OSError as exc:
            refuse(f"--merge: cannot create {verdict_path} ({exc}).")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(json.dumps(merged, indent=2) + "\n")
        _seal_forget()
        # The program's own seal row, RECORD-ONLY: the verdict is outside the sealed set and bound by its
        # .verdict-writes.jsonl row alone (content-seal.sh, PROGRAM ROWS). A failed append changes no
        # outcome.
        if SEAL_LIB:
            if subprocess.run(["bash", SEAL_LIB, "--record", _merge_state_dir(verdict_path),
                               "program:validate-gate-adjudication", verdict_path],
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode != 0:
                sys.stderr.write(f"NOTE: the program seal row for {verdict_path} was not appended\n")
            _seal_forget()
        print(f"VALIDATE-GATE-ADJUDICATION: MERGED ({verdict_path}, {pn} part(s), "
              f"{len(E)} escalated check(s) for {gate_type})")
        mode = "coverage"


    if not os.path.isfile(verdict_path):
        # ABSENT is not a soft pass. The bounded-join could not find the verdict at the nonce path,
        # which — with the nonce derived from gate_type + timestamp — means no fresh verdict exists.
        sys.stderr.write(
            f"VALIDATE-GATE-ADJUDICATION: FAIL — verdict absent at {verdict_path}.\n"
            f"  A missing verdict is non-delivery (Rule 20), not a clean gate. Dispatch the "
            f"gate-adjudicator, join its deliverable, then re-run. HARD_BLOCK if it does not land.\n"
        )
        sys.exit(2)

    try:
        with open(verdict_path, "r", encoding="utf-8") as fh:
            V = json.load(fh)
    except (ValueError, OSError) as exc:
        sys.stderr.write(
            f"VALIDATE-GATE-ADJUDICATION: FAIL — verdict at {verdict_path} is not parseable JSON "
            f"({exc}). MALFORMED == ABSENT: an unreadable verdict blocks.\n"
        )
        sys.exit(2)

    if not isinstance(V, dict):
        block(1, "verdict is valid JSON but not an object.")

    # --- envelope (exit 1 on any mismatch) ---
    if V.get("schema_id") != f"{MARKER}":
        block(1, f"schema_id is {V.get('schema_id')!r}, not {MARKER!r}. This is not a "
                 f"GATE_ADJUDICATION_VERDICT.")

    for f in ("gate_type", "gate_series_id", "gate_nonce", "generated_at"):
        val = V.get(f)
        if val is None or (isinstance(val, str) and not val.strip()):
            extra = ""
            if f == "gate_series_id":
                # This is the one that closes --series. A new verdict without it is invisible to
                # the stall rung, and the rung's own skip-legacy behaviour would hide it, so the
                # per-pass gate is where it has to be caught.
                extra = (" The series id is stamped ONCE at gate entry and repeated on every pass"
                         " of this gate; it is NOT the per-pass gate_nonce. Without it this pass"
                         " cannot be counted against the stall rung.")
            block(1, f"required envelope field '{f}' is missing or empty.{extra}")

    if V["gate_type"] != gate_type:
        block(1, f"gate_type {V['gate_type']!r} does not match the adjudicated gate type "
                 f"{gate_type!r}. A verdict for another gate type is not evidence about this gate.")

    # gate_nonce MUST equal the verdict filename stem — this is the freshness anchor. A stale
    # verdict from an earlier gate lives at a different path and carries a different nonce.
    stem = os.path.basename(verdict_path)
    for suffix in (".verdict.json", ".json"):
        if stem.endswith(suffix):
            stem = stem[: -len(suffix)]
            break
    if V["gate_nonce"] != stem:
        block(1, f"gate_nonce {V['gate_nonce']!r} does not match the verdict filename stem "
                 f"{stem!r}. The nonce is the freshness anchor; a mismatch means this file is stale "
                 f"or foreign and must not read as this gate's verdict.")

    if not re.match(PATTERNS["gate_nonce"], V["gate_nonce"]):
        block(1, f"gate_nonce {V['gate_nonce']!r} does not match the required "
                 f"<gate_type>-<UTC-timestamp> shape.")
    # --- THE SERIES-ID FORM ------------------------------------------------------------------------
    # The lead mints gate_series_id as `<gate_type>-s<N>-<TS>`, or `<gate_type>-<slug>-s<N>-<TS>` for a
    # gate dispatched for exactly one story (gate-validation.md "At gate entry";
    # the same-series rule there decides mint vs reuse at dispatch). Field order is load-bearing:
    # the dispatch guard's nonce regex is unanchored, and with <TS> directly after `-s<N>-` it
    # cannot match the timestamp inside a series id. <TS> is the series-entry time, so it can never
    # be later than this pass's nonce. Six properties, each its own message: the gate_type prefix,
    # the `-s<N>-` field, N without a leading zero, the slug's form, a `\Z`-anchored trailing
    # timestamp, and that timestamp no later than the nonce. The sprint number is
    # NOT checked against anything: this validator has no reliable reader of the snapshot's
    # sprint_id, and the field's job here is grouping, which the stall rung does by equality.
    #
    # HOW THE FALSE-POSITIVE SET REACHED ZERO. Measured against the reference consumer's committed
    # verdict corpus (239 verdicts, nonces 20260715..20261014T142805Z), driven through this
    # validator's --coverage mode with the cutoff opened to 00000000T000000Z: the arm fires on 77 --
    # 60 carry a form the prescription never existed for (`<gate>-<TS>`, bare `story-s311`,
    # `s310-planning`, `architecture.md-s311`, a 4-digit time, a hyphenated slug such as
    # `-deploy-validate-` or `-reset-`) and 1 well-formed id has a series timestamp 2 minutes after
    # its own nonce. The other 16 are the consumer's own `-s<N>-story<M>-<TS>` story-gate ids, which put
    # the slug AFTER the sprint field; the prescribed form puts it before, so they are refused, and
    # being pre-cutoff history they are never judged. The other 94 carry no series id and
    # are refused by the required-field arm above before this one is reached. Scoping by "judge only ids already in the new form"
    # is not an option: it scores the motivating defect -- the `<gate>-<TS>` ids the adjudicator
    # invents -- as a non-instance. So the arm judges by NONCE TIMESTAMP: a pass whose nonce is at
    # or after SERIES_FORM_FROM was minted after the prescription shipped; earlier passes are
    # written history and are not re-judged. SERIES_FORM_FROM is derived as strictly after that
    # corpus's latest nonce and after every nonce literal in core/fixtures/ that predates it, which
    # leaves 0 of 239 in scope. KNOWN LIMIT: a pass minted after the cutoff under OLD prose (a
    # consumer that pulls mid-gate) fails here once; its re-dispatch mints a new-form id under the
    # same-series rule's step 3, so the gate re-dispatches once and does not wedge.
    SERIES_FORM_FROM = "20261015T000000Z"
    _nonce_ts = V["gate_nonce"].rsplit("-", 1)[-1]
    if _nonce_ts >= SERIES_FORM_FROM:
        _sid = str(V["gate_series_id"])
        _gt = V["gate_type"]
        if not _sid.startswith(_gt + "-"):
            block(1, f"gate_series_id {_sid!r} does not start with this verdict's gate_type "
                     f"'{_gt}-'. The lead mints it as <gate_type>-s<N>-<TS> at gate entry "
                     f"(gate-validation.md) and the brief hands it to you; never invent one.")
        # The one optional field is a single-story gate's slug, and it sits BEFORE -s<N>-, so <TS>
        # always directly follows -s<N>-: the dispatch guard's unanchored
        # `(planning|story|implementation|sprint-review|retro)-<ts>` regex then cannot match inside
        # the id whatever letters the slug ends in (measured: `-storyretro-s317-<TS>` gives it no
        # match, while the slug-after placement `-s317-storyretro-<TS>` gives it `retro-<ts>`). The
        # slug begins `story`, so it can never be an `s<digits>` token the rotator's `*-s<N>-*`
        # selector would read as a sprint. re.S keeps a trailing newline inside the tail, where the
        # `\Z`-anchored timestamp check refuses it.
        _m = re.match(r"(?:(.*?)-)?s([0-9]+)-(.*)", _sid[len(_gt) + 1:], re.S)
        if not _m:
            block(1, f"gate_series_id {_sid!r} carries no -s<N>- sprint field after "
                     f"'{_gt}-'. The prescribed form is <gate_type>-s<N>-<TS>, N being the "
                     f"snapshot's sprint_id; copy the id from the brief, never invent one.")
        _slug, _sn, _sts = _m.group(1), _m.group(2), _m.group(3)
        if not re.match(r"[1-9][0-9]*\Z", _sn):
            block(1, f"gate_series_id {_sid!r} carries sprint field s{_sn}; N is the snapshot's "
                     f"sprint_id, a positive integer with no leading zero.")
        if _slug is not None and not re.match(r"story[a-z0-9]+\Z", _slug):
            block(1, f"gate_series_id {_sid!r} carries story slug {_slug!r}, which is not 'story' "
                     f"followed by lowercase [a-z0-9]: the lead writes the dispatched story-index "
                     f"lowercased, with each . or - as x, before the -s<N>- field.")
        if not re.match(r"[0-9]{8}T[0-9]{6}Z\Z", _sts):
            block(1, f"gate_series_id {_sid!r} does not end in a <YYYYMMDDTHHMMSSZ> "
                     f"series-entry timestamp directly after its -s<N>- field.")
        if _sts > _nonce_ts:
            block(1, f"gate_series_id {_sid!r} carries series-entry time {_sts}, LATER than this "
                     f"pass's nonce time {_nonce_ts}. A series is entered at or before every one "
                     f"of its passes, so this id was minted after the pass it labels.")

    if not re.match(PATTERNS["iso8601_utc"], str(V["generated_at"])):
        block(1, f"generated_at {V['generated_at']!r} is not ISO 8601 UTC.")

    for f in ("adjudicator_agent_id", "catalog"):
        val = V.get(f)
        if val is None or (isinstance(val, str) and not val.strip()):
            block(1, f"required field '{f}' is missing or empty.")


    if mode == "coverage":
        # The envelope arms above have already run, the nonce/stem arm among them, so the path
        # named below is a path whose file agrees with its own filename about which gate pass it
        # reports. Everything after this point is the LEAD's question, not the adjudicator's.
        _cov_fails = coverage_arms()
        print(f"VALIDATE-GATE-ADJUDICATION: COVERAGE-OK ({verdict_path}, {len(E)} escalated "
              f"check(s) for {gate_type} all present, {len(_cov_fails)} FAIL verdict(s) not "
              f"adjudicated by this mode)")
        sys.exit(0)


    # --- the DISPATCH BINDING -------------------------------------------------------------------
    # Every field checked above is written by whoever wrote the file, the nonce and the stem
    # included, so the freshness anchor above anchors the file to ITSELF. This arm asks the one
    # question the file cannot answer about itself: did a dispatch produce it, and did that dispatch
    # happen AFTER the nonce was minted. The nonce is minted at gate ENTRY, before the dispatch, so
    # on a real pass the work always postdates it -- and a forged nonce that wins the reader's
    # lexical pick has to be minted late, which is the direction this catches.
    #
    # NOT a name join. `adjudicator_agent_id` matches a spawn-ledger name for 92 of the reference
    # consumer's 193 conforming verdicts and is free-form prose in most of the rest; the file this
    # arm exists for carries an id that IS in the ledger. Only the timestamps discriminate, and
    # only a hook writes those.
    #
    # The vocabulary and the window are shared with `core/hooks/ai-dlc-gate-remediation-guard.sh`
    # arm 7a, which reads the same two ledgers for the same decision at edit time. Read that arm's
    # header for the census behind the 900s window and the enumerated false-refusal set.
    # ONE VOCABULARY, TWO IMPLEMENTATIONS, AND THE SIXTH MEMBER IS WHY IT IS WRITTEN OUT. Scored
    # against the guard's jq over the reference consumer's 195 stems the two agreed on 193 and
    # disagreed on exactly the two non-conforming filenames, where jq said `unbound-malformed` and
    # this said `unbound`. Both refuse, so no verdict moved -- which is precisely the shape a
    # drifting duplicate has before it matters. Neither reader reaches those two today (the guard's
    # pick filters them and the envelope arm above rejects them), so the repair is to spell the same
    # six members here rather than to add a reader for a state that cannot arrive.
    BINDING_STATUSES = ("bound-write", "bound-dispatch", "exempt", "nocorpus", "unbound",
                        "unbound-malformed")


    # A HARD CONSTANT, for the reason K is one above: a window the environment can widen is an
    # opt-out shipped inside the mechanism. Measured with it overridable: a value of 10^9 bound
    # every forged nonce to the next real dispatch and passed the receipt and all three fixtures.
    # The guard carries the same literal (`DISPATCH_WINDOW_S=900`); the two readers of these
    # ledgers must move together.
    _window = 900
    _binding = dispatch_binding(stem, os.path.dirname(os.path.abspath(verdict_path)), _window)
    if _binding not in BINDING_STATUSES:
        block(2, f"dispatch binding returned {_binding!r}, which is not one of {BINDING_STATUSES}.")
    if _binding.startswith("unbound"):
        block(1,
              f"gate_nonce {V['gate_nonce']!r} is bound to NO dispatch. Nothing in "
              f"spawn-ledger.jsonl or gate-adjudication/.verdict-writes.jsonl records a "
              f"gate-adjudicator dispatched at or after this nonce, or a dispatched agent writing "
              f"this stem at or after it.\n"
              f"  The nonce is minted at gate ENTRY and the adjudicator is dispatched after it, so "
              f"a nonce with no dispatch at or after it was minted after the work it reports -- "
              f"which is what a hand-assembled verdict at a chosen timestamp looks like, and it "
              f"sorts above every real pass in the reader that picks the live one.\n"
              f"  This is NOT satisfied by naming a real agent in adjudicator_agent_id: that field "
              f"is written by whoever writes the file. Re-run the gate -- mint the nonce at entry, "
              f"THEN dispatch the gate-adjudicator.")

    # --- verdicts (exit 1 on any coverage/shape/FAIL defect) ---
    # The shape and coverage half is `coverage_arms()` above, which `--coverage` also calls; the
    # FAIL half is below, and is the half that mode does not run.
    if "carried" in V:
        _cr = V["carried"]
        if not isinstance(_cr, dict) or not _cr:
            block(1, "CARRY-ENVELOPE-MISMATCH: `carried` is not a non-empty object of check_id -> origin nonce.")
        carried_envelope_ok(os.path.dirname(os.path.abspath(verdict_path)), _merge_state_dir(verdict_path), stem,
                            gate_type, {str(k): str(v) for k, v in _cr.items()}, E, schema_path, map_path,
                            lambda m: block(1, m))
        for _e in V.get("verdicts", []):
            if isinstance(_e, dict) and str(_e.get("check_id")) in _cr and not (
                    _e.get("verdict") == "PASS" and str(_e.get("evidence", "")).startswith(
                        CARRY_EVIDENCE % _cr[str(_e.get("check_id"))])):
                block(1, f"CARRY-ROW: check {_e.get('check_id')!r} is named carried and is not a PASS whose evidence "
                         f"opens with its origin.")
    fails = coverage_arms()

    if not E:
        print(f"VALIDATE-GATE-ADJUDICATION: PASS — 0 escalated checks for {gate_type}; verdict "
              f"envelope well-formed.")
        sys.exit(0)

    # --- the SUPPRESSED carve-out (see the shell header above the python block) ---------------
    # A FAIL is non-blocking ONLY when an in-force SUPPRESSED entry names this check in THIS
    # verdict's catalog. The rows come from validate-suppression-lifetime.sh --in-force, which is
    # the one owner of "in force". A row whose bracket is spelled matches only its own catalog. A
    # row with NO bracket — escalations.md makes the bracket mandatory, but the sibling's shape
    # arm only requires the id — counts as `core` and nothing else: the sibling resolves ids
    # against the core catalog alone, so a bare id can only ever have named a core check, and an
    # author error that drops the required field must not buy wider coverage than writing it
    # correctly would. Measured before this clause existed: a bare `16` covered an extension
    # check `16` in a catalog the entry never named.
    #
    # THE ROW'S OPERATOR-AUTH FIELD WAS ALREADY VERIFIED IN THE SHELL PRELUDE, against the
    # transcript corpus the caller named, and every row reaching this reader is one whose quote a
    # genuine operator turn carries; the ones that did not verify were dropped there and counted
    # into GA_UNVERIFIED_CITES, which the block below names. The field is still carried and still
    # discarded HERE, and the field count is what makes that visible: both readers of this row
    # (`ai-dlc-gate-remediation-guard.sh` arm 7b is the other) take the same bounded split so
    # the row shape cannot narrow under one of them.
    in_force_status = os.environ.get("GA_IN_FORCE_STATUS", "not-asked")
    unverified_cites = int(os.environ.get("GA_UNVERIFIED_CITES", "0") or 0)
    verifier_errors = int(os.environ.get("GA_VERIFIER_ERRORS", "0") or 0)
    unbounded_cites = int(os.environ.get("GA_UNBOUNDED_CITES", "0") or 0)
    in_force = {}
    # "\n"-only split, matching the remediation guard (see load_waivers).
    for raw in os.environ.get("GA_IN_FORCE", "").split("\n"):
        parts = raw.split("\t", 5)
        if len(parts) < 6:
            continue
        cat, cid_s, expires, elapsed, _auth, header = parts
        in_force.setdefault((cat or "core", cid_s), (expires, elapsed, header))
    catalog = str(V.get("catalog", ""))
    # --- the FAIL_WAIVED carve-out --------------------------------------------------------------
    # A FAIL_WAIVED is non-blocking ONLY when its waiver_id names a waiving entry the sibling's
    # --waivers listed (OVERRIDDEN, or SUPPRESSED and in force) and whose operator citation the
    # shell prelude VERIFIED, by the same loop and the same predicate as the in-force rows. The join
    # is rules.waiver_id's: exact equality after trailing whitespace is stripped from both sides. A
    # SUPPRESSED waiver must also suppress this check in this catalog. Every other FAIL_WAIVED is a
    # FAIL and falls through to the SUPPRESSED carve-out and then to the block, like any FAIL.
    waivers = load_waivers(os.environ.get("GA_WAIVERS", ""))
    verdict_of = {str(e.get("check_id")): e for e in V.get("verdicts", []) if isinstance(e, dict)}
    # SPRINT SCOPE. The verdict's sprint is the `s<N>` field of gate_series_id (gate-validation.md
    # "At gate entry": <gate_type>[-<slug>]-s<N>-<TS>); a verdict with no such field has no known
    # sprint and its waiver cannot be scoped, so it fails closed. The join is `waiver_covers`, the
    # one the stall rung uses too.
    vsprint = verdict_sprint(V)
    waived = []
    unwaived = []
    for cid in fails:
        e = verdict_of.get(cid, {})
        if e.get("verdict") != "FAIL_WAIVED":
            continue
        wid = str(e.get("waiver_id", "")).rstrip()
        w = waivers.get(wid)
        sprint_ok = waiver_sprint_ok(wid, vsprint)
        if waiver_covers(w, wid, vsprint, catalog, cid):
            waived.append(cid)
            print(f"VALIDATE-GATE-ADJUDICATION: WAIVED — check {cid!r} FAIL_WAIVED is covered by its "
                  f"{w[0] if w else 'UNRESOLVED'} waiver, citation verified: {wid}")
        elif w and not sprint_ok:
            unwaived.append(cid)
            _hs = ",".join("S" + n for n in re.findall(r"[Ss]([0-9]+)", wid)) or "none"
            _vs = vsprint if vsprint is not None else "unknown (gate_series_id has no -s<N>-)"
            print(f"VALIDATE-GATE-ADJUDICATION: UNWAIVED — check {cid!r} is FAIL_WAIVED under a "
                  f"sprint-scoped waiver, and the waiving entry's header carries sprint {_hs} while "
                  f"the verdict's sprint is {_vs}: an entry waives only a check of the sprint its "
                  f"header names as S<N>; it is a FAIL.")
        else:
            unwaived.append(cid)
            print(f"VALIDATE-GATE-ADJUDICATION: UNWAIVED — check {cid!r} is FAIL_WAIVED under waiver_id "
                  f"{wid!r}, which names no current OVERRIDDEN or in-force SUPPRESSED entry whose "
                  f"citation verifies{'' if not w else ' for this check'}; it is a FAIL.")
    suppressed = []
    blocking = []
    for cid in fails:
        if cid in waived:
            continue
        hit = in_force.get((catalog, cid))
        if hit:
            expires, elapsed, header = hit
            suppressed.append(cid)
            print(f"VALIDATE-GATE-ADJUDICATION: SUPPRESSED — check {cid!r} FAIL is covered by an "
                  f"in-force SUPPRESSED entry (expires after {expires} gate(s), {elapsed} charged "
                  f"since authorization: gates that recorded this check, or every gate if none "
                  f"has): {header}")
        else:
            blocking.append(cid)

    if blocking:
        reason = ""
        if not in_force_status.startswith("ok:"):
            reason = (f" No SUPPRESSED carve-out was applied ({in_force_status}); a suppression "
                      f"that cannot be read covers nothing.")
        else:
            # The status is downgraded only once the block stands, and it mirrors the
            # remediation guard's own wording so a lead reading one and then the other must not
            # work out whether they are talking about the same predicate.
            if unverified_cites:
                reason += (f" unverified-citation: {unverified_cites} in-force entr(y/ies) cite an "
                           f"operator message that is NOT in the transcript corpus, so they "
                           f"suppress nothing.")
            if verifier_errors:
                reason += (f" verifier-error: {verifier_errors} in-force entr(y/ies) could not be "
                           f"verified because the citation verifier failed (a tooling failure, "
                           f"not a finding about the citation), so they suppress nothing until it "
                           f"can run.")
            if suppressed:
                reason += (f" {len(suppressed)} other FAIL(s) are under an in-force suppression; "
                           f"these are not.")
            if waived:
                reason += f" {len(waived)} other FAIL_WAIVED check(s) are under a verified waiver; these are not."
        if unwaived:
            reason += (f" FAIL_WAIVED with no verified waiver: "
                       f"{sorted(unwaived, key=lambda x: (len(x), x))}.")
        block(1, f"gate check(s) FAILED per the adjudicator: {sorted(blocking, key=lambda x: (len(x), x))}. "
                 f"The lead owns the block; this verdict is what it adopts.{reason}")

    if waived:
        # Its own line, and never the all-PASS one: a waived gate passed, its checks did not.
        print(f"VALIDATE-GATE-ADJUDICATION: PASS ({verdict_path}, {len(E)} escalated check(s) for "
              f"{gate_type}, {len(E) - len(suppressed) - len(waived)} PASS, {len(waived)} FAIL_WAIVED "
              f"under a verified waiver: {sorted(waived, key=lambda x: (len(x), x))}, "
              f"{len(suppressed)} FAIL under an in-force SUPPRESSED entry, "
              f"unbounded-citation: {unbounded_cites})")
        sys.exit(0)

    if suppressed:
        print(f"VALIDATE-GATE-ADJUDICATION: PASS ({verdict_path}, {len(E)} escalated check(s) for "
              f"{gate_type}, {len(E) - len(suppressed)} PASS, {len(suppressed)} FAIL under an "
              f"in-force SUPPRESSED entry: {sorted(suppressed, key=lambda x: (len(x), x))}, "
              f"unbounded-citation: {unbounded_cites})")
        sys.exit(0)

    print(f"VALIDATE-GATE-ADJUDICATION: PASS ({verdict_path}, {len(E)} escalated check(s) for "
          f"{gate_type}, all PASS)")
    sys.exit(0)


if __name__ == "__main__":
    main()
