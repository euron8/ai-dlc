import json,glob,os,re,collections
ROOT=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
C=[json.loads(l) for l in open('calls.jsonl')]
want=collections.defaultdict(set)
for c in C:
    if c['name']=='Bash' and 'wait-for-deliverable' in c['cmd']: want[c['unit']].add(1)
k=collections.Counter(); ex=[]
for p in glob.glob(ROOT+'/*.jsonl')+glob.glob(ROOT+'/*/subagents/*.jsonl'):
    u=os.path.basename(p)[:-6]
    if os.path.getmtime(p)<1797104000: continue
    for raw in open(p,errors='replace'):
        if 'STALLED' not in raw and 'DELIVERED' not in raw: continue
        r=json.loads(raw); t=r.get('timestamp','')
        if not ('2026-12-12T19:46'<t<'2026-12-23T06'): continue
        co=(r.get('message') or {}).get('content')
        if not isinstance(co,list): continue
        for b in co:
            if b.get('type')!='tool_result': continue
            s=b['content'] if isinstance(b['content'],str) else ' '.join(x.get('text','') for x in b['content'])
            if re.search(r'(^|\n)(\S+ )?DELIVERED[ :]',s): k['results with DELIVERED line']+=1
            for m in re.finditer(r'[^\n]{0,60}\bSTALLED\b[^\n]{0,120}',s):
                k['STALLED mention']+=1; ex.append((t[:16],u[:8],m.group(0)[:170]))
print(k)
seen=collections.Counter(re.sub(r'\d+','N',e[2])[:80] for e in ex)
for x,v in seen.most_common(12): print(v,x)
