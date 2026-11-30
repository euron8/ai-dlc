step-route scratch (read-only analysis of s321-s324 lead transcripts)
ev.py       pass 1: compact per-session event stream from units.jsonl + graph transcripts -> ev.jsonl (timestamped rows only)
start.py    session start to first step-file Read, calls by class -> start.out
start2.py   start-phase minutes per call class (s322-s324) -> start2.out
recov.py    post-compaction windows A/B, read KB by class -> recov_pipeline.out/.json, recov_all.out
recov2.py   hook block per compaction (narrowed or whole mandate) and step reads in first 30 calls -> recov2.json/.out
snap.py     snapshot-update.sh calls by kind and op per sprint -> snap.out
hand.py     handoff windows, calls, push minutes, guard fires -> hand.out
fix1.py     move-to-history call composition and what precedes it -> fix1.out
fix234.py   refusal classes, implementation.md same-file comparison, backgrounded-push control, resume vs fresh start -> fix234.out
Inline (not saved as files, so not re-runnable from here): check-owed per-call timings and outputs, ToolSearch/Read lists at start,
advisor-after-compaction latency, snapshot gap+run minutes by kind, engine-version bins of compactions, resume-preflight result list,
git push background count. Figures from those are labelled in the final reply.
