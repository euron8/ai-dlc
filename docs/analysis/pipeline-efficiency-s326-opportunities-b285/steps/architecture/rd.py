import json,sys,os,collections,glob
toks=sys.argv[1:]
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
info={}
for l in open(O+'spawns.jsonl'):
    x=json.loads(l)
    if x['sprint'] in(325,): info[x['unit']]=(x['role'],x['step'],x['start'])
base=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
paths={}
for sess in glob.glob(base+'*/subagents'):
    for p in glob.glob(sess+'/agent-*.jsonl'):
        u=os.path.basename(p)[:-6]
        if u in info: paths[u]=p
leads=[base+'6f6d316f-dc5d-4db6-bbea-a03ec457e61e.jsonl',base+'bc951132-443c-4e23-a564-e02e3869687d.jsonl',base+'f4f0c775-edab-41bc-8a7f-4bb159ebea78.jsonl']
print('sprint325 units',len(info),'with transcripts',len(paths))
def scan(p,tok):
    uses={};ok=0
    for l in open(p):
        d=json.loads(l)
        if d.get('type')=='assistant' and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_use' and tok in json.dumps(b['input']) and b['name'] in('Read','Bash','Grep','Edit','mcp__plugin_context-mode_context-mode__ctx_execute'):
                    uses[b['id']]=1
        elif d.get('type')=='user' and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_result' and b['tool_use_id'] in uses and not b.get('is_error'):
                    c=b.get('content'); c=c if isinstance(c,str) else json.dumps(c)
                    if 'denied' in c[:200].lower() or 'hook error' in c[:200]: continue
                    ok+=1
    return ok
for tok in toks:
    cnt=collections.Counter()
    for u,p in paths.items():
        if scan(p,tok): cnt[(info[u][0],info[u][1][:30])]+=1
    print('##',tok,dict(cnt.most_common(12)),'subagents total',sum(cnt.values()))
    print('   leads',[ (os.path.basename(p)[:8],scan(p,tok)) for p in leads])
