import sys, json, re, datetime as dt, collections
out='/private/tmp/claude-501/s/585330788598/scratchpad/out'
def p(t): return dt.datetime.fromisoformat(t.replace('Z','+00:00'))
eng=[(p('2026-11-29T22:01:02Z'),'0.1281.0')]
for f in ('eng325.txt','eng326.txt'):
    for l in open(f):
        m=re.match(r'(\S+) (\S+) (\S+)',l); t=p(m[1]).astimezone(dt.timezone.utc)
        if m[3]!=eng[-1][1] and t>eng[-1][0]: eng.append((t,m[3]))
print('PULLS (merge time on sprint branch, UTC)')
for t,v in eng: print(t.strftime('%m-%d %H:%M'),v)
segs=[json.loads(l) for l in open(out+'/segs.jsonl')]
def base(st):
    m=re.match(r'gate-validation\[(.*)\]',st); return m[1] if m else st
def ev(t):
    r=None
    for a,b in eng:
        if a<=t: r=b
    return r
for sp in (325,326):
    print('=== sprint',sp)
    tab=collections.defaultdict(lambda:collections.defaultdict(float)); rng={}; n=collections.Counter(); engs=collections.defaultdict(set)
    for x in segs:
        if x['sprint']!=sp or x['kind']!='lead': continue
        a,b=p(x['first']),p(x['last'])
        pts=[a]+[t for t,_ in eng if a<t<b]+[b]; tot=(b-a).total_seconds() or 1
        st=base(x['step'])
        for i in range(len(pts)-1):
            w=(pts[i+1]-pts[i]).total_seconds()/tot
            tab[st][ev(pts[i])]+=x['active']*w/3600
            engs[st].add(ev(pts[i]))
        n[st]+=1
        r=rng.get(st,[a,b]); rng[st]=[min(r[0],a),max(r[1],b)]
    for st,d in sorted(tab.items(),key=lambda kv:rng[kv[0]][0]):
        tot=sum(d.values())
        print(st.ljust(18),rng[st][0].strftime('%m-%d %H:%M'),rng[st][1].strftime('%m-%d %H:%M'),'segs',n[st],'act %.1fh'%tot,'engines',len(engs[st]),', '.join('%s:%.0f%%'%(k,v/tot*100) for k,v in sorted(d.items())))
