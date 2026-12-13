import sys, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import D5, dol
def rc(r, nbytes, ci):
    a,b,c,d=r['p']; w=D5.get(r['model'],0); n=len(r['calls'])
    return (nbytes/2.5)*(w+max(0,n-1-ci)*c)/1e6
for s in (324,325,326):
    R=load(s); own=collections.Counter(); oth=collections.Counter(); n=collections.Counter(); sp=collections.Counter(); den=0
    for r in R:
        for t in r['tools']:
            if t[0]=='Read' and 'team-roles/' in (t[1] or ''):
                if t[5]: den+=1; continue
                nm=t[1].split('team-roles/')[-1].replace('.md','')
                k='own' if nm==r['role'] else 'other'
                (own if k=='own' else oth)[r['role']]+=rc(r,t[4] or 0,t[6]); n[k]+=1
    print(f's{s}: team-roles Reads ok: own-role-file {n["own"]} reads ${sum(own.values()):.1f}; other-role files {n["other"]} reads ${sum(oth.values()):.1f}; denied {den}; own by role {[(k,round(v,1)) for k,v in own.most_common(5)]}; other {[(k,round(v,1)) for k,v in oth.most_common(4)]}')
# role contract $ per KB (sys[1] bytes, s325)
for s in (325,326):
    R=[r for r in load(s) if r['calls'] and r['comp'].get('sys')]
    by=collections.defaultdict(lambda:[0,0.0,0])

