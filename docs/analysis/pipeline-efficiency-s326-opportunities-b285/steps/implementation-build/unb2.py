import json,glob,os,re,sys
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for s in ['038453ec','f22e84bc','3e4039cc','e0e421e9','45a68cea','822ff83c']:
    f=glob.glob(H+s+'*.jsonl')[0]; pend={}
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        cc=(r.get('message') or {}).get('content')
        if not isinstance(cc,list): continue
        for b in cc:
            if b.get('type')=='tool_use' and b['name']=='Bash' and 'validate-held-stories' in b['input'].get('command','') and 'sed -n' not in b['input'].get('command','') and 'cat ' not in b['input'].get('command','')[:5]:
                pend[b['id']]=(r.get('timestamp','')[:19],b['input']['command'][:90].replace('\n',' '))
            if b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
                ts,cmd=pend[b['tool_use_id']]
                lines=[x for x in t.split('\n') if re.match(r'(UNBLOCKED|HOLD|MET|MISSING|UNDECL|UNACC|NEEDS|AGED|STALE|held-stories|PENDING|EDGE)',x.strip())]
                print(s,ts[5:],cmd[:60],'|',' // '.join(x[:110] for x in lines[:6]))
