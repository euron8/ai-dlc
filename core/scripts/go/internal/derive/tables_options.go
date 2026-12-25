package derive

// optionRows is the option table, one row per token: cmd|sub|token|arity|note. A token is admitted only when
// it is byte-identical to a row; tables_decide.go reads it.
const optionRows = `
grep||-E|none|gnu+bsd seed
grep||--extended-regexp|none|gnu+bsd seed
grep||-F|none|gnu+bsd seed
grep||--fixed-strings|none|gnu+bsd seed
grep||-G|none|gnu+bsd seed
grep||--basic-regexp|none|gnu+bsd seed
grep||-i|none|gnu+bsd seed
grep||--ignore-case|none|gnu+bsd seed
grep||-v|none|gnu+bsd seed
grep||--invert-match|none|gnu+bsd seed
grep||-w|none|gnu+bsd seed
grep||--word-regexp|none|gnu+bsd seed
grep||-x|none|gnu+bsd seed
grep||--line-regexp|none|gnu+bsd seed
grep||-c|none|gnu+bsd seed
grep||--count|none|gnu+bsd seed
grep||-L|none|gnu+bsd seed
grep||--files-without-match|none|gnu+bsd seed
grep||-l|none|gnu+bsd seed
grep||--files-with-matches|none|gnu+bsd seed
grep||-o|none|gnu+bsd seed
grep||--only-matching|none|gnu+bsd seed
grep||-q|none|gnu+bsd seed
grep||--quiet|none|gnu+bsd seed
grep||--silent|none|gnu+bsd seed
grep||-s|none|gnu+bsd seed
grep||--no-messages|none|gnu+bsd seed
grep||-b|none|gnu+bsd seed
grep||--byte-offset|none|gnu+bsd seed
grep||-H|none|gnu+bsd seed
grep||-h|none|gnu+bsd seed
grep||--no-filename|none|gnu+bsd seed
grep||-n|none|gnu+bsd seed
grep||--line-number|none|gnu+bsd seed
grep||--null|none|gnu+bsd seed
grep||-z|none|gnu+bsd seed
grep||--null-data|none|gnu+bsd seed
grep||-a|none|gnu+bsd seed
grep||--text|none|gnu+bsd seed
grep||-I|none|gnu+bsd seed
grep||-U|none|gnu+bsd seed
grep||--binary|none|gnu+bsd seed
grep||-r|none|gnu+bsd seed
grep||-R|none|gnu+bsd seed
grep||--recursive|none|gnu+bsd seed
grep||--line-buffered|none|gnu+bsd seed
grep||-V|none|gnu+bsd seed
grep||--version|none|gnu+bsd seed
grep||--help|none|gnu+bsd seed
grep||-e|required|gnu+bsd seed
grep||--regexp|required|gnu+bsd seed
grep||-m|required|gnu+bsd seed
grep||--max-count|required|gnu+bsd seed
grep||-A|required|gnu+bsd seed
grep||--after-context|required|gnu+bsd seed
grep||-B|required|gnu+bsd seed
grep||--before-context|required|gnu+bsd seed
grep||-C|required|gnu+bsd seed
grep||--binary-files|required|gnu+bsd seed
grep||-D|required|gnu+bsd seed
grep||--devices|required|gnu+bsd seed
grep||-d|required|gnu+bsd seed
grep||--directories|required|gnu+bsd seed
grep||--include|required|gnu+bsd seed
grep||--exclude|required|gnu+bsd seed
grep||--exclude-dir|required|gnu+bsd seed
grep||--color|optional|gnu+bsd seed
grep||--colour|optional|gnu+bsd seed
grep||-f|required|gnu+bsd (BSD grep page: -f file, --file=file, reads patterns); reference consumer _bmad-output/planning-artifacts/s312/gate-sprint-review-repair-p1.md:189, 6 uses
grep||-P|none|GNU grep only (Perl regex, no value); BSD grep refuses it, "invalid option -- P", exit 2; reference consumer _bmad-output/planning-artifacts/s311/consolidation-coverage-carry-over-backlog.md:102, 1 use
rg||--no-context-separator|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--auto-hybrid-regex|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-auto-hybrid-regex|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--binary|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-binary|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--block-buffered|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-block-buffered|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-b|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--byte-offset|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-s|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--case-sensitive|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--column|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-column|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-c|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--count|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--count-matches|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--crlf|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-crlf|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-encoding|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--files|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-l|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--files-with-matches|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--files-without-match|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-F|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--fixed-strings|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-fixed-strings|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-L|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--follow|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-follow|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--glob-case-insensitive|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-glob-case-insensitive|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--heading|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-heading|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-.|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--hidden|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-hidden|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-i|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-case|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-file-case-insensitive|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-file-case-insensitive|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--include-zero|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-v|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--invert-match|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--json|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-json|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--line-buffered|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-line-buffered|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-n|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--line-number|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-N|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-line-number|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-x|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--line-regexp|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--max-columns-preview|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-max-columns-preview|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--mmap|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-mmap|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-U|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--multiline|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-multiline|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--multiline-dotall|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-multiline-dotall|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-config|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-I|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-filename|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-dot|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-dot|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-exclude|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-exclude|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-files|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-files|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-global|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-global|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-messages|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-messages|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-parent|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-parent|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-ignore-vcs|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--ignore-vcs|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-messages|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--messages|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-pcre2-unicode|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--pcre2-unicode|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-require-git|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--require-git|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-unicode|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--unicode|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-0|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--null|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--null-data|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--one-file-system|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-one-file-system|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-o|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--only-matching|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--passthru|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-P|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--pcre2|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-pcre2|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-p|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--pretty|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-q|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--quiet|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-S|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--smart-case|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--stats|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-stats|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-a|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--text|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-text|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--trim|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--no-trim|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--type-list|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-u|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--unrestricted|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--vimgrep|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-H|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--with-filename|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-w|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--word-regexp|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--help|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||--version|none|gnu-only (rg not installed; built from the GNU man text) seed
rg||-A|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--after-context|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-B|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--before-context|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-C|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--context|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--context-separator|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--color|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--colors|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--dfa-size-limit|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-E|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--encoding|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--engine|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--field-context-separator|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--field-match-separator|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-g|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--glob|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--iglob|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-M|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--max-columns|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-m|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--max-count|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--max-depth|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--max-filesize|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--path-separator|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--regex-size-limit|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-e|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--regexp|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-r|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--replace|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--sort|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--sortr|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-j|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--threads|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-t|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--type|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||-T|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--type-not|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--type-add|required|gnu-only (rg not installed; built from the GNU man text) seed
rg||--type-clear|required|gnu-only (rg not installed; built from the GNU man text) seed
sed||-n|none|gnu+bsd seed
sed||-E|none|gnu+bsd seed
sed||-r|none|gnu+bsd seed
sed||-u|none|gnu+bsd seed
sed||-e|required|gnu+bsd seed
awk||-F|required|gnu+bsd seed
awk||-v|required|gnu+bsd seed
find||-empty|none|gnu+bsd seed
find||-d|none|gnu+bsd seed
find||-prune|none|gnu+bsd seed
find||-print|none|gnu+bsd seed
find||-print0|none|gnu+bsd seed
find||-ls|none|gnu+bsd seed
find||-quit|none|gnu+bsd seed
find||-true|none|gnu+bsd seed
find||-false|none|gnu+bsd seed
find||-nouser|none|gnu+bsd seed
find||-nogroup|none|gnu+bsd seed
find||-xdev|none|gnu+bsd seed
find||-mount|none|gnu+bsd seed
find||-follow|none|gnu+bsd seed
find||-ignore_readdir_race|none|gnu+bsd seed
find||-noignore_readdir_race|none|gnu+bsd seed
find||-noleaf|none|gnu+bsd seed
find||-H|none|gnu+bsd seed
find||-L|none|gnu+bsd seed
find||-P|none|gnu+bsd seed
find||-not|none|gnu+bsd seed
find||-o|none|gnu+bsd seed
find||-a|none|gnu+bsd seed
find||-and|none|gnu+bsd seed
find||-or|none|gnu+bsd seed
find||-name|required|gnu+bsd seed
find||-iname|required|gnu+bsd seed
find||-path|required|gnu+bsd seed
find||-ipath|required|gnu+bsd seed
find||-wholename|required|gnu+bsd seed
find||-iwholename|required|gnu+bsd seed
find||-regex|required|gnu+bsd seed
find||-iregex|required|gnu+bsd seed
find||-lname|required|gnu+bsd seed
find||-ilname|required|gnu+bsd seed
find||-type|required|gnu+bsd seed
find||-maxdepth|required|gnu+bsd seed
find||-mindepth|required|gnu+bsd seed
find||-size|required|gnu+bsd seed
find||-mtime|required|gnu+bsd seed
find||-atime|required|gnu+bsd seed
find||-ctime|required|gnu+bsd seed
find||-mmin|required|gnu+bsd seed
find||-amin|required|gnu+bsd seed
find||-cmin|required|gnu+bsd seed
find||-newer|required|gnu+bsd seed
find||-anewer|required|gnu+bsd seed
find||-cnewer|required|gnu+bsd seed
find||-perm|required|gnu+bsd seed
find||-user|required|gnu+bsd seed
find||-group|required|gnu+bsd seed
find||-uid|required|gnu+bsd seed
find||-gid|required|gnu+bsd seed
find||-links|required|gnu+bsd seed
find||-inum|required|gnu+bsd seed
find||-samefile|required|gnu+bsd seed
find||-fstype|required|gnu+bsd seed
sort||-b|none|gnu+bsd seed
sort||--ignore-leading-blanks|none|gnu+bsd seed
sort||-d|none|gnu+bsd seed
sort||--dictionary-order|none|gnu+bsd seed
sort||-f|none|gnu+bsd seed
sort||--ignore-case|none|gnu+bsd seed
sort||-g|none|gnu+bsd seed
sort||--general-numeric-sort|none|gnu+bsd seed
sort||-i|none|gnu+bsd seed
sort||--ignore-nonprinting|none|gnu+bsd seed
sort||-M|none|gnu+bsd seed
sort||--month-sort|none|gnu+bsd seed
sort||-h|none|gnu+bsd seed
sort||--human-numeric-sort|none|gnu+bsd seed
sort||-n|none|gnu+bsd seed
sort||--numeric-sort|none|gnu+bsd seed
sort||-r|none|gnu+bsd seed
sort||--reverse|none|gnu+bsd seed
sort||-V|none|gnu+bsd seed
sort||--version-sort|none|gnu+bsd seed
sort||-c|none|gnu+bsd seed
sort||-C|none|gnu+bsd seed
sort||-m|none|gnu+bsd seed
sort||--merge|none|gnu+bsd seed
sort||-s|none|gnu+bsd seed
sort||-u|none|gnu+bsd seed
sort||--unique|none|gnu+bsd seed
sort||-z|none|gnu+bsd seed
sort||--zero-terminated|none|gnu+bsd seed
sort||--help|none|gnu+bsd seed
sort||--version|none|gnu+bsd seed
sort||--sort|required|gnu+bsd seed
sort||-k|required|gnu+bsd seed
sort||--key|required|gnu+bsd seed
sort||-S|required|gnu+bsd seed
sort||--buffer-size|required|gnu+bsd seed
sort||-t|required|gnu+bsd seed
sort||--field-separator|required|gnu+bsd seed
sort||--batch-size|required|gnu+bsd seed
sort||--check|optional|gnu+bsd seed
uniq||-c|none|gnu+bsd seed
uniq||--count|none|gnu+bsd seed
uniq||-d|none|gnu+bsd seed
uniq||--repeated|none|gnu+bsd seed
uniq||-i|none|gnu+bsd seed
uniq||--ignore-case|none|gnu+bsd seed
uniq||-u|none|gnu+bsd seed
uniq||--unique|none|gnu+bsd seed
uniq||-f|required|gnu+bsd seed
uniq||--skip-fields|required|gnu+bsd seed
uniq||-s|required|gnu+bsd seed
uniq||--skip-chars|required|gnu+bsd seed
cut||-n|none|gnu+bsd seed
cut||-s|none|gnu+bsd seed
cut||-b|required|gnu+bsd seed
cut||-c|required|gnu+bsd seed
cut||-d|required|gnu+bsd seed
cut||-f|required|gnu+bsd seed
head||-c|required|gnu+bsd seed
head||--bytes|required|gnu+bsd seed
head||-n|required|gnu+bsd seed
head||--lines|required|gnu+bsd seed
head||-NUM|num|measured: BSD head and GNU ghead both run -<n> on this machine; neither man page documents it
tail||-q|none|gnu+bsd seed
tail||--quiet|none|gnu+bsd seed
tail||--silent|none|gnu+bsd seed
tail||-v|none|gnu+bsd seed
tail||--verbose|none|gnu+bsd seed
tail||-c|required|gnu+bsd seed
tail||--bytes|required|gnu+bsd seed
tail||-n|required|gnu+bsd seed
tail||--lines|required|gnu+bsd seed
tail||-NUM|num|BSD page: historic -<n> syntax supported; GNU gtail runs -<n> on this machine (measured)
nl||-p|none|gnu+bsd seed
nl||-b|required|gnu+bsd seed
nl||-d|required|gnu+bsd seed
nl||-f|required|gnu+bsd seed
nl||-h|required|gnu+bsd seed
nl||-i|required|gnu+bsd seed
nl||-l|required|gnu+bsd seed
nl||-n|required|gnu+bsd seed
nl||-s|required|gnu+bsd seed
nl||-v|required|gnu+bsd seed
nl||-w|required|gnu+bsd seed
wc||-c|none|gnu+bsd seed
wc||-l|none|gnu+bsd seed
wc||-L|none|gnu+bsd seed
wc||-m|none|gnu+bsd seed
wc||-w|none|gnu+bsd seed
comm||-1|none|gnu+bsd seed
comm||-2|none|gnu+bsd seed
comm||-3|none|gnu+bsd seed
cat||-b|none|gnu+bsd seed
cat||-e|none|gnu+bsd seed
cat||-n|none|gnu+bsd seed
cat||-s|none|gnu+bsd seed
cat||-t|none|gnu+bsd seed
cat||-u|none|gnu+bsd seed
cat||-v|none|gnu+bsd seed
ls||-1|none|gnu+bsd seed
ls||-a|none|gnu+bsd seed
ls||-A|none|gnu+bsd seed
ls||-b|none|gnu+bsd seed
ls||-C|none|gnu+bsd seed
ls||-c|none|gnu+bsd seed
ls||-d|none|gnu+bsd seed
ls||-f|none|gnu+bsd seed
ls||-F|none|gnu+bsd seed
ls||-h|none|gnu+bsd seed
ls||-H|none|gnu+bsd seed
ls||-i|none|gnu+bsd seed
ls||-k|none|gnu+bsd seed
ls||-l|none|gnu+bsd seed
ls||-L|none|gnu+bsd seed
ls||-m|none|gnu+bsd seed
ls||-n|none|gnu+bsd seed
ls||-o|none|gnu+bsd seed
ls||-p|none|gnu+bsd seed
ls||-q|none|gnu+bsd seed
ls||-r|none|gnu+bsd seed
ls||-R|none|gnu+bsd seed
ls||-s|none|gnu+bsd seed
ls||-S|none|gnu+bsd seed
ls||-t|none|gnu+bsd seed
ls||-u|none|gnu+bsd seed
ls||-x|none|gnu+bsd seed
ls||--color|optional|gnu+bsd seed
diff||--normal|none|gnu+bsd seed
diff||-q|none|gnu+bsd seed
diff||--brief|none|gnu+bsd seed
diff||-s|none|gnu+bsd seed
diff||--report-identical-files|none|gnu+bsd seed
diff||-c|none|gnu+bsd seed
diff||-u|none|gnu+bsd seed
diff||-e|none|gnu+bsd seed
diff||--ed|none|gnu+bsd seed
diff||-n|none|gnu+bsd seed
diff||--rcs|none|gnu+bsd seed
diff||-y|none|gnu+bsd seed
diff||--side-by-side|none|gnu+bsd seed
diff||--suppress-common-lines|none|gnu+bsd seed
diff||-p|none|gnu+bsd seed
diff||--show-c-function|none|gnu+bsd seed
diff||-t|none|gnu+bsd seed
diff||--expand-tabs|none|gnu+bsd seed
diff||-T|none|gnu+bsd seed
diff||--initial-tab|none|gnu+bsd seed
diff||-r|none|gnu+bsd seed
diff||--recursive|none|gnu+bsd seed
diff||--no-dereference|none|gnu+bsd seed
diff||-N|none|gnu+bsd seed
diff||--new-file|none|gnu+bsd seed
diff||--unidirectional-new-file|none|gnu+bsd seed
diff||--ignore-file-name-case|none|gnu+bsd seed
diff||--no-ignore-file-name-case|none|gnu+bsd seed
diff||-i|none|gnu+bsd seed
diff||--ignore-case|none|gnu+bsd seed
diff||-b|none|gnu+bsd seed
diff||--ignore-space-change|none|gnu+bsd seed
diff||-w|none|gnu+bsd seed
diff||--ignore-all-space|none|gnu+bsd seed
diff||-B|none|gnu+bsd seed
diff||--ignore-blank-lines|none|gnu+bsd seed
diff||-a|none|gnu+bsd seed
diff||--text|none|gnu+bsd seed
diff||--strip-trailing-cr|none|gnu+bsd seed
diff||-d|none|gnu+bsd seed
diff||--minimal|none|gnu+bsd seed
diff||--speed-large-files|none|gnu+bsd seed
diff||--help|none|gnu+bsd seed
diff||--version|none|gnu+bsd seed
diff||-C|required|gnu+bsd seed
diff||-U|required|gnu+bsd seed
diff||-W|required|gnu+bsd seed
diff||--width|required|gnu+bsd seed
diff||-F|required|gnu+bsd seed
diff||--show-function-line|required|gnu+bsd seed
diff||--label|required|gnu+bsd seed
diff||--tabsize|required|gnu+bsd seed
diff||-x|required|gnu+bsd seed
diff||--exclude|required|gnu+bsd seed
diff||-S|required|gnu+bsd seed
diff||--starting-file|required|gnu+bsd seed
diff||-I|required|gnu+bsd seed
diff||--ignore-matching-lines|required|gnu+bsd seed
diff||-D|required|gnu+bsd seed
diff||--ifdef|required|gnu+bsd seed
diff||--color|optional|gnu+bsd seed
shasum||-b|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--binary|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||-t|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--text|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||-c|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--check|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--tag|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--ignore-missing|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--quiet|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--status|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--strict|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||-w|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--warn|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--help|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||--version|none|gnu+bsd (shasum page; the GNU sha256sum page agrees) seed
shasum||-a|required|shasum page (-a, --algorithm 1, 224, 256 ...); reference consumer _bmad-output/gate-adjudication/s303/story6-authoring.repair.md:86, 192 uses
sha256sum||-b|none|gnu+bsd seed
sha256sum||--binary|none|gnu+bsd seed
sha256sum||-t|none|gnu+bsd seed
sha256sum||--text|none|gnu+bsd seed
sha256sum||-c|none|gnu+bsd seed
sha256sum||--check|none|gnu+bsd seed
sha256sum||--tag|none|gnu+bsd seed
sha256sum||--ignore-missing|none|gnu+bsd seed
sha256sum||--quiet|none|gnu+bsd seed
sha256sum||--status|none|gnu+bsd seed
sha256sum||--strict|none|gnu+bsd seed
sha256sum||-w|none|gnu+bsd seed
sha256sum||--warn|none|gnu+bsd seed
sha256sum||--help|none|gnu+bsd seed
sha256sum||--version|none|gnu+bsd seed
basename||-a|none|gnu+bsd seed
basename||-s|required|gnu+bsd seed
echo||-n|none|gnu+bsd (-e and -E are GNU only, so off) seed
test||-f|none|test primary, gnu+bsd seed
test||-d|none|test primary, gnu+bsd seed
test||-e|none|test primary, gnu+bsd seed
test||-s|none|test primary, gnu+bsd seed
test||-z|none|test primary, gnu+bsd seed
test||-n|none|test primary, gnu+bsd seed
test||-eq|none|test primary, gnu+bsd seed
test||-ne|none|test primary, gnu+bsd seed
test||-lt|none|test primary, gnu+bsd seed
test||-le|none|test primary, gnu+bsd seed
test||-gt|none|test primary, gnu+bsd seed
test||-ge|none|test primary, gnu+bsd seed
test||-r|none|test primary, gnu+bsd seed
test||-x|none|test primary, gnu+bsd seed
test||-L|none|test primary, gnu+bsd seed
git|log|-p|none|git man seed
git|log|-u|none|git man seed
git|log|--patch|none|git man seed
git|log|-s|none|git man seed
git|log|--no-patch|none|git man seed
git|log|--raw|none|git man seed
git|log|--patch-with-raw|none|git man seed
git|log|--patch-with-stat|none|git man seed
git|log|--compact-summary|none|git man seed
git|log|--numstat|none|git man seed
git|log|--shortstat|none|git man seed
git|log|--cumulative|none|git man seed
git|log|--summary|none|git man seed
git|log|-z|none|git man seed
git|log|--name-only|none|git man seed
git|log|--name-status|none|git man seed
git|log|--no-color|none|git man seed
git|log|--no-renames|none|git man seed
git|log|--rename-empty|none|git man seed
git|log|--no-rename-empty|none|git man seed
git|log|--check|none|git man seed
git|log|--full-index|none|git man seed
git|log|--binary|none|git man seed
git|log|-D|none|git man seed
git|log|--irreversible-delete|none|git man seed
git|log|--pickaxe-all|none|git man seed
git|log|--pickaxe-regex|none|git man seed
git|log|-R|none|git man seed
git|log|--no-relative|none|git man seed
git|log|-a|none|git man seed
git|log|--text|none|git man seed
git|log|--ignore-cr-at-eol|none|git man seed
git|log|--ignore-space-at-eol|none|git man seed
git|log|-b|none|git man seed
git|log|--ignore-space-change|none|git man seed
git|log|-w|none|git man seed
git|log|--ignore-all-space|none|git man seed
git|log|--ignore-blank-lines|none|git man seed
git|log|-W|none|git man seed
git|log|--function-context|none|git man seed
git|log|--no-ext-diff|none|git man seed
git|log|--no-textconv|none|git man seed
git|log|--minimal|none|git man seed
git|log|--patience|none|git man seed
git|log|--histogram|none|git man seed
git|log|--indent-heuristic|none|git man seed
git|log|--no-indent-heuristic|none|git man seed
git|log|--no-prefix|none|git man seed
git|log|--default-prefix|none|git man seed
git|log|--find-copies-harder|none|git man seed
git|log|--ws-error-highlight|required|git man; measured consuming a separate value on this git seed
git|log|-l|required|git man; measured consuming a separate value on this git seed
git|log|--diff-filter|required|git man; measured consuming a separate value on this git seed
git|log|-S|required|git man; measured consuming a separate value on this git seed
git|log|-G|required|git man; measured consuming a separate value on this git seed
git|log|--find-object|required|git man; measured consuming a separate value on this git seed
git|log|-I|required|git man; measured consuming a separate value on this git seed
git|log|--ignore-matching-lines|required|git man; measured consuming a separate value on this git seed
git|log|--inter-hunk-context|required|git man; measured consuming a separate value on this git seed
git|log|--diff-algorithm|required|git man; measured consuming a separate value on this git seed
git|log|--src-prefix|required|git man; measured consuming a separate value on this git seed
git|log|--dst-prefix|required|git man; measured consuming a separate value on this git seed
git|log|--line-prefix|required|git man; measured consuming a separate value on this git seed
git|log|--max-depth|required|git man; measured consuming a separate value on this git seed
git|log|-U|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--unified|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--stat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|-X|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--dirstat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--dirstat-by-file|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--submodule|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--color|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--word-diff|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--color-words|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--abbrev|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|-B|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--break-rewrites|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|-M|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--find-renames|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|-C|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--find-copies|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--relative|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--ignore-submodules|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|-p|none|git man seed
git|show|-u|none|git man seed
git|show|--patch|none|git man seed
git|show|-s|none|git man seed
git|show|--no-patch|none|git man seed
git|show|--raw|none|git man seed
git|show|--patch-with-raw|none|git man seed
git|show|--patch-with-stat|none|git man seed
git|show|--compact-summary|none|git man seed
git|show|--numstat|none|git man seed
git|show|--shortstat|none|git man seed
git|show|--cumulative|none|git man seed
git|show|--summary|none|git man seed
git|show|-z|none|git man seed
git|show|--name-only|none|git man seed
git|show|--name-status|none|git man seed
git|show|--no-color|none|git man seed
git|show|--no-renames|none|git man seed
git|show|--rename-empty|none|git man seed
git|show|--no-rename-empty|none|git man seed
git|show|--check|none|git man seed
git|show|--full-index|none|git man seed
git|show|--binary|none|git man seed
git|show|-D|none|git man seed
git|show|--irreversible-delete|none|git man seed
git|show|--pickaxe-all|none|git man seed
git|show|--pickaxe-regex|none|git man seed
git|show|-R|none|git man seed
git|show|--no-relative|none|git man seed
git|show|-a|none|git man seed
git|show|--text|none|git man seed
git|show|--ignore-cr-at-eol|none|git man seed
git|show|--ignore-space-at-eol|none|git man seed
git|show|-b|none|git man seed
git|show|--ignore-space-change|none|git man seed
git|show|-w|none|git man seed
git|show|--ignore-all-space|none|git man seed
git|show|--ignore-blank-lines|none|git man seed
git|show|-W|none|git man seed
git|show|--function-context|none|git man seed
git|show|--no-ext-diff|none|git man seed
git|show|--no-textconv|none|git man seed
git|show|--minimal|none|git man seed
git|show|--patience|none|git man seed
git|show|--histogram|none|git man seed
git|show|--indent-heuristic|none|git man seed
git|show|--no-indent-heuristic|none|git man seed
git|show|--no-prefix|none|git man seed
git|show|--default-prefix|none|git man seed
git|show|--find-copies-harder|none|git man seed
git|show|--ws-error-highlight|required|git man; measured consuming a separate value on this git seed
git|show|-l|required|git man; measured consuming a separate value on this git seed
git|show|--diff-filter|required|git man; measured consuming a separate value on this git seed
git|show|-S|required|git man; measured consuming a separate value on this git seed
git|show|-G|required|git man; measured consuming a separate value on this git seed
git|show|--find-object|required|git man; measured consuming a separate value on this git seed
git|show|-I|required|git man; measured consuming a separate value on this git seed
git|show|--ignore-matching-lines|required|git man; measured consuming a separate value on this git seed
git|show|--inter-hunk-context|required|git man; measured consuming a separate value on this git seed
git|show|--diff-algorithm|required|git man; measured consuming a separate value on this git seed
git|show|--src-prefix|required|git man; measured consuming a separate value on this git seed
git|show|--dst-prefix|required|git man; measured consuming a separate value on this git seed
git|show|--line-prefix|required|git man; measured consuming a separate value on this git seed
git|show|--max-depth|required|git man; measured consuming a separate value on this git seed
git|show|-U|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--unified|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--stat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|-X|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--dirstat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--dirstat-by-file|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--submodule|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--color|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--word-diff|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--color-words|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--abbrev|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|-B|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--break-rewrites|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|-M|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--find-renames|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|-C|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--find-copies|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--relative|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--ignore-submodules|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|-p|none|git man seed
git|diff|-u|none|git man seed
git|diff|--patch|none|git man seed
git|diff|-s|none|git man seed
git|diff|--no-patch|none|git man seed
git|diff|--raw|none|git man seed
git|diff|--patch-with-raw|none|git man seed
git|diff|--patch-with-stat|none|git man seed
git|diff|--compact-summary|none|git man seed
git|diff|--numstat|none|git man seed
git|diff|--shortstat|none|git man seed
git|diff|--cumulative|none|git man seed
git|diff|--summary|none|git man seed
git|diff|-z|none|git man seed
git|diff|--name-only|none|git man seed
git|diff|--name-status|none|git man seed
git|diff|--no-color|none|git man seed
git|diff|--no-renames|none|git man seed
git|diff|--rename-empty|none|git man seed
git|diff|--no-rename-empty|none|git man seed
git|diff|--check|none|git man seed
git|diff|--full-index|none|git man seed
git|diff|--binary|none|git man seed
git|diff|-D|none|git man seed
git|diff|--irreversible-delete|none|git man seed
git|diff|--pickaxe-all|none|git man seed
git|diff|--pickaxe-regex|none|git man seed
git|diff|-R|none|git man seed
git|diff|--no-relative|none|git man seed
git|diff|-a|none|git man seed
git|diff|--text|none|git man seed
git|diff|--ignore-cr-at-eol|none|git man seed
git|diff|--ignore-space-at-eol|none|git man seed
git|diff|-b|none|git man seed
git|diff|--ignore-space-change|none|git man seed
git|diff|-w|none|git man seed
git|diff|--ignore-all-space|none|git man seed
git|diff|--ignore-blank-lines|none|git man seed
git|diff|-W|none|git man seed
git|diff|--function-context|none|git man seed
git|diff|--no-ext-diff|none|git man seed
git|diff|--no-textconv|none|git man seed
git|diff|--minimal|none|git man seed
git|diff|--patience|none|git man seed
git|diff|--histogram|none|git man seed
git|diff|--indent-heuristic|none|git man seed
git|diff|--no-indent-heuristic|none|git man seed
git|diff|--no-prefix|none|git man seed
git|diff|--default-prefix|none|git man seed
git|diff|--find-copies-harder|none|git man seed
git|diff|--ws-error-highlight|required|git man; measured consuming a separate value on this git seed
git|diff|-l|required|git man; measured consuming a separate value on this git seed
git|diff|--diff-filter|required|git man; measured consuming a separate value on this git seed
git|diff|-S|required|git man; measured consuming a separate value on this git seed
git|diff|-G|required|git man; measured consuming a separate value on this git seed
git|diff|--find-object|required|git man; measured consuming a separate value on this git seed
git|diff|-I|required|git man; measured consuming a separate value on this git seed
git|diff|--ignore-matching-lines|required|git man; measured consuming a separate value on this git seed
git|diff|--inter-hunk-context|required|git man; measured consuming a separate value on this git seed
git|diff|--diff-algorithm|required|git man; measured consuming a separate value on this git seed
git|diff|--src-prefix|required|git man; measured consuming a separate value on this git seed
git|diff|--dst-prefix|required|git man; measured consuming a separate value on this git seed
git|diff|--line-prefix|required|git man; measured consuming a separate value on this git seed
git|diff|--max-depth|required|git man; measured consuming a separate value on this git seed
git|diff|-U|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--unified|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--stat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|-X|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--dirstat|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--dirstat-by-file|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--submodule|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--color|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--word-diff|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--color-words|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--abbrev|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|-B|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--break-rewrites|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|-M|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--find-renames|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|-C|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--find-copies|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--relative|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--ignore-submodules|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|diff|--cached|none|git man seed
git|diff|--staged|none|git man seed
git|diff|--merge-base|none|git man seed
git|diff|--exit-code|none|git man seed
git|diff|--quiet|none|git man seed
git|diff|--ita-invisible-in-index|none|git man seed
git|log|--abbrev-commit|none|git man seed
git|log|--no-abbrev-commit|none|git man seed
git|log|--oneline|none|git man seed
git|log|--no-expand-tabs|none|git man seed
git|log|--no-notes|none|git man seed
git|log|-m|none|git man seed
git|log|-c|none|git man seed
git|log|--cc|none|git man seed
git|log|--dd|none|git man seed
git|log|--no-diff-merges|none|git man seed
git|log|-t|none|git man seed
git|log|--encoding|required|git man; measured consuming a separate value on this git seed
git|log|--diff-merges|required|git man; measured consuming a separate value on this git seed
git|log|--pretty|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--format|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--expand-tabs|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--notes|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--abbrev-commit|none|git man seed
git|show|--no-abbrev-commit|none|git man seed
git|show|--oneline|none|git man seed
git|show|--no-expand-tabs|none|git man seed
git|show|--no-notes|none|git man seed
git|show|-m|none|git man seed
git|show|-c|none|git man seed
git|show|--cc|none|git man seed
git|show|--dd|none|git man seed
git|show|--no-diff-merges|none|git man seed
git|show|-t|none|git man seed
git|show|--encoding|required|git man; measured consuming a separate value on this git seed
git|show|--diff-merges|required|git man; measured consuming a separate value on this git seed
git|show|--pretty|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--format|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--expand-tabs|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|show|--notes|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--all-match|none|git man seed
git|log|--invert-grep|none|git man seed
git|log|-i|none|git man seed
git|log|--regexp-ignore-case|none|git man seed
git|log|--basic-regexp|none|git man seed
git|log|-E|none|git man seed
git|log|--extended-regexp|none|git man seed
git|log|-F|none|git man seed
git|log|--fixed-strings|none|git man seed
git|log|-P|none|git man seed
git|log|--perl-regexp|none|git man seed
git|log|--merges|none|git man seed
git|log|--no-merges|none|git man seed
git|log|--no-min-parents|none|git man seed
git|log|--no-max-parents|none|git man seed
git|log|--first-parent|none|git man seed
git|log|--exclude-first-parent-only|none|git man seed
git|log|--remove-empty|none|git man seed
git|log|--not|none|git man seed
git|log|--all|none|git man seed
git|log|--ignore-missing|none|git man seed
git|log|--single-worktree|none|git man seed
git|log|--cherry|none|git man seed
git|log|--cherry-pick|none|git man seed
git|log|--cherry-mark|none|git man seed
git|log|--left-only|none|git man seed
git|log|--right-only|none|git man seed
git|log|--left-right|none|git man seed
git|log|--boundary|none|git man seed
git|log|--follow|none|git man seed
git|log|--simplify-by-decoration|none|git man seed
git|log|--show-pulls|none|git man seed
git|log|--full-history|none|git man seed
git|log|--dense|none|git man seed
git|log|--sparse|none|git man seed
git|log|--simplify-merges|none|git man seed
git|log|--date-order|none|git man seed
git|log|--author-date-order|none|git man seed
git|log|--topo-order|none|git man seed
git|log|--reverse|none|git man seed
git|log|--do-walk|none|git man seed
git|log|--relative-date|none|git man seed
git|log|--parents|none|git man seed
git|log|--children|none|git man seed
git|log|--graph|none|git man seed
git|log|--no-decorate|none|git man seed
git|log|--clear-decorations|none|git man seed
git|log|--source|none|git man seed
git|log|--mailmap|none|git man seed
git|log|--no-mailmap|none|git man seed
git|log|--use-mailmap|none|git man seed
git|log|--no-use-mailmap|none|git man seed
git|log|--full-diff|none|git man seed
git|log|--log-size|none|git man seed
git|log|-g|none|git man seed
git|log|--walk-reflogs|none|git man seed
git|log|--reflog|none|git man seed
git|log|--no-abbrev|none|git man seed
git|log|-n|required|git man; measured consuming a separate value on this git seed
git|log|--max-count|required|git man; measured consuming a separate value on this git seed
git|log|--skip|required|git man; measured consuming a separate value on this git seed
git|log|--since|required|git man; measured consuming a separate value on this git seed
git|log|--after|required|git man; measured consuming a separate value on this git seed
git|log|--since-as-filter|required|git man; measured consuming a separate value on this git seed
git|log|--until|required|git man; measured consuming a separate value on this git seed
git|log|--before|required|git man; measured consuming a separate value on this git seed
git|log|--author|required|git man; measured consuming a separate value on this git seed
git|log|--committer|required|git man; measured consuming a separate value on this git seed
git|log|--grep|required|git man; measured consuming a separate value on this git seed
git|log|--grep-reflog|required|git man; measured consuming a separate value on this git seed
git|log|--glob|required|git man; measured consuming a separate value on this git seed
git|log|--exclude|required|git man; measured consuming a separate value on this git seed
git|log|--date|required|git man; measured consuming a separate value on this git seed
git|log|--decorate-refs|required|git man; measured consuming a separate value on this git seed
git|log|--decorate-refs-exclude|required|git man; measured consuming a separate value on this git seed
git|log|-L|required|git man; measured consuming a separate value on this git seed
git|log|--min-parents|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--max-parents|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--branches|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--tags|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--remotes|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--ancestry-path|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--no-walk|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--show-linear-break|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|--decorate|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|log|-NUM|num|git man: -<number> limits the commits shown seed
git|grep|-a|none|git man seed
git|grep|--text|none|git man seed
git|grep|-I|none|git man seed
git|grep|--no-textconv|none|git man seed
git|grep|-i|none|git man seed
git|grep|--ignore-case|none|git man seed
git|grep|-w|none|git man seed
git|grep|--word-regexp|none|git man seed
git|grep|-v|none|git man seed
git|grep|--invert-match|none|git man seed
git|grep|-h|none|git man seed
git|grep|-H|none|git man seed
git|grep|--full-name|none|git man seed
git|grep|-E|none|git man seed
git|grep|--extended-regexp|none|git man seed
git|grep|-G|none|git man seed
git|grep|--basic-regexp|none|git man seed
git|grep|-P|none|git man seed
git|grep|--perl-regexp|none|git man seed
git|grep|-F|none|git man seed
git|grep|--fixed-strings|none|git man seed
git|grep|-n|none|git man seed
git|grep|--line-number|none|git man seed
git|grep|--column|none|git man seed
git|grep|-l|none|git man seed
git|grep|--files-with-matches|none|git man seed
git|grep|--name-only|none|git man seed
git|grep|-L|none|git man seed
git|grep|--files-without-match|none|git man seed
git|grep|-z|none|git man seed
git|grep|--null|none|git man seed
git|grep|-o|none|git man seed
git|grep|--only-matching|none|git man seed
git|grep|-c|none|git man seed
git|grep|--count|none|git man seed
git|grep|-q|none|git man seed
git|grep|--quiet|none|git man seed
git|grep|--all-match|none|git man seed
git|grep|--and|none|git man seed
git|grep|--or|none|git man seed
git|grep|--not|none|git man seed
git|grep|-r|none|git man seed
git|grep|--recursive|none|git man seed
git|grep|--no-recursive|none|git man seed
git|grep|--no-color|none|git man seed
git|grep|--break|none|git man seed
git|grep|--heading|none|git man seed
git|grep|-p|none|git man seed
git|grep|--show-function|none|git man seed
git|grep|-W|none|git man seed
git|grep|--function-context|none|git man seed
git|grep|--cached|none|git man seed
git|grep|--untracked|none|git man seed
git|grep|--exclude-standard|none|git man seed
git|grep|--no-exclude-standard|none|git man seed
git|grep|--recurse-submodules|none|git man seed
git|grep|--max-depth|required|git man; measured consuming a separate value on this git seed
git|grep|-A|required|git man; measured consuming a separate value on this git seed
git|grep|--after-context|required|git man; measured consuming a separate value on this git seed
git|grep|-B|required|git man; measured consuming a separate value on this git seed
git|grep|--before-context|required|git man; measured consuming a separate value on this git seed
git|grep|-C|required|git man; measured consuming a separate value on this git seed
git|grep|--context|required|git man; measured consuming a separate value on this git seed
git|grep|-m|required|git man; measured consuming a separate value on this git seed
git|grep|--max-count|required|git man; measured consuming a separate value on this git seed
git|grep|--threads|required|git man; measured consuming a separate value on this git seed
git|grep|-e|required|git man; measured consuming a separate value on this git seed
git|grep|--color|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|ls-files|-c|none|git man seed
git|ls-files|--cached|none|git man seed
git|ls-files|-d|none|git man seed
git|ls-files|--deleted|none|git man seed
git|ls-files|-m|none|git man seed
git|ls-files|--modified|none|git man seed
git|ls-files|-o|none|git man seed
git|ls-files|--others|none|git man seed
git|ls-files|-i|none|git man seed
git|ls-files|--ignored|none|git man seed
git|ls-files|-s|none|git man seed
git|ls-files|--stage|none|git man seed
git|ls-files|-u|none|git man seed
git|ls-files|--unmerged|none|git man seed
git|ls-files|-k|none|git man seed
git|ls-files|--killed|none|git man seed
git|ls-files|--resolve-undo|none|git man seed
git|ls-files|-z|none|git man seed
git|ls-files|-t|none|git man seed
git|ls-files|-v|none|git man seed
git|ls-files|-f|none|git man seed
git|ls-files|--directory|none|git man seed
git|ls-files|--no-empty-directory|none|git man seed
git|ls-files|--eol|none|git man seed
git|ls-files|--deduplicate|none|git man seed
git|ls-files|--exclude-standard|none|git man seed
git|ls-files|--error-unmatch|none|git man seed
git|ls-files|--full-name|none|git man seed
git|ls-files|--recurse-submodules|none|git man seed
git|ls-files|--debug|none|git man seed
git|ls-files|--sparse|none|git man seed
git|ls-files|-x|required|git man; measured consuming a separate value on this git seed
git|ls-files|--exclude|required|git man; measured consuming a separate value on this git seed
git|ls-files|--with-tree|required|git man; measured consuming a separate value on this git seed
git|ls-files|--format|required|git man; measured consuming a separate value on this git seed
git|ls-files|--abbrev|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--verify|none|git man seed
git|rev-parse|-q|none|git man seed
git|rev-parse|--quiet|none|git man seed
git|rev-parse|--sq|none|git man seed
git|rev-parse|--not|none|git man seed
git|rev-parse|--symbolic|none|git man seed
git|rev-parse|--symbolic-full-name|none|git man seed
git|rev-parse|--all|none|git man seed
git|rev-parse|--git-dir|none|git man seed
git|rev-parse|--git-common-dir|none|git man seed
git|rev-parse|--absolute-git-dir|none|git man seed
git|rev-parse|--show-toplevel|none|git man seed
git|rev-parse|--show-superproject-working-tree|none|git man seed
git|rev-parse|--shared-index-path|none|git man seed
git|rev-parse|--is-inside-git-dir|none|git man seed
git|rev-parse|--is-inside-work-tree|none|git man seed
git|rev-parse|--is-bare-repository|none|git man seed
git|rev-parse|--is-shallow-repository|none|git man seed
git|rev-parse|--show-cdup|none|git man seed
git|rev-parse|--show-prefix|none|git man seed
git|rev-parse|--show-ref-format|none|git man seed
git|rev-parse|--local-env-vars|none|git man seed
git|rev-parse|--revs-only|none|git man seed
git|rev-parse|--no-revs|none|git man seed
git|rev-parse|--flags|none|git man seed
git|rev-parse|--no-flags|none|git man seed
git|rev-parse|--end-of-options|none|git man seed
git|rev-parse|--default|required|git man; measured consuming a separate value on this git seed
git|rev-parse|--prefix|required|git man; measured consuming a separate value on this git seed
git|rev-parse|--git-path|required|git man; measured consuming a separate value on this git seed
git|rev-parse|--resolve-git-dir|required|git man; measured consuming a separate value on this git seed
git|rev-parse|--short|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--abbrev-ref|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--branches|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--tags|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--remotes|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--show-object-format|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--output-object-format|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--glob|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--exclude|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--exclude-hidden|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--disambiguate|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--path-format|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--since|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--after|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--until|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|rev-parse|--before|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|cat-file|-t|none|git man seed
git|cat-file|-s|none|git man seed
git|cat-file|-e|none|git man seed
git|cat-file|-p|none|git man seed
git|cat-file|--mailmap|none|git man seed
git|cat-file|--no-mailmap|none|git man seed
git|cat-file|--use-mailmap|none|git man seed
git|cat-file|--no-use-mailmap|none|git man seed
git|cat-file|--batch-all-objects|none|git man seed
git|cat-file|--buffer|none|git man seed
git|cat-file|--unordered|none|git man seed
git|cat-file|--follow-symlinks|none|git man seed
git|cat-file|--no-filter|none|git man seed
git|cat-file|-Z|none|git man seed
git|cat-file|-z|none|git man seed
git|cat-file|--batch|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|cat-file|--batch-check|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|cat-file|--batch-command|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|cat-file|--filter|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|describe|--all|none|git man seed
git|describe|--tags|none|git man seed
git|describe|--contains|none|git man seed
git|describe|--exact-match|none|git man seed
git|describe|--long|none|git man seed
git|describe|--no-match|none|git man seed
git|describe|--no-exclude|none|git man seed
git|describe|--always|none|git man seed
git|describe|--first-parent|none|git man seed
git|describe|--debug|none|git man seed
git|describe|--match|required|git man; measured consuming a separate value on this git seed
git|describe|--exclude|required|git man; measured consuming a separate value on this git seed
git|describe|--dirty|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|describe|--broken|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|describe|--abbrev|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|describe|--candidates|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|-s|none|git man seed
git|status|--short|none|git man seed
git|status|-b|none|git man seed
git|status|--branch|none|git man seed
git|status|--show-stash|none|git man seed
git|status|--long|none|git man seed
git|status|-v|none|git man seed
git|status|--verbose|none|git man seed
git|status|-z|none|git man seed
git|status|--no-column|none|git man seed
git|status|--ahead-behind|none|git man seed
git|status|--no-ahead-behind|none|git man seed
git|status|--renames|none|git man seed
git|status|--no-renames|none|git man seed
git|status|--porcelain|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|-u|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|--untracked-files|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|--ignore-submodules|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|--ignored|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|--column|optional|git man; a separate value is NOT consumed on this git, so attached only seed
git|status|--find-renames|optional|git man; a separate value is NOT consumed on this git, so attached only seed
find||!|none|gnu+bsd seed
find||(|none|gnu+bsd seed
find||)|none|gnu+bsd seed
`
