$ ! DRV198B.COM - drv198's second job (README.md, case G03): another
$ ! job's DISMOUNT of the tape that the probe's own process mounted
$ ! foreign on MUA0:.
$ !
$ ! @DRV198B START, in the probe's process, starts a detached process
$ ! that runs this procedure through LOGINOUT, a job of its own that needs
$ ! no queue manager. It then waits up to 60 seconds for DRV198B.OUT and
$ ! types it. The probe's directory reaches the detached process through
$ ! the system logical name DRV198_HERE, since a detached process
$ ! inherits no process logical names.
$ !
$ ! Run with no P1, in the detached process: DISMOUNT/NOUNLOAD MUA0:, and
$ ! its status and the drive's state afterwards written to DRV198B.OUT,
$ ! made under another name and renamed once complete.
$ SET NOON
$ IF P1 .EQS. "START" THEN GOTO START
$ DISMOUNT/NOUNLOAD MUA0:
$ S = $STATUS
$ OPEN/WRITE OUT DRV198_HERE:DRV198B.TMP
$ WRITE OUT "DISMOUNT status ", F$FAO("%X!XL", S)
$ WRITE OUT F$MESSAGE(S)
$ WRITE OUT "MNT ", F$GETDVI("MUA0:", "MNT")
$ CLOSE OUT
$ RENAME DRV198_HERE:DRV198B.TMP DRV198_HERE:DRV198B.OUT
$ EXIT
$START:
$ HERE = F$ENVIRONMENT("DEFAULT")
$ DEFINE/SYSTEM DRV198_HERE 'HERE'
$ IF F$SEARCH("DRV198B.OUT") .NES. "" THEN DELETE DRV198B.OUT;*
$ RUN/DETACHED/AUTHORIZE/INPUT='HERE'DRV198B.COM/OUTPUT=NL:/PROCESS_NAME=DRV198B -
      SYS$SYSTEM:LOGINOUT
$ N = 0
$WAIT:
$ IF F$SEARCH("DRV198B.OUT") .NES. "" THEN GOTO DONE
$ N = N + 1
$ IF N .GT. 60 THEN GOTO DONE
$ WAIT 00:00:01
$ GOTO WAIT
$DONE:
$ DEASSIGN/SYSTEM DRV198_HERE
$ TYPE DRV198B.OUT
$ EXIT
