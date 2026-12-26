C     Variables' lives under the optimizer (Phase 206, subtask 4): which
C     variables keep a place in memory from one call to the next, and
C     which need none. One that every path sets before reading it has
C     no value a later call can see, and may be in a register, or in
C     several, one for each of its separate lives; one that a call may
C     read first keeps what the last call left there, as VAX FORTRAN's
C     static storage does.
      PROGRAM OPTLIVES
      INTEGER TALLY, CARRY, TWICE, SHARE, SAVED
      DOUBLE PRECISION HALF
      INTEGER I, N, SUM, K
C     TALLY counts its calls in a variable it reads before setting.
      N = 0
      DO 10 I = 1, 4
         N = N + TALLY(I)
   10 CONTINUE
      PRINT 100, 'TALLY', N, I
C     CARRY sets its variable on some calls and only reads it on others.
      K = CARRY(.TRUE., 10)
      K = K + CARRY(.FALSE., 99)
      PRINT 100, 'CARRY', K
C     PUT's variable is read by a call that comes in at GET.
      CALL PUT(5)
      CALL GET(K)
      PRINT 100, 'ENTRY', K
C     SUM and I each have two lives here, neither reading the other's.
      SUM = 0
      DO 20 I = 1, 10
   20 SUM = SUM + I
      N = SUM
      SUM = 0
      DO 30 I = 1, 5
   30 SUM = SUM + I*I
      PRINT 100, 'LIVES', N, SUM, I
C     Each of K's lives starts from the one before.
      K = 3
      K = K + 1
      N = K
      K = K*2
      PRINT 100, 'CHAIN', N, K
      PRINT 100, 'TWICE', TWICE(5)
      PRINT 100, 'SHARE', SHARE(4)
      N = SAVED(1)
      PRINT 100, 'SAVED', N, SAVED(2)
C     A loop left by a GO TO, its variables read afterwards.
      K = 0
      DO 40 I = 1, 100
         K = K + I
         IF (K .GT. 20) GO TO 50
   40 CONTINUE
   50 PRINT 100, 'EXIT', I, K
      PRINT 110, 'HALF', HALF(9.0D0)
  100 FORMAT (1X, A, 4I6)
  110 FORMAT (1X, A, F6.2)
      END
      INTEGER FUNCTION TALLY(STEP)
      INTEGER STEP, CALLS, T
      CALLS = CALLS + 1
      T = STEP*2
      TALLY = T + CALLS
      END
      INTEGER FUNCTION CARRY(SET, V)
      LOGICAL SET
      INTEGER V, HELD
      IF (SET) HELD = V
      CARRY = HELD + 1
      END
      SUBROUTINE PUT(V)
      INTEGER V, KEPT, OUT
      KEPT = V*3
      RETURN
      ENTRY GET(OUT)
      OUT = KEPT + 1
      END
C     T's first life ends at the call, whose value starts its second.
      INTEGER FUNCTION TWICE(X)
      INTEGER X, T, U, BUMP
      T = X + 1
      U = T*2
      T = BUMP(U + 1)
      TWICE = T + U
      END
      INTEGER FUNCTION BUMP(V)
      INTEGER V
      BUMP = V + 100
      END
C     A is also B(2): a store to either changes the other.
      INTEGER FUNCTION SHARE(X)
      INTEGER X, A, B(2)
      EQUIVALENCE (A, B(2))
      A = X
      B(2) = B(2) + 1
      SHARE = A
      A = X*2
      B(1) = 7
      B(2) = B(2) + B(1)
      SHARE = SHARE*100 + A
      END
C     S is named in a SAVE statement, and D has an initial value that
C     the first call reads.
      INTEGER FUNCTION SAVED(V)
      INTEGER V, S, D
      SAVE S
      DATA D /40/
      S = V
      D = D + 1
      SAVED = S + D
      END
      DOUBLE PRECISION FUNCTION HALF(X)
      DOUBLE PRECISION X, T
      T = X
      HALF = T/2
      END
