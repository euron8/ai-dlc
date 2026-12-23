import re,sys
S=sys.argv[1]
for l in open("cl.txt"):
    if re.search(r"gen-round-briefs|join-remediator|merge-adversarial|pause|compact|snapshot",l): print("CL",l[:230].rstrip())
h=None; hits={}
for l in open(S+"/docs/backlog.md"):
    if l.startswith("### ") or l.startswith("## "): h=l.strip()[:150]
    for k,p in {"dispatch":r"Brief:|gen-round-briefs.{0,80}(print|prompt)","help":r"--help","compaction":r"compaction(s)? (count|cost|recover)|per compaction","snapshotrow":r"snapshot.{0,80}(by hand|join writes|script writes)","thinking":r"thinking","poll":r"poll"}.items():
        if re.search(p,l,re.I): hits.setdefault(k,{}).setdefault(h,0); hits[k][h]+=1
for k,v in hits.items():
    print("==",k)
    for a,b in sorted(v.items(),key=lambda x:-x[1])[:4]: print("  ",b,a)
