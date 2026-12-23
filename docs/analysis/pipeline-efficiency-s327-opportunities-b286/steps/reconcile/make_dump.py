"""make_dump.py: copy extract.py to extract_dump.py in this dir, adding a per-record dump (recs.jsonl) for lead sessions.
Every edit is a literal replace asserted to match exactly once. The class of each record is the DELTA of the extractor's own
active/op_wait/agent_wait counters (no re-implemented classification); the dump changes no charge."""
import sys
W = '/private/tmp/claude-501/s/993211726063/scratchpad/eff/docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py'
D = sys.argv[1]
s = open(W).read()
def rep(old, new):
    global s
    assert s.count(old) == 1, (s.count(old), old)
    s = s.replace(old, new)
rep('cfh = open(os.path.join(OUT, "classes.jsonl"), "w")\n',
    'cfh = open(os.path.join(OUT, "classes.jsonl"), "w")\nrfh = open(os.path.join(OUT, "recs.jsonl"), "w")\n')
rep('    ri = -1; mine = []; bgids = set()\n', '    ri = -1; mine = []; bgids = set(); RR = []\n')
rep('        mode = None\n        if prev_t is not None:\n',
    '        mode = None; _has = prev_t is not None; _pt = prev_t; _b = (S["active"], S["op_wait"], S["agent_wait"])\n        if prev_t is not None:\n')
rep('        if K: K.interval(kk, tt, mode)\n',
    '''        if K: K.interval(kk, tt, mode)
        if lead and _has:
            _gap = max(0.0, tt - _pt)
            _da = S["active"] - _b[0]; _do = S["op_wait"] - _b[1]; _dg = S["agent_wait"] - _b[2]
            if mode == "x": _c = "x"
            elif _do > 0: _c = "o"; assert abs(_do - _gap) < 1e-6 and _da == 0 and _dg == 0
            elif _dg > 0: _c = "g"; assert abs(_dg - _gap) < 1e-6 and _da == 0
            else: _c = "a"; assert abs(_da - _gap) < 1e-6
            _m = r.get("message") or {}
            _cc = _m.get("content") if typ == "user" else None
            _tr = isinstance(_cc, list) and any(isinstance(x, dict) and x.get("type") == "tool_result" for x in _cc)
            RR.append(dict(t=t, ky=[kk[0], kk[1]], c=_c, gap=_gap, ty=typ, tr=_tr,
                           cs=bool(r.get("isCompactSummary")) and not dup, mid=_m.get("id") if typ == "assistant" else None))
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
