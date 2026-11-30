import json,os,re,collections
D=os.path.dirname(os.path.abspath(__file__))
rows=json.load(open(D+'/rows.json'))
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
inv=0; mer=0; other=collections.Counter(); ex=[]; ctrl=0
for r in rows:
    for s in r['sessions']:
        import glob
        f=glob.glob(P+s+'*.jsonl')[0]
        for l in open(f):
            try: d=json.loads(l)
            except: continue
            m=d.get('message')
            if d.get('type')!='user' or not isinstance(m,dict): continue
            c=m.get('content')
            txt=c if isinstance(c,str) else ' '.join(b.get('text','') for b in c if isinstance(b,dict) and b.get('type')=='text') if isinstance(c,list) else ''
            if not txt or txt.startswith('<task-notification') or txt.startswith('Base directory') or txt.startswith('<system'): continue
            if '<command-name>/ai-dlc-update' in txt: inv+=1; continue
            t=txt.strip()
            if len(t)<=90:
                if re.search(r'merge',t,re.I): mer+=1
                else: other[t[:60]]+=1
            else: other['<long %d>'%len(t)]+=1
print('invocations',inv,'short merge msgs',mer)
print(other.most_common(14))
