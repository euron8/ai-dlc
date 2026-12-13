import json,glob,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
us=[json.loads(l) for l in open(O+'units.jsonl')]
n=0;L=collections.defaultdict(list);ck=collections.Counter()
for u in us:
    if u['kind']!='lead' or u['sprint'] not in (324,325,326): continue
    f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/'+u['unit']+'.jsonl')
    if not f: continue
    for l in open(f[0]):
        try:d=json.loads(l)
        except: continue
        c=d.get('message',{}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Bash':
                cmd=x['input'].get('command','')
                if 'gate-run.sh close' in cmd or 'gate-run.sh' in cmd and ' close' in cmd:
                    L[u['sprint']].append(len(cmd))
                if 'gate-checkpoint' in cmd: ck[(u['sprint'],'checkpoint')]+=1
                if re.search(r'gate-checkpoint\.sh[^|;&]*\brecord\b',cmd): ck[(u['sprint'],'record')]+=1
                if re.search(r'--rows|--lead-rows|lead-rows',cmd): ck[(u['sprint'],'rows-flag')]+=1
                if 'gate-run.sh close' in cmd and u['sprint']==326 and n<2:
                    n+=1; print(cmd[:900]); print('----')
import statistics as st
for s in L: print(s,'close cmds',len(L[s]),'median bytes',st.median(L[s]),'sum',sum(L[s]))
print(dict(ck))
