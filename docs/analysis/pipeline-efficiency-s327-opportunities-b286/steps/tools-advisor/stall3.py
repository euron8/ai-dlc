import json,glob,os,re,collections
ROOT=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
C=[json.loads(l) for l in open('calls.jsonl')]
W=[c for c in C if c['name']=='Bash' and re.search(r'wait-for-deliverable\.sh',c['cmd'])]
ids=None
k=collections.Counter()
for p in glob.glob(ROOT+'/*.jsonl')+glob.glob(ROOT+'/*/subagents/*.jsonl'):
    if os.path.getmtime(p)<1797104000: continue
    for raw in open(p,errors='replace'):
        for name,pat in (('dispatch','STALLED DISPATCH'),('file',r' STALLED \S+:\d+:\d+'),('line','STALLED[ :]'),('ctl','BEAT|DELIVERED')):
            if re.search(pat,raw) and '"tool_result"' in raw:
                r=json.loads(raw); t=r.get('timestamp','')
                if not ('2026-12-12T19:46'<t<'2026-12-23T06'): continue
                co=(r.get('message') or {}).get('content')
                for b in co if isinstance(co,list) else []:
                    if b.get('type')!='tool_result': continue
                    s=b['content'] if isinstance(b['content'],str) else ' '.join(x.get('text','') for x in b['content'])
                    if name=='ctl':
                        if re.search(r'^(\S+ )?(BEAT|DELIVERED)\b',s,re.M): k['ctl']+=1
                    else:
                        for m in re.finditer(r'[^\n]*(STALLED DISPATCH| STALLED \S+:\d+:\d+)[^\n]*',s) if name!='line' else []:
                            if not m.group(0).lstrip().startswith('#') and not re.match(r'\s*\d+[\t:-]',m.group(0)): k[name+': '+m.group(0)[:200]]+=1
print(k.most_common(20))
