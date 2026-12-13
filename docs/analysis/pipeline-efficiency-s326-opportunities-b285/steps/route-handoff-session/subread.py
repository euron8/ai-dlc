#!/usr/bin/env python3 -I
"""Subagent transcripts of s324-s326 lead sessions: Read tool_use of pipeline-snapshot.md / continuation-log; control: Read of any file > 0."""
import json, glob, os
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
U=[json.loads(l) for l in open(O+'units.jsonl')]
for sp in (324,325,326):
    nf=0; snap=0; cl=0; rd=0; snapbytes=0
    for u in U:
        if u['kind']!='lead' or u['sprint']!=sp: continue
        for f in glob.glob(R+u['sess']+'/subagents/*.jsonl'):
            nf+=1
            for l in open(f):
                if '"Read"' not in l: continue
                try: r=json.loads(l)
                except Exception: continue
                m=r.get('message')
                if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
                for b in m['content']:
                    if b.get('type')=='tool_use' and b.get('name')=='Read':
                        p=b['input'].get('file_path','')
                        rd+=1
                        if 'pipeline-snapshot.md' in p: snap+=1
                        if 'pipeline-continuation-log' in p: cl+=1
    print('s%d subagent transcripts %d | Reads %d (control >0) | Read(pipeline-snapshot.md) %d | Read(continuation-log) %d'%(sp,nf,rd,snap,cl))
