#!/usr/bin/env python3
"""Apply the s324 outcome paragraphs, the three closes, BL-1191's close and the new BL-1265 entry to docs/backlog.md.

Usage: python3 -I apply-backlog.py <backlog.md path> [--with ID,ID]   (default set below; BL-1189, BL-541, BL-819 and
BL-1186 are appended only after the releases that also edit them land).
Each paragraph goes at the END of its entry: before the entry's `Step:` line, or before `verify:` when it has none.
"""
import re, sys

SP = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
A, B, C = SP + "/outcome-a.vkLjTl", SP + "/outcome-b.Am5o9R", SP + "/outcome-c.aBEUe3"
DRAFT = {538: A, 583: A, 846: A, 397: A, 512: B, 541: B, 804: B, 972: B, 974: B, 1030: B, 1166: B,
         1167: C, 1168: C, 1174: C, 1175: C, 1189: C, 1190: C, 1255: C}
DEFAULT = [538, 583, 846, 397, 512, 804, 972, 974, 1030, 1166, 1167, 1168, 1174, 1175, 1190, 1255]
WEAK = {972, 1030, 1166}               # their closing "Value citation for the step" sentence is not an s324 catch
PROV = "Batch 273, the s324 efficiency analysis (session ai-dlc-6c, lead ai-dlc-40); reading in `docs/analysis/pipeline-efficiency-s324-opportunities-b273.md`, section 5."
CLOSE = {
    1174: "**LANDED (vVERSION_PLACEHOLDER).** " + PROV + " The done condition is met by the s324 reading above: the corrected clock is the published clock for a second complete sprint, the control reproduces the committed s323 roll byte for byte, and a corrected sprint total no longer moves with the pin. The instrument defects the s324 run found are a new goal, BL-1265.",
    1168: "**LANDED (vVERSION_PLACEHOLDER).** " + PROV + " The done condition is met by the s324 reading above: every s324 call of `validate-spawn-ledger.sh` ran the fix and reads 7.0 s a call against the 35.0 s baseline; `wait-for-deliverable.sh` is left as it is because waiting is 88.6% of its seconds.",
    1255: "**LANDED (vVERSION_PLACEHOLDER).** " + PROV + " Closed on the done condition's second branch: no move gains. Shard a's loaded cost is 109 s against 555 s, below the longest plain unit, and 1 of 100 recovered s324 push outputs dispatched it.",
}
path = sys.argv[1]
ids = DEFAULT
if "--with" in sys.argv:
    ids = [int(x) for x in sys.argv[sys.argv.index("--with") + 1].split(",")]

t = open(path).read().split("\n")

def bounds(n):
    heads = [i for i, l in enumerate(t) if re.match(r"^## BL-\d+ ", l)]
    for k, i in enumerate(heads):
        if t[i].startswith("## BL-%d " % n):
            return i, (heads[k + 1] if k + 1 < len(heads) else len(t))
    sys.exit("BL-%d: entry not found" % n)

def insert_at_end(n, paras):
    i, e = bounds(n)
    at = None
    for j in range(i, e):
        if t[j].startswith("Step: "):
            at = j
    if at is None:
        for j in range(i, e):
            if t[j].startswith("verify:"):
                at = j
    if at is None:
        sys.exit("BL-%d: no Step:/verify: trailer" % n)
    block = []
    for p in paras:
        block += [p, ""]
    t[at:at] = block

done = []
for n in ids:
    raw = open("%s/outcome-BL-%d.txt" % (DRAFT[n], n)).read().strip()
    if not raw.startswith("Outcome measured:"):
        sys.exit("BL-%d: draft does not start with Outcome measured:" % n)
    if n in WEAK:
        k = raw.find(" Value citation for the step")
        if k < 0:
            sys.exit("BL-%d: expected weak citation sentence not found" % n)
        raw = raw[:k].rstrip()
    paras = [p.strip() for p in re.split(r"\n\s*\n", raw) if p.strip()]
    if n == 846:   # the validator reads the FIRST anchored line: re-anchor the s323 reading
        i, e = bounds(n)
        hit = 0
        for j in range(i, e):
            if t[j].startswith("Outcome measured: graph s323"):
                t[j] = "Earlier reading (s323, batch 261): " + t[j][len("Outcome measured: "):]; hit += 1
            elif t[j].startswith("Verdict: ") and hit == 1:
                t[j] = "Earlier verdict (s323): " + t[j][len("Verdict: "):]; hit += 1
        if hit != 2:
            sys.exit("BL-846: re-anchor expected 2 lines, changed %d" % hit)
    if n in CLOSE:
        paras.append("Verdict: pipeline fell")
        paras.append(CLOSE[n])
    insert_at_end(n, paras)
    done.append(n)

# BL-1191: close on its one done condition (the next run lands a report the coverage check accepts)
if "--with" not in sys.argv:
    insert_at_end(1191, [
        "Outcome measured: the second run of the analysis under the runbook (batch 273), against the first run (batch 261). This entry has no graph pipeline step: the cost lives in the analysis session of this repo, so no consumer sprint's hours or dollars move. Before: the first reading was taken with no per-step pass, and its later per-step pass changed published totals (one sprint's total moved from 111.0 h to 100.1 h). After: the second run was started from the runbook alone by a session that had not run it, dispatched one reader per step (12 step readers, 23 readers in all), and its report `docs/analysis/pipeline-efficiency-s324-opportunities-b273.md` carries a declared section for each of the 24 expected step files: `bash scripts/validate-efficiency-report-coverage.sh` prints `PASS docs/analysis/pipeline-efficiency-s324-opportunities-b273.md (24 of 24)`. The check fired on the first draft (three sections whose declared file was named on no other line: `architecture.md`, `retro.md`, `stories-test-strategy.md`) and passed after they were fixed, so it can fail. One runbook defect was found by the run and corrected in the same commit: action 3's control command omitted `ROLL_CACHE_TIER=0` (added by 0.1205.0), without which the control differs on 56 lines. Not measured: the hours and dollars of the analysis session itself (an ai-dlc session, outside the graph corpus).",
        "**LANDED (vVERSION_PLACEHOLDER).** " + PROV + " The one done condition is met: the next run of the analysis under the runbook landed a report that the coverage check accepts.",
    ])
    done.append(1191)

    # BL-1265, the new entry, appended after the last entry
    entry = open(SP + "/bl-1265.md").read().rstrip("\n").split("\n")
    while t and t[-1] == "":
        t.pop()
    t += ["", ""] + entry + [""]
    done.append(1265)

open(path, "w").write("\n".join(t))
print("applied:", " ".join("BL-%d" % n for n in done))
