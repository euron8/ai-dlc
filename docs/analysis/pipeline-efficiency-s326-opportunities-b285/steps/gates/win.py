import json,sys,datetime as dt
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
segs=[json.loads(l) for l in open(O+'segs.jsonl')]
def win(a,b):
    a,b=T(a),T(b); act=op=aw=0;steps={}
    for s in segs:
        if s['kind']!='lead': continue
        f,l=T(s['first']),T(s['last'])
        if l<=a or f>=b: continue
        fr=(min(l,b)-max(f,a))/max(l-f,1e-9)
        act+=s['active']*fr; op+=s['op_wait']*fr; aw+=s['agent_wait']*fr
        steps[s['step']]=steps.get(s['step'],0)+s['active']*fr
    print(sys.argv[1:],'window min',round((b-a)/60),'lead active min',round(act/60),'op_wait',round(op/60),'agent_wait',round(aw/60),{k:round(v/60) for k,v in steps.items() if v>60})
for i in range(1,len(sys.argv),2): win(sys.argv[i],sys.argv[i+1])
