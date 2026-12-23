import re,sys
R="/private/tmp/claude-501/s/993211726063/scratchpad/eff/core/skills/ai-dlc/steps/"
f=sys.argv[1]
L=open(R+f+".md").read().split("\n")
for i,l in enumerate(L,1):
    if re.match(r"#{1,5} |\*\*[0-9]+[a-z]?\.|[0-9]+[a-z]?\. \*\*",l): print(i,l[:110])
print("--- operator touchpoints")
for i,l in enumerate(L,1):
    if re.search(r"AskUserQuestion|operator (reply|confirm|approv|validat|decides|says|authoriz)|wait for (the )?(human|operator)|Wait for",l,re.I): print(i,l[:170])
