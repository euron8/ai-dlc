# How to return your findings (this replaces "What to return" in PREAMBLE.md and any earlier version of this file)

A hook denies a reader writing `findings.md`, so do NOT write a findings file, and do NOT send your findings as a
series of numbered messages (they flood the lead).

1. Put your COMPLETE findings, nothing shortened, in your ONE final reply, at whatever length they need. The lead
   recovers the full text from your transcript, so it does not matter that the delivered copy is cut. Same content
   rules as before: a 5-to-10-line plain-language summary first, then the evidence with every script/command named,
   tiered BLOCKER / DEFECT / NOTE, and "Not measured, and whether it was available" last.
2. Immediately BEFORE that final reply, send the lead exactly ONE `SendMessage` (to `team-lead`) of at most 2,000
   characters: your summary, your three most important findings with their figures, anything that contradicts the
   brief or another report, any BLOCKER, and the absolute path of your scratch directory.
3. Keep scripts and their outputs in your own scratch directory with a short `README.txt` naming each script and its
   output (a README and scripts are allowed; only the findings file is denied). Analysis you ran inline must be saved
   there as a script and re-run from the file; say which figure did not reproduce.
4. If you already sent some numbered parts, stop: put ALL the content (including the parts already sent) in the one
   final reply.
