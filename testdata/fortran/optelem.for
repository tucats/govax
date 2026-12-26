      PROGRAM OPTELEM
C     Elements of arrays that a loop keeps using, their subscripts not
C     changing there: those the optimizer may hold in a register for
C     the loop, and those it must leave in memory, because something
C     else in the loop could be the same storage, or the loop might
C     never have touched them. Each line is the same either way.
      INTEGER L(10), M(10), W(6,6), T(10), LL(4)
      INTEGER CA(10), CB(10)
      INTEGER*2 H(8)
      REAL X(8)
      DOUBLE PRECISION Q(8)
      INTEGER P(8), R(6)
      EQUIVALENCE (P(3), R(1))
      INTEGER GG(6), G(5), G0
      EQUIVALENCE (GG(1), G0), (GG(2), G(1))
      CHARACTER*10 C, C2
      INTEGER I, J, K, N, S, NEXTV
      COMMON /ELEM/ CA, CB
C
      DO 10 I = 1, 10
         L(I) = I
         M(I) = 10*I
         T(I) = 0
         CA(I) = I*I
         CB(I) = 0
   10 CONTINUE
      DO 12 J = 1, 6
         DO 11 I = 1, 6
            W(I,J) = I - J
   11    CONTINUE
   12 CONTINUE
      DO 13 I = 1, 8
         H(I) = I
         X(I) = I
         Q(I) = 100*I
         P(I) = I
   13 CONTINUE
      DO 14 I = 1, 4
         LL(I) = I
   14 CONTINUE
C
C     One element of each kind, and nothing else of its array.
      J = CA(2)
      K = CA(1) + 1
      DO 20 I = 1, 10
         L(J) = L(J) + M(I)
         W(K,J) = W(K,J) + I
         H(K) = H(K) + I
         X(J) = X(J) + M(I)
         Q(K) = Q(K) + M(I)*0.5D0
         IF (M(I) .GT. CB(2)) CB(2) = M(I)
   20 CONTINUE
      WRITE (*, 900) 'HELD', L(4), W(2,4), H(2), INT(X(4)), INT(Q(2)),
     1   CB(2)
C
C     Two subscripts that are sometimes one element.
      DO 30 K = 1, 3
         DO 25 I = 1, 4
            T(K) = T(K) + 1 + T(I)
   25    CONTINUE
   30 CONTINUE
      WRITE (*, 900) 'SAME', T(1), T(2), T(3), T(4)
C
C     Subscripts a constant apart are never one element.
      J = CA(2) - 1
      DO 40 I = 1, 5
         M(J) = M(J) + I
         M(J+1) = M(J+1) + M(J)
         M(J-1) = M(J+1) - M(J-1)
   40 CONTINUE
      WRITE (*, 900) 'APART', M(2), M(3), M(4)
C
C     Two names for one element: R(3) is P(5).
      J = CA(2) + 1
      DO 50 I = 1, 6
         P(J) = P(J) + I
         R(J-2) = R(J-2)*2
   50 CONTINUE
      WRITE (*, 900) 'NAMES', P(5), R(3)
C
C     Calls: LL is the program's alone; BUMP changes CA(3) and CB(1).
      DO 60 I = 1, 5
         LL(2) = LL(2) + I
         CA(3) = CA(3) + 1
         CALL BUMP(I)
   60 CONTINUE
      S = LL(2)
      WRITE (*, 900) 'CALLS', S, CA(3), CB(1)
C
C     A function's value, and ways out of a loop.
      DO 65 I = 1, 4
         LL(3) = NEXTV(I)
   65 CONTINUE
      S = LL(3)
      J = CA(2) + 2
      DO 70 I = 1, 10
         T(J) = T(J) + I*I
         IF (T(J) .GT. 50) GO TO 75
   70 CONTINUE
      T(J) = -1
   75 WRITE (*, 900) 'EXITS', S, T(6), I
      CALL FIRST(L, 10, 2, 20)
      CALL FIRST(L, 3, 3, 1000)
      WRITE (*, 900) 'FIRST', L(2), L(3)
C
C     An element the loop never touches: G(0) is G0's storage.
      J = CB(9)
      G0 = 7
      N = 0
      DO 80 I = 1, 5
         IF (J .GT. 0) G(J) = G(J) + 100
         G0 = G0 + I
   80 CONTINUE
      DO 85 I = 1, N
         G(J) = G(J) + 1
   85 CONTINUE
      WRITE (*, 900) 'NEVER', G0
C
C     Loops in loops: CB(J+3) is fixed in the inner loop only, and
C     CB(7) might be it.
      DO 95 J = 1, 3
         CB(J+3) = J
         DO 90 I = 1, 4
            CB(J+3) = CB(J+3) + W(I,J)
            LL(1) = LL(1) + 1
   90    CONTINUE
         CB(7) = CB(7) + CB(J+3)
   95 CONTINUE
      S = LL(1)
      WRITE (*, 900) 'NEST', CB(4), CB(5), CB(6), CB(7), S
C
C     A subscript that changes in the loop, by itself and by an
C     element the loop stores into.
      J = CA(1)
      DO 100 I = 1, 6
         T(J) = T(J) + 100*I
         IF (I .EQ. 3) J = 2
  100 CONTINUE
      P(1) = 1
      DO 110 I = 1, 4
         M(P(1)) = M(P(1)) + I
         P(1) = P(1) + 1
  110 CONTINUE
      WRITE (*, 900) 'MOVES', T(1), T(2), M(1), M(2), M(3), M(4), P(1)
C
C     A floating element only stored, and one read first.
      J = CA(2)
      DO 115 I = 1, 8
         X(J-1) = I*0.5
         IF (M(I) .GT. X(J+1)) X(J+1) = M(I)
  115 CONTINUE
      WRITE (*, 900) 'REAL', INT(X(3)), INT(X(4)), INT(X(5))
C
C     One character of a variable whose text is moved in the loop.
      C = 'ABCDEFGHIJ'
      J = CA(2)
      DO 120 I = 1, 3
         C(J:J) = CHAR(ICHAR(C(J:J)) + 1)
         C2 = C
         C(J+1:J+1) = C2(J:J)
  120 CONTINUE
      WRITE (*, 910) C, C2
  900 FORMAT (1X, A, 7I8)
  910 FORMAT (1X, A, 1X, A)
      END
      SUBROUTINE BUMP(I)
C     What a call may change behind the caller's back.
      INTEGER I, CA(10), CB(10)
      COMMON /ELEM/ CA, CB
      CA(3) = CA(3)*2
      CB(1) = CB(1) + CA(3) + I
      END
      INTEGER FUNCTION NEXTV(I)
      INTEGER I
      NEXTV = I*I + 1
      END
      SUBROUTINE FIRST(D, N, J, LIMIT)
C     A RETURN from inside the loop, with D(J) changed.
      INTEGER D(*), N, J, LIMIT, I
      DO 10 I = 1, N
         D(J) = D(J) + I
         IF (D(J) .GE. LIMIT) RETURN
   10 CONTINUE
      D(J) = -D(J)
      END
