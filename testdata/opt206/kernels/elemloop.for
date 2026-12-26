      PROGRAM ELEMLOOP
C     One element of an array used on every iteration of a loop that
C     doesn't change its subscripts: a matrix product whose sum is the
C     inner loop's one element, the same through dummy arguments, sums
C     and largest values by column, counts by bucket in short loops,
C     elements of an array in COMMON, and REAL*8 sums into an element.
      INTEGER N
      PARAMETER (N = 36)
      REAL A(N,N), B(N,N), C(N,N), D(N,N)
      INTEGER G(60,50), S(50), M(50), CNT(0:15)
      INTEGER I, J, K, L, T, U
      DOUBLE PRECISION V(120), W(120), R(8)
      INTEGER TOT(4)
      COMMON /SUMS/ TOT
C
      DO 20 J = 1, N
         DO 10 I = 1, N
            A(I,J) = MOD(I*J, 7) - 3
            B(I,J) = MOD(I + 2*J, 5) - 2
            C(I,J) = 0.0
            D(I,J) = 1.0
   10    CONTINUE
   20 CONTINUE
      DO 50 J = 1, N
         DO 40 I = 1, N
            DO 30 K = 1, N
               C(I,J) = C(I,J) + A(I,K)*B(K,J)
   30       CONTINUE
   40    CONTINUE
   50 CONTINUE
      CALL MUL(A, B, D, N)
      T = 0
      U = 0
      DO 70 J = 1, N
         DO 60 I = 1, N
            T = T + INT(C(I,J))*(MOD(I + J, 3) + 1)
            U = U + INT(D(I,J))*(MOD(I*J, 4) + 1)
   60    CONTINUE
   70 CONTINUE
      WRITE (*, 900) T, U
C
      DO 90 J = 1, 50
         DO 80 I = 1, 60
            G(I,J) = MOD(I*37 + J*J*11, 1009)
   80    CONTINUE
   90 CONTINUE
      T = 0
      U = 0
      DO 130 L = 1, 12
         DO 110 J = 1, 50
            S(J) = L
            M(J) = -1
            DO 100 I = 1, 60
               S(J) = S(J) + G(I,J)
               IF (G(I,J) .GT. M(J) .AND. MOD(I + L, 4) .NE. 0)
     1            M(J) = G(I,J)
  100       CONTINUE
  110    CONTINUE
         DO 120 J = 1, 50
            T = T + S(J)*MOD(J, 3)
            U = U + M(J)
  120    CONTINUE
  130 CONTINUE
      WRITE (*, 900) T, U
C
      DO 140 K = 0, 15
         CNT(K) = 0
  140 CONTINUE
      DO 160 I = 1, 9000
         K = MOD(I*7, 16)
         DO 150 J = 1, MOD(I, 5) + 1
            CNT(K) = CNT(K) + J
  150    CONTINUE
  160 CONTINUE
      T = 0
      DO 170 K = 0, 15
         T = T + CNT(K)*(K + 1)
  170 CONTINUE
      WRITE (*, 900) T, CNT(0), CNT(15)
C
      DO 180 I = 1, 4
         TOT(I) = 0
  180 CONTINUE
      DO 190 I = 1, 20000
         TOT(1) = TOT(1) + MOD(I, 11)
         IF (MOD(I, 3) .EQ. 0) TOT(2) = TOT(2) + 1
         IF (MOD(I*3, 977) .GT. TOT(3)) TOT(3) = MOD(I*3, 977)
  190 CONTINUE
      CALL TALLY(1500)
      WRITE (*, 900) TOT
C
      DO 200 I = 1, 120
         V(I) = I
         W(I) = MOD(I, 9) - 4
  200 CONTINUE
      DO 210 J = 1, 8
         R(J) = 0.0D0
  210 CONTINUE
      DO 240 L = 1, 30
         DO 230 J = 1, 8
            DO 220 I = 1, 120
               R(J) = R(J) + V(I)*W(I)*J
  220       CONTINUE
  230    CONTINUE
  240 CONTINUE
      WRITE (*, 900) INT(R(1)), INT(R(8))
  900 FORMAT (1X, 4I12)
      END
      SUBROUTINE MUL(A, B, C, N)
C     The product added into C, the arrays dummy arguments.
      INTEGER N, I, J, K
      REAL A(N,N), B(N,N), C(N,N)
      DO 30 J = 1, N
         DO 20 I = 1, N
            DO 10 K = 1, N
               C(I,J) = C(I,J) + A(I,K)*B(K,J)
   10       CONTINUE
   20    CONTINUE
   30 CONTINUE
      END
      SUBROUTINE TALLY(LIMIT)
C     The fourth total, by a loop that stops early.
      INTEGER LIMIT, I, TOT(4)
      COMMON /SUMS/ TOT
      DO 10 I = 1, 100000
         TOT(4) = TOT(4) + I
         IF (I .GE. LIMIT) GO TO 20
   10 CONTINUE
   20 TOT(4) = TOT(4) - 1
      END
