      PROGRAM STENCIL
C     Subscripts that differ by constants: a grid relaxed toward the
C     average of each point's four neighbors, 18 sweeps, and 15
C     generations of a game of life on a grid that wraps around.
      INTEGER G(0:33, 0:33), X(0:33, 0:33)
      INTEGER L(0:33, 0:33), N(0:33, 0:33)
      INTEGER I, J, S, K, TOTAL, LIVE
      DO 20 J = 0, 33
         DO 10 I = 0, 33
            G(I, J) = 0
            L(I, J) = 0
   10    CONTINUE
         G(0, J) = 1000*J
   20 CONTINUE
      DO 60 S = 1, 18
         DO 30 J = 0, 33
            DO 30 I = 0, 33
               X(I, J) = G(I, J)
   30    CONTINUE
         DO 40 J = 1, 32
            DO 40 I = 1, 32
               X(I, J) = (G(I-1, J) + G(I+1, J) + G(I, J-1)
     1                    + G(I, J+1))/4
   40    CONTINUE
         DO 50 J = 0, 33
            DO 50 I = 0, 33
               G(I, J) = X(I, J)
   50    CONTINUE
   60 CONTINUE
      TOTAL = 0
      DO 70 J = 1, 32
         DO 70 I = 1, 32
            TOTAL = TOTAL + G(I, J)
   70 CONTINUE
      WRITE (*, 900) TOTAL, G(1, 1), G(6, 20)
C
      DO 80 J = 1, 32
         DO 80 I = 1, 32
            IF (MOD(I*5 + J*J, 3) .EQ. 0) L(I, J) = 1
   80 CONTINUE
      DO 140 S = 1, 15
         DO 90 I = 1, 32
            L(I, 0) = L(I, 32)
            L(I, 33) = L(I, 1)
   90    CONTINUE
         DO 100 J = 0, 33
            L(0, J) = L(32, J)
            L(33, J) = L(1, J)
  100    CONTINUE
         LIVE = 0
         DO 120 J = 1, 32
            DO 110 I = 1, 32
               K = L(I-1, J-1) + L(I-1, J) + L(I-1, J+1)
     1           + L(I, J-1) + L(I, J+1)
     2           + L(I+1, J-1) + L(I+1, J) + L(I+1, J+1)
               N(I, J) = 0
               IF (K .EQ. 3 .OR. (K .EQ. 2 .AND. L(I, J) .EQ. 1))
     1            N(I, J) = 1
               LIVE = LIVE + N(I, J)
  110       CONTINUE
  120    CONTINUE
         DO 130 J = 1, 32
            DO 130 I = 1, 32
               L(I, J) = N(I, J)
  130    CONTINUE
  140 CONTINUE
      WRITE (*, 900) LIVE
  900 FORMAT (1X, 3I10)
      END
