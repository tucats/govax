      PROGRAM FMTIO
C     Formatted records made and read back in memory: FTNRTL's format
C     interpreter, its editing of integers, reals, and text, and what
C     each I/O statement costs before it moves a character.
      CHARACTER*40 BUF
      CHARACTER*4 TAG
      INTEGER I, J, K, TOTAL, TAGS
      REAL X, Y, SUM
      TOTAL = 0
      TAGS = 0
      SUM = 0.0
      DO 10 I = 1, 600
         X = I*0.25
         TAG = 'T' // CHAR(48 + MOD(I, 10)) // CHAR(65 + MOD(I, 26))
         WRITE (BUF, 900) I, X, TAG, MOD(I, 2) .EQ. 0, MOD(I, 97)
         READ (BUF, 910) J, Y, K
         TOTAL = TOTAL + J + K
         SUM = SUM + Y
         IF (BUF(17:20) .EQ. TAG) TAGS = TAGS + 1
         IF (BUF(22:22) .EQ. 'T') TAGS = TAGS + 2
   10 CONTINUE
      WRITE (*, 920) TOTAL, TAGS, INT(SUM)
  900 FORMAT (I6, 1X, F8.2, 1X, A4, L2, I5)
  910 FORMAT (I6, 1X, F8.2, 7X, I5)
  920 FORMAT (1X, 3I10)
      END
