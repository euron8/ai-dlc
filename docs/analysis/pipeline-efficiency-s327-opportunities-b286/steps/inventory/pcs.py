import subprocess,re
T='/private/tmp/claude-501/s/993211726063/scratchpad/eff'
def read(p): return open(T+'/'+p).read()
live=read('docs/backlog.md'); arch=read('docs/backlog.archive.md'); cl=read('CHANGELOG.md')
def heads(s):
    out=[]; cur=None
    for l in s.split('\n'):
        if l.startswith('## '): cur=l
        out.append((cur,l))
    return out
H={'live':heads(live),'arch':heads(arch),'cl':heads(cl)}
names=['APPLY-SH-PRESCRIBES','CAP-DENY-FORCES','CARRY-OVER-EVAL-INVOKES','COMMIT-INFLIGHT-GUARD-ALLROW','CONVERGENCE-SERIES-GLOB','FENCE-DRIFT','GATE-PASSED-IDEMPOTENCE','GEN-ROUND-BRIEFS-MARK','GEN-ROUND-BRIEFS-REFUSES','KEEP-SECTIONS-LANE-JOIN','MERGE-ADVERSARIAL-CROSS-DIR','PULL-ASK-LEDGER','SERIAL-OPENER','SERIAL-REPAIR-ROUND','SPEC-JOIN-LR-CAP','VALIDATOR-QUOTE-BLIND']
for n in names:
    t='PC-S327-'+n
    r=[]
    for k,v in H.items():
        hs=sorted(set((h or '')[:16] for h,l in v if t in l))
        r.append('%s:%s'%(k,hs[:4]))
    print(n,r)
