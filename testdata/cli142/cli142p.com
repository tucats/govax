$ ! CLI142P.COM - Phase 142's probe: the subprocess CLI142.COM spawns.
$ ! Written by testdata/cli142/gen.go. It has the parent's command table,
$ ! symbols, and logical names (SPAWN's defaults).
$ SET NOON
$ SET VERIFY
$ !
$ WRITE SYS$OUTPUT "######## SUBPROCESS"
$ WRITE SYS$OUTPUT "#### CASE C13A: a parent's verb in the subprocess"
$ CLIQ_ITEMS == "$VERB,FIRST"
$ CLIQ_LOCAL == ""
$ QA FROMCHILD
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE C13B: a system verb deleted here"
$ CLIQ_ITEMS == ""
$ CLIQ_LOCAL == ""
$ SET COMMAND/DELETE=TYPE
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ TYPE CLI142$DIR:CLI142N.CLD
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE C13C: a system verb replaced here"
$ CLIQ_ITEMS == "$VERB,FILE,$LINE"
$ CLIQ_LOCAL == ""
$ SET COMMAND CLI142$DIR:CLI142R
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ TYPE ABC
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE C13D: a verb added here"
$ CLIQ_ITEMS == "$VERB"
$ CLIQ_LOCAL == ""
$ SET COMMAND CLI142$DIR:CLI142N
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ QNO
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "CLI142P FINISHED"
$ LOGOUT
