import glob, json, os, re, collections, datetime as dt
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
W0,W1="2026-11-20T04:17:36Z","2026-11-29T22:00:00Z"
INSTALL="2026-11-21T00:58:34Z"
toks={"sr_sh":"standing-rulings.sh","sr_rec":"operator-standing-rulings.md","proposal":"Standing ruling proposal","hookdeny":"matches SR-","dp":"DP-324-","decpend":"DECISION PENDING","veto":"Veto window","srcrec":"source: recommendation","answers_hist":"operator-answers-history.md"}
cnt=collections.defaultdict(lambda: collections.Counter())
ex={}
def side(t): return "pre" if t<INSTALL else "post"
for p in glob.glob(ROOT+"/*.jsonl")+glob.glob(ROOT+"/*/subagents/*.jsonl"):
    sub="/subagents/" in p
    if os.path.getmtime(p) < dt.datetime(2026,11,20).timestamp(): continue
    uses={}
    for l in open(p,errors="replace"):
        try:r=json.loads(l)
        except: continue
        t=r.get("timestamp")
        if not t or t<W0 or t>W1: continue
        m=r.get("message") or {}; c=m.get("content")
        if r.get("type")=="assistant" and isinstance(c,list):
            for b in c:
                if b.get("type")=="tool_use":
                    uses[b["id"]]=(t,b["name"],json.dumps(b.get("input") or {}))
        elif r.get("type")=="user" and isinstance(c,list):
            for b in c:
                if b.get("type")=="tool_result":
                    u=uses.get(b.get("tool_use_id"))
                    if not u: continue
                    err=bool(b.get("is_error"))
                    rt=b.get("content"); rt=rt if isinstance(rt,str) else json.dumps(rt)
                    for k,tok in toks.items():
                        if tok in u[2] and u[1] in ("Bash","AskUserQuestion","Write","Edit"):
                            key=(("sub" if sub else "lead"),side(u[0]),u[1],"err" if err else "ok")
                            cnt[k][key]+=1
                            if not err and k in("sr_sh","proposal","dp","decpend") : ex.setdefault((k,key),(u[0],u[2][:200]))
                        if tok in rt and k in ("hookdeny","proposal"):
                            cnt[k+"_inresult"][("sub" if sub else "lead",side(u[0]),u[1],"err" if err else "ok")]+=1
for k in sorted(cnt):
    print(k, dict(cnt[k]))
for k,v in ex.items(): print("EX",k,v)
