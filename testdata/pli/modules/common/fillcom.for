C     FILL: adds N items to the STATS common block PL/I shares, and sets
C     the XYZ common's string.
      SUBROUTINE FILL(N)
      INTEGER N, I, ICOUNT, ITOTAL
      CHARACTER*20 XYZ
      COMMON /STATS/ ICOUNT, ITOTAL
      COMMON /XYZ/ XYZ
      DO 10 I = 1, N
         ICOUNT = ICOUNT + 1
         ITOTAL = ITOTAL + I * 10
   10 CONTINUE
      XYZ = 'SET BY FORTRAN'
      RETURN
      END
