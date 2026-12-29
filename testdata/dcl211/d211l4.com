$ ! D211L4.COM - Phase 211's DCL probe (README.md): IF with THEN
$ ! and nothing after it, on one line.
$ SET NOON
$ SET VERIFY
$ IF 1 THEN
$ SHOW SYMBOL $STATUS
$ WRITE SYS$OUTPUT "L4 end"
$ SET NOVERIFY
$ EXIT
