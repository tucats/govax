C     MBXB: BOB's half of the milestone's mailbox exchange.
C
C     ALICE's MBXA names its two mailboxes in DUA1:[ALICE]MBX.NAM: the
C     first carries her messages to BOB, the second his to her. BOB runs
C     this once MBX.RDY says the names are there. It reads ALICE's
C     greeting and answers it.
      PROGRAM MBXB
      IMPLICIT NONE
      CHARACTER*32 FROMNAM, TONAM
      CHARACTER*80 MSG
      INTEGER*4 FROMLEN, TOLEN, MSGLEN

      OPEN (UNIT=1, FILE='DUA1:[ALICE]MBX.NAM', STATUS='OLD',
     1      READONLY)
C     Q gives the number of characters each record holds.
      READ (1, '(Q,A)') FROMLEN, FROMNAM
      READ (1, '(Q,A)') TOLEN, TONAM
      CLOSE (UNIT=1)

      OPEN (UNIT=2, FILE=FROMNAM(1:FROMLEN), STATUS='OLD')
      OPEN (UNIT=3, FILE=TONAM(1:TOLEN), STATUS='OLD')
      READ (2, '(Q,A)') MSGLEN, MSG
      WRITE (6, '(1X,A,A)') 'BOB GOT: ', MSG(1:MSGLEN)
      WRITE (3, '(A)') 'HELLO FROM BOB'
      CLOSE (UNIT=2)
      CLOSE (UNIT=3)
      END
