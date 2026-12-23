import json,glob,os,re,collections,subprocess
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
G="/Users/n8/git/graph"
for h in ["8d62338b9","5dcc75091","9cfa543a4","5d8dddd0c"]:
    r=subprocess.run(["git","-C",G,"show","--stat","--format=%h %cI parents=%p%n%B",h],capture_output=True,text=True).stdout
    print(r[:1500]);print("on-sprint-branch",subprocess.run(["git","-C",G,"merge-base","--is-ancestor",h,"ai-dlc/carry-over/epic-fvs-closeout"]).returncode,
      "on-main",subprocess.run(["git","-C",G,"merge-base","--is-ancestor",h,"main"]).returncode,
      "on-origin-main",subprocess.run(["git","-C",G,"merge-base","--is-ancestor",h,"origin/main"]).returncode)
vals=collections.Counter()
for f in glob.glob(T+"*.jsonl")+glob.glob(T+"*/subagents/**/*.jsonl",recursive=True):
    txt=open(f,errors="replace").read()
    top=f[len(T):].count("/")==0
    if top:
        for l in txt.split("\n"):
            if '"tool_use"' not in l or "current_step_file" not in l:continue
            d=json.loads(l)
            if not("2026-12-12T19:47"<=d.get("timestamp","")<="2026-12-23T06"):continue
            for c in d["message"]["content"]:
                if c.get("type")=="tool_use" and c["name"]=="Bash":
                    for v in re.findall(r"--set\s+current_step_file[= ]+[\"']?([\w./-]+)",c["input"]["command"]):vals[v]+=1
    if not re.search(r"zero-activity|only FAILED|deployed roots for exclusion",txt):continue
    for l in txt.split("\n"):
        if '"tool_use"' not in l:continue
        try:d=json.loads(l)
        except Exception:continue
        for c in d.get("message",{}).get("content",[]):
            if isinstance(c,dict) and c.get("type")=="tool_use" and c["name"]=="Bash" and re.search(r"git [^\n]*commit|gh pr (create|merge)",c["input"].get("command","")) and re.search(r"zero-activity|only FAILED|deployed roots",c["input"]["command"]):
                print("MAKER",f[len(T):][:100],d["timestamp"],c["input"]["command"][:100].replace("\n"," "))
print("current_step_file values set in window (lead):",vals)
for f in glob.glob(T+"*.jsonl"):
    s=os.path.basename(f)[:8]
    if s in("5f81c28a","27964268","7b562f0e"):
        n=0
        for l in open(f,errors="replace"):
            d=json.loads(l)
            if d.get("type")=="user" and isinstance(d.get("message",{}).get("content"),str) and n<4:
                print(s,d["timestamp"],d["message"]["content"][:500].replace("\n"," "));n+=1
