$ ! VOL148S.COM - the subprocesses of Phase 148's probe (VOL148.COM spawns
$ ! it twice). P1 is READ: the parent has P2 mounted privately, and the
$ ! subprocess reads it; or OWN: P2 is free, and the subprocess ALLOCATEs
$ ! it and mounts it privately, and ends with it mounted. P2 and P3 are
$ ! the scratch volumes' devices.
$ SET NOON
$ SET VERIFY
$ VA = P2
$ WRITE SYS$OUTPUT "######## SUBPROCESS ", P1
$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), " PID ", F$GETJPI("","PID"), " OWNER ", F$GETJPI("","OWNER"), " MASTER_PID ", F$GETJPI("","MASTER_PID")
$ IF P1 .EQS. "OWN" THEN GOTO OWN
$ !
$ WRITE SYS$OUTPUT "#### CASE T01: DIRECTORY of the parent's private volume"
$ DIRECTORY/NOHEAD/NOTRAIL 'VA'[000000]
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE T02: DISMOUNT of the parent's private volume"
$ ! Not tried: it would end the volume the parent goes on to use. The
$ ! device's owner, by $GETDVI, says whose it is.
$ WRITE SYS$OUTPUT "PID """, F$GETDVI(VA,"PID"), """ ALL ", F$GETDVI(VA,"ALL"), " MOUNTCNT ", F$GETDVI(VA,"MOUNTCNT")
$ GOTO DONE
$ !
$ OWN:
$ WRITE SYS$OUTPUT "#### CASE T11: ALLOCATE"
$ ALLOCATE 'VA'
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "PID """, F$GETDVI(VA,"PID"), """ ALL ", F$GETDVI(VA,"ALL")
$ WRITE SYS$OUTPUT "#### CASE T12: MOUNT (private)"
$ MOUNT/NOASSIST 'VA' V148A
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "PID """, F$GETDVI(VA,"PID"), """ ALL ", F$GETDVI(VA,"ALL"), " MNT ", F$GETDVI(VA,"MNT"), " MOUNTCNT ", F$GETDVI(VA,"MOUNTCNT"), " SHR ", F$GETDVI(VA,"SHR")
$ SHOW DEVICE/FULL 'VA'
$ SHOW LOGICAL/FULL DISK$V148A
$ DIRECTORY/NOHEAD/NOTRAIL 'VA'[000000]
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ !
$ DONE:
$ WRITE SYS$OUTPUT "SUBPROCESS ", P1, " FINISHED"
$ EXIT
