import json,re,os,glob,collections
from datetime import datetime
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
R=json.load(open(os.path.dirname(os.path.abspath(__file__))+'/sess.json'))
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
rx=re.compile(r'(reconcile/(pull\.sh \w[\w-]*|push-drain\.sh|self-update-push\.sh|self-update-gate\.sh|emit-report\.sh|apply\.sh|ledger-rotate\.sh)|git push|gh pr \w+)')
out={}
for r in R:
    f=P+r['unit']+'.jsonl'
    launch={}; done={}
    for l in open(f):
        try: d=json.loads(l)
        except: continue
        ts=d.get('timestamp'); m=d.get('message')
        if not ts or not isinstance(m,dict): continue
        c=m.get('content')
        if isinstance(c,str): c=[{'type':'text','text':c}]
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            t=b.get('type')
            if t=='tool_use' and b['name']=='Bash':
                cmd=b['input'].get('command','')
                mm=rx.search(cmd)
                if mm: launch[b['id']]=(ts,mm.group(1).replace('reconcile/',''),bool(b['input'].get('run_in_background')))
            elif t=='tool_result':
                done.setdefault(b['tool_use_id'],ts)
            elif t=='text' and d.get('type')=='user':
                for tid in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',b.get('text','')):
                    done[tid]=ts   # notification time wins for bg
    agg=collections.defaultdict(lambda:[0,0.0])
    for i,(ts,k,bg) in launch.items():
        if i in done:
            dur=(p(done[i])-p(ts)).total_seconds()/60
            agg[k][0]+=1; agg[k][1]+=dur
    out[r['unit'][:8]]={k:(v[0],round(v[1],1)) for k,v in agg.items()}
json.dump(out,open(os.path.dirname(os.path.abspath(__file__))+'/bg.json','w'))
for u in ['68ab63d5','a134568d','acc77961','7f1f7380','422c8903','b769bdad','c95312ee','94685f7e','b6e77fee','53cd169a','4db1d4c8','39e779d1']:
    print(u,out[u])
