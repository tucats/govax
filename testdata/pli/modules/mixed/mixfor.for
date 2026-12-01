C     FORTRAN routines MIXED.PLI calls.
C
C     ISUM: the sum of an array's first N elements.
      INTEGER FUNCTION ISUM(A, N)
      INTEGER N, A(N), I
      ISUM = 0
      DO 10 I = 1, N
         ISUM = ISUM + A(I)
   10 CONTINUE
      RETURN
      END
C
C     AVG: the mean of an array's first N elements.
      REAL FUNCTION AVG(A, N)
      INTEGER N, I
      REAL A(N), S
      S = 0.0
      DO 10 I = 1, N
         S = S + A(I)
   10 CONTINUE
      AVG = S / N
      RETURN
      END
C
C     FCALL: calls the routine it is given with N, then with N + 1.
      SUBROUTINE FCALL(F, N)
      EXTERNAL F
      INTEGER N
      CALL F(N)
      CALL F(N + 1)
      RETURN
      END
C
C     LENSTR: its string argument's length.
      INTEGER FUNCTION LENSTR(S)
      CHARACTER*(*) S
      LENSTR = LEN(S)
      RETURN
      END
