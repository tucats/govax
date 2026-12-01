C     FSTATS.OLB: FORTRAN routines VMSINFO.PLI calls from an object
C     library.
C
C     FSTATS: the mean and the largest of an array's first N elements.
      SUBROUTINE FSTATS(A, N, AMEAN, AMAX)
      INTEGER N, I
      REAL A(N), AMEAN, AMAX, S
      S = 0.0
      AMAX = A(1)
      DO 10 I = 1, N
         S = S + A(I)
         AMAX = MAX(AMAX, A(I))
   10 CONTINUE
      AMEAN = S / N
      RETURN
      END
C
C     FCOUNT: how many of an array's first N elements are above X.
      INTEGER FUNCTION FCOUNT(A, N, X)
      INTEGER N, I
      REAL A(N), X
      FCOUNT = 0
      DO 10 I = 1, N
         IF (A(I) .GT. X) FCOUNT = FCOUNT + 1
   10 CONTINUE
      RETURN
      END
