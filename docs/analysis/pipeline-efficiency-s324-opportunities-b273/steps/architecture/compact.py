import json,datetime,sys,os
P=sys.argv[1]; lo=sys.argv[2]; hi=sys.argv[3]
def p(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
ev=[]
with open(P) as f:
    for l in f:
        d=json.loads(l)
        if d.get('type')=='user' and lo<=d['timestamp']<=hi:
            c=d['message'].get('content')
            if isinstance(c,list): c=' '.join(b.get('text','') for b in c if isinstance(b,dict) and b.get('type')=='text')
            if c and 'continued from a previous conversation' in c[:300]:
                ev.append(('C',d['timestamp'],len(c)))
        elif d.get('type')=='assistant' and lo<=d['timestamp']<=hi and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_use':
                    i=b['input']; nm=b['name']
                    if nm=='Read': k=os.path.basename(i.get('file_path',''))+':'+str(i.get('offset',''))+'+'+str(i.get('limit',''))
                    elif nm=='Bash': k=i.get('command','')[:60]
                    else: k=nm
                    ev.append(('T',d['timestamp'],nm,k))
ev.sort(key=lambda e:e[1])
ci=[i for i,e in enumerate(ev) if e[0]=='C']
for n,i in enumerate(ci):
    t0=p(ev[i][1]); out=[]
    reads=0;bytes_=0; first_work=None; adv=None
    for e in ev[i+1:]:
        if e[0]=='C': break
        dt=(p(e[1])-t0).total_seconds()
        if dt>900: break
        if e[0]=='T':
            if e[2]=='Read': reads+=1
            if e[2]=='mcp__advisor__consult' and adv is None: adv=dt
            if e[2]=='Agent' and first_work is None: first_work=dt
    print(ev[i][1][11:19],'summary_chars',ev[i][2],'reads_15min',reads,'first_advisor_s',None if adv is None else round(adv),'first_agent_dispatch_s',None if first_work is None else round(first_work))
