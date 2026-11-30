#!/usr/bin/env python3 -I
"""phases_s324.py: hand-set phases over tl_s324.tsv (timeline.py output of lead 666051b8). Control: total wall must equal 18:38:46 -> 21:59:58 = 201.2 min."""
import re,collections
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL/'
rows=[l.rstrip('\n').split('\t') for l in open(D+'tl_s324.tsv')][1:]
def sec(t):
    h,m,s=map(int,t.split(':')); return h*3600+m*60+s
B=[("1 retro-open + HARD_BLOCK + manual carry","18:38:46"),
("2 gather+party seats (3) in parallel","19:01:01"),
("3 draft shard + retro doc write","19:10:24"),
("4 dispositions, improvements, rule audit, commits","19:20:33"),
("5 5c prep: advisor, validators, sprint-status close","19:23:47"),
("6 5c arms loop (citation repair) until adjudicator","19:29:11"),
("7 adjudicator x4 + Check 9 operator ask","20:13:46"),
("8 lead gate checks + gate entry + close","20:37:10"),
("9 6a commit + push1 + PR + push2","20:46:36"),
("10 commentary pause (operator)","20:52:44"),
("11 merge + land + finish + 7b/7d","21:49:33")]
END=sec("21:59:58")
OP={"1 retro-open + HARD_BLOCK + manual carry":18.4*60}
agg={}
for r in rows:
    ts,dur,th,tool,err,s=r; t=sec(ts)
    if t<sec(B[0][1]): continue
    p=max(i for i,b in enumerate(B) if sec(b[1])<=t)
    a=agg.setdefault(p,[0,0,0.0,0,0])
    a[0]+=1; a[1]+=int(err==' 1' or err=='1'); a[2]+=float(dur)
    if tool.startswith('mcp__advisor'): a[3]+=1
    if tool=='Read' and re.search(r'steps/retro\.md|postcompact|pipeline-snapshot|gate-validation|SKILL',s): a[4]+=1
tw=tc=0
for i,(n,st) in enumerate(B):
    en=sec(B[i+1][1]) if i+1<len(B) else END
    w=en-sec(st); a=agg.get(i,[0,0,0,0,0])
    print("%-52s wall %5.1f min calls %3d err %2d advisor %d reread %d tooldur %.1f"%(n,w/60,a[0],a[1],a[3],a[4],a[2]/60))
    tw+=w; tc+=a[0]
print("TOTAL wall %.1f min calls %d"%(tw/60,tc))
