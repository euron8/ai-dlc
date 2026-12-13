import re,datetime as dt
rows=[]
for l in open('graph_rec.txt'):
    h,t,s=l.rstrip('\n').split('|',2)
    m=re.search(r'0\.(\d+)\.0 → 0\.(\d+)\.0',s)
    if not m: continue
    rows.append((dt.datetime.fromisoformat(t).astimezone(dt.timezone.utc),h,int(m.group(1)),int(m.group(2)),'(#' in s))
rows.sort()
S325=dt.datetime(2026,11,29,22,1,tzinfo=dt.timezone.utc)
E325=dt.datetime(2026,12,8,0,28,tzinfo=dt.timezone.utc)
E326=dt.datetime(2026,12,12,19,46,46,tzinfo=dt.timezone.utc)
print('reconcile commits (utc) n=',len(rows))
last=None
for r in rows:
    print(r[0].strftime('%m-%dT%H:%MZ'),r[1],'->',r[3],'PRmerge' if r[4] else 'branch')
def first(v):
    c=[r for r in rows if r[3]>=v]
    return c[0] if c else None
def phase(t):
    return 'pre-s325' if t<S325 else 's325' if t<E325 else 's326' if t<E326 else 'after-s326'
print()
import sys
for v in range(1282,1343):
    r=first(v)
    print(v, (r[0].strftime('%m-%dT%H:%MZ'),r[1],r[3],phase(r[0])) if r else 'NOT IN GRAPH RECONCILES')
