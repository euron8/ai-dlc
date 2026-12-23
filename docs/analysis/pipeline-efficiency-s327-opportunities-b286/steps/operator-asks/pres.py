import json,glob,os,datetime,re,collections
out=os.path.dirname(os.path.abspath(__file__))
def ts(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
a=json.load(open(out+'/asks.json'))
ex=[x for x in a if x['r_t'] and not x['err']]
H=[]
for f in glob.glob(os.path.expanduser('~/.claude/projects/*/*.jsonl')):
    if os.path.getmtime(f)<ts('2026-12-12T19:00:00Z'): continue
    proj=f.split('/')[-2]
    for l in open(f):
        if '"human"' not in l: continue
        y=json.loads(l)
        o=y.get('origin');o=o.get('kind') if isinstance(o,dict) else o
        if y.get('type')=='user' and o=='human' and not y.get('isMeta') and y.get('timestamp'): H.append((ts(y['timestamp']),proj))
print('human msgs total',len(H),collections.Counter(p for _,p in H).most_common(5))
for i,x in enumerate(ex):
    s,e=ts(x['t']),ts(x['r_t'])
    if e-s<1800: continue
    inside=sorted(t for t,p in H if s+5<t<e-5)
    c=collections.Counter(p for t,p in H if s+5<t<e-5)
    q=x['input']['questions']
    pts=[s]+inside+[e]
    print('A%d wait_h=%.1f msgs_elsewhere=%d first_after_min=%s projects=%s'%(i+1,(e-s)/3600,len(inside),round((inside[0]-s)/60) if inside else None,dict(c)))
qs=sum(len(x['input']['questions']) for x in ex)
rec=sum(1 for x in ex for q in x['input']['questions'] if any(o['label'].endswith('(Recommended)') for o in q['options']))
multi=sum(1 for x in ex for q in x['input']['questions'] if sum(o['label'].endswith('(Recommended)') for o in q['options'])>1)
P=re.compile(r'[\w./-]+\.\w+:\d+|[\w./-]+ ~\d+|[\w./-]+\.\w+[^.]*\bline \d+|No premise:')
prem=sum(1 for x in ex for q in x['input']['questions'] if P.search(q['question']+' '+' '.join(o.get('description','') for o in q['options'])))
took=tot=0
for x in ex:
    for v in x['tur']['answers'].values() if isinstance(x['tur'],dict) and x['tur'].get('answers') else []:
        tot+=1;took+=('(Recommended)' in v)
print('asks',len(ex),'questions',qs,'withRec',rec,'twoRec',multi,'withPremise',prem,'answers',tot,'tookRec',took)
print('options',[ [len(q['options']) for q in x['input']['questions']] for x in ex])
