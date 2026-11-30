import json,os,statistics
D=os.path.dirname(os.path.abspath(__file__))
rows={r['name']:r for r in json.load(open(D+'/rows.json'))}
dl=[3,12,1,2,3,6,16,1,3,2,7,2,3,6,1,3,3,2,3,2,1,2,1,6,6,2,4,4]
print('sum',sum(dl),'n',len(dl))
xs=[];ys=[];cs=[]
for i,d in enumerate(dl):
    r=rows['P%02d'%(i+1)]
    if r['name']<'P04': continue
    xs.append(d); ys.append(r['act']); cs.append(r['calls'])
def lr(x,y):
    mx=statistics.mean(x); my=statistics.mean(y)
    b=sum((a-mx)*(c-my) for a,c in zip(x,y))/sum((a-mx)**2 for a in x); return my-b*mx,b,statistics.correlation(x,y)
print('driver pulls act vs version-delta: intercept %.1f slope %.2f r %.2f'%lr(xs,ys))
print('driver pulls calls vs delta: intercept %.1f slope %.2f r %.2f'%lr(xs,cs))
# buckets
for lo,hi in ((1,1),(2,3),(4,7),(8,99)):
    sel=[(d,rows['P%02d'%(i+1)]) for i,d in enumerate(dl) if lo<=d<=hi and i+1>=4]
    if sel: print('delta %d-%d n=%d mean act %.1f mean calls %.0f'%(lo,hi,len(sel),statistics.mean(r['act'] for d,r in sel),statistics.mean(r['calls'] for d,r in sel)))
# per-session wall (sum of spans)
from datetime import datetime
R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
tw=0
for r in rows.values():
    w=sum((p(R[s]['last'])-p(R[s]['first'])).total_seconds()/60 for s in r['sessions']); r['wall2']=w; tw+=w
print('total session-span wall min %.0f (%.1f h); median per pull %.0f'%(tw,tw/60,statistics.median(r['wall2'] for r in rows.values())))
print('humans typed turns sum',sum(R[s]['humans'] for r in rows.values() for s in r['sessions']))
print('op wait min (segs) %.0f ; agent wait %.0f'%(sum(r['opw'] for r in rows.values()),sum(r['agw'] for r in rows.values())))
single=[r for i,r in enumerate(rows.values()) if r['nprs']==1 and r['name']>='P04']; multi=[r for r in rows.values() if r['nprs']>1 and r['name']>='P04']
print('single-PR driver pulls n',len(single),'mean act %.1f calls %.0f'%(statistics.mean(r['act'] for r in single),statistics.mean(r['calls'] for r in single)),'multi n',len(multi),'mean act %.1f calls %.0f per pull; per PR act %.1f'%(statistics.mean(r['act'] for r in multi),statistics.mean(r['calls'] for r in multi),statistics.mean(r['act']/r['nprs'] for r in multi)))
# trend by thirds
names=sorted(rows)
for lab,sel in (('P04-P12',names[3:12]),('P13-P20',names[12:20]),('P21-P28',names[20:28])):
    print(lab,'mean act/pull %.1f median %.1f mean calls %.0f asks %d cmp %d'%(statistics.mean(rows[n]['act'] for n in sel),statistics.median(rows[n]['act'] for n in sel),statistics.mean(rows[n]['calls'] for n in sel),sum(rows[n]['asks'] for n in sel),sum(rows[n]['cmp'] for n in sel)))
# total hours
print('total act min %.0f = %.1f h'%(sum(r['act'] for r in rows.values()),sum(r['act'] for r in rows.values())/60))
