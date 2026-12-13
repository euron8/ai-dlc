import json,glob,re,collections
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
U=[json.loads(l) for l in open('../out/units.jsonl')]
sess=sorted({u['sess'] for u in U if u['kind']=='lead' and u['sprint']==326})
pat=re.compile(r'bug-analysis(?!-adversarial)[\w\-/]*\.md|bug-fix-oneshot|fold-architecture|bug-analysis-adversarial')
c=collections.Counter();who=collections.Counter()
for s in sess:
    for f in glob.glob(P+s+'*.jsonl')+glob.glob(P+s+'*/subagents/*.jsonl'):
        tu={};err=set();ts={}
        for l in open(f):
            d=json.loads(l);m=d.get('message')
            if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
            for b in m['content']:
                if not isinstance(b,dict): continue
                if b.get('type')=='tool_use': tu[b['id']]=b; ts[b['id']]=d.get('timestamp') or ''
                elif b.get('type')=='tool_result' and b.get('is_error'): err.add(b['tool_use_id'])
        for i,b in tu.items():
            if i in err or b['name']!='Read': continue
            fp=b['input'].get('file_path','')
            m=pat.search(fp)
            if m and ts[i]>'2026-12-11T03:20':
                c[re.sub(r'.*/','',fp)[:50]]+=1; who[('sub' if '/subagents/' in f else 'lead')]+=1
print('Reads after planning commit (03:20Z 12-11) of bug-analysis / one-shot / fold files in s326:',sum(c.values()),dict(who));print(c.most_common(8))
