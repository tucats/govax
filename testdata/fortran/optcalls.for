C     A function's value used where the call leaves it (Phase 206,
C     subtask 5): tested, compared, assigned, and added by the statement
C     right after the call, which may read it from R0; and the uses
C     that can't: a value read twice, one read after another statement,
C     and a temporary that another statement passes by reference or
C     puts in an I/O list.
      PROGRAM OPTCALLS
      LOGICAL ODD, L
      INTEGER TWICE, NEXT, K, N, I
      DOUBLE PRECISION HALVE, ZERO, D
C     A LOGICAL function tested, and its opposite.
      N = 0
      DO 10 I = 1, 6
         IF (ODD(I)) N = N + 1
         IF (.NOT. ODD(I)) N = N + 10
   10 CONTINUE
      PRINT 100, 'TESTS', N
C     Compared with a constant and with a variable, and as the first
C     test of an .AND. and of an .OR.
      K = 4
      N = 0
      DO 20 I = 1, 6
         IF (TWICE(I) .GT. 6) N = N + 1
         IF (TWICE(I) .EQ. K) N = N + 10
         IF (ODD(I) .AND. I .GT. 2) N = N + 100
         IF (ODD(I) .OR. I .EQ. 6) N = N + 1000
   20 CONTINUE
      PRINT 100, 'COMPARE', N
C     Assigned, added, subtracted, multiplied, and converted.
      K = TWICE(5)
      K = K + TWICE(3)
      K = 100 - TWICE(K)
      K = TWICE(2)*K
      D = TWICE(7)
      PRINT 110, 'ARITHMETIC', K, D
C     An arithmetic IF on the value.
      N = 0
      DO 30 I = 1, 5
         IF (NEXT(I)) 31, 32, 33
   31    N = N + 1
         GO TO 30
   32    N = N + 10
         GO TO 30
   33    N = N + 100
   30 CONTINUE
      PRINT 100, 'SIGNS', N
C     REAL*8 values: assigned, compared, added, and a zero returned.
      D = HALVE(9.0D0)
      IF (HALVE(D) .LT. 3.0D0) D = D + HALVE(1.0D0)
      D = D + ZERO(D)
      PRINT 120, 'DOUBLE', D
C     A value read twice, and one read after another statement.
      K = TWICE(3)
      N = K*K + K
      L = ODD(7)
      K = 0
      IF (L) K = N
      PRINT 100, 'KEPT', K, N
C     Values tested between I/O lists and calls that use temporaries.
      N = 0
      DO 40 I = 1, 3
         IF (ODD(I)) N = N + I
         PRINT 100, 'ITEM', I*2, TWICE(I) + 1
   40 CONTINUE
      CALL SHOW(N + 1)
      IF (ODD(N)) CALL SHOW(N*2)
  100 FORMAT (1X, A, 4I6)
  110 FORMAT (1X, A, I6, F8.2)
  120 FORMAT (1X, A, F8.2)
      END
      LOGICAL FUNCTION ODD(I)
      INTEGER I
      ODD = MOD(I, 2) .EQ. 1
      END
      INTEGER FUNCTION TWICE(I)
      INTEGER I
      TWICE = 2*I
      END
      INTEGER FUNCTION NEXT(I)
      INTEGER I
      NEXT = I - 3
      END
      DOUBLE PRECISION FUNCTION HALVE(X)
      DOUBLE PRECISION X
      HALVE = X/2
      END
      DOUBLE PRECISION FUNCTION ZERO(X)
      DOUBLE PRECISION X
      ZERO = 0.0D0
      END
      SUBROUTINE SHOW(K)
      INTEGER K
      PRINT 100, 'SHOW', K
  100 FORMAT (1X, A, 4I6)
      END
