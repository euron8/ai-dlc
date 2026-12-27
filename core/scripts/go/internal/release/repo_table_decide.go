package release

// RepoRule is one rule of this repository: the id its findings carry, and what it binds.
type RepoRule struct{ ID, Sentence string }

// RepoRules is the rule table, the source of the invariant index. Every id here has a rule that reports under
// it, and every rule of the enforcement-map, path-mapping and doc-refs checks that has an invariant's id
// reports under one that stands here. An id that leaves the table is not used again.
func RepoRules() []RepoRule {
	return []RepoRule{
		{"I1", "every check of the gate file has a row in the enforcement map"},
		{"I2", "every check of the enforcement map has an anchor in the gate file"},
		{"I6", "a check's heading in the gate file has the catalog's form, and heading and anchor stand together"},
		{"I11", "a step file that dispatches a review and a repair is in Check 24's scope, and the scope names no other"},
		{"I12", "every directory under `core/` has a row in the install table the path mapping is rendered from"},
		{"I16", "prose a consumer reads cites no `core/` directory, and the shipped anchors file passes the rule its copies are held to"},
		{"I19", "the intensity table of Rule 8 is the only statement of the validation-cycle minimums; its one copy is bound by I131"},
		{"I22", "every role has a config entry, its model key exists, its effort is one of the closed set, and the read-only role keeps no write tool"},
		{"I23", "every rule file that ships is one the rule-file audit reads"},
		{"I28", "the lists of the core manifest partition what core ships: no entry in two, none in no list, none naming nothing"},
		{"I32", "a skill that Check 17 pins is the one its own step file invokes"},
		{"I36", "a clause of the layer contract names an enforcer that is there, and its code is one the enforcer writes"},
		{"I38", "a clause of the layer contract is named in the prose home it gives"},
		{"I44", "install and uninstall name nothing under the consumer's own home for local machinery"},
		{"I45", "core takes no check id and no rule number from the band kept for a consumer"},
		{"I46", "the extension kinds are one set, in the layer audit and in the page that teaches them"},
		{"I51", "the backfill commit has one subject: the retro step writes the one the anchors schema licenses"},
		{"I61", "a clause's bullet in its prose home leads with the level the layer contract gives"},
		{"I62", "prose that names a code of the layer contract names the clause beside it"},
		{"I67", "the crosswalk file is named once, in the layer contract, and its template is there"},
		{"I70", "the pull-request class file is named once, in the layer contract, and its template is there"},
		{"I72", "the keys of a pull-request class are one set, in the trunk audit and in the page that teaches them"},
		{"I73", "the story-field file is named once, in the layer contract, and its template is there"},
		{"I76", "every flat file of the skill root is shipped and claimed by the manifest, or declared not shipped"},
		{"I78", "the example an author copies declares the layer contract's own version"},
		{"I79", "every rule below the re-attach cut declares what carries it, and the carrier is there"},
		{"I80", "an enumeration of the intensity set names every member of it"},
		{"I82", "an artifact path that core's prose prescribes obeys the artifact path grammar"},
		{"I82b", "a directory that core's prose prescribes under an area spells the sprint slot"},
		{"I89", "a citation of a gate procedure names a heading that is there, and every procedure heading is cited"},
		{"I90", "a step file's imperative to fix names the role that does it"},
		{"I91", "the harness-origin literals are one declaration: no other file under `core/` or `scripts/` writes one"},
		{"I93", "the files that read the empty-subject verdict name it as a run prints it, and never as it once did"},
		{"I94", "the pause-routing texts are one declaration: no other file under `core/` or `scripts/` writes one"},
		{"I96", "the adversarial cycle's stopping rule is a verdict, never a pass count"},
		{"I99", "a placeholder in a prescribed file name does not conceal a sprint"},
		{"I100", "no shipped prose prescribes a bare `git push`"},
		{"I101", "the most MAJOR findings a series may close with is one number, in the adversary's role file and in the convergence check"},
		{"I102", "a rotation's destination is spelled as the grammar says, never as a dated archive"},
		{"I108", "the derived-fence grammar is taught in one passage, byte-identical in its five role files and nowhere else"},
		{"I110", "the In-Flight status words that prose teaches are the ones the snapshot accepts"},
		{"I112", "the review and QA verdicts are one set in the role that writes them and the gate that reads them"},
		{"I114", "a shipped skill's frontmatter sets nothing on the session that invokes it"},
		{"I119", "no shipped prose prescribes a whole fan-out in one message"},
		{"I121", "every role file carries the paragraph on checking with one read-only command once, byte-identical, and no other file carries it"},
		{"I122", "every role file carries the advisor paragraph once, byte-identical, and no other file carries it"},
		{"I123", "every role file carries the paragraph on writing in chunks once, byte-identical, directly after the advisor paragraph, and no other file carries it"},
		{"I124", "the party-seat section is byte-identical in exactly architect, dev, pm and tea, and no other file carries it"},
		{"I129", "the finding classes are one set in code-reviewer.md, qa.md and the record-only route"},
		{"I130", "every rule body is named by exactly one READ AND FOLLOW pointer in SKILL.md"},
		{"I131", "the Rule 8 intensity table in SKILL.md is byte-identical to the one in its rule body"},
		{"I136", "the override of the state directory is read in one place"},
	}
}

// repoVocabulary is one closed set that an owner declares and other files read. Exactly one of Extract (the
// members in the owner's text), Set (the members the Go owner exports) and Reason (why this tree holds none)
// is set.
type repoVocabulary struct {
	Name, ID, Owner string
	Extract         func(text string) []string
	Set             func() []string
	Reason          string
	Readers         []string
}
