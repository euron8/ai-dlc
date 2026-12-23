from pop import *
import re,collections
exec(open(D+'/q3.py').read().split('ev_all = []')[0].split('from pop import *')[1])
NOJ={'merge':r'--(check-keys|help|pair-sep|dry-run|map|check-header|derived-set)\b','join':r'--(help|escalations|agent-writes|sources|check-part)\b'}
def status(lab,nm,x,out):
    c=x['a']['command']
    m=re.search(nm+r'\.sh([^\n;|&]*)',c); args=m.group(1) if m else ''
    if re.search(r'^\s*(MERGED:|JOINED:|PLAN-FILE:)',out,re.M): return 'ok'
    if re.search(NOJ[lab],args): return 'query mode'
    if 'REFUSED' in out: return 'refused'
    return 'no success line shown'
if __name__=='__main__':
    for nm,lab in (('merge-adversarial-shards','merge'),('join-remediator-shards','join')):
        C=collections.Counter(); ex=[]
        for s,(ev,res) in ses.items():
            for k,t,x in ev:
                if k=='tu' and x['n']=='Bash' and not denied(res,x['id']) and inv(x['a'].get('command',''),nm):
                    st=status(lab,nm,x,res[x['id']][0]); C[st]+=1
                    if st=='no success line shown': ex.append((x['a']['command'].replace('\n',' ; ')[:170], res[x['id']][0][:150].replace('\n',' / ')))
        print(lab,C)
        for e in ex[:8]: print('  C',e[0]); print('  O',e[1])
