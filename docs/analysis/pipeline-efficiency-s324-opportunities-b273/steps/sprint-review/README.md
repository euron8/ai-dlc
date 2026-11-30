# step-review scratch
Run each with `python3 -I <file>` (paths are absolute inside).
- cost.py: per-sprint spawn cost by role, 1h/5m/tiered rates (output cost.out)
- seats.py: seat-only vs other spawns per sprint
- branches.py: fix-branch and phase cost groups for s324
- tl.py: s324 spawn timeline (non-seat spawns, seat window)
- cls.py: lead class split (classes.jsonl) for the s324 review segments, s321-323 comparison
- party.py, party2.py: party findings by role/severity; major findings list (from sprint-review-party-findings.md in graph 53f4d670b)
- lead.py, res.py, cmd.py, ask.py, ver.py, integ.py: lead transcript timelines, results, the Check 915 ask, verdict-script call count, integration check runs
- err.py: seat-error scan; rel.sh, rel2.sh: release/version lookups in the ai-dlc worktree
- lead_c0.txt, lead_66.txt, integ1.txt: lead tool-call timelines
- findings.md: complete findings
Not reproduced from file: none; inline greps for core line numbers were run by hand in the transcript.
