s=open("/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s323-opportunities-b261/scripts/asks/dump.py").read()
s=s.replace('W0, W1 = "2026-10-30T00:10:03Z", "2026-11-20T04:20:00Z"','W0, W1 = "2026-11-12T13:45:38Z", "2026-11-29T22:00:00Z"')
s=s.replace('EDGES = [("2026-11-09T00:00:00Z", 321), ("2026-11-13T08:00:00Z", 322), ("2026-11-20T04:20:00Z", 323)]','EDGES = [("2026-11-20T04:17:36.019Z", 323), ("2026-11-29T21:59:58.036Z", 324), ("2099-01-01T00:00:00Z", 325)]')
assert "323), (" in s
open("dump324.py","w").write(s)
