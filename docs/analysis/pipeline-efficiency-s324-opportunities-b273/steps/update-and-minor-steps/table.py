import json,os,collections
D=os.path.dirname(os.path.abspath(__file__))
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
U={u['unit'][:8]:u for u in map(json.loads,open(S+'units.jsonl')) if u['kind']=='lead' and u['sprint']==324}
SP=[json.loads(l) for l in open(S+'spawns.jsonl')]
from datetime import datetime
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
pulls=[('P01',['68ab63d5'],'0.1177',1),('P02',['a134568d'],'0.1189',1),('P03',['acc77961'],'0.1190',1),
('P04',['7f1f7380'],'0.1191+0.1192',2),('P05',['422c8903'],'0.1193+94+95',3),('P06',['b769bdad'],'0.1198+0.1201',2),
('P07',['49860761'],'0.1202+0.1217',2),('P08',['5f961935'],'0.1218',1),('P09',['9e2bd191','1a8712cc','0b1c5019'],'0.1220+0.1221',2),
('P10',['d9129a87','af1be022'],'0.1223',1),('P11',['ca28a972'],'0.1226+0.1230',2),('P12',['2344dc17','be75fa7e'],'0.1232',1),
('P13',['c95312ee'],'0.1235',1),('P14',['7ae64dc3','94685f7e'],'0.1241',1),('P15',['6e1169fd'],'0.1242',1),('P16',['dafc0a1e'],'0.1245',1),
('P17',['263c226a'],'0.1248',1),('P18',['40bd16ae'],'0.1250',1),('P19',['b6e77fee'],'0.1253',1),('P20',['b7915b5d'],'0.1255',1),
('P21',['b752feb8'],'0.1256',1),('P22',['ce72591e'],'0.1258',1),('P23',['4ad847c6'],'0.1259',1),('P24',['53cd169a'],'0.1260+0.1265',2),
('P25',['cdfd2a0a'],'0.1271',1),('P26',['c0a53a40'],'0.1273',1),('P27',['4db1d4c8'],'0.1277',1),('P28',['39e779d1'],'0.1281',1)]
allr=sorted(R.values(),key=lambda r:r['first'])
pu={s for _,ss,_,_ in pulls for s in ss}
def neighbours(s):
    i=[k for k,r in enumerate(allr) if r['unit'][:8]==s][0]
    def lastStep(r):
        st={k:v for k,v in r['steps'].items() if k!='pre-step' and not k.startswith('gate-validation')}
        return max(st,key=st.get) if st else None
    prev=next((allr[j] for j in range(i-1,-1,-1) if allr[j]['unit'][:8] not in pu and allr[j]['calls']>20),None)
    nxt=next((allr[j] for j in range(i+1,len(allr)) if allr[j]['unit'][:8] not in pu and allr[j]['calls']>20),None)
    return (lastStep(prev) if prev else None),(lastStep(nxt) if nxt else None)
# prices opus/sonnet list (in,out,cr,cw1h) per M
PR={'opus':(4,20,.2,8),'sonnet':(2,10,.2,4)}
def lead_tokens(s):
    t=[0]*7
    for v in U[s]['tok'].values():
        for k in range(7): t[k]+=v[k]
    return t
def usd(t,pr):
    i,o,cr,cw=pr
    return (t[0]*i+t[3]*o+t[2]*cr+t[1]*cw)/1e6
tot=collections.Counter()
rows=[]
for name,ss,vers,nprs in pulls:
    rs=[R[s] for s in ss]
    first=min(r['first'] for r in rs); last=max(r['last'] for r in rs)
    wall=(p(last)-p(first)).total_seconds()/60
    act=sum(r['active']-r['steps'].get('deploy-validate',0) for r in rs)
    opw=sum(r['opwait'] for r in rs); agw=sum(r['agentwait'] for r in rs)
    calls=sum(r['calls'] for r in rs); mc=sum(r['modelcalls'] for r in rs)
    cmp_=sum(r['comp'] for r in rs); asks=sum(r['asks'] for r in rs)
    aw=sum(r['askwait'] for r in rs)/60
    sp=[x for x in SP if x['sess'] in ss]
    spd=sum(x['usd'] for x in sp); spm=sum(x['minutes'] for x in sp)
    push=sum(r['push'] for r in rs); prc=sum(r['prcreate'] for r in rs); prm=sum(r['prmerge'] for r in rs)
    lt=[0]*7
    for s in ss:
        for k,v in enumerate(lead_tokens(s)): lt[k]+=v
    drv=any(R[s]['pull'] for s in ss)
    pv,nx=neighbours(ss[0])
    rows.append(dict(name=name,vers=vers,nprs=nprs,sessions=ss,first=first,wall=wall,act=act,opw=opw,agw=agw,calls=calls,mc=mc,cmp=cmp_,asks=asks,aw=aw,
        spawns=len(sp),spd=spd,spm=spm,push=push,prc=prc,prm=prm,drv=drv,prev=pv,next=nx,
        lead_son=usd(lt,PR['sonnet']),lead_opus=usd(lt,PR['opus']),lcr=lt[2]/1e6))
json.dump(rows,open(D+'/rows.json','w'),indent=0)
print('pull vers wall act opw asks(aw) calls mc cmp spw$ push prc/prm leadSon$ drv prev|next')
for r in rows:
    print('%s %-14s %4.0f %4.0f %4.0f  %d(%3.0f) %4d %4d %d %d/$%.2f %2d %d/%d $%.1f %s %s|%s'%(r['name'],r['vers'],r['wall'],r['act'],r['opw'],r['asks'],r['aw'],r['calls'],r['mc'],r['cmp'],r['spawns'],r['spd'],r['push'],r['prc'],r['prm'],r['lead_son'],'D' if r['drv'] else '-',r['prev'],r['next']))
def agg(rs,label):
    n=len(rs); npr=sum(r['nprs'] for r in rs)
    print(label,'pulls',n,'PRs',npr,'act %.0f (%.1f/pull %.1f/PR)'%(sum(r['act'] for r in rs),sum(r['act'] for r in rs)/n,sum(r['act'] for r in rs)/npr),
      'wall %.0f'%sum(r['wall'] for r in rs),'opw %.0f'%sum(r['opw'] for r in rs),'calls %d (%.0f/pull)'%(sum(r['calls'] for r in rs),sum(r['calls'] for r in rs)/n),
      'mc %d'%sum(r['mc'] for r in rs),'asks %d'%sum(r['asks'] for r in rs),'cmp %d'%sum(r['cmp'] for r in rs),'spawn$ %.2f'%sum(r['spd'] for r in rs),'spawns %d'%sum(r['spawns'] for r in rs),
      'push %d'%sum(r['push'] for r in rs),'leadSon$ %.0f opus$ %.0f'%(sum(r['lead_son'] for r in rs),sum(r['lead_opus'] for r in rs)))
agg(rows,'ALL'); agg([r for r in rows if not r['drv']],'PRE-DRIVER'); agg([r for r in rows if r['drv']],'DRIVER')
agg([r for r in rows if r['drv'] and r['name']<='P12'],'DRIVER first half (P04-P12)'); agg([r for r in rows if r['name']>'P12'],'DRIVER P13-P28')
import statistics
for lab,rs in (('pre',[r for r in rows if not r['drv']]),('drv',[r for r in rows if r['drv']]),('P13+',[r for r in rows if r['name']>'P12'])):
    a=[r['act']/r['nprs'] for r in rs]; print(lab,'median act/PR %.1f'%statistics.median(a),'min %.1f max %.1f'%(min(a),max(a)),'median calls/PR %.0f'%statistics.median([r['calls']/r['nprs'] for r in rs]))
