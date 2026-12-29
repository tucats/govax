$ ! D211P1.COM - Phase 211's DCL probe (README.md): data lines that
$ ! nothing reads, and a dollar sign that isn't the line's first
$ ! character.
$ SET NOON
$ WRITE SYS$OUTPUT "P1 start"
data line one
data line two
$ WRITE SYS$OUTPUT "P1 middle ",$STATUS
data line three
  $ WRITE SYS$OUTPUT "an indented dollar sign"
$ WRITE SYS$OUTPUT "P1 end ",$STATUS
$ EXIT
