import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
for sp in (323,324):
    a=collections.Counter(); n=collections.Counter()
    for (u,s,ci,kind,name,summ,sz) in flows:
        if s!=sp or kind!="utext": continue
        a[name[:24]]+=sz or 0; n[name[:24]]+=1
    print("== s%d utext by 24-char prefix"%sp, sum(n.values()), "total KB %.0f"%(sum(a.values())/1000))
    for k,v in a.most_common(10): print("   %-28r %7.0f KB n %d"%(k,v/1000,n[k]))
    h=collections.Counter(); hn=collections.Counter()
    for (u,s,ci,kind,name,summ,sz) in flows:
        if s!=sp or kind!="att": continue
        if name.startswith("hook_additional_context") or name.startswith("queued_command") or name.startswith("prompt_snapshot"):
            h[(name,summ[:50])]+=sz or 0; hn[(name,summ[:50])]+=1
    print("   attachments top by (type, first 50 chars)")
    for k,v in h.most_common(8): print("   %-90r %7.0f KB n %d"%(k,v/1000,hn[k]))
