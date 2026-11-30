import json,subprocess,sys
G='/Users/n8/git/graph'; B='ai-dlc/carry-over/base-capital-path'
ns=sys.argv[1:]
for n in ns:
    t=subprocess.run(['git','-C',G,'show',f'{B}:_bmad-output/gate-adjudication/planning-{n}.verdict.json'],capture_output=True,text=True).stdout
    d=json.loads(t)
    v=d['verdicts']
    from collections import Counter
    c=Counter(x['verdict'] for x in v)
    print('###',n,d['generated_at'],dict(c))
    for x in v:
        if x['verdict']!='PASS':
            print('  ',x['check_id'],x['verdict'],x.get('evidence','')[:int(300)].replace('\n',' '))
