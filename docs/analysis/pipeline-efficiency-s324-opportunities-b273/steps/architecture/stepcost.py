import csv
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/steps.csv'
P={'opus':(4,20,0.2),'sonnet':(2,10,0.2),'haiku':(.1,.5,.01),'fable':(10,50,.25)}
rows=list(csv.DictReader(open(O)))
def f(r,k):
    try: return float(r.get(k) or 0)
    except: return 0.0
print('sprint step elapsed active agent_wait op_wait comp seg sub_active_h sub$1h sub$5m sub_calls lead_calls(local) humans')
for s in ('321','322','323','324'):
    tot=None
    for st in ('architecture','gate-validation[architecture]','ui-direction'):
        for r in rows:
            if r['sprint']==s and r['step']==st:
                u1=u5=0;calls=0
                for m,(i,o,c) in P.items():
                    cw=f(r,f'sub_{m}_cw'); inn=f(r,f'sub_{m}_in'); out=f(r,f'sub_{m}_out'); cr=f(r,f'sub_{m}_cr')
                    base=(inn*i+out*o+cr*c)/1e6
                    u1+=base+cw*2*i/1e6; u5+=base+cw*1.25*i/1e6; calls+=f(r,f'sub_{m}_calls')
                lead=sum(f(r,k) for k in r if k.startswith('lead_') and k.endswith('_calls'))
                print(s,st[:28].ljust(28),round(f(r,'elapsed_h'),2),round(f(r,'active_h'),2),round(f(r,'agent_wait_h'),2),round(f(r,'op_wait_h'),2),int(f(r,'compactions')),round(f(r,'sub_active_h'),2),round(u1,1),round(u5,1),int(calls),int(lead),int(f(r,'humans')))
