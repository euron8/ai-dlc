"""Per s327 lead session: every gap > 600 s between consecutive records (monotone clock), with what
ended it and what preceded it; plus model call counts, compact summaries, resume prompts. Pin 2026-12-23T06:00Z."""
import json,glob,os,sys,collections,datetime as dt
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
PIN='2026-12-23T06:00:00'
def ts(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
def text(r):
    c=(r.get('message') or {}).get('content')
    if isinstance(c,str): return c
    if isinstance(c,list):
        o=[]
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='text': o.append(b.get('text',''))
            elif b.get('type')=='tool_use': o.append('TOOL:'+b.get('name','')+' '+json.dumps(b.get('input'))[:90])
            elif b.get('type')=='tool_result':
                x=b.get('content'); o.append('RESULT'+('(err)' if b.get('is_error') else '')+':'+(x if isinstance(x,str) else json.dumps(x))[:120])
        return ' '.join(o)
    return str(r.get('content') or '')
for f in sorted(glob.glob(D+'*.jsonl')):
    R=[]
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        if r.get('timestamp') and r.get('type') in ('user','assistant','system','queue-operation'): R.append(r)
    R=[r for r in R if r['timestamp']<PIN]
    if not R or max(r['timestamp'] for r in R)<'2026-12-12T19:47': continue
    R0=[r for r in R if r['timestamp']>='2026-12-12T19:47']
    if not R0: continue
    mods=collections.Counter(); seen=set()
    nsum=0; skills=[]; gaps=[]; hi=None; prev=None
    for r in R0:
        m=r.get('message') or {}
        if r['type']=='assistant' and m.get('id') not in seen:
            seen.add(m.get('id')); mods[m.get('model')]+=1
        if r.get('isCompactSummary'): nsum+=1
        t=text(r)
        if r['type']=='user' and not r.get('isCompactSummary') and ('<command-name>' in t or t.strip().startswith('/ai-dlc')):
            skills.append((r['timestamp'][5:16],t.replace('\n',' ')[:100]))
        T=ts(r['timestamp'])
        if hi is None or T>hi:
            if hi is not None and (T-hi).total_seconds()>1800:
                gaps.append((hi.strftime('%m-%d %H:%M'),T.strftime('%m-%d %H:%M'),round((T-hi).total_seconds()/3600,2),prev,(r['type']+': '+t.replace('\n',' '))[:170]))
            hi=T
        if t and r['type'] in('assistant','user'): prev=(r['type']+': '+t.replace('\n',' '))[:170]
    print('\n##',os.path.basename(f)[:8],R0[0]['timestamp'][5:16],R0[-1]['timestamp'][5:16],'calls',sum(mods.values()),dict(mods),'summaries',nsum)
    for s in skills[:6]: print('  CMD',*s)
    for g in gaps: print('  GAP %s -> %s %.2fh\n    before: %s\n    ended : %s'%g)
