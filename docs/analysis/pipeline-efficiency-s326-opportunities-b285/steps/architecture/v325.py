import json,subprocess,collections
G='/Users/n8/git/graph'
for n in ['20261202T214538Z','20261202T222249Z','20261203T041644Z']:
    t=subprocess.run(['git','-C',G,'show',f'bf1685482:_bmad-output/gate-adjudication/planning-{n}.verdict.json'],capture_output=True,text=True).stdout
    d=json.loads(t); v=d['verdicts']
    print('###',n,d['generated_at'],dict(collections.Counter(x['verdict'] for x in v)))
    for x in v:
        if x['verdict']!='PASS': print('  ',x['check_id'],x['verdict'],x.get('evidence','')[:500].replace('\n',' '))
