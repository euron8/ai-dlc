import json,glob,datetime,re
O='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
ses=[json.loads(l) for l in open(O+'ev.jsonl') ]
ses=[s for s in ses if s['sprint']==327]
T=lambda s: datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
z=lambda t: datetime.datetime.utcfromtimestamp(t).strftime('%d %H:%M:%S')
# commits: (sha, UTC commit time)
for sha,ct in [('6294852d5','2026-12-13T12:02:48Z'),('ebe71bd59','2026-12-13T12:04:31Z'),('9819e20a9','2026-12-13T21:14:55Z'),('fb94e28f9','2026-12-16T01:26:02Z'),('aebf2253b','2026-12-18T19:58:33Z')]:
    t=T(ct)
    for s in ses:
        ev=s['events']
        idx=[i for i,e in enumerate(ev) if e[1]=='tu' and e[2]=='Bash' and re.search(r'git[^|;]* commit',e[3]) and e[0]<=t+3 and e[0]>t-180]
        if not idx: continue
        i=idx[-1]
        prev=[k for k in range(i) if ev[k][1]=='tu' and ev[k][2]=='Bash' and re.search(r'git[^|;]* commit',ev[k][3])]
        p=prev[-1] if prev else 0
        seg=[e for e in ev[p+1:i+1]]
        act=0;last=ev[p][0];n=0
        for e in seg:
            if e[1]!='tu':continue
            n+=1; end=e[6] if len(e)>6 else e[0]; d=end-last
            if d<600: act+=d
            last=max(last,end)
        print(sha,s['sess'][:8],z(ev[i][0]),'since prior commit',z(ev[p][0]),'calls',n,'active_min %.1f'%(act/60), 'snap_calls',sum(1 for e in seg if e[1]=='tu' and 'snapshot-update' in e[3]), 'cmp',sum(1 for e in seg if e[1]=='cb'))
        for e in seg[-8:]:
            if e[1]=='tu': print('     ',e[2][:10],e[3][:100].replace('\n',' '))
