import csv, collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=list(csv.DictReader(open(O+'steps.csv')))
print(len(rows))
steps=collections.Counter((r['sprint'],r['step']) for r in rows if r['sprint'] in('321','322','323','324'))
for k in sorted(steps):
    if 'implementation' in k[1]: print(k, steps[k])
leadcalls=lambda r: sum(float(r[c] or 0) for c in r if c.startswith('lead_') and c.endswith('_calls'))
print('sprint step bucket active_h agent_wait_h compact elapsed_h op_wait_h leadcalls sub_active_h')
for r in rows:
    if r['sprint'] in('321','322','323','324') and r['step'] in ('implementation','gate-validation[implementation]'):
        print(r['sprint'],r['step'][:30],r['bucket'][:18],r['active_h'],r['agent_wait_h'],r['compactions'],r['elapsed_h'],r['op_wait_h'],int(leadcalls(r)),r['sub_active_h'],r['segments'])
