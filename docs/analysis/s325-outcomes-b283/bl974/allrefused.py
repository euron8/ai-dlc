import json, re, sys
for l in open(sys.argv[1]):
    r = json.loads(l)
    if r["sprint"] != sys.argv[2]: continue
    refs = re.findall(r"REFUSED:[^\n]*", r["result"])
    print("=== %s %s %s nREF=%d is_error=%s" % (r["t"], r["session"][:8], r["id"], len(refs), r["is_error"]))
    print("CMD:", r["cmd"][:600].replace("\n", " ; "))
    for x in refs: print("  ", x[:400])
