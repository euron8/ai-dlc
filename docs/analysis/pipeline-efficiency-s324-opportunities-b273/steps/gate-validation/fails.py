import json,glob,os
B='/Users/n8/git/graph/_bmad-output/implementation-artifacts/s324/gate-adjudication/'
for f in sorted(glob.glob(B+'*.verdict.json')):
    nm=os.path.basename(f)
    if nm.startswith('implementation-'): continue
    j=json.load(open(f))
    for v in j['verdicts']:
        if v['verdict']!='PASS':
            print('=====',nm,'check',v['check_id'],v['verdict'])
            print(v.get('evidence','')[:1500])
            print('remediation:',str(v.get('remediation',''))[:400], [k for k in v.keys()])
