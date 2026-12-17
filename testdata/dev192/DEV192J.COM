$ ! DEV192J.COM - dev192's batch job, run as TESTER (README.md): what an
$ ! account with no privileges, UIC [200,201], may do with each device.
$ ! P1 names the case. DV is DV192, beside this procedure; each of its
$ ! lines starts with "#" (DV192.MAR says what they hold). $STATUS is a
$ ! string symbol ("%X..."), written as it is.
$ SET NOON
$ SET VERIFY
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,, "DEVICE") + -
         F$PARSE(F$ENVIRONMENT("PROCEDURE"),,, "DIRECTORY")
$ DV :== $'HERE'DV192.EXE
$ DEVS = "TTA1:,TTA2:,OPA0:,LPA0:,NLA0:,MBA0:,DEV192_MB0,DEV192_MBP," + -
         "DUA2:,DUA3:,MUA0:,MTA0:"
$ WRITE SYS$OUTPUT "#JOB ", P1, " ", F$GETJPI("", "USERNAME"), " ", F$GETJPI("", "UIC")
$ GOTO 'P1'
$ !
$ ! A: each device's profile, as TESTER may see it, and the templates.
$A:
$ SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ I = 0
$A_LOOP:
$ D = F$ELEMENT(I, ",", DEVS)
$ IF D .EQS. "," THEN GOTO DONE
$ IF F$GETDVI(D, "EXISTS")
$ THEN
$   WRITE SYS$OUTPUT "#DEV ", D
$   SHOW SECURITY/CLASS=DEVICE 'D'
$   WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ ELSE
$   WRITE SYS$OUTPUT "#NODEV ", D
$ ENDIF
$ I = I + 1
$ GOTO A_LOOP
$ !
$ ! B: $ASSIGN, $ALLOC, and DCL's ALLOCATE of each device.
$B:
$ I = 0
$B_LOOP:
$ D = F$ELEMENT(I, ",", DEVS)
$ IF D .EQS. "," THEN GOTO B_PRINT
$ IF F$GETDVI(D, "EXISTS")
$ THEN
$   CALL USE 'D'
$ ELSE
$   WRITE SYS$OUTPUT "#NODEV ", D
$ ENDIF
$ I = I + 1
$ GOTO B_LOOP
$B_PRINT:
$ CALL PRINTER
$ GOTO DONE
$ !
$ ! T, T2, D2, and L: the same for one device each.
$T:
$ CALL USE TTA1:
$ GOTO DONE
$T2:
$ CALL USE TTA2:
$ GOTO DONE
$D2:
$ CALL USE DUA2:
$ GOTO DONE
$L:
$ CALL USE LPA0:
$ CALL PRINTER
$ GOTO DONE
$ !
$ ! C: a terminal's reads and writes, virtual, logical, and physical.
$C:
$ DV TR TTA1:
$ DV TL TTA1:
$ DV TP TTA1:
$ DV TW TTA1:
$ DV TX TTA1:
$ DV TY TTA1:
$ GOTO DONE
$ !
$ ! M: SYSTEM's two mailboxes, the template's protection and one
$ ! closed to group and world.
$M:
$ DV AS DEV192_MB0
$ DV MW DEV192_MB0
$ DV MR DEV192_MB0
$ DV MX DEV192_MB0
$ DV ML DEV192_MB0
$ DV AS DEV192_MBP
$ DV MW DEV192_MBP
$ DV MR DEV192_MBP
$ DV MX DEV192_MBP
$ DV ML DEV192_MBP
$ GOTO DONE
$ !
$ ! D: a disk's blocks, logical and physical, read, and written back.
$D:
$ DV DR DUA2:
$ DV DP DUA2:
$ DV DW DUA2:
$ DV DQ DUA2:
$ GOTO DONE
$ !
$ ! E: the templates, and an attempt to change one (to the value the
$ ! script gives it back afterwards, should it succeed).
$E:
$ SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=MAILBOX -
      /PROTECTION=(S:RWPL,O:RWPL,G:RWPL,W:RWPL) DEVICE
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ GOTO DONE
$ !
$ ! H: SET AUDIT and SHOW AUDIT (the script disables MOUNT afterwards,
$ ! should the SET succeed).
$H:
$ SHOW AUDIT/ALARM
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ SET AUDIT/ALARM/ENABLE=MOUNT
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ GOTO DONE
$ !
$ ! Z: refusals, for the alarms of failed access.
$Z:
$ DV AS TTA1:
$ DV AL OPA0:
$ DV DR DUA2:
$ DV MR DEV192_MBP
$ GOTO DONE
$ !
$ ! Z2: TTA1 and a mailbox with alarm ACEs.
$Z2:
$ DV AS TTA1:
$ DV MW DEV192_MB0
$ GOTO DONE
$ !
$ ! USE: P1's $ASSIGN, $ALLOC, then DCL's ALLOCATE and DEALLOCATE.
$USE: SUBROUTINE
$ SET NOON
$ WRITE SYS$OUTPUT "#USE ", P1
$ DV AS 'P1'
$ DV AL 'P1'
$ ALLOCATE 'P1'
$ S = $STATUS
$ WRITE SYS$OUTPUT "#STATUS ", S
$ IF F$INTEGER(S) THEN DEALLOCATE 'P1'
$ EXIT 1
$ ENDSUBROUTINE
$ !
$ ! PRINTER: a line written to LPA0: directly.
$PRINTER: SUBROUTINE
$ SET NOON
$ IF .NOT. F$GETDVI("LPA0:", "EXISTS") THEN EXIT 1
$ OPEN/WRITE/ERROR=NOPEN P LPA0:
$ WRITE P "dev192 from TESTER"
$ CLOSE P
$ WRITE SYS$OUTPUT "#PRINTED"
$ EXIT 1
$NOPEN:
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ EXIT 1
$ ENDSUBROUTINE
$ !
$DONE:
$ WRITE SYS$OUTPUT "#END ", P1
$ EXIT
