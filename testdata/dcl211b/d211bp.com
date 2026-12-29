$ ! D211BP.COM - Phase 211's DCL probe, round 2 (README.md): the
$ ! parameters that the procedure was given.
$ WRITE SYS$OUTPUT "P1=>",P1,"< P2=>",P2,"< P3=>",P3,"<"
$ EXIT
