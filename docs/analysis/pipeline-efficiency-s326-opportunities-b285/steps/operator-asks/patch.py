src=open("/Users/n8/git/ai-dlc-285-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py").read()
old='''elif (human_prompt(r) and not (OPWAIT and r.get("isCompactSummary"))) or ask or inpause: S["op_wait"] += gap'''
new='''elif (human_prompt(r) and not (OPWAIT and r.get("isCompactSummary"))) or ask or inpause:
                    S["op_wait"] += gap
                    _cls = "ask" if ask else ("pause" if inpause else "human")
                    if not dup: OPLOG.write(json.dumps(dict(sess=sess, unit=unit, cls=_cls, t0=prev_t, t1=tt, gap=gap, step=ST(), sprint=sprint_of(t), iso=t, ri=ri, asks=[v[0] for v in pend.values()])) + "\\n")'''
assert src.count(old)==1
src=src.replace(old,new)
assert src.count("OUT = sys.argv[1]\n")==1
src=src.replace("OUT = sys.argv[1]\n","OUT = sys.argv[1]\nOPLOG = open(os.path.join(OUT, 'oplog.jsonl'), 'w')\n",1)
open("%s/extract_oplog.py"%"/private/tmp/claude-501/s/585330788598/scratchpad/operator-asks.VushqZ","w").write(src)
