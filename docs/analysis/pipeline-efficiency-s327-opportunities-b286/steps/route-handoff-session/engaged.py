import json,glob,collections,re,datetime
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
O='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
z=lambda t: datetime.datetime.utcfromtimestamp(t).strftime('%d %H:%M:%S')
ev=[json.loads(l) for l in open(O+'ev.jsonl')]
helpf=collections.Counter(); stop=collections.Counter(); dp=collections.Counter(); oa=collections.Counter(); pause=[]
for s in ev:
    if s['sprint']!=327 or 'ai-dlc' not in s['skills']: continue
    for e in s['events']:
        if e[1]=='tu' and e[2]=='Bash':
            m=re.search(r'snapshot-update\.sh\s+--help(\s+\S+)?',e[3])
            if m: helpf['bare' if not m.group(1) or not m.group(1).strip().startswith(('-','a','r','l','s','m','o')) else 'op '+m.group(1).strip()]+=1
        if e[1]=='sh': stop[re.sub(r'\d+','N',e[3][20:75])]+=1
    for l in open(glob.glob(R+s['sess']+'.jsonl')[0]):
        r=json.loads(l)
        if r.get('type')!='assistant': continue
        for b in (r.get('message') or {}).get('content') or []:
            if b.get('type')=='text':
                t=b['text']
                if 'DECISION PENDING' in t: dp[s['sess'][:8]]+=1
                if re.search(r'^Operator action:',t,re.M): oa[s['sess'][:8]]+=1
        for b in (r.get('message') or {}).get('content') or []:
            if b.get('type')=='tool_use' and b['name']=='Bash' and re.search(r'touch[^;&|]*pipeline-paused\.flag',b['input'].get('command','')): pause.append((s['sess'][:8],r['timestamp'][8:19]))
print('help',helpf.most_common(8)); print('stop hooks',stop.most_common(10)); print('DECISION PENDING',dict(dp),'Operator action',dict(oa),'lead pause touches',len(pause),pause[:12])
