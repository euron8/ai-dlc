import json, datetime as dt, collections, re, glob, os
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
def t(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
x=sorted([a for a in sp if a['sprint']==327 and a['start']>='2026-12-15T21:14' and a['step'] in('stories-test-strategy','unjoined','gate-validation[stories-test-strategy]')],key=lambda a:a['start'])
def rnd(a):
    d=a['description'].lower(); s=a['start'][5:16]; r=a['role']
    day=s
    if day<'12-15T21:45': return '01 author'
    if day<'12-15T22:00:30' and r in('sm','dev','architect','tea','general-purpose'): return '02 party seats'
    if day<'12-15T22:43': return '03 party repair'
    if day<'12-15T22:55': return '04 elicitation'
    if day<'12-15T23:30': return '05 elicit repair'
    if day<'12-15T23:55': return '06 adv p1'
    if day<'12-16T00:15': return '07 p1 repair'
    if day<'12-16T00:45': return '08 adv p2'
    if day<'12-16T02:00': return '09 strategy digest'
    if day<'12-17T03': return '10 adv p3'
    if day<'12-18T19:50': return '11 p3 repair'
    if day<'12-19': return '12 adv p4'
    if day<'12-20T23:00': return '13 p4 repair'
    if day<'12-22': return '14 adv p5'
    if 'p5 repair' in d or 'p5 serial' in d: return '15 p5 repair'
    if day<'12-22T12': return '16 adv p6'
    if 'repair p6' in d or 'fan-in sweep p6' in d: return '17 p6 repair'
    if 'repair p7' in d: return '19 p7 repair'
    if day<'12-22T15:05': return '18 adv p7'
    return '19 p7 repair'
def adv(a):
    fs=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/*/subagents/%s.jsonl'%a['unit']))
    if not fs: return None
    P={'opus':(4,20),'sonnet':(2,10),'haiku':(.1,.5),'fable':(10,50),'fable52':(8,40)}
    u=0;n=0;seen=set()
    for f in fs:
        for l in open(f):
            if 'advisor_message' not in l: continue
            d=json.loads(l); m=d.get('message') or {}
            for i,it in enumerate((m.get('usage') or {}).get('iterations') or []):
                if it.get('type')!='advisor_message': continue
                k=(m.get('id'),i)
                if k in seen: continue
                seen.add(k)
                mm=it.get('model') or ''
                fam='fable52' if 'fable-5-2' in mm else next((x for x in('opus','sonnet','haiku','fable') if x in mm),'fable')
                pi,po=P[fam]; u+=(it.get('input_tokens',0)*pi+it.get('output_tokens',0)*po)/1e6; n+=1
    return u,n
R=collections.OrderedDict()
miss=0
for a in x:
    R.setdefault(rnd(a),[]).append(a)
T=[0,0,0,0]
for k in sorted(R):
    c=R[k]; s=min(a['start'] for a in c); e=max(a['end'] for a in c)
    av=[adv(a) for a in c]; miss+=sum(v is None for v in av)
    au=sum(v[0] for v in av if v); an=sum(v[1] for v in av if v)
    u=sum(a['usd'] for a in c)
    T[0]+=len(c);T[1]+=u;T[2]+=au;T[3]+=an
    print('%s | %s-%s | %.0f min | n=%d | $%.1f | adv $%.1f (%d) | amin %.0f'%(k,s[5:16],e[11:16],(t(e)-t(s)).total_seconds()/60,len(c),u,au,an,sum(a['minutes'] for a in c)))
print(T,'missing transcripts',miss)
for k in ('02 party seats',):
    c=R[k]; d=collections.defaultdict(float)
    for a in c: d[('cross ' if 'cross' in a['description'] else '')+a['role']]+=a['usd']
    print({kk:round(v,1) for kk,v in d.items()})
for k in ('04 elicitation','06 adv p1','08 adv p2','10 adv p3','12 adv p4','14 adv p5','16 adv p6','18 adv p7'):
    c=R[k]
    cr=sum(a['usd'] for a in c if 'cross' in a['description'])
    print(k,'cross $%.1f'%cr, 'n', len(c))
