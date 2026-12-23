import json,glob,os,re,datetime,collections
def ts(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
S=collections.defaultdict(set)
for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/segs.jsonl'):
    x=json.loads(l)
    if x['kind']=='lead' and x['sprint'] in(324,325,326): S[x['sprint']].add(x['sess'])
P=re.compile(r'[\w./-]+\.\w+:\d+|[\w./-]+ ~\d+|[\w./-]+\.\w+[^.]*\bline \d+|No premise:')
for sp,ss in sorted(S.items()):
    seen=set();n=q=r=p=den=0;w=0;night=0
    for s in ss:
        for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/%s*.jsonl'%s)):
            calls={};res={}
            for l in open(f):
                y=json.loads(l)
                c=(y.get('message') or {}).get('content')
                if not isinstance(c,list):continue
                for b in c:
                    if y.get('type')=='assistant' and b.get('type')=='tool_use' and b['name']=='AskUserQuestion':calls[b['id']]=(y['timestamp'],b['input'])
                    if y.get('type')=='user' and isinstance(b,dict) and b.get('type')=='tool_result':res.setdefault(b['tool_use_id'],(y['timestamp'],b.get('is_error')))
            for i,(t,inp) in calls.items():
                if i in seen or i not in res:continue
                seen.add(i)
                if res[i][1]:den+=1;continue
                n+=1
                a,e=ts(t),ts(res[i][0]);w+=e-a
                d=(int(a)//86400-1)*86400
                while d<e: night+=max(0,min(e,d+12*3600)-max(a,d+3*3600));d+=86400
                for qq in inp['questions']:
                    q+=1;r+=any('(Recommended)' in o['label'] for o in qq['options'])
                    p+=bool(P.search(qq['question']+' '+' '.join(o.get('description','') for o in qq['options'])))
    print(sp,'sessions',len(ss),'asks',n,'denied',den,'q',q,'rec',r,'prem',p,'wait_h %.1f night_h %.1f'%(w/3600,night/3600))
