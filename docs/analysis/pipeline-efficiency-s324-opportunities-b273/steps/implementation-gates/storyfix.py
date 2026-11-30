"""Assign unparsed-story seats (seats.tsv story '?') to a story from the seat's own dispatch brief (first user message of its subagent transcript):
the `gate-plan:` path `.../gate-transition/<story>-g<G>-p<M>.plan`, else a `story:` line. Writes seats2.tsv. Control: parsed-story seats whose brief plan story
disagrees with the description story are counted."""
import json, glob, re, os, collections
HERE='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/'
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
idx={}
for f in glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/*/subagents/agent-*.jsonl'):
    idx[os.path.basename(f)[:-6]]=f
print('transcripts indexed',len(idx),'control agent-zzzz in idx:','agent-zzzz' in idx)
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
uid={ (r['sprint'],r['start'],r['description']):r['unit'] for r in sp}
def brief(unit):
    f=idx.get(unit)
    if not f: return None
    with open(f,errors='replace') as fh:
        for _ in range(6):
            l=fh.readline()
            if not l: break
            try: r=json.loads(l)
            except: continue
            m=r.get('message') or {}
            c=m.get('content')
            if r.get('type')=='user' or m.get('role')=='user':
                if isinstance(c,list): c=' '.join(x.get('text','') for x in c if isinstance(x,dict))
                if c: return c[:6000]
    return None
n=0;fixed=0;dis=0;chk=0
out=open(HERE+'seats2.tsv','w')
for l in open(HERE+'seats.tsv'):
    p=l.rstrip('\n').split('\t')
    story=p[1]
    u=uid.get((int(p[0]),p[4],None))
    # find unit by start+sprint+role (description truncated in seats.tsv)
    key=[r['unit'] for r in sp if r['sprint']==int(p[0]) and r['start']==p[4] and r['role']==p[3] and (r['description'] or '')[:60]==p[11]]
    unit=key[0] if key else None
    p.append(unit or '')
    if p[2] in ('g1','g2','g3','pre','rework','remed') and unit:
        b=brief(unit)
        bs=None
        if b:
            m=re.search(r'gate-transition/(\d+-\d+)-g(?:\d|close)-p\d+\.plan',b) or re.search(r'briefs/(?:s324-)?(\d-\d)-',b) or re.search(r'^\s*story:\s*S?3?2?4?-?(\d+[.-]\d+)',b,re.M)
            if m: bs=m.group(1).replace('.','-')
        if story=='?':
            n+=1
            if bs: p[1]=bs; fixed+=1
        elif bs and p[0]=='324':
            chk+=1
            if bs!=story: dis+=1
    out.write('\t'.join(p)+'\n')
print('unparsed gate seats',n,'assigned from brief',fixed,'| parsed seats with a brief story:',chk,'disagree',dis)
