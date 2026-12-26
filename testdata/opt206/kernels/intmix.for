      PROGRAM INTMIX
C     Integers and tests in straight lines and GO TO loops: the steps
C     of the 3N+1 problem, greatest common divisors, a hash by shifts
C     and masks, constants scattered through expressions, and MOD by
C     powers of two.
      INTEGER I, N, STEPS, LONGST, G, A, B, T, H, S, U, V, W
      INTEGER IGCD
      LONGST = 0
      STEPS = 0
      DO 30 I = 1, 1500
         N = I
         S = 0
   10    IF (N .EQ. 1) GO TO 20
         IF (MOD(N, 2) .EQ. 0) THEN
            N = N/2
         ELSE
            N = 3*N + 1
         END IF
         S = S + 1
         GO TO 10
   20    STEPS = STEPS + S
         IF (S .GT. LONGST) LONGST = S
   30 CONTINUE
      WRITE (*, 900) STEPS, LONGST
C
      G = 0
      DO 50 I = 1, 2000
         A = MOD(I*7919, 10007) + 1
         B = MOD(I*104729, 9973) + 1
         G = G + IGCD(A, B)
   50 CONTINUE
C
      H = 12345
      DO 60 I = 1, 20000
         H = IEOR(H, ISHFT(H, 5))
         H = IAND(H + I, 1048575)
         H = IEOR(H, ISHFT(H, -3))
   60 CONTINUE
      WRITE (*, 900) G, H
C
      S = 0
      U = 0
      V = 0
      W = 0
      DO 70 I = 1, 20000
         T = MOD(I, 64)
         S = S + 1 + T + 2
         U = U + 2*T*4 + T*1 + 0
         V = V + MOD(I, 8) + MOD(I*3, 16) - 5 + 3
         IF (T + 1 .GT. 60 .AND. MOD(I, 2) .EQ. 1) W = W + T - 1 + 4
   70 CONTINUE
      WRITE (*, 900) S, U, V, W
  900 FORMAT (1X, 4I12)
      END
      INTEGER FUNCTION IGCD(A, B)
      INTEGER A, B, X, Y, R
      X = A
      Y = B
   10 IF (Y .EQ. 0) GO TO 20
      R = MOD(X, Y)
      X = Y
      Y = R
      GO TO 10
   20 IGCD = X
      END
