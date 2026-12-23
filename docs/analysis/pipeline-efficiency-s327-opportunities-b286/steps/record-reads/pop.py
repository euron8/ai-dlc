from load import *
ses = pickle.load(open(D + '/ses.pkl', 'rb'))
POP=[]
for s,(ev,res) in ses.items():
    first={}
    for idx,(k,ts,x) in enumerate(ev):
        if k!='tu': continue
        if x['mid'] not in first: first[x['mid']]=(idx,ts,x)
    for mid,(idx,ts,x) in first.items():
        if kind(x['n'],x['a'])!='b': continue
        g=sub(x['a'])
        if g and not denied(res,x['id']): POP.append((s,idx,ts,x,g))
def cmd(x):
    a=x['a']; return str(a.get("command") or a.get("code") or a.get("file_path") or a.get("queries") or "")
