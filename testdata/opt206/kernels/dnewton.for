      PROGRAM DNEWTON
C     REAL*8 scalars, which a pair of registers can hold: square roots
C     by Newton's method, a polynomial by Horner's rule, and an integral
C     by the midpoint rule.
      DOUBLE PRECISION X, Y, SUM, H, T, P, COEF(0:7)
      INTEGER I, J, N
      SUM = 0.0D0
      DO 20 I = 1, 2000
         X = I
         Y = X
         DO 10 J = 1, 12
            Y = (Y + X/Y)*0.5D0
   10    CONTINUE
         SUM = SUM + Y
   20 CONTINUE
      WRITE (*, 900) INT(SUM*1000.0D0)
C
      DO 30 I = 0, 7
         COEF(I) = I + 1
   30 CONTINUE
      SUM = 0.0D0
      DO 50 I = 1, 3000
         X = I/4096.0D0
         P = COEF(7)
         DO 40 J = 6, 0, -1
            P = P*X + COEF(J)
   40    CONTINUE
         SUM = SUM + P
   50 CONTINUE
      WRITE (*, 900) INT(SUM*100.0D0)
C
      N = 10000
      H = 1.0D0/N
      SUM = 0.0D0
      DO 60 I = 1, N
         T = (I - 0.5D0)*H
         SUM = SUM + 4.0D0/(1.0D0 + T*T)
   60 CONTINUE
      WRITE (*, 900) INT(SUM*H*100000.0D0)
  900 FORMAT (1X, I12)
      END
