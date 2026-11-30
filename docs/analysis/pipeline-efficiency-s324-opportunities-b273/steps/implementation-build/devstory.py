import json,re,collections,sys
from datetime import datetime,timezone
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc)
for SP in (321,322,323,324):
    rs=[json.loads(l) for l in open(O+'spawns.jsonl')]
    rs=[r for r in rs if r['sprint']==SP and r['role'] in('dev','dev-escalated','protected-path-editor') and r['step'] in('implementation','gate-validation[implementation]')]
    rs.sort(key=lambda r:r['start'])
    st=collections.OrderedDict()
    oth=[]
    for r in rs:
        d=re.sub(r's?\d{3}[- ]','',r['description'],count=1) if re.match(r'.*s?%d'%SP,r['description']) else r['description']
        m=re.search(r'(?<![\d.])(\d)[.-](\d)(?![\d.])',d)
        if not m: oth.append(r); continue
        k=m.group(1)+'.'+m.group(2)
        st.setdefault(k,[]).append(r)
    t0=T(rs[0]['start'])
    print('== s%d dev spawns %d first %s; matched stories %d; unmatched %d ($%.1f %.0f min)'%(SP,len(rs),rs[0]['start'][:16],len(st),len(oth),sum(r['usd'] for r in oth),sum(r['minutes'] for r in oth)))
    tot=[0,0,0.0]
    for k in sorted(st):
        v=st[k]; first=min(v,key=lambda r:r['start'])
        late=(T(first['start'])-t0).total_seconds()/3600
        n=len(v); mins=sum(r['minutes'] for r in v); usd=sum(r['usd'] for r in v)
        tot[0]+=n;tot[1]+=mins;tot[2]+=usd
        print(k.ljust(4),first['role'][:10].ljust(10),'first +%5.1fh'%late,first['start'][5:16],'n=%d'%n,'min=%6.1f'%mins,'$%6.1f'%usd,'calls=%d'%sum(r['calls'] for r in v))
    print('  matched total n=%d min=%.0f $%.1f ; per story n=%.2f min=%.0f $%.1f (stories=%d)'%(tot[0],tot[1],tot[2],tot[0]/len(st),tot[1]/len(st),tot[2]/len(st),len(st)))
    for r in oth: print('  other:',r['start'][5:16],r['role'],r['minutes'],r['usd'],r['description'][:60])
