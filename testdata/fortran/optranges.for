C     What /OPTIMIZE does once it knows between which numbers an integer
C     lies (Phase 206, subtask 6): MOD by a power of two made a mask where
C     the number can't be negative, and left alone where it can; tests of
C     even, odd, and multiples made tests of bits; tests that can only
C     come out one way; constants multiplied once; and the numbers it
C     must know nothing of: a product that wraps, a variable a call
C     changes, one in COMMON, one that shares storage.
      PROGRAM OPTRANGES
      INTEGER S, T, K, J, N, E, O, Z, M8, LIMIT, P, Q
      INTEGER KC
      COMMON /RNG/ KC
      EQUIVALENCE (P, Q)
C     A DO variable from 1: never negative.
      S = 0
      T = 0
      DO 10 I = 1, 100
         S = S + MOD(I, 8)
         T = T + MOD(I*3, 16) + MOD(I, 7)
   10 CONTINUE
      PRINT 900, 'UP', S, T
C     To a limit the compiler can't see.
      N = LIMIT(37)
      S = 0
      DO 20 I = 1, N
         S = S + MOD(I, 4)
         IF (MOD(I, 2) .EQ. 1) S = S + 100
   20 CONTINUE
      PRINT 900, 'LIMIT', S, I
C     From below zero: MOD has the sign of its first argument.
      S = 0
      T = 0
      DO 30 I = -10, 10
         S = S + MOD(I, 4)
         T = T + MOD(I, 4)*(I + 11)
   30 CONTINUE
      PRINT 900, 'SIGNED', S, T
C     Even, odd, and multiples of 8, of numbers of both signs.
      E = 0
      O = 0
      Z = 0
      M8 = 0
      DO 40 I = -17, 17
         IF (MOD(I, 2) .EQ. 0) E = E + 1
         IF (MOD(I, 2) .EQ. 1) O = O + 1
         IF (MOD(I, 2) .NE. 0) Z = Z + 1
         IF (MOD(I, 8) .EQ. 0) M8 = M8 + 1
   40 CONTINUE
      PRINT 900, 'PARITY', E, O, Z, M8
C     Stepping down, and the variable after its loop.
      S = 0
      DO 50 I = 12, 1, -1
         S = S + MOD(I, 4)
   50 CONTINUE
      PRINT 900, 'DOWN', S, MOD(I, 4), I
C     A loop written with GO TO, bounded by its own test.
      S = 0
      K = 1
   60 IF (K .GT. 100) GO TO 70
      S = S + MOD(K, 16) + IABS(K) + MOD(K, 1000)
      K = K + 3
      GO TO 60
   70 PRINT 900, 'GOTO', S, K
C     A product that wraps round: nothing may be taken of its sign.
      K = 12345
      S = 0
      T = 0
      DO 80 I = 1, 12
         K = K*1103515245 + 12345
         S = S + MOD(K, 16)
         IF (MOD(K, 2) .EQ. 1) T = T + 1
         IF (K .LT. 0) T = T + 100
   80 CONTINUE
      PRINT 900, 'WRAP', S, T
C     A mask, a quotient, and products of constants.
      S = 0
      DO 90 I = 1, 40
         J = IAND(I*37, 255)
         S = S + MOD(J, 16) + MOD(J, 256) + MOD(J/2, 128)
         S = S + 2*J*4 + 3*(J*5)
   90 CONTINUE
      PRINT 900, 'MASK', S
C     Tests that can only come out one way.
      S = 0
      DO 100 I = 1, 9
         IF (I .GT. 0) S = S + 1
         IF (I .GT. 20) S = S + 1000
         J = IAND(I, 3) + 1
         IF (J) 101, 102, 103
  101    S = S + 10000
  102    S = S + 100000
  103    S = S + J
  100 CONTINUE
      PRINT 900, 'SETTLED', S
C     Numbers the compiler must know nothing of: each was 5, and isn't.
      K = 5
      CALL FLIP(K)
      KC = 5
      CALL FLIPC
      P = 5
      Q = -5
      PRINT 900, 'CHANGED', MOD(K, 4), MOD(KC, 4), MOD(P, 4)
  900 FORMAT (1X, A, 4I8)
      END

      INTEGER FUNCTION LIMIT(N)
      INTEGER N, CALLS
      SAVE CALLS
      DATA CALLS /0/
      CALLS = CALLS + 1
      LIMIT = N + CALLS - 1
      END

      SUBROUTINE FLIP(K)
      INTEGER K, CALLS
      SAVE CALLS
      DATA CALLS /0/
      CALLS = CALLS + 1
      K = -K
      END

      SUBROUTINE FLIPC
      INTEGER KC, CALLS
      COMMON /RNG/ KC
      SAVE CALLS
      DATA CALLS /0/
      CALLS = CALLS + 1
      KC = -KC
      END
