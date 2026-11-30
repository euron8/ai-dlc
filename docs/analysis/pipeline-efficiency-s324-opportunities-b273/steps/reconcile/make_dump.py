"""Copy extract.py to extract_dump.py in this dir, adding a per-record dump (recs.jsonl) for lead sessions. Every edit is
a literal replace asserted to match exactly once. The dump changes no charge."""
import sys
W = '/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py'
D = sys.argv[1]
s = open(W).read()
def rep(old, new):
    global s
    assert s.count(old) == 1, (s.count(old), old)
    s = s.replace(old, new)
rep('cfh = open(os.path.join(OUT, "classes.jsonl"), "w")\n',
    'cfh = open(os.path.join(OUT, "classes.jsonl"), "w")\nrfh = open(os.path.join(OUT, "recs.jsonl"), "w")\n')
rep('    ri = -1; mine = []\n', '    ri = -1; mine = []; RR = []\n')
rep('        mode = None\n        if prev_t is not None:\n',
    '        mode = None; _has = False\n        if prev_t is not None:\n')
rep('            force = OPWAIT and (ask or inpause)\n',
    '            force = OPWAIT and (ask or inpause)\n            _has = True; _gap = gap; _ask = ask; _inp = bool(inpause); _force = bool(force)\n')
rep('        if K: K.interval(kk, tt, mode)\n',
    '''        if lead and _has:
            if mode == "x": _c = "x"; _why = "dup" if dup else "tail"
            elif _gap <= 300 and not _force: _c = "a"; _why = None
            elif (typ == "user" and human_prompt(r) and not (OPWAIT and r.get("isCompactSummary"))) or _ask or _inp:
                _c = "o"; _why = "ask" if _ask else ("pause" if _inp else "human")
            else: _c = "g"; _why = None
            _m = r.get("message") or {}
            _cc = _m.get("content") if typ == "user" else None
            _tr = isinstance(_cc, list) and any(isinstance(x, dict) and x.get("type") == "tool_result" for x in _cc)
            _ag = []
            if typ == "assistant":
                for x in _m.get("content") or []:
                    if isinstance(x, dict) and x.get("type") == "tool_use" and x.get("name") in ("Agent", "Task"): _ag.append(x.get("id"))
            RR.append(dict(t=t, ky=[kk[0], kk[1]], c=_c, why=_why, gap=_gap, ty=typ, tr=_tr, hp=bool(human_prompt(r)),
                           cs=bool(r.get("isCompactSummary")) and not dup, mid=_m.get("id") if typ == "assistant" else None, ag=_ag))
        if K: K.interval(kk, tt, mode)
''')
rep('    if K: K.write(unit, sess, usage, segs, TIERS)\n',
    '''    if lead:
        for _r in RR:
            _k = (_r["ky"][0], _r["ky"][1])
            _f = segs.get(_k, {}).get("first")
            _r["sp"] = sprint_of(_f) if _f else None
            _r["u"] = unit; _r["s"] = sess
            rfh.write(json.dumps(_r) + "\\n")
        for mid, (model, u, t, s_) in usage.items():
            _f = segs.get(s_, {}).get("first")
            rfh.write(json.dumps(dict(k="u", u=unit, s=sess, ky=[s_[0], s_[1]], sp=sprint_of(_f) if _f else None, model=model, mid=mid)) + "\\n")
    if K: K.write(unit, sess, usage, segs, TIERS)
''')
rep('cfh.close()\nprint("done"', 'cfh.close(); rfh.close()\nprint("done"')
open(D + '/extract_dump.py', 'w').write(s)
print('ok')
