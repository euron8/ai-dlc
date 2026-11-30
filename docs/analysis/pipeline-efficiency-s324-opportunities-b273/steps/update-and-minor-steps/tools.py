import json,os,glob,collections,re
D=os.path.dirname(os.path.abspath(__file__))
rows=json.load(open(D+'/rows.json'))
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
def run(sel):
    h=collections.Counter(); reads=collections.Counter(); dec=0; n=0
    for r in rows:
        if sel(r['name']):
            for s in r['sessions']:
                f=glob.glob(P+s+'*.jsonl')[0]
                tu={};err=set()
                for l in open(f):
                    try: d=json.loads(l)
                    except: continue
                    m=d.get('message')
                    if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
                    for b in m['content']:
                        if not isinstance(b,dict): continue
                        if b.get('type')=='tool_use': tu[b['id']]=b
                        elif b.get('type')=='tool_result' and b.get('is_error'): err.add(b['tool_use_id'])
                for i,b in tu.items():
                    if i in err: continue
                    h[b['name']]+=1; n+=1
                    inp=b.get('input',{})
                    if b['name']=='Read':
                        fp=inp.get('file_path','')
                        if 'ai-dlc-update/reconcile/' in fp or 'ai-dlc-update/SKILL' in fp: reads['engine-update-files']+=1
                        elif '/.claude/skills/ai-dlc/' in fp: reads['consumer ai-dlc skill/extensions']+=1
                        elif '/tmp/' in fp or 'scratchpad' in fp: reads['scratch outputs']+=1
                        else: reads['other']+=1
                    if b['name']=='Bash' and 'pull-decisions.tsv' in inp.get('command','') and re.search(r'>>|printf|tee',inp.get('command','')): dec+=1
    return n,h,reads,dec
for lab,sel in (('pre',lambda n:n<'P04'),('driver',lambda n:n>='P04')):
    n,h,reads,dec=run(sel)
    print(lab,'executed calls',n,dict(h.most_common(8)),'reads',dict(reads),'hand-written pull-decisions appends',dec)
