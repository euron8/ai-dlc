runv.sh/runall.sh: variant chains (dirs v_defaults v_off drop_* oldpin_def)
extract_dump.py (make_dump.py): per-record dump
agg.py: rows.pkl + control(a)
tab.py -> tab.out: totals + per-step s325/s327
tab_drop_*.out: same with one switch off
spans.py -> spans327o.txt spans327g.txt: merged wait spans
asks.py -> asks.out: AskUserQuestion, session gaps
gaps.py/gaps2.py -> gaps.out: agent-wait records
dump.py: transcript window printer (d1.out d2.out)
roll_local.py -> roll_local_*.txt: roll.py with m5max/qwen4a3b added to LOCAL
clean.sh: removed per-variant dumps (recs/rows.pkl/jsonl) after figures were recorded; rerun runall.sh then agg.py to rebuild
