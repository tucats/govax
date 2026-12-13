# testdata/scripts — terminal scripts as tests

Each `NAME.script` here is a regression test: multitest's
`TestScriptCorpus` (`internal/multitest/scriptcorpus_test.go`) runs it at
the console of a fresh govax and holds its capture to `NAME.capture`,
byte for byte (docs/planning/PHASE-176 - script language.md, Decision 14).
Adding a test is adding the two files; no Go changes.

The scripts run in shards of eight, each shard in a process of its own,
and each script in an empty directory of its own: the test console has
no default volume, so a file CREATE makes is a host file in the
directory govax runs in. A script's failures aren't the test's. A script
may fail on purpose, and its capture records the failure and the
`# script NAME ended, N failures` line.

## The scripts

| Script | What it covers |
| --- | --- |
| `basics.script` | TYPE, SYNC, WAIT, EXPECT (one failing on purpose), NOTE, SET FAILURE CONTINUE; a wait's note placed mid-line where its text ended |
| `procedures.script` | PROCEDURE and calls, a qualifier and its default, a `name...` parameter, a procedure calling a procedure, INCLUDE of `procs.inc`, which includes the built-in `dcl.inc` |
| `loops.script` | FOR, REPEAT, IF TARGET (GOVAX here) |
| `cases.script` | a top-level statement, SETUP, RECOVER, cases passed, failed and recovered, and run after a failure; the case counts |
| `flow.script` | WAIT MATCH … INTO and `<$name>`, `<$name.2>`; WAIT … ELSE; WAIT FIRST with a text arm and with WHEN TIMEOUT |
| `typefile.script` | TYPE FILE (`lines.txt`: an empty line and a `<`), and `dcl.inc`'s DCL and DCL_FILE |

## How the captures were checked

Each capture was written by hand before the script first ran. Its parts
come from termscript's rules: the capture's tags and notation (`doc.go`'s
"The capture"), the events' texts (`# 12 TYPE …`, `# FAILED at line …`,
`# not met at line …, so its ELSE runs`, `# 28 END CASE C02 recovered`,
the case counts), labels for procedures and TYPE FILE (`14.1.2`, `10.3`),
and a note's place: before the typing for TYPE, where a wait was met for
WAIT and SYNC, where its text ended for a text wait. DCL's side was
worked out from DCL's behaviour: the echo, the line WRITE writes, `6 * 7`
and `1 + 2 + 3`, INQUIRE adding `: ` to its prompt, CREATE's reverse-video
`Exit` on Ctrl/Z, and the console's first output (`%SYSTEM-S-INIT` and
the prompt). All six matched on their first run. A capture changed on
purpose (`BETA` made `GAMMA`) failed at the line changed. The corpus ran
ten times over, and twice under the race detector, with no difference.

To see a whole capture while checking a new one by hand, set
`GOVAX_SHOW_CAPTURE=1`; the test logs it. Never copy a capture from a run
unchecked.

## Writing a script for the corpus

A capture is compared byte for byte, so a script must make the same one
on every run:

- **Begin with a SYNC.** A statement that doesn't wait would be noted
  before the console's first output had arrived, on some runs and not
  on others.
- **Wait for text only where nothing else follows it before DCL reads,
  or put a SYNC straight after the wait.** A note written just after a
  text wait (a WHEN arm's, a NOTE's) would fall before or after the rest
  of the output, depending on when it arrived. An INQUIRE's prompt is
  such a text (`flow.script`).
- **Wait for text the output holds and the echo doesn't** (the lint's
  warning): DCL can make the text from pieces (`"SEC" + "OND"`, `6+1`).
- **Leave out what changes**: times, dates, process ids, the host's
  directories (SHOW DEFAULT at the test console names one).
- WATCH isn't here: whether a watched text is found after the statement
  that typed or in the wait after it depends on when the output comes, so
  its note's place does too. termscript's own tests cover it, on a fake
  terminal that answers at once.
