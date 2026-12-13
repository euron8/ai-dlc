import json,re,sys
f=sys.argv[1]
starts={}  # toolu id -> (ts,cmd)
tid={}     # toolu id -> task id
notes={}   # task id -> (ts,status,summary)
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not('2026-12-12T04:50'<=ts<='2026-12-12T13:45'): continue
    m=d.get('message')
    if not isinstance(m,dict): continue
    c=m.get('content')
    if d.get('type')=='assistant' and isinstance(c,list):
        for b in c:
            if b.get('type')=='tool_use' and b['name']=='Bash':
                cm=b['input'].get('command','')
                if re.search(r'sprint-integration-check\.sh\s',cm) and '--onto' in cm and 'grep' not in cm[:40] and 'help' not in cm:
                    starts[b['id']]=(ts,cm,b['input'].get('run_in_background'))
    if d.get('type')=='user':
        txt=json.dumps(c)
        for k in list(starts):
            if k in txt and 'tool_result' in txt:
                mm=re.search(r'Command running in background with ID: (\w+)',txt)
                if mm: tid[k]=mm.group(1)
        if 'task-notification' in txt:
            mm=re.search(r'<task-id>(\w+)</task-id>.*?<status>(\w+)</status>.*?<summary>(.*?)</summary>',txt,re.S)
            if mm: notes[mm.group(1)]=(ts,mm.group(2),mm.group(3)[:100])
for k,(ts,cm,bg) in starts.items():
    t=tid.get(k)
    print(ts[11:19],'bg',bg,t,notes.get(t),'|',re.sub(r'\s+',' ',cm)[:100])
