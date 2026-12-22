"""BL-538: medians per width band, from first dispatch and from 15 minutes earlier.
Usage: growth.py OUT  (needs OUT/spawns.json and OUT/rounds.json)"""
import json,os,sys
src=open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'rounds.py')).read().split("rows.sort(")[0]
exec(src)
import statistics as st
R2=json.load(open(os.path.join(sys.argv[1],'rounds.json')))
full={s[:8]:s for s in {c['owner'] for c in calls if c['kind']=='lead'}}
def grow(r,pre):
    a=T(r['ts'])-pre*60;b=T(r['ts'])+r['wall']*60
    w=win(full[r['s']],a,b);x=[q for q in L(full[r['s']]) if a<=q[0]<=b]
    g=0;p=None;co=0
    for q in x:
        if q[1]=='c':co+=1;p=None
        elif q[1]=='a' and q[4]:
            if p is not None and q[4]>p:g+=q[4]-p
            p=q[4]
    return g/1e3,co,w['turns'],w['lmin'],sum(q[4] for q in {z[2]:z for z in x if z[1]=='a'}.values())/1e6
for pre in(0,15):
  for lo,hi in((8,14),(15,24),(25,49),(50,200)):
    for k in'DL':
      x=[r for r in R2 if r['k']==k and r['sprint']>=321 and lo<=r['n']<=hi and not(r['s']=='3616ea71' and r['wall']>300)]
      if x:
        z=[grow(r,pre) for r in x];N=len(z);tt=sum(q[2] for q in z)
        print('pre',pre,lo,hi,k,'n',N,'ctx growth med %.0fk'%st.median(q[0] for q in z),'compactions',sum(q[1] for q in z),'rounds>0',sum(q[1]>0 for q in z),'turns med %.0f'%st.median(q[2] for q in z),'lmin med %.1f'%st.median(q[3] for q in z),'Mtok read med %.1f'%st.median(q[4] for q in z),'comp/100turns %.1f'%(100*sum(q[1] for q in z)/tt))
