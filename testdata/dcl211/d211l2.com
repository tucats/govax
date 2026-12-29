$ ! D211L2.COM - Phase 211's DCL probe (README.md): GOSUB to a label
$ ! that the procedure doesn't have.
$ SET NOON
$ WRITE SYS$OUTPUT "L2 before"
$ GOSUB NOSUCHLABEL
$ WRITE SYS$OUTPUT "L2 after ",$STATUS
$ EXIT
