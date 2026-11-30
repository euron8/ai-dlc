import json,collections,csv
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P={'opus':(4,20,0.2,8),'sonnet':(2,10,0.2,4),'haiku':(.1,.5,.01,.2),'fable':(10,50,.25,20)}
P5={f:(i,o,cr,1.25*i) for f,(i,o,cr,cw) in P.items()}
def fam(m):
    m=m.lower()
    for k in P:
        if k in m: return k
    return 'local'
def usd(d,Pp,f):
    if f=='local': return 0
    i,o,cr,cw=Pp[f]; return (d[0]*i+d[3]*o+d[2]*cr+d[1]*cw)/1e6
U={}
for l in open(S+'units.jsonl'):
    u=json.loads(l)
    if u['kind']=='sub': U[u['unit']]=u['tok']
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
out=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for s in sp:
    if 'carry-over-evaluation' not in s['step']: continue
    a=b=0
    for k,d in U[s['unit']].items():
        f=fam(k.split('|',1)[1]); a+=usd(d,P,f); b+=usd(d,P5,f)
    o=out[(s['sprint'],'gate' if s['step'].startswith('gate') else 'coe')]; o[0]+=1;o[1]+=s['minutes'];o[2]+=a;o[3]+=b
print('== spawns, agent-min, $1h, $5m per sprint/part')
for k in sorted(out): print(k,'n=%d min=%.0f 1h=%.1f 5m=%.1f'%tuple(out[k]))
R=collections.defaultdict(lambda:collections.defaultdict(lambda:[0,0.0,0.0]))
for s in sp:
    if 'carry-over-evaluation' in s['step'] and s['sprint'] in(322,323,324):
        r=R[s['role']][s['sprint']]; r[0]+=1;r[1]+=s['minutes'];r[2]+=s['usd']
print('== by role n/min/$ for 322 323 324')
for role in sorted(R): print('%-16s'%role,*['%3d %6.0f %6.1f'%tuple(R[role][x]) for x in (322,323,324)])
print('== steps.csv')
for x in csv.DictReader(open(S+'steps.csv')):
    if 'carry' in x['step'] and x['bucket']=='pipeline' and x['sprint'] in('320','322','323','324'):
        print(x['sprint'],x['step'],'elapsed',x['elapsed_h'],'active',x['active_h'],'agent_wait',x['agent_wait_h'],'op',x['op_wait_h'],'compactions',x['compactions'])
C=collections.defaultdict(lambda:collections.defaultdict(float))
for l in open(S+'classes.jsonl'):
    r=json.loads(l)
    if 'carry' in r.get('step','') and r['sprint'] in(322,323,324):
        C[r['sprint']][r['cls']+'_min']+=r['active']/60; C[r['sprint']]['calls']+=r['calls']; C[r['sprint']]['active_min']+=r['active']/60
for k in sorted(C): print(k,{a:round(b,1) for a,b in C[k].items()})
