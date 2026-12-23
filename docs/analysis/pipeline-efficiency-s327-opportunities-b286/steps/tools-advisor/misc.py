import json,glob,os,re,datetime as dt,collections
ROOT=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
T=lambda s:dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
C=[json.loads(l) for l in open('calls.jsonl')]
# lead 13 22:00 - 23:40
lead=[p for p in glob.glob(ROOT+'/*.jsonl')]
for p in lead:
    for raw in open(p,errors='replace'):
        if '2026-12-13T2' not in raw: continue
        r=json.loads(raw); t=r.get('timestamp','')
        if not ('2026-12-13T22:09'<t<'2026-12-13T23:35'): continue
        m=r.get('message') or {}; c=m.get('content')
        if r.get('type')=='assistant' and isinstance(c,list):
            for b in c:
                if b['type']=='text': print(t[11:19],os.path.basename(p)[:4],'A',b['text'][:140].replace('\n',' '))
                if b['type']=='tool_use' and b['name'] in('AskUserQuestion','Agent','TaskStop','SendMessage'): print(t[11:19],os.path.basename(p)[:4],'T',b['name'])
        elif r.get('type')=='user':
            s=c if isinstance(c,str) else ' '.join(x.get('text','') for x in c if isinstance(x,dict) and x.get('type')=='text') if c else ''
            if s and not r.get('isMeta'): print(t[11:19],os.path.basename(p)[:4],'U',s[:140].replace('\n',' '))
print('--- suite')
B=[c for c in C if c['name']=='Bash' and c['e']]
for c in B:
    cmd=c['cmd']
    if re.search(r'(^|[\s;&|/])(python3? -m )?pytest\s',cmd) or 'test-deploy-validate-runners' in cmd or (c['e']-c['s']>60 and re.search(r'env |test_245',cmd)):
        m=re.search(r'[^\n;]{0,30}(pytest\s|test-deploy-validate-runners\.sh|test_245)[^\n;]{0,100}',cmd)
        if m: print(round(c['e']-c['s']),c['seat'][:10],m.group(0)[:130])
