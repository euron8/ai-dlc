import sys, json, collections, glob, os, re
sys.path.insert(0,'.')
from lib import *
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
rows={}
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    d=json.loads(l); rows[d['unit']]=d
for s in (324,325,326):
    R=load(s)
    use=collections.defaultdict(lambda:[0,0,0,0]) # spawns, spawns using skill, uses, errors
    names=collections.Counter()
    for r in R:
        tl=[t for t in r['tools'] if t[0]=='Skill']
        u=use[r['role']]; u[0]+=1
        if tl: u[1]+=1; u[2]+=len(tl); u[3]+=sum(1 for t in tl if t[5])
        if tl and s>=325:
            row=rows[r['unit']]
            g=glob.glob(P+row['sess']+'*/subagents/'+r['unit']+'.jsonl')
            for line in open(g[0]):
                if '"name":"Skill"' not in line: continue
                try:o=json.loads(line)
                except: continue
                if o.get('type')!='assistant': continue
                for b in o['message']['content']:
                    if b.get('type')=='tool_use' and b['name']=='Skill': names[(r['role'],str(b['input'].get('skill')))]+=1
    print('s%d'%s, {k:v for k,v in use.items() if v[1]>0})
    print('   names',names.most_common(12))
