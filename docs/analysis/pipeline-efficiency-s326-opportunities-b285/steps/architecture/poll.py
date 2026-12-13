import datetime as dt,collections,sys
def P(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
for f,lo,hi,lab in [(sys.argv[1],'2026-12-02T10:22','2026-12-02T21:38','CYCLE'),(sys.argv[1],'2026-12-02T21:38','2026-12-02T23:11','GATE-bc'),(sys.argv[2],'2026-12-03T02:49','2026-12-03T04:30','GATE-f4')]:
    rows=[l.rstrip('\n').split('\t') for l in open(f)]
    rows=[r for r in rows if lo<=r[0][:16]<=hi]
    n=sum(1 for r in rows if r[2]=='ListAgents')
    # consecutive-ListAgents time
    t=0.0
    for a,b in zip(rows,rows[1:]):
        if a[2]=='ListAgents' and b[2]=='ListAgents':
            g=(P(b[0])-P(a[0])).total_seconds()
            if g<=300:t+=g
    print(lab,'ListAgents calls',n,'of',len(rows),'; time inside ListAgents runs (min)',round(t/60,1))
