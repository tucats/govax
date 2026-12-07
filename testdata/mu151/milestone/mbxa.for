C     MBXA: ALICE's half of the milestone's mailbox exchange.
C
C     It creates two temporary mailboxes, one for each direction, with a
C     protection mask of zero, so that any user may use them. Their
C     device names go in MBX.NAM, in the user's default directory, for
C     BOB's program, MBXB, to read; then MBX.RDY says that MBX.NAM is
C     complete. It sends its greeting through the first mailbox and
C     waits for BOB's in the second.
      PROGRAM MBXA
      IMPLICIT NONE
      INCLUDE '($DVIDEF)'
      INTEGER*4 SYS$CREMBX, LIB$GETDVI, STATUS
      INTEGER*2 OUTCH, INCH, OUTLEN, INLEN
      INTEGER*4 MSGLEN
      CHARACTER*32 OUTNAM, INNAM
      CHARACTER*80 MSG

      STATUS = SYS$CREMBX(%VAL(0), OUTCH, %VAL(128), %VAL(1024),
     1                    %VAL(0), , )
      IF (.NOT. STATUS) CALL LIB$SIGNAL(%VAL(STATUS))
      STATUS = SYS$CREMBX(%VAL(0), INCH, %VAL(128), %VAL(1024),
     1                    %VAL(0), , )
      IF (.NOT. STATUS) CALL LIB$SIGNAL(%VAL(STATUS))

      STATUS = LIB$GETDVI(DVI$_DEVNAM, OUTCH, , , OUTNAM, OUTLEN)
      IF (.NOT. STATUS) CALL LIB$SIGNAL(%VAL(STATUS))
      STATUS = LIB$GETDVI(DVI$_DEVNAM, INCH, , , INNAM, INLEN)
      IF (.NOT. STATUS) CALL LIB$SIGNAL(%VAL(STATUS))

      OPEN (UNIT=1, FILE='MBX.NAM', STATUS='NEW',
     1      CARRIAGECONTROL='LIST')
      WRITE (1, '(A)') OUTNAM(1:OUTLEN)
      WRITE (1, '(A)') INNAM(1:INLEN)
      CLOSE (UNIT=1)
      OPEN (UNIT=1, FILE='MBX.RDY', STATUS='NEW')
      CLOSE (UNIT=1)

      OPEN (UNIT=2, FILE=OUTNAM(1:OUTLEN), STATUS='OLD')
      OPEN (UNIT=3, FILE=INNAM(1:INLEN), STATUS='OLD')
      WRITE (2, '(A)') 'HELLO FROM ALICE'
C     Q gives the number of characters the record holds.
      READ (3, '(Q,A)') MSGLEN, MSG
      WRITE (6, '(1X,A,A)') 'ALICE GOT: ', MSG(1:MSGLEN)
      CLOSE (UNIT=2)
      CLOSE (UNIT=3)
      END
