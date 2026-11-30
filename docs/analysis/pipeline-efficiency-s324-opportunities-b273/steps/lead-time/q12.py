import json,glob,os,collections,sys
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
for pre in ("422c8903","5eb61aa1","02774920","6192971c","a8a5d24b","b650149b","aaafe3c2","d624a92f","07b5aa8d","12199375","e56cbcad","c0afdac6","666051b8"):
    p=glob.glob(R+pre+"*.jsonl")[0]
    v=collections.Counter(); y=0; first=None
    for l in open(p,errors="replace"):
        try: r=json.loads(l)
        except Exception: continue
        if r.get("version"): v[r["version"]]+=1
        if r.get("type")=="assistant":
            for c in (r.get("message") or {}).get("content") or []:
                if isinstance(c,dict) and c.get("type")=="tool_use" and c.get("name")=="Yield": y+=1
    print(pre,dict(v),"Yield",y)
