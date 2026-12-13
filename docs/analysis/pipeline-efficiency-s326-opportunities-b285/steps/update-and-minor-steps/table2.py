import json,re,glob,collections,os
from datetime import datetime
D=os.path.dirname(os.path.abspath(__file__))
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
R=json.load(open(D+'/sess.json'))
PULL=['7246b222','2986f781','88acdcb9','baa96622','c9254ff9','d7422473','24f1dbef','6c552b05','248b28d9','2815f37b','330ffe91','90d123aa','2628286f','fff25cf9','e9681866','5c7f1775','3db524ea']
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
rx=re.compile(r'(reconcile/(pull\.sh \w[\w-]*|self-update-push\.sh|push-drain\.sh|apply\.sh)|git push|gh pr \w+)')
rows=[]
for r in sorted(R,key=lambda r:r['first']):
    if r['unit'][:8] not in PULL: continue
    f=P+r['unit']+'.jsonl'
    launch={};done={};adv=0;skillreads=0;extreads=0;tu={};err=set()
    for l in open(f):
        d=json.loads(l);ts=d.get('timestamp');m=d.get('message')
        if not ts or not isinstance(m,dict): continue
        c=m.get('content')
        if isinstance(c,str): c=[{'type':'text','text':c}]
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            t=b.get('type')
            if t=='tool_use':
                tu[b['id']]=b
                if b['name']=='Bash':
                    mm=rx.search(b['input'].get('command',''))
                    if mm: launch[b['id']]=(ts,mm.group(1).replace('reconcile/',''))
            elif t=='tool_result':
                done.setdefault(b['tool_use_id'],ts)
                if b.get('is_error'): err.add(b['tool_use_id'])
            elif t=='text' and d.get('type')=='user':
                for tid in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',b.get('text','')): done[tid]=ts
    for i,b in tu.items():
        if i in err or i not in done: continue
        if b['name']=='mcp__advisor__consult': adv+=1
        if b['name']=='Read':
            fp=b['input'].get('file_path','')
            if 'ai-dlc-update/' in fp: skillreads+=1
            elif '/.claude/skills/ai-dlc/' in fp: extreads+=1
    agg=collections.defaultdict(lambda:[0,0.0])
    for i,(ts,k) in launch.items():
        if i in done and i not in err:
            agg[k][0]+=1;agg[k][1]+=(p(done[i])-p(ts)).total_seconds()/60
    wall=(p(r['last'])-p(r['first'])).total_seconds()/60
    pl=r['pull']
    rows.append(dict(s=r['unit'][:8],first=r['first'][5:16],wall=wall,act=r['active'],op=r['opwait'],aw=r['agentwait'],calls=r['calls'],cmp=r['comp'],hum=r['humans'],asks=r['asks'],sp=r['spawns'],vers=list(r['vers']),pull=pl,adv=adv,skillreads=skillreads,extreads=extreads,bg={k:(v[0],round(v[1],1)) for k,v in agg.items()}))
json.dump(rows,open(D+'/rows2.json','w'),indent=0)
for x in rows:
    print(x['s'],x['first'],'wall%4.0f act%4.0f op%4.0f aw%4.0f calls%4d cmp%d hum%d asks%d sp%d adv%d skillRd%d extRd%d'%(x['wall'],x['act'],x['op'],x['aw'],x['calls'],x['cmp'],x['hum'],x['asks'],x['sp'],x['adv'],x['skillreads'],x['extreads']),x['vers'],{k:v for k,v in x['pull'].items() if k in('resolve','gate','dry-run','apply','deliver','finish')},{k:v for k,v in x['bg'].items() if k.startswith(('pull.sh apply','pull.sh deliver','pull.sh dry','self-update-push'))})
for lab,sel in (('s325',lambda x:x['s']!='3db524ea'),('s326',lambda x:x['s']=='3db524ea'),('all',lambda x:True)):
    xs=[x for x in rows if sel(x)]
    print(lab,'sessions',len(xs),'nonempty',sum(1 for x in xs if x['calls']),'wall',round(sum(x['wall'] for x in xs)),'act',round(sum(x['act'] for x in xs)),'op',round(sum(x['op'] for x in xs)),'aw',round(sum(x['aw'] for x in xs)),'calls',sum(x['calls'] for x in xs),'cmp',sum(x['cmp'] for x in xs),'asks',sum(x['asks'] for x in xs),'sp',sum(x['sp'] for x in xs),'adv',sum(x['adv'] for x in xs),'skillRd',sum(x['skillreads'] for x in xs),'extRd',sum(x['extreads'] for x in xs))
    c=collections.Counter()
    for x in xs:
        for k,v in x['pull'].items(): c[k]+=v
    print(' subcmds',dict(c))
