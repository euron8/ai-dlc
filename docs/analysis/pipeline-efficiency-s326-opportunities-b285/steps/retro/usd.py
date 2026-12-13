import csv
P={'opus':(4,20,0.2,8),'sonnet':(2,10,0.2,4)}
rows=list(csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')))
def f(r,k):
    try:return float(r.get(k) or 0)
    except:return 0
for r in rows:
    if r['sprint'] in('324','325','326') and r['step'] in('retro','gate-validation[retro]'):
        out=[r['sprint'],r['step'],'act %.2f aw %.2f op %.2f el %.2f comp %s humans %s'%(f(r,'active_h'),f(r,'agent_wait_h'),f(r,'op_wait_h'),f(r,'elapsed_h'),r['compactions'],r['humans'])]
        for seat in('lead','sub'):
            for m in('opus','sonnet','deepseek41'):
                c=f(r,f'{seat}_{m}_calls')
                if not c: continue
                if m not in P: out.append(f'{seat}_{m} calls {c:.0f} (local)'); continue
                p=P[m]; i=f(r,f'{seat}_{m}_in');o=f(r,f'{seat}_{m}_out');cr=f(r,f'{seat}_{m}_cr');cw=f(r,f'{seat}_{m}_cw')
                u1=(i*p[0]+o*p[1]+cr*p[2]+cw*p[3])/1e6
                u5=(i*p[0]+o*p[1]+cr*p[2]+cw*p[0]*1.25)/1e6
                out.append(f'{seat}_{m} calls {c:.0f} $1h {u1:.2f} $5m {u5:.2f}')
        print(' | '.join(out))
