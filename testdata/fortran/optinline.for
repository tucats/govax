C     Calls of small procedures, which /OPTIMIZE expands in line (Phase
C     206, subtask 11): each kind of argument, a callee's loop and its
C     variables, a common block seen through three units' declarations
C     of it, one expansion inside another, and the calls that must stay
C     calls or stay careful: a subscript the callee changes, a function
C     that reads the variable its value is assigned to, and a count kept
C     from call to call.
      PROGRAM OPTINLINE
      INTEGER A(5), S, T, ISQ, NEXT, TWICE, KEEP, MIXED
      DOUBLE PRECISION D, HALF
      COMMON /BLK/ KOM, KOUNT
      DATA A /3, 1, 4, 1, 5/
C     A variable, an expression's value, an array element, a constant.
      S = 0
      DO 10 I = 1, 3
         S = S + ISQ(I) + ISQ(I + 1) + ISQ(A(I)) + ISQ(2)
   10 CONTINUE
      PRINT 100, 'SQUARES', S
C     A subroutine with a loop of its own, changing its first argument.
      T = 100
      CALL TOTAL(T, A)
      PRINT 100, 'TOTAL', T
C     The element is chosen before the callee changes the subscript.
      J = 2
      CALL STEP(A(J), J)
      PRINT 100, 'STEP', J, A(2), A(3)
C     The callee reads KOM after assigning its own name: KOM must not
C     have the new value yet.
      KOM = 7
      KOM = MIXED(5)
      PRINT 100, 'MIXED', KOM
C     A count kept from call to call.
      K1 = NEXT()
      K2 = NEXT()
      K3 = NEXT()
      PRINT 100, 'NEXT', K1, K2, K3
C     One expansion inside another.
      PRINT 100, 'TWICE', TWICE(6), TWICE(A(5))
C     One common block, by two other units' declarations of it.
      KOUNT = 0
      CALL NOTE
      CALL NOTE
      CALL SEEN(M)
      PRINT 100, 'NOTED', M, KOUNT
C     REAL*8, its value assigned on either of two paths.
      D = HALF(9.0D0) + HALF(-3.0D0)
      PRINT 200, 'HALF', D
C     A local set before each use, and a RETURN in the middle.
      PRINT 100, 'KEEP', KEEP(4), KEEP(10), KEEP(-1)
  100 FORMAT (1X, A, 3I6)
  200 FORMAT (1X, A, F8.3)
      END

      INTEGER FUNCTION ISQ(N)
      ISQ = N * N
      END

      SUBROUTINE TOTAL(K, V)
      INTEGER K, V(5)
      DO 10 I = 1, 5
         K = K + V(I)
   10 CONTINUE
      END

      SUBROUTINE STEP(K, J)
      J = J + 1
      K = K * 10 + J
      END

      INTEGER FUNCTION MIXED(N)
      COMMON /BLK/ KOM, KOUNT
      MIXED = N * 2
      MIXED = MIXED + KOM
      END

      INTEGER FUNCTION NEXT()
      INTEGER N
      SAVE N
      DATA N /0/
      N = N + 1
      NEXT = N
      END

      INTEGER FUNCTION TWICE(N)
      INTEGER ISQ
      TWICE = ISQ(N) + ISQ(N)
      END

      SUBROUTINE NOTE
      COMMON /BLK/ IA, IB
      IB = IB + 1
      END

      SUBROUTINE SEEN(M)
      INTEGER K(2)
      COMMON /BLK/ K
      M = K(2)
      END

      DOUBLE PRECISION FUNCTION HALF(X)
      DOUBLE PRECISION X
      IF (X .GE. 0) THEN
         HALF = X / 2
      ELSE
         HALF = 0
      END IF
      END

      INTEGER FUNCTION KEEP(N)
      KEEP = 0
      IF (N .LT. 0) RETURN
      M = N + 1
      IF (M .GT. 8) M = 8
      KEEP = M * 2
      END
