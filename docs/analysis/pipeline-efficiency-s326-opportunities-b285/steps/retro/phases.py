import re,sys
def sec(t):
    h,m,s=map(int,t.split(':')); return h*3600+m*60+s
def run(tl,B,start,end,op):
    rows=[l.rstrip('\n').split('\t') for l in open(tl)][1:]
    base=sec(start); 
    def norm(t):
        x=sec(t); return x+86400 if x<sec('12:00:00') and sec(start)>sec('12:00:00') else x
    bs=[(n,norm(t)) for n,t in B]; E=norm(end); S=norm(start)
    agg={}
    for r in rows:
        ts,dur,th,tool,err,s=r; t=norm(ts)
        if t<S or t>E: continue
        p=max(i for i,b in enumerate(bs) if b[1]<=t)
        a=agg.setdefault(p,[0,0,0])
        a[0]+=1; a[1]+=(err=='1'); a[2]+=tool.startswith('mcp__advisor')
    tw=0;tc=0
    for i,(n,st) in enumerate(bs):
        en=bs[i+1][1] if i+1<len(bs) else E
        a=agg.get(i,[0,0,0]); w=en-st
        print('%-58s wall %5.1f calls %3d err %2d adv %d op %.1f'%(n,w/60,a[0],a[1],a[2],op.get(n,0)/60)); tw+=w;tc+=a[0]
    print('TOTAL %.1f min calls %d'%(tw/60,tc))
if sys.argv[1]=='325':
    B=[("1 open (+3 min refusal, denied 600s call)","22:30:22"),("2 gather+3 seats parallel, lead waits","22:37:15"),("3 draft shard, doc, improvements, rule audit","22:49:07"),
("4 re-read step, advisor, dispositions, sprint-close, anchor","22:59:59"),("5 gate: arms, 2 adjudicators, remediator, 915 edit, 8 advisors","23:15:02"),
("6 close gate, commit","23:46:19"),("7 push1 full hook (blocked by ORIGIN_TAG), fix, push2","23:49:55"),("8 PR, merge, land","00:13:21"),("9 finish (lock-waiter kills), push main","00:17:24"),("10 step 7 handoff, pause flag","00:24:19")]
    run('tl_s325.tsv',B,'22:30:22','00:28:00',{})
else:
    B=[("1 route + open","17:42:48"),("2 gather + 3 seats + round 2","17:44:19"),("3 draft shard, doc, dispositions, sprint-close, anchor","17:58:10"),("4 arms (2a node OOM loop)","18:30:40"),("5 adjudicator + read failures","18:36:36"),
("6 operator ask (2 waivers)","18:47:23"),("7 waivers, gate close x3, commit","19:01:42"),("8 gitleaks full-range, cdk diff, smoke (6 min)","19:13:27"),("9 push, PR, merge, land","19:33:41"),("10 finish","19:44:29")]
    run('tl_s326.tsv',B,'17:42:48','19:46:46',{"6 operator ask (2 waivers)":840})
