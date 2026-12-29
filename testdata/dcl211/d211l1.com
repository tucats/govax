$ ! D211L1.COM - Phase 211's DCL probe (README.md): GOTO to a label
$ ! that the procedure doesn't have.
$ SET NOON
$ WRITE SYS$OUTPUT "L1 before"
$ GOTO NOSUCHLABEL
$ WRITE SYS$OUTPUT "L1 after ",$STATUS
$ EXIT
