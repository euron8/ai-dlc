import json,glob,os,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
S=set()
for l in open(O+'segs.jsonl'):
    x=json.loads(l)
    if x['kind']=='lead' and x['step'] in('architecture','gate-validation[architecture]') and x['sprint'] in(321,322,323): S.add((x['sprint'],x['sess']))
print(sorted(S))
names={}
for l in open(O+'spawns.jsonl'):
    x=json.loads(l); names[x['unit'].replace('agent-','')]=x['description']
win={321:('2026-11-03T04:00','2026-11-04T04:47'),322:('2026-11-10T02:40','2026-11-10T08:30'),323:('2026-11-17T20:39','2026-11-18T03:37')}
for sp,sess in sorted(S):
    P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/%s.jsonl'%sess)
    lo,hi=win[sp]
    sm=[];ag=0;ref=0;ask=0;uses={}
    for l in open(P):
        d=json.loads(l)
        if d['type']=='assistant' and lo<=d['timestamp'][:16]<=hi and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_use':
                    if b['name']=='SendMessage': sm.append(str(b['input'].get('message'))[:90].replace('\n',' '))
                    if b['name']=='AskUserQuestion': ask+=1
                    if b['name']=='Agent': uses[b['id']]=1; ag+=1
        elif d['type']=='user' and isinstance(d['message'].get('content'),list):
            for b in d['message']['content']:
                if b.get('type')=='tool_result' and b['tool_use_id'] in uses and b.get('is_error'): ref+=1
    print(sp,sess[:8],'SendMessage',len(sm),'Agent calls',ag,'refused',ref,'AskUserQuestion',ask)
    for m in sm: print('    ',m)
