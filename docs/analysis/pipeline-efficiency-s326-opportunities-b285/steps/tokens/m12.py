import sys, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import D5, dol
def eff_first(r):
    c=r['calls'][0]; a,b,cr,cw1=r['p']; w=D5.get(r['model'],0); F=c[1]+c[2]+c[3]
    return (c[1]*a+c[2]*w+c[3]*cr)/max(F,1)
def cc(r,tokens):
    n=len(r['calls']); return tokens*(eff_first(r)+(n-1)*r['p'][2])/1e6
DEF={'Agent':5508,'Skill':1846,'mcp__plugin_context-mode_context-mode__ctx_execute':1282,'ToolSearch':1475}
for s in (325,326):
    R=[r for r in load(s) if r['calls'] and r['comp'].get('sys') is not None]
    print('=== s%d: tool defs present (by tools_bytes) vs used; role: n, has-Agent, Agent uses, spawns using Agent, $ of Agent def'%s)
    by=collections.defaultdict(lambda:[0,0,0,0,0.0])
    for r in R:
        has=r['comp']['tools_bytes']>=16000
        x=by[r['role']]; x[0]+=1
        u=[t for t in r['tools'] if t[0]=='Agent' and not t[5]]
        if has:
            x[1]+=1; x[4]+=cc(r,5508/2.5)
            x[2]+=len(u); x[3]+= 1 if u else 0
    tot=0
    for k,v in sorted(by.items(), key=lambda kv:-kv[1][4]):
        if v[1]==0: continue
        print(f'  {k:22s} n {v[0]:4d} carrying Agent def {v[1]:4d} uses {v[2]:3d} spawns-using {v[3]:3d}  Agent-def $5m {v[4]:5.1f}')
        tot+=v[4]
    print('  total Agent def $',round(tot,1))
    # ToolSearch / ctx_execute usage
    for nm in ('ToolSearch','mcp__plugin_context-mode_context-mode__ctx_execute'):
        u=sum(1 for r in R for t in r['tools'] if t[0]==nm); sp=sum(1 for r in R if any(t[0]==nm for t in r['tools']))
        d=sum(cc(r,DEF[nm]/2.5) for r in R if r['comp']['tools_bytes']>=9000)
        print(f'  {nm[-30:]}: uses {u} in {sp}/{len(R)} spawns; def carried $5m {d:.1f}')
