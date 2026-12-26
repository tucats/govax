      PROGRAM LEAVES
C     Small functions that call nothing, their work in local variables,
C     each called from a loop: what a call costs, and what a variable
C     that is set before it is read costs in memory. Every value is a
C     whole number or a whole number of 1024ths, so the arithmetic is
C     exact in any floating format.
      DOUBLE PRECISION X, Y, S, CLAMP, RADD, HYP2
      INTEGER I, ERR, IMAX3, K
      S = 0.0D0
      ERR = 0
      K = 0
      DO 10 I = 1, 20000
         X = DBLE(MOD(I*37, 1001)) - 500.0D0
         Y = DBLE(MOD(I*91, 777)) - 388.0D0
         S = RADD(S, CLAMP(X, 100.0D0), ERR)
         S = RADD(S, HYP2(X, Y)/1024.0D0, ERR)
         K = K + IMAX3(MOD(I, 13), MOD(I, 7), MOD(I, 11))
   10 CONTINUE
      WRITE (*, 900) INT(S), INT((S - INT(S))*1024.0D0), ERR, K
  900 FORMAT (1X, 4I10)
      END
      DOUBLE PRECISION FUNCTION RADD(X, Y, ERR)
      DOUBLE PRECISION X, Y, S, LIMIT
      INTEGER ERR
      PARAMETER (LIMIT = 1.0D6)
      RADD = 0.0D0
      S = X + Y
      IF (ABS(S) .GT. LIMIT) THEN
         IF (ERR .EQ. 0) ERR = 1
         RADD = S - LIMIT
         RETURN
      END IF
      IF (ABS(S) .GE. 1.0D-12) RADD = S
      END
      DOUBLE PRECISION FUNCTION CLAMP(X, BOUND)
      DOUBLE PRECISION X, BOUND, A
      A = ABS(X)
      IF (A .GT. BOUND) A = BOUND
      CLAMP = SIGN(A, X)
      END
      DOUBLE PRECISION FUNCTION HYP2(X, Y)
      DOUBLE PRECISION X, Y, XX, YY
      XX = X*X
      YY = Y*Y
      HYP2 = XX + YY
      END
      INTEGER FUNCTION IMAX3(A, B, C)
      INTEGER A, B, C, M
      M = A
      IF (B .GT. M) M = B
      IF (C .GT. M) M = C
      IMAX3 = M
      END
