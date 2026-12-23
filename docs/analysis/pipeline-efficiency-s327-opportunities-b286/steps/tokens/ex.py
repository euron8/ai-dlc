"""ex.py: per-spawn records for s324..s327 (calls, advisor iterations, tools, first-request composition, brief) -> spawns_x.jsonl ; calls after PIN dropped. python3 -I ex.py"""
import json, os, glob, collections
from multiprocessing import Pool
S='/private/tmp/claude-501/s/993211726063/scratchpad/'; D=S+'tokens-subagent.W32KnP/'
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/'); PIN='2026-12-23T06:00:00'
def proc(row):
    g=glob.glob(P+row['sess']+'*/subagents/'+row['unit']+'.jsonl')+glob.glob(P+row['sess']+'*/subagents/**/'+row['unit']+'.jsonl',recursive=True)
    base={k:row[k] for k in ('unit','sess','sprint','step','role','model_ran','model_bound','effort_bound','description','usd','start','end','minutes')}
    if not g: base['missing']=True; return base
    msgs={}; order=[]; res={}; shape=None; blobs={}; first=None; brief=None; users=[]
    for line in open(g[0]):
        try: r=json.loads(line)
        except Exception: continue
        t=r.get('type')
        if t=='assistant':
            if (r.get('timestamp') or '')[:19]>PIN: continue
            m=r['message']; mid=m['id']
            d=msgs.get(mid)
            if d is None: d=msgs[mid]={'ts':r.get('timestamp'),'tools':[],'txt':0,'model':m.get('model'),'last':''}; order.append(mid)
            d['u']=m['usage']
            for b in m['content']:
                if b['type']=='tool_use': d['tools'].append((b['id'],b['name'],b.get('input',{})))
                elif b['type']=='text': d['txt']+=len(b.get('text','')); d['last']=b.get('text','')[-300:]
        elif t=='user':
            c=r['message']['content']
            if brief is None: brief=c if isinstance(c,str) else '\n'.join(b.get('text','') for b in c if b.get('type')=='text')
            if isinstance(c,list):
                for b in c:
                    if b.get('type')=='tool_result':
                        cc=b.get('content'); s=cc if isinstance(cc,str) else ''.join(x.get('text','') for x in cc if isinstance(x,dict)) if isinstance(cc,list) else ''
                        res[b['tool_use_id']]=(len(s.encode()),bool(b.get('is_error')),s[:200])
        elif t=='api-request-shape':
            if shape is None: shape=r['shape']
        elif t=='api-request-blob': blobs[r['hash']]=r['message']
        elif t=='api-request':
            if first is None: first=r
    calls=[]; tools=[]; advs=[]; inner=collections.Counter()
    for ci,mid in enumerate(order):
        d=msgs[mid]; u=d['u']; cc=u.get('cache_creation') or {}
        out=u.get('output_tokens',0)
        calls.append([d['ts'],u.get('input_tokens',0),u.get('cache_creation_input_tokens',0),u.get('cache_read_input_tokens',0),out,
            (u.get('output_tokens_details') or {}).get('thinking_tokens',0),cc.get('ephemeral_1h_input_tokens',0),d['model'],d['txt']])
        for x in u.get('iterations') or []:
            if x.get('type')=='advisor_message':
                advs.append([ci,x.get('model'),x.get('input_tokens',0) or 0,x.get('output_tokens',0) or 0,x.get('cache_read_input_tokens',0) or 0,x.get('cache_creation_input_tokens',0) or 0,d['ts']])
        for tid,nm,inp in d['tools']:
            n,er,head=res.get(tid,(None,None,''))
            arg=inp.get('file_path') or inp.get('path') or inp.get('command') or inp.get('code') or inp.get('skill') or ''
            tools.append([nm,str(arg)[:600],inp.get('offset'),inp.get('limit'),n,er,ci,len(json.dumps(inp))])
    comp={}
    if shape:
        comp['sys']=[len(x.get('text','').encode()) for x in shape.get('system',[])]
        comp['systxt']=[x.get('text','')[:60] for x in shape.get('system',[])]
        comp['tools']={x.get('name'):len(json.dumps(x)) for x in shape.get('tools',[])}
    if first:
        tl=[]
        for h in first.get('tail',[]):
            b=blobs.get(h)
            if b:
                cont=b['content'] if isinstance(b['content'],list) else [{'type':'text','text':b['content']}]
                for x in cont:
                    s=x.get('text','') if x.get('type')=='text' else json.dumps(x)
                    tl.append([b['role'],len(s.encode()),s[:120],s.find('skills are available') if 'skills are available' in s else -1, s])
        comp['tail']=[]
        for role,n,head,sk,s in tl:
            skl=0
            i=s.find('skills are available')
            if i>=0:
                # bytes of the skills section: from the marker's line to the next top-level heading
                lines=s[i:].split('\n'); acc=len(lines[0])+1; 
                for ln in lines[1:]:
                    if ln.startswith('# ') or ln.startswith('Today') or ln.startswith('<') : break
                    acc+=len(ln.encode())+1
                skl=acc
            comp['tail'].append([role,n,head,skl])
    base.update(calls=calls,tools=tools,advs=advs,comp=comp,brief=brief or '',path=g[0],last=msgs[order[-1]]['last'] if order else '')
    return base
if __name__=='__main__':
    rows=[json.loads(l) for l in open(S+'out/spawns.jsonl')]
    rows=[r for r in rows if r['sprint']>=324]
    with Pool(8) as p, open(D+'spawns_x.jsonl','w') as o:
        for rec in p.imap_unordered(proc,rows,chunksize=4): o.write(json.dumps(rec)+'\n')
