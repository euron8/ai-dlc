package record

// The headers of the two operator histories, written once, by whoever creates the file. A file that is
// there keeps the header it has.

// historyCite is the check an entry is verified with; it is named until it is replaced.
const historyCite = "validate-steering-budget" + ".sh"

const historyRotation = "Rotation: none, ever. The filename ends `-history.md` so the artifact-budget validator\n" +
	"treats it as an archive (Rule 25(a)): growth is free, and nothing may trim it.\n" +
	"\n" +
	"---\n" +
	"\n"

// HistoryRequestsHeader opens the file of operator requests.
const HistoryRequestsHeader = "# Operator Requests\n" +
	"\n" +
	"Every message an operator sent, recorded by the UserPromptSubmit hook BEFORE any agent read\n" +
	"it. Append-only. Written by the `ai-dlc-hook` program; no agent may edit or reorder it.\n" +
	"\n" +
	"This file exists because `user_request_verbatim` in the pipeline snapshot is the LEAD's\n" +
	"account of what was asked, and a lead that misremembers the ask produces a snapshot nothing\n" +
	"can contradict. This is the record that can.\n" +
	"\n" +
	"`body` is what the operator composed, with any leading slash-command token moved to\n" +
	"`command`. That split is what makes an entry CITABLE: the harness hands the hook the raw\n" +
	"typed text, while the session transcript stores the same message as an envelope holding only\n" +
	"the argument body. Verify any entry with:\n" +
	"\n" +
	"    " + historyCite + " --dir <transcript-dir> --cite \"<a phrase from body>\"\n" +
	"\n" +
	historyRotation

// HistoryAnswersHeader opens the file of operator answers.
const HistoryAnswersHeader = "# Operator Answers\n" +
	"\n" +
	"Every AskUserQuestion answer an operator selected, recorded by the PostToolUse hook\n" +
	"from the hook's own payload. Append-only. Written by the `ai-dlc-hook` program; no\n" +
	"agent may edit or reorder it.\n" +
	"\n" +
	"This file exists because an AskUserQuestion answer never raises UserPromptSubmit, so\n" +
	"the capture of typed messages structurally cannot see it. The operator's\n" +
	"selections -- including every pipeline decision the lead deliberately stopped to ask\n" +
	"for -- lived only in the transcript, and a field claiming one was a lead's account of\n" +
	"a choice with nothing able to contradict it.\n" +
	"\n" +
	"**The `SHA256:` and the fenced body cover the ANSWER ONLY.** The `Question:` line is\n" +
	"text the LEAD authored and no hash covers it. Citing your own question back at a\n" +
	"provenance check is not evidence, which is why `" + historyCite + "` returns\n" +
	"only the answer side of each pair. Verify any entry with:\n" +
	"\n" +
	"    " + historyCite + " --dir <transcript-dir> --cite \"<a phrase from body>\"\n" +
	"\n" +
	"One entry per question/answer pair, never per tool call: a single AskUserQuestion may\n" +
	"ask up to four independent questions, and one hash over all of them could not cite\n" +
	"any one of them.\n" +
	"\n" +
	historyRotation
