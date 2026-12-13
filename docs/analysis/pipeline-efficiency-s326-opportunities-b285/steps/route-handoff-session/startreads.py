#!/usr/bin/env python3 -I
"""Resume sessions (resume-preflight seen, no route-fresh-start read), before the first compaction: KB read by file class in the first 40 calls and gap+run minutes of those Reads.
Classes: route (steps/route*.md), snapshot, owed (owed-derivations.last), step (other steps/*.md, incl _dispatch-protocol/_gate-procedures), digest, other."""
import json, re, collections, statistics as S
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses=[json.loads(l) for l in open(D+'ev.jsonl')]
def c(a):
    p=a.split('@')[0]
    if re.search(r'steps/route',p): return 'route'
    if 'pipeline-snapshot' in p: return 'snapshot'
    if 'owed-derivations' in p: return 'owed'
    if 'postcompact-digest' in p: return 'digest'
    if '/steps/' in p: return 'step'
    return 'other'
for sp in (324,325,326):
    kb=collections.Counter(); mn=collections.Counter(); n=0; per=[]
    for s in ses:
        if s['sprint']!=sp or 'ai-dlc' not in s['skills']: continue
        ev=s['events']
        if not any(e[1]=='tu' and e[2]=='Bash' and 'resume-preflight' in e[3] for e in ev[:80]): continue
        if any(e[1]=='tu' and e[2]=='Read' and 'route-fresh-start' in e[3] for e in ev): continue
        n+=1; k=0; prev=ev[0][0]; tot=0
        for e in ev:
            if e[1]=='cb': break
            if e[1]!='tu': continue
            k+=1
            if k>40: break
            end=e[6] if len(e)>6 else e[0]
            if e[2]=='Read':
                cl=c(e[3]); kb[cl]+=e[4]/1024; d=min(end-prev,600); mn[cl]+=d/60; tot+=e[4]/1024
            prev=max(prev,end)
        per.append(tot)
    print('s%d resumes %d: KB per resume %s | read-call minutes (gap+run) per resume %s | total KB median %.0f'%(sp,n,{k:round(v/n) for k,v in kb.items()},{k:round(v/n,2) for k,v in mn.items()},S.median(per)))
