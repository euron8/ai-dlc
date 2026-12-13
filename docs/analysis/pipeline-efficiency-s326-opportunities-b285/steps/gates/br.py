import json,glob,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==326 and r['description'] in sys.argv[1:]:
        f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/*/subagents/'+r['unit']+'.jsonl')
        d=json.loads(open(f[0]).readline())
        c=d['message']['content']
        t=c if isinstance(c,str) else c[0]['text']
        print(r['description'],len(t)); print(t[:2600]); print('---FINAL',r['final_text'][:900])
