$ ! D211L3.COM - Phase 211's DCL probe (README.md): CALL of a
$ ! subroutine that the procedure doesn't have.
$ SET NOON
$ WRITE SYS$OUTPUT "L3 before"
$ CALL NOSUCHLABEL
$ WRITE SYS$OUTPUT "L3 after ",$STATUS
$ EXIT
