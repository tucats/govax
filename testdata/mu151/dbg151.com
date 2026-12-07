$ ! DBG151.COM - Phase 151's probe: the debugger's commands from a
$ ! procedure's data lines (case D01). RUN CALLME starts the debugger
$ ! (CALLME is linked /DEBUG), which reads DBG$INPUT, SYS$INPUT by
$ ! default: here, the lines below. Does the output show each command
$ ! after DBG>? govax's doesn't (DEVIATIONS.md, Phase 149).
$ RUN CALLME
EXAMINE/DECIMAL R0
CALL TWELVE
GO
EXIT
$ WRITE SYS$OUTPUT F$FAO("STATUS %X!XL", $STATUS)
$ WRITE SYS$OUTPUT "END"+"MARK"
$ EXIT
