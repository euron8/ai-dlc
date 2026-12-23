import json,glob,os,datetime
def ts(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
a=[x for x in json.load(open('asks.json')) if x['r_t'] and not x['err']]
x=a[13];s,e=ts(x['t']),ts(x['r_t']);T=[]
for g in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/%s*/subagents/**/*.jsonl'%x['sess']),recursive=True):
    for l in open(g):
        try:t=ts(json.loads(l)['timestamp'])
        except:continue
        if s<t<e:T.append(t)
T.sort();print(len(T),(T[0]-s)/60,(T[-1]-s)/60,(e-s)/60)
