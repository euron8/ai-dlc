import json,glob,collections,re,statistics as S,datetime
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
O='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
ses=[json.loads(l) for l in open(O+'ev.jsonl')]
def fcat(p):
    if 'pipeline-snapshot' in p: return 'snapshot'
    if '/steps/' in p or p.startswith('steps/'): return 'step:'+p.split('/')[-1]
    if '/skills/' in p or '.claude/' in p: return 'engine-rules'
    if 'planning-artifacts' in p or 'implementation-artifacts' in p: return 'artifacts'
    return 'other-file'
def tcat(n,i):
    if n=='Read': return 'Read '+fcat(i.get('file_path','')).split(':')[0]
    if n=='Bash':
        c=i.get('command','')
        if 'snapshot-update' in c: return 'Bash snapshot-update'
        if re.search(r'pipeline-snapshot',c): return 'Bash reads snapshot'
        if 'verdict.sh' in c or re.search(r'validate-|gate-run|audit-',c): return 'Bash validator/gate'
        if re.search(r'^\s*(cd [^;&]+[;&]+\s*)?(sed -n|grep|cat|head|tail|awk|rg|jq|ls|wc|find|python3)',c): return 'Bash read-like'
        return 'Bash other'
    if n=='advisor' or n.startswith('mcp__advisor'): return 'advisor'
    if n.startswith('mcp__plugin_context'): return 'context-mode'
    return n
for sp in (325,326,327):
    tot=collections.Counter(); calls=collections.Counter(); pre=[]; post=[]; trig=collections.Counter(); ncmp=0
    stepn=collections.Counter(); stepb=collections.Counter(); per_step_reads=collections.Counter(); spanr=[]
    for s in ses:
        if s['sprint']!=sp or 'ai-dlc' not in s['skills']: continue
        f=glob.glob(R+s['sess']+'.jsonl')[0]
        uses={}; last=None; reads_this=collections.Counter(); first=None
        for l in open(f):
            r=json.loads(l)
            if r.get("type")=="api-request-blob": continue
            if isinstance(r.get("attachment"),dict) and r["attachment"].get("type")=="prompt_snapshot": continue
            if r.get('subtype')=='compact_boundary':
                m=r.get('compactMetadata') or {}; pre.append(m.get('preTokens') or 0); post.append(m.get('postTokens') or 0); trig[m.get('trigger')]+=1; ncmp+=1
                continue
            msg=r.get('message') if isinstance(r.get('message'),dict) else {}
            c=msg.get('content')
            a=r.get('attachment')
            if r.get('type')=='attachment' and isinstance(a,dict):
                tot['attach:'+str(a.get('type'))]+=len(json.dumps(a)); continue
            if isinstance(c,str) and r.get('type')=='user':
                k='compact summary' if r.get('isCompactSummary') else ('teammate msg' if 'teammate-message' in c[:200] else ('task notif' if c.startswith('<task-notif') else 'user/meta text'))
                tot[k]+=len(c); continue
            if not isinstance(c,list): continue
            for b in c:
                t=b.get('type')
                if t=='tool_use':
                    uses[b['id']]=(b['name'],b.get('input',{})); tot['tool_use input (lead output)']+=len(json.dumps(b.get('input',{})))
                elif t=='tool_result':
                    u=uses.get(b.get('tool_use_id'))
                    if not u: continue
                    cc=b.get('content'); n=len(cc) if isinstance(cc,str) else len(json.dumps(cc))
                    k=tcat(*u); tot['result: '+k]+=n; calls[k]+=1
                    if u[0]=='Read' and not b.get('is_error'):
                        p=u[1].get('file_path','')
                        if fcat(p).startswith('step:'): stepn[fcat(p)[5:]]+=1; stepb[fcat(p)[5:]]+=n
                elif t=='advisor_tool_result': tot['result: advisor']+=len(json.dumps(b.get('content')))
                elif t=='text':
                    tot[('assistant text' if r.get('type')=='assistant' else 'user text block')]+=len(b.get('text',''))
                elif t=='thinking': tot['thinking']+=len(b.get('thinking',''))
    s=sum(tot.values())
    print('== s%d compactions %d trigger %s preTokens med %.0fK postTokens med %.0fK | total appended chars %.1f MB, per compaction %.0f KB'%(sp,ncmp,dict(trig),S.median(pre)/1e3,S.median(post)/1e3,s/1e6,s/1024/max(ncmp,1)))
    for k,v in tot.most_common(18): print('   %5.1f%% %7.0f KB %s'%(100*v/s,v/1024,k))
    print('   step-file reads (successful) %d, %.0f KB:'%(sum(stepn.values()),sum(stepb.values())/1024), ['%s n=%d %dKB'%(k,stepn[k],stepb[k]/1024) for k,_ in stepb.most_common(7)])
