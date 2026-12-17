$ ! DEV192A.COM - dev192's alarm settings put back as they were
$ ! (README.md). VMS keeps SET AUDIT's settings across a boot, so the
$ ! probe changes only what it puts back. P1:
$ !
$ !   SAVE     SHOW AUDIT/ALARM's listing written to AUD192.LIS, beside
$ !            this procedure, unless it is there already (a run again
$ !            keeps the first run's)
$ !   ACLON    ACL alarms enabled, if the listing had them off
$ !   ACLOFF   ACL alarms disabled, if the listing had them off
$ !
$ ! The listing has ACL on a line of its own when ACL alarms are enabled.
$ SET NOON
$ F = F$PARSE("AUD192.LIS", F$ENVIRONMENT("PROCEDURE"),,, "SYNTAX_ONLY")
$ F = F - F$PARSE(F,,, "VERSION")
$ IF P1 .EQS. "SAVE"
$ THEN
$   IF F$SEARCH(F) .EQS. "" THEN SHOW AUDIT/ALARM/OUTPUT='F'
$   TYPE 'F'
$   EXIT
$ ENDIF
$ ON_ = 0
$ OPEN/READ/ERROR=NOFILE L 'F'
$READ:
$ READ/END_OF_FILE=DONE L LINE
$ IF F$EDIT(LINE, "TRIM,UPCASE") .EQS. "ACL" THEN ON_ = 1
$ GOTO READ
$DONE:
$ CLOSE L
$ IF ON_
$ THEN
$   WRITE SYS$OUTPUT "#ACL alarms were on: left as they are"
$   EXIT
$ ENDIF
$ IF P1 .EQS. "ACLON" THEN SET AUDIT/ALARM/ENABLE=ACL
$ IF P1 .EQS. "ACLOFF" THEN SET AUDIT/ALARM/DISABLE=ACL
$ WRITE SYS$OUTPUT "#ACL alarms were off: ", P1
$ EXIT
$NOFILE:
$ WRITE SYS$OUTPUT "#no ", F, ": run DEV192A SAVE first"
$ EXIT
