import json,collections
OP=[json.loads(l) for l in open("ex/oplog.jsonl")]
def night_overlap(a,b):
    # seconds of [a,b] (epoch) inside 04:00-12:00 UTC
    tot=0; d=int(a//86400)*86400-86400
    while d<b:
        s=d+4*3600; e=d+12*3600
        tot+=max(0,min(b,e)-max(a,s)); d+=86400
    return tot
C=collections.defaultdict(float); T=collections.defaultdict(float)
for o in OP:
    if o["sprint"] in(325,326):
        C[(o["sprint"],o["cls"])]+=night_overlap(o["t0"],o["t1"]); T[(o["sprint"],o["cls"])]+=o["gap"]
for k in sorted(T): print(k,"total h",round(T[k]/3600,2),"inside 23:00-07:00 ET h",round(C[k]/3600,2))
for s in (325,326): print(s,"all",round(sum(T[k] for k in T if k[0]==s)/3600,2),"night",round(sum(C[k] for k in C if k[0]==s)/3600,2))
# control: window fully inside night = full; fully outside = 0
print("control inside",night_overlap(1.76e9-1.76e9%86400+5*3600,1.76e9-1.76e9%86400+6*3600),"outside",night_overlap(1.76e9-1.76e9%86400+15*3600,1.76e9-1.76e9%86400+16*3600))
