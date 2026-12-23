import json,os
d=os.path.dirname(os.path.abspath(__file__))
r=json.load(open(d+'/pauses.json'))
L=['%d %s %.1f | %s'%(i,x['sess'],x['min'],x['atext'][-300:].replace('\n',' ')) for i,x in enumerate(r)]
open(d+'/pv.txt','w').write('\n'.join(L))
