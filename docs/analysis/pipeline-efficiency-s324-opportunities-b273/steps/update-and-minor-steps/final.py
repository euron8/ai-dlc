import json,os
from datetime import datetime
D=os.path.dirname(os.path.abspath(__file__))
rows=json.load(open(D+'/rows.json')); R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
dl=[3,12,1,2,3,6,16,1,3,2,7,2,3,6,1,3,3,2,3,2,1,2,1,6,6,2,4,4]
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
print('P  engine(d)  wall act calls ask/wait cmp sp/$ pushes mid')
for i,r in enumerate(rows):
    w=sum((p(R[s]['last'])-p(R[s]['first'])).total_seconds()/60 for s in r['sessions'])
    mid='same' if r['prev'] and r['prev']==r['next'] else ('edge' if r['prev'] else '?')
    print('%s %-14s d%-2d %4.0f %3.0f %4d %d/%-3.0f %d %d/%.2f %2d %s'%(r['name'][1:],r['vers'].replace('0.',''),dl[i],w,r['act'],r['calls'],r['asks'],r['aw'],r['cmp'],r['spawns'],r['spd'],r['push'],mid))
