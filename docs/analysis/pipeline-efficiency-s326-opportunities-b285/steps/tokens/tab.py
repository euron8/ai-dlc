import sys, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import dol
SP=(323,324,325,326)
R={s:load(s) for s in SP}
def tab(key,name,top=22):
    ks=collections.Counter()
    for s in SP:
        for r in R[s]: ks[key(r)]+=dol(r,'5m')
    print('===',name,'(n / $5m / $1h) per sprint')
    for k,_ in ks.most_common(top):
        out=[]
        for s in SP:
            v=[r for r in R[s] if key(r)==k]
            out.append('%4d %7.1f %7.1f'%(len(v),sum(dol(r,'5m') for r in v),sum(dol(r,'1h') for r in v)))
        print('%-34s'%k[:34],' | '.join(out))
tab(lambda r:r['role'],'role')
tab(lambda r:r['step'],'step',30)
tab(lambda r:r['role']+'/'+r['model'],'role/model',30)
