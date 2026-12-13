import json,os,glob,re,collections
S='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
U=[json.loads(l) for l in open(S+'units.jsonl')]
STEPS=['research-requirements','route-fresh-start','artifact-consolidation','bug-investigation','codebase-inventory','deep-codebase-analysis','discovery','ui-direction','doc-reconciliation','doc-repair-backfill','implementation','NOSUCHSTEP-zq9x']
rx={s:re.compile(r'steps/'+re.escape(s)+r'\.md') for s in STEPS}
LOG=[]
res=collections.defaultdict(lambda:collections.defaultdict(lambda:[0,set()]))
for spr in (322,324,325,326):
    sess=sorted({u['sess'] for u in U if u['kind']=='lead' and u['sprint']==spr})
    for s in sess:
        files=glob.glob(P+s+'*.jsonl')+glob.glob(P+s+'*/subagents/*.jsonl')
        for f in files:
            tu={}; err=set()
            for l in open(f):
                try: d=json.loads(l)
                except: continue
                m=d.get('message')
                if not isinstance(m,dict): continue
                c=m.get('content')
                if not isinstance(c,list): continue
                for b in c:
                    if not isinstance(b,dict): continue
                    if b.get('type')=='tool_use': tu[b['id']]=(b['name'],json.dumps(b.get('input',{})))
                    elif b.get('type')=='tool_result' and b.get('is_error'): err.add(b['tool_use_id'])
            for i,(n,inp) in tu.items():
                if i in err: continue
                pass
                for st,r in rx.items():
                    if r.search(inp):
                        isread = n=='Read' or ('cat ' in inp or 'sed -n' in inp or 'head ' in inp or 'ctx_execute' in n)
                        res[spr][st][0]+=1; res[spr][st][1].add(s[:8]+('/sub' if '/subagents/' in f else '')); LOG.append((spr,st,s[:8],'sub' if '/subagents/' in f else 'lead',n,inp[:230]))
for spr in sorted(res):
    print(spr,{st:(v[0],len(v[1])) for st,v in res[spr].items()})
print('sprints with no hits at all:',[s for s in (322,324,325,326) if s not in res])
json.dump({str(k):{st:[v[0],sorted(v[1])] for st,v in d.items()} for k,d in res.items()},open(os.path.dirname(os.path.abspath(__file__))+'/minor_new.json','w'))

import pickle
pickle.dump(LOG,open(os.path.dirname(os.path.abspath(__file__))+'/minor_log.pkl','wb'))
