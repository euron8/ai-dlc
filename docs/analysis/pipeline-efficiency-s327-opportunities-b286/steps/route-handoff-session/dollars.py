#!/usr/bin/env python3 -I
"""Lead dollars per extractor class and sprint from classes.jsonl tok = {model: [in, cw, cr, out, calls, cw5m, cw1h]}. Prices per M tokens (roll.py P): opus (4,20,0.2,8) sonnet (2,10,0.2,4);
cw: 5m tokens at 1.25 x input, 1h tokens and the untiered remainder at P's cw. Hosted models priced as listed; local models $0 API and, as token-eq, priced at sonnet (roll.py LOCAL_REPLACED_BY lead seat)."""
import json, collections
P={'opus':(4,20,.2,8),'sonnet':(2,10,.2,4),'haiku':(.1,.5,.01,.2),'fable':(10,50,.25,20)}
R=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/classes.jsonl')]
def fam(m):
    for f in P:
        if f in m: return f
    return None
def usd(tok, local_as=None):
    t=0.0; api=0.0
    for m,v in tok.items():
        i,cw,cr,o,n,c5,c1=v
        f=fam(m)
        loc=False
        if f is None:
            if local_as is None: continue
            f=local_as; loc=True
        pi,po,pcr,pcw=P[f]
        rem=max(cw-c5-c1,0)
        d=(i*pi+o*po+cr*pcr+c5*pi*1.25+(c1+rem)*pcw)/1e6
        t+=d
        if not loc: api+=d
    return api,t
A=collections.defaultdict(lambda:[0.0,0.0,0.0,0])
for r in R:
    if r['kind']!='lead' or r['sprint'] not in (324,325,326,327): continue
    a,t=usd(r['tok'],'sonnet')
    k=(r['sprint'],r['cls']); A[k][0]+=a; A[k][1]+=t; A[k][2]+=r['active']; A[k][3]+=r['calls']
for sp in (324,325,326,327):
    print('s%d lead  class: API$ / token-eq$ (sonnet for local calls) / active h / calls'%sp)
    for c in ('snapshot','compaction-recovery','step-reread','dispatch','gate-run','merge','other'):
        a=A[(sp,c)]; print('   %-20s $%6.1f / $%6.1f / %5.2f h / %5d'%(c,a[0],a[1],a[2]/3600,a[3]))
# the roll step rows for this step's steps
S={}
import csv
for r in csv.DictReader(open('/private/tmp/claude-501/s/993211726063/scratchpad/out/steps.csv')):
    pass
