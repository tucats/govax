$ ! F211T.COM - Phase 211's files probe (README.md): TYPE of the print
$ ! file, for a run with /OUTPUT. With a first parameter the procedure
$ ! shows its commands.
$ SET NOON
$ IF P1 .NES. "" THEN SET VERIFY
$ WRITE SYS$OUTPUT "before TYPE"
$ TYPE F211P.PRN
$ WRITE SYS$OUTPUT "after TYPE"
$ SET NOVERIFY
$ EXIT
