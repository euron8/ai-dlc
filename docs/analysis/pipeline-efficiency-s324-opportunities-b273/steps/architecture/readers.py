import json,sys,os,collections
# usage: readers.py token filelist  -- executed tool_use whose input mentions token, paired with non-error result; by role/step
tok=sys.argv[1]; lst=sys.argv[2]; sprint=int(sys.argv[3])
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
info={}
for l in open(O+'spawns.jsonl'):
    x=json.loads(l)
    if x['sprint']==sprint: info[x['unit']]=(x['role'],x['step'])
base=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
cnt=collections.Counter(); files=collections.defaultdict(set)
for fn in open(lst).read().split():
    p=base+fn.lstrip('./')
    unit=os.path.basename(p)[:-6]
    uses={}
    ok=0
    for l in open(p):
        d=json.loads(l)
        if d.get('type')=='assistant' and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_use' and tok in json.dumps(b['input']) and b['name'] in('Read','Bash','Grep','Edit','mcp__plugin_context-mode_context-mode__ctx_execute'):
                    uses[b['id']]=b['name']
        elif d.get('type')=='user' and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_result' and b['tool_use_id'] in uses and not b.get('is_error'):
                    c=b.get('content'); c=c if isinstance(c,str) else json.dumps(c)
                    if 'denied' in c[:200].lower() or 'hook error' in c[:200]: continue
                    ok+=1
    if ok:
        r=info.get(unit) or (('LEAD',unit[:8]) if '/subagents/' not in p else ('?', '?'))
        cnt[r]+=1; files[r].add(unit[:14])
for k,v in sorted(cnt.items(),key=lambda x:-x[1]): print(k,v)
