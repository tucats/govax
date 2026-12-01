C     FORTRAN routines STARARGS.PLI calls.
C
C     SUM: the sum of an array's first N elements (the User's Guide's
C     14.3.3), the array by reference.
      REAL FUNCTION SUM(A, N)
      INTEGER N, I
      REAL A(N)
      SUM = 0.0
      DO 10 I = 1, N
         SUM = SUM + A(I)
   10 CONTINUE
      RETURN
      END
C
C     FTNCALL: an array, stored by columns, given to PL/I's SHOWPL by a
C     class A descriptor. IA(I,J) is 10*I + J.
      SUBROUTINE FTNCALL
      INTEGER IA(2:3,4), I, J
      DO 20 J = 1, 4
         DO 10 I = 2, 3
            IA(I,J) = 10*I + J
   10    CONTINUE
   20 CONTINUE
      CALL SHOWPL(%DESCR(IA))
      RETURN
      END
