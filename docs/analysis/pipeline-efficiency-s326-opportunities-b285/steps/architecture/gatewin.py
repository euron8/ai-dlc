import sys,collections,datetime as dt,re
def P(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
def win(f,lo,hi,label):
    rows=[l.rstrip('\n').split('\t') for l in open(f)]
    rows=[r for r in rows if lo<=r[0]<=hi]
    c=collections.Counter(r[2] for r in rows)
    wait=0;act=0;prev=None
    gaps=[]
    for r in rows:
        t=P(r[0]); e=P(r[1]) if r[1] else t
        if prev is not None:
            g=(t-prev).total_seconds()
            if g<=300: act+=g
            elif g>300: gaps.append((round(g/60,1),prev.strftime('%H:%M:%S'),r[2],r[4][:80]))
        prev=max(e,t) if prev is None else max(prev,e)
    print(label,len(rows),'calls; active(<=300s gaps) min',round(act/60,1)); print(' ',dict(c.most_common(8)))
    for g in gaps: print('   gap>5m',g)
win(sys.argv[1],'2026-12-02T21:38:00','2026-12-02T23:11:00','GATE bc')
win(sys.argv[2],'2026-12-03T02:49:00','2026-12-03T04:30:00','GATE f4')
win(sys.argv[1],'2026-12-02T10:22:00','2026-12-02T21:38:00','CYCLE bc')
