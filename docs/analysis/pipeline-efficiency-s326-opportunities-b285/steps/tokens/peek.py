import json, glob, os
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
rows=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl')]
row=[r for r in rows if r['sprint']==326 and r['role']=='remediator'][0]
f=glob.glob(P+row['sess']+'*/subagents/'+row['unit']+'.jsonl')[0]
blobs={};first=None
for line in open(f):
    r=json.loads(line)
    if r.get('type')=='api-request-blob': blobs[r['hash']]=r['message']
    elif r.get('type')=='api-request' and first is None: first=r
    elif r.get('type')=='api-request-shape' and 'shape' in r and not locals().get('sh'): sh=r['shape']
h=first['tail'][1]; b=blobs[h]
c=b['content'] if isinstance(b['content'],list) else [{'type':'text','text':b['content']}]
t=c[0]['text']; print(len(t)); print(t[:600]); print('....'); 
import re
print(re.findall(r'^- ([\w:.-]+):',t,re.M)[:80], len(re.findall(r'^- [\w:.-]+:',t,re.M)))
print(t[-300:])
print('SYS keys', list(sh.keys()), [ (x.get('text','')[:100]) for x in sh['system']])
print('=====')
import re
for m in re.finditer(r'(?m)^(The following [^\n]{0,80}|# [^\n]{0,60}|<system-reminder>[^\n]{0,60}|Today[^\n]{0,40})',t): print(m.start(), repr(m.group(0)[:90]))
i=t.find('skills are available'); print('skills marker',i)
print(len(re.findall(r'(?m)^- [\w:.-]+:',t)))
# tail 0 of other blocks
for hh in first['tail']:
    bb=blobs.get(hh)
    if bb:
        cc=bb['content'] if isinstance(bb['content'],list) else [{'type':'text','text':bb['content']}]
        print(bb['role'],[ (len(x.get('text','')), x.get('text','')[:80].replace('\n',' ')) for x in cc])
