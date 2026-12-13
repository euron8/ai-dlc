import csv
P={'opus':(4,20,0.2,8),'sonnet':(2,10,0.2,4)}
for r in csv.DictReader(open('../out/steps.csv')):
    if r['step']!='deploy-validate' or r['sprint'] not in('322','323','324','325','326') or r['bucket']!='pipeline': continue
    out={}
    for seat in('lead','sub'):
        for fam,(i,o,cr,cw) in P.items():
            g=lambda k: float(r.get(f'{seat}_{fam}_{k}') or 0)
            calls=g('calls')
            if not calls: continue
            c5=g('cw5m');c1=g('cw1h');cwt=g('cw')
            base=(g('in')*i+g('out')*o+g('cr')*cr)/1e6
            all1=base+cwt*cw/1e6
            all5=base+cwt*1.25*i/1e6
            tier=base+(c5*1.25*i+c1*cw+(cwt-c5-c1)*cw)/1e6
            out[(seat,fam)]=(int(calls),round(all1,1),round(all5,1),round(tier,1))
    print(r['sprint'],out)
