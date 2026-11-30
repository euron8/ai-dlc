import re, collections
txt=open("/Users/n8/git/graph/_bmad-output/operator-answers-history.md",errors="replace").read()
ents=re.split(r"\n## (?=\d{4}-\d\d-\d\dT)",txt)[1:]
rows=[]
for e in ents:
    ts=e[:20]
    q=re.search(r"- Question[^:]*: (.*)",e); q=q.group(1) if q else ""
    a=re.search(r"```text\n(.*?)\n```",e,re.S); a=a.group(1).strip() if a else ""
    rows.append((ts,q,a))
print("entries",len(rows),"first",rows[0][0],"last",rows[-1][0])
fam={"merge-pr":r"[Mm]erge (PR|#\d)|merge it|Merge now","override-readopt":r"[Oo]verride.{0,60}(readopt|hunk|drift|shadow)|Readopt","conflict-hunk":r"conflict hunk|ASK digest|classify-conflict|conflict row","3a-waiver-suppress":r"\b3a\b|suppress","check-22":r"Check 22","mem-headroom":r"headroom|mlx-serve|admission|GiB","push-ask":r"push|--no-verify"}
B1="2026-11-20T04:17:36Z";E1="2026-11-29T22:00:00Z"
for k,rx in fam.items():
    c=collections.Counter(); ans=collections.Counter()
    for ts,q,a in rows:
        if re.search(rx,q):
            per="<s324" if ts<B1 else ("s324" if ts<E1 else "x")
            c[per]+=1
            if per=="<s324": ans[a[:40]]+=1
    print(k,dict(c),"top prior answers:",ans.most_common(3))
