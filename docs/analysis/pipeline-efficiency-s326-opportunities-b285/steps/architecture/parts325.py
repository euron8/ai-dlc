import json,re,collections,datetime as dt
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
def P(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
rows=[r for r in rows if r['sprint']==325 and ('architecture' in r['step'])]
def part(r):
    d=r['description']; 
    if r['step'].startswith('gate'): return 'G gate '+r['role']
    if re.match(r's325 architecture chain|Architect chain',d,re.I) or 'chain' in d.lower() and r['role']=='architect' and 'Re-derive' not in d: return 'P1 chain'
    if 'analyst' in r['role']: return 'P0 analyst'
    if d.startswith('PM routes'): return 'P2 readiness'
    if d.startswith('Render SPEC'): return 'P2 spec render'
    if d.startswith('Party') and 'repair' not in d.lower(): return 'P3 party seats'
    if re.match(r'Party repair|Serial lane remed|Serial fan-in',d): return 'P4 party repair'
    if d.startswith('Elicitation shard') or d.startswith('Elicitation cross'): return 'P6 elicitation'
    if d.startswith('Elicitation repair') or d.startswith('Elicitation serial') or d.startswith('Operator-decision'): return 'P7 elicitation repair'
    m=re.search(r'[Pp]ass (\d)',d)
    if m and r['role']=='adversary': return 'A p'+m.group(1)+' adversarial'
    m=re.search(r'[Rr]epair p(\d)|[Aa]dversarial repair|Serial lane-1 rem|Serial fan-in rem|Adjudication repair p1|Serial-record|Elicitation escalation|Elicitation F-2b',d)
    if m: 
        n=re.search(r'p(\d)',d); return 'R repair '+('p'+n.group(1) if n else 'p1')
    return 'X other:'+d[:40]
c=collections.OrderedDict()
for r in sorted(rows,key=lambda r:r['start']):
    k=part(r); x=c.setdefault(k,[0,0.0,0.0,r['start'],r['end']]); x[0]+=1;x[1]+=r['minutes'];x[2]+=r['usd']; x[3]=min(x[3],r['start']); x[4]=max(x[4],r['end'])
tot=[0,0,0]
for k,v in c.items():
    print(f"{k:45s} n={v[0]:3d} agentmin={v[1]:6.1f} usd={v[2]:6.1f} {v[3][5:16]}..{v[4][5:16]}"); tot[0]+=v[0];tot[1]+=v[1];tot[2]+=v[2]
print('TOTAL',tot)
