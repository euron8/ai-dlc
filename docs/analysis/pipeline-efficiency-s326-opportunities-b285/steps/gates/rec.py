import json,glob,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
us=[json.loads(l) for l in open(O+'units.jsonl')]
C=collections.Counter(); rows=collections.Counter()
for u in us:
    if u['kind']!='lead' or u['sprint'] not in (324,325,326): continue
    f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/'+u['unit']+'.jsonl')
    if not f: continue
    uses={}
    for l in open(f[0]):
        try:d=json.loads(l)
        except: continue
        c=d.get('message',{}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Bash': uses[x['id']]=x['input'].get('command','')
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                cmd=uses.pop(x['tool_use_id'])
                if x.get('is_error'): C[(u['sprint'],'errored')]+=1; continue
                if re.search(r'gate-checkpoint\.sh[^|;&]*\brecord\b',cmd):
                    C[(u['sprint'],'record calls')]+=1
                    # rows per call: count --check / ids heuristics
                    rows[u['sprint']]+=len(re.findall(r'(?:--check|--id)\s',cmd)) or 1
                if re.search(r'gate-checkpoint\.sh[^|;&]*\b(list|status|show)\b',cmd): C[(u['sprint'],'checkpoint list')]+=1
for s in (324,325,326): print(s,C[(s,'record calls')],'rows~',rows[s],'list',C[(s,'checkpoint list')])
