import json,subprocess,re,collections
G=["git","-C","/Users/n8/git/graph"];B="ai-dlc/carry-over/epic-fvs-closeout"
def run(*a):return subprocess.run(G+list(a),capture_output=True,text=True).stdout
files=[f for f in run("ls-tree","-r","--name-only",B,"_bmad-output").split("\n") if re.search(r"s32[1-6]/.*gate-adjudication/.*verdict.*\.json$|gate-adjudication.*s32[1-6].*\.json$",f)]
if not files:
    files=[f for f in run("ls-tree","-r","--name-only",B,"_bmad-output").split("\n") if "gate-adjudication" in f]
    print("sample",len(files),files[:8])
else:
    res=collections.defaultdict(lambda:collections.defaultdict(collections.Counter));n=collections.Counter()
    for f in files:
        t=run("show",B+":"+f)
        try:d=json.loads(t)
        except Exception:n["unparsed"]+=1;continue
        sp=re.search(r"s32\d",f).group(0)
        rows=d.get("checks") or d.get("verdicts") or d.get("rows") or []
        gate=str(d.get("gate_type") or d.get("gate") or "")
        ids=[str(r.get("check_id") or r.get("id") or r.get("check")) for r in rows]
        kind="impl" if ("implementation" in gate or "22r" in ids) else gate or "?"
        n[(sp,kind)]+=1
        for r in rows:
            res[kind if kind!="impl" or sp<"s323" else "impl-s323-26"][str(r.get("check_id") or r.get("id") or r.get("check"))][str(r.get("verdict") or r.get("status"))]+=1
    print(len(files),dict(n))
    print("sample keys",list(d.keys()))
    for c,v in sorted(res["impl-s323-26"].items()):print(c,dict(v))
