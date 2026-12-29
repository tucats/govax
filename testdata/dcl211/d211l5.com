$ ! D211L5.COM - Phase 211's DCL probe (README.md): IF with
$ ! something other than THEN after its expression, on its line and on
$ ! the next.
$ SET NOON
$ SET VERIFY
$ IF 1 WRITE SYS$OUTPUT "no THEN"
$ SHOW SYMBOL $STATUS
$ IF 1
$ WRITE SYS$OUTPUT "the command after IF"
$ SHOW SYMBOL $STATUS
$ WRITE SYS$OUTPUT "L5 end"
$ SET NOVERIFY
$ EXIT
