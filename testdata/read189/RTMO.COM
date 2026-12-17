$ ! RTMO.COM - testdata/read189's helper (README.md): one READ/TIME_OUT,
$ ! with how long it took (in hundredths of a second), its status, and
$ ! what it left in its symbol.
$ !   P1  the READ's /TIME_OUT value
$ !   P2  how the READ is made:
$ !       ""       of SYS$COMMAND alone: the procedure's ON action as it is
$ !       "ERR"    of SYS$COMMAND, with /ERROR=ERR
$ !       "EOF"    of SYS$COMMAND, with /END_OF_FILE=EOF
$ !       "AHEAD"  as ERR, after a 3-second WAIT for keys typed ahead
$ !       "DATA"   of SYS$INPUT, this procedure's data line after it
$ X = "OLD"
$ WRITE SYS$OUTPUT "START"
$ IF P2 .EQS. "AHEAD" THEN WAIT 00:00:03
$ T0 = F$TIME()
$ IF P2 .EQS. "ERR" .OR. P2 .EQS. "AHEAD" THEN GOTO WITH_ERROR
$ IF P2 .EQS. "EOF" THEN GOTO WITH_EOF
$ IF P2 .EQS. "DATA" THEN GOTO WITH_DATA
$ READ/TIME_OUT='P1'/PROMPT="T> " SYS$COMMAND X
$ S = $STATUS
$ R = "READ ENDED"
$ GOTO SHOW
$ WITH_ERROR:
$ READ/TIME_OUT='P1'/PROMPT="T> "/ERROR=ERR SYS$COMMAND X
$ S = $STATUS
$ R = "READ ENDED"
$ GOTO SHOW
$ WITH_EOF:
$ READ/TIME_OUT='P1'/PROMPT="T> "/END_OF_FILE=EOF SYS$COMMAND X
$ S = $STATUS
$ R = "READ ENDED"
$ GOTO SHOW
$ WITH_DATA:
$ READ/TIME_OUT='P1' SYS$INPUT X
DATA LINE
$ S = $STATUS
$ R = "READ ENDED"
$ GOTO SHOW
$ ERR:
$ S = $STATUS
$ R = "ERROR LABEL"
$ GOTO SHOW
$ EOF:
$ S = $STATUS
$ R = "EOF LABEL"
$ SHOW:
$ T1 = F$TIME()
$ H0 = ((F$INTEGER(F$CVTIME(T0,,"HOUR"))*60 + F$INTEGER(F$CVTIME(T0,,"MINUTE")))*60 + F$INTEGER(F$CVTIME(T0,,"SECOND")))*100 + F$INTEGER(F$CVTIME(T0,,"HUNDREDTH"))
$ H1 = ((F$INTEGER(F$CVTIME(T1,,"HOUR"))*60 + F$INTEGER(F$CVTIME(T1,,"MINUTE")))*60 + F$INTEGER(F$CVTIME(T1,,"SECOND")))*100 + F$INTEGER(F$CVTIME(T1,,"HUNDREDTH"))
$ WRITE SYS$OUTPUT R
$ WRITE SYS$OUTPUT "ELAPSED=", H1 - H0
$ WRITE SYS$OUTPUT "STATUS=%X", F$FAO("!XL", S)
$ WRITE SYS$OUTPUT "X=[", X, "] LENGTH=", F$LENGTH(X)
$ EXIT
