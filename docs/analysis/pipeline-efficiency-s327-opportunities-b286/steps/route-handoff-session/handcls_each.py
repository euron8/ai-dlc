#!/usr/bin/env python3 -I
"""Handoff windows (as hand.py: first Read of steps/handoff.md -> `handoff-run.sh finish` / touch .driver/handoff): minutes by call class, as previous-event-end -> this call's result
(gap = lead decode, run = tool), gaps >600 s dropped and counted apart as 'idle'. Classes: advisor, push, snapshot-update, handoff-run, beat/wait, other Bash, Read, other tool. Input ev.jsonl."""
import json, re, collections
D='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
ses=[json.loads(l) for l in open(D+'ev.jsonl')]
def cls(e):
    n,a=e[2],e[3]
    if n=='advisor' or n.startswith('mcp__advisor'): return 'advisor'
    if n=='Read': return 'Read'
    if n=='Bash':
        if 'git push' in a: return 'push'
        if 'handoff-run.sh' in a: return 'handoff-run'
        if 'snapshot-update' in a: return 'snapshot-update'
        if 'wait-for-deliverable' in a: return 'beat'
        return 'other Bash'
    return 'other tool:'+n[:14]
for sp in (327,):
    tot=collections.Counter(); n=0; idle=0.0; humans=0
    for s in ses:
        if s['sprint']!=sp: continue
        ev=s['events']
        hs=[i for i,e in enumerate(ev) if e[1]=='tu' and e[2]=='Read' and 'steps/handoff.md' in e[3]]
        groups=[]
        for i in hs:
            if not groups or i-groups[-1][-1]>60: groups.append([i])
            else: groups[-1].append(i)
        for g in groups:
            i0=g[0]; end=None
            for j in range(i0,len(ev)):
                e=ev[j]
                if e[1]=='tu' and e[2]=='Bash' and (('.driver/handoff' in e[3] and 'touch' in e[3]) or 'handoff-run.sh finish' in e[3]): end=j; break
            if end is None: continue
            n+=1; prev=ev[i0][0]; acc0=sum(tot.values()); c0=sum(1 for e in ev[i0:end+1] if e[1]=="tu")
            for e in ev[i0:end+1]:
                if e[1]=='hu': humans+=1
                if e[1]!='tu': continue
                t1=e[6] if len(e)>6 else e[0]
                d=t1-prev
                if d>600: idle+=d; prev=t1; continue
                tot[cls(e)]+=d; prev=max(prev,t1)
            print(" ",s["sess"][:8],"active_min",round((sum(tot.values())-acc0)/60,1),"calls",c0,"span",ev[i0][0],ev[end][0])
    allm=sum(tot.values())/60
    print('s%d handoffs %d: %.1f min (+%.1f idle >600s dropped); human turns %d'%(sp,n,allm,idle/60,humans), {k:round(v/60,1) for k,v in tot.most_common()})
