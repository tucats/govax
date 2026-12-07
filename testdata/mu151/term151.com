$ ! TERM151.COM - Phase 151's probe: what a subprocess spawned on the
$ ! terminal says its terminal and priorities are (case T09), and what a
$ ! procedure at the terminal sees (case T10).
$ WRITE SYS$OUTPUT "TERMINAL=<", F$GETJPI("","TERMINAL"), ">"
$ WRITE SYS$OUTPUT "PRIB=", F$GETJPI("","PRIB"), " PRI=", F$GETJPI("","PRI")
$ WRITE SYS$OUTPUT "MODE=", F$MODE(), " PID=", F$GETJPI("","PID"), -
	" OWNER=", F$GETJPI("","OWNER")
$ WRITE SYS$OUTPUT "END"+"MARK"
$ EXIT
