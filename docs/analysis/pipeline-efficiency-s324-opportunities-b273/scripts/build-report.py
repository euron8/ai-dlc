#!/usr/bin/env python3
"""Assemble the report from its three part files, applying the 4d correction, and apply the three small edits
(roll.py constants, runbook control switch and current state). Usage: python3 -I build-report.py"""
import sys, re

SP = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
W = "/Users/n8/git/ai-dlc-wt-273-efficiency"

def sub1(s, old, new, what):
    if s.count(old) != 1:
        sys.exit("EDIT FAILED (%s): expected 1 occurrence, found %d" % (what, s.count(old)))
    return s.replace(old, new)

p = [open("%s/report-parts/p%d.md" % (SP, i)).read() for i in (1, 2, 3)]

# 4d correction: the advisor touchpoints at the gates have named catches; 4d is a reading, not a removal.
p[1] = sub1(p[1],
    "A hook demanded an advisor call before the gate program 11 times (13.9\n  minutes), though the program renders that entry itself since 0.1270.0 (item 4d).",
    "A hook demanded an advisor call before the gate program 11 times (13.9\n  minutes). Those touchpoints have named catches (section 7.6), so the hook stays; whether one of its arms now guards an\n  action only the program takes is a reading (item 4d).",
    "6.8 advisor hook")
p[1] = sub1(p[1],
    "nothing for the lead to record; no advisor call\n  before the arms.",
    "nothing for the lead to record.",
    "6.8 smallest gate")
p[2] = sub1(p[2],
    "4d no advisor demand before the gate program;",
    "4d a reading of the consults that followed the gate hook's denials, a deny arm removed only where it guards an action the program now owns and its consults caught nothing;",
    "8 row 4")
p[2] = sub1(p[2],
    "the sampled catch rate; the per-touchpoint\n  tags carry about 25% error.",
    "the sampled catch rate (10 of 30). At the two gate touchpoints 14 of 30 sampled calls each caught a named error,\n  one of them a false pass in the gate log. The per-touchpoint tags carry about 25% error.",
    "7.6 advisor") if "the sampled catch rate; the per-touchpoint\n  tags carry about 25% error." in p[2] else p[2]
p[2] = sub1(p[2],
    "Eleven parts are buildable now with no overlap on the batch's other releases: 1a with 1c, 2a, 4b, 4d with\n4f, 5a with 5b,",
    "Eleven parts are buildable now with no overlap on the batch's other releases: 1a with 1c, 2a, 4b, 4f,\n5a with 5b,",
    "8 sequencing a")
p[2] = sub1(p[2],
    "Parts that need a reading or a design first: 1b, 2c, 4e, 5c,",
    "Parts that need a reading or a design first: 1b, 2c, 4d, 4e, 5c,",
    "8 sequencing b")

report = "".join(p)
open("%s/docs/analysis/pipeline-efficiency-s324-opportunities-b273.md" % W, "w").write(report)
print("report bytes:", len(report.encode()), "lines:", report.count("\n"))

# roll.py constants
f = "%s/docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py" % W
s = open(f).read()
s = sub1(s, "FALLBACK = {314: 315, 322: 321, 323: 321}   # s322's and s323's lead seats",
            "FALLBACK = {314: 315, 322: 321, 323: 321, 324: 321}   # s322's, s323's and s324's lead seats", "roll FALLBACK")
s = sub1(s, "322: 8, 323: 18}   # s322:", "322: 8, 323: 18, 324: 19}   # s324: 19 stories, all done at the s324 close (sprint-status.yaml of graph commit 4a66b7ce2). s322:", "roll STORIES")
open(f, "w").write(s)

# runbook: control switch and current state
f = "%s/docs/plans/pipeline-efficiency-analysis.md" % W
s = open(f).read()
s = sub1(s, "EXTRACT_IDLE_TAIL=0 EXTRACT_SPLIT_SEGS=0`. Its whole-file", "EXTRACT_IDLE_TAIL=0 EXTRACT_SPLIT_SEGS=0 ROLL_CACHE_TIER=0`. Its whole-file", "runbook control")
s = sub1(s,
    "The s323 analysis is landed at the path above. The next run covers the sprints after s323 and writes a new\nreport named",
    "The s324 analysis is landed at `docs/analysis/pipeline-efficiency-s324-opportunities-b273.md`, with its directory. The\ninstrument defects that run found are BL-1265. The next run covers the sprints after s324 and writes a new\nreport named",
    "runbook current state")
open(f, "w").write(s)
print("edits applied")
