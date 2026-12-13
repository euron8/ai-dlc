import json,glob,re,sys
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
for s in sys.argv[1:]:
    f=glob.glob(P+s+'*.jsonl')[0]
    tu={};res={}
    for l in open(f):
        d=json.loads(l);m=d.get('message')
        if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
        for b in m['content']:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use' and b['name']=='Bash' and re.search(r'pull\.sh\s+(apply|merge)',b['input'].get('command','')): tu[b['id']]=(d.get('timestamp'),b['input']['command'][-110:].replace('\n',' '),b['input'].get('run_in_background'))
            if b.get('type')=='tool_result' and b['tool_use_id'] in tu:
                c=b.get('content'); c=c if isinstance(c,str) else ' '.join(x.get('text','') for x in c if isinstance(x,dict))
                res[b['tool_use_id']]=c
    for i,(ts,cmd,bg) in tu.items():
        r=res.get(i,'')
        key=[x for x in r.split('\n') if re.search(r'refus|REFUS|blocked|BLOCK|stop|ASK|pending|FAIL|moved|dirty|conflict|ok|done|complete',x)][:3]
        print(s[:8],(ts or '?')[11:16],'bg' if bg else 'fg',cmd[-70:],'=>',' / '.join(k[:110] for k in key))
