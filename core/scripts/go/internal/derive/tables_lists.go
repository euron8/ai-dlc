package derive

// endoptsRows is the end-of-options list, cmd|sub|citation: after a standalone "--" every word is an operand
// for these commands, and a dash word there is refused for every other.
const endoptsRows = `
grep||man grep STANDARDS (POSIX.1-2008); getopt(3) line 38
sort||man sort STANDARDS (POSIX.1-2008); getopt(3) line 38
uniq||man uniq STANDARDS (POSIX.1-2001); getopt(3) line 38
cut||man cut STANDARDS (POSIX.2); getopt(3) line 38
wc||man wc STANDARDS (POSIX.1-2001); getopt(3) line 38
comm||man comm STANDARDS (POSIX.2); getopt(3) line 38
nl||man nl STANDARDS (POSIX.1-2001); getopt(3) line 38
cat||man cat STANDARDS (POSIX.2); getopt(3) line 38
diff||man diff STANDARDS (POSIX.1-2008); getopt(3) line 38
tail||man tail STANDARDS (POSIX.2 superset); getopt(3) line 38
ls||man ls STANDARDS (POSIX.1-2001, POSIX.1-2008); getopt(3) line 38
sed||man sed STANDARDS (POSIX.2 superset); getopt(3) line 38
basename||man basename STANDARDS (POSIX.2); getopt(3) line 38
dirname||man dirname STANDARDS (POSIX.2, the basename page); getopt(3) line 38
printf||man printf: "-- must be used before format" when the format begins with a dash
shasum||shasum parses with Perl Getopt::Long (/usr/bin/shasum line 23); man Getopt::Long: insert a double dash "--" to stop option processing
git|grep|git help grep: SYNOPSIS "[--] [<pathspec>...]"; OPTIONS "--  Signals the end of options; the rest of the parameters are <pathspec> limiters."
git|log|git help log: SYNOPSIS "git log [<options>] [<revision-range>] [[--] <path>...]"
git|diff|git help diff: SYNOPSIS "git diff [<options>] [<commit>] [--] [<path>...]"
git|ls-files|git help ls-files: SYNOPSIS "[--] [<file>...]"; OPTIONS "--  Do not interpret any more arguments as options."
git|status|git help status: SYNOPSIS "git status [<options>] [--] [<pathspec>...]"
`

// neverRows is the NEVER set, cmd|sub|token|why: options that write a file, run a program or never return.
// It grants nothing; a NEVER token that is also an option row stops every run.
const neverRows = `
find||-exec|runs a command
find||-execdir|runs a command
find||-ok|runs a command
find||-okdir|runs a command
find||-delete|deletes files
find||-fprint|writes a file
find||-fprint0|writes a file
find||-fprintf|writes a file
find||-fls|writes a file
sort||-o|writes a file
sort||--output|writes a file
sort||--compress-program|runs a program
sort||-T|writes temporary files to a named directory
sort||--temporary-directory|writes temporary files to a named directory
sed||-i|rewrites the input file
sed||-I|rewrites the input file
sed||--in-place|rewrites the input file
sed||-f|reads the script from a file this checker cannot see
sed||--file|reads the script from a file this checker cannot see
awk||-f|reads the program from a file this checker cannot see
awk||--file|reads the program from a file this checker cannot see
awk||-E|reads the program from a file this checker cannot see
awk||--exec|reads the program from a file this checker cannot see
awk||-i|loads a source file
awk||--include|loads a source file
awk||-l|loads a shared library
awk||--load|loads a shared library
rg||--pre|runs a program for every file searched
rg||--pre-glob|selects files for --pre
rg||-z|runs external decompression programs
rg||--search-zip|runs external decompression programs
diff||-l|pipes output through pr
diff||--paginate|pipes output through pr
tail||-f|never returns
tail||-F|never returns
tail||--follow|never returns
git|grep|-O|opens the matches in a pager program
git|grep|--open-files-in-pager|opens the matches in a pager program
git|grep|--textconv|runs a textconv filter program
git|diff|--ext-diff|runs an external diff program
git|diff|--textconv|runs a textconv filter program
git|diff|--output|writes a file
git|diff|--no-index|compares paths outside the repository
git|show|--ext-diff|runs an external diff program
git|show|--textconv|runs a textconv filter program
git|show|--output|writes a file
git|show|--show-signature|runs gpg
git|log|--ext-diff|runs an external diff program
git|log|--textconv|runs a textconv filter program
git|log|--output|writes a file
git|log|--show-signature|runs gpg
git|cat-file|--textconv|runs a textconv filter program
git|cat-file|--filters|runs external filter programs
`
