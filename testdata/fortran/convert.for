C CONVERT - unformatted files in other machines' forms (OPEN's CONVERT=,
C the HP Fortran manual's 12.6.9; Phase 114): each of the nine conversions
C writing the same three values, the record's bytes read back through a
C unit with none, and the values read back through one with the same;
C every kind of item in one big-endian record; FOR$CONVERTnnn naming a
C unit's conversion over OPEN's, for a unit OPENed and one opened by its
C first WRITE, and a value that isn't a conversion; a value with no form
C in the file (FOR$_FLOCONFAI) on reading and on writing; a /G_FLOATING
C unit's REAL*8 written as D; direct access and an indexed file's key.
C Each IOSTAT is the number VMS's FORTRAN run-time library gave in
C testdata/for114's runs.
      PROGRAM CONVRT
      CHARACTER*13 CONV(9), ANSWER
      BYTE B(48)
      INTEGER I, J, N, IOS, BAD, ONE, INF
      INTEGER LIB$SET_LOGICAL, LIB$DELETE_LOGICAL
      REAL X, Y, RESOP
      DOUBLE PRECISION D
      EQUIVALENCE (BAD, RESOP)
      DATA CONV /'LITTLE_ENDIAN', 'BIG_ENDIAN', 'CRAY', 'IBM', 'VAXD',
     1 'VAXG', 'FDX', 'FGX', 'NATIVE'/
C
C REAL 1.5, DOUBLE PRECISION 1.5 (D_floating), and INTEGER 1, written
C under each conversion: IEEE in either byte order, CRAY's and IBM's forms
C big-endian, a D value as G under VAXG and FGX. What the manual leaves
C out goes as it is: REAL under CRAY, D under VAXD and FDX (which change
C only G). Each record is read back as bytes, then as the values.
C
      DO 10 I = 1, 9
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT=CONV(I))
      WRITE (1) 1.5, 1.5D0, 1
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED')
      READ (1) (B(J), J = 1, 16)
      WRITE (6, '(1X,A13,16Z3.2)') CONV(I), (B(J), J = 1, 16)
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED',
     1 CONVERT=CONV(I))
      READ (1) X, D, N
      IF (X .NE. 1.5 .OR. D .NE. 1.5D0 .OR. N .NE. 1)
     1 WRITE (6, *) 'READ BACK', X, D, N
      CLOSE (1, DISPOSE='DELETE')
   10 CONTINUE
C
C Every kind of item under BIG_ENDIAN.
C
      CALL KINDS
C
C 0.1 has no exact form anywhere, and IBM's hexadecimal digits keep fewer
C of its bits than F does: the value read back is the nearest IBM value.
C
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='IBM')
      WRITE (1) 0.1, 0.1D0
      REWIND 1
      READ (1) X, D
      WRITE (6, '(1X,A,2L2)') 'IBM 0.1', X .EQ. 0.1, D .EQ. 0.1D0
      WRITE (6, '(1X,A,Z9.8)') 'F', X
      CLOSE (1, DISPOSE='DELETE')
C
C FOR$CONVERT020 wins over the OPEN's CONVERT=, and INQUIRE answers it.
C FOR$CONVERT021 gives unit 21, which no OPEN opens, its conversion.
C
      IOS = LIB$SET_LOGICAL('FOR$CONVERT020', 'BIG_ENDIAN')
      OPEN (20, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='LITTLE_ENDIAN')
      INQUIRE (20, CONVERT=ANSWER)
      WRITE (20) 1
      CLOSE (20)
      OPEN (20, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED')
      READ (20) (B(J), J = 1, 4)
      WRITE (6, '(1X,A,1X,A,4Z3.2)') 'UNIT 20', ANSWER, (B(J), J = 1, 4)
      CLOSE (20, DISPOSE='DELETE')
      IOS = LIB$SET_LOGICAL('FOR$CONVERT021', 'ibm')
      WRITE (21) 1.5
      INQUIRE (21, CONVERT=ANSWER)
      CLOSE (21)
      OPEN (21, STATUS='OLD', FORM='UNFORMATTED')
      READ (21) (B(J), J = 1, 4)
      WRITE (6, '(1X,A,1X,A,4Z3.2)') 'UNIT 21', ANSWER, (B(J), J = 1, 4)
      CLOSE (21, DISPOSE='DELETE')
      IOS = LIB$DELETE_LOGICAL('FOR$CONVERT021')
C
C A name that isn't a conversion fails the OPEN, even with a good
C CONVERT=: FOR$_KEYVALERR.
C
      IOS = LIB$SET_LOGICAL('FOR$CONVERT020', 'BIG')
      OPEN (20, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='BIG_ENDIAN', IOSTAT=IOS)
      WRITE (6, '(1X,A,I3)') 'BIG', IOS
      IOS = LIB$DELETE_LOGICAL('FOR$CONVERT020')
C
C A record holding 1.5 and an infinity in IEEE S, big-endian, made by
C writing their bytes as integers: reading it under BIG_ENDIAN fails at
C the infinity (FOR$_FLOCONFAI). X has its converted value, Y F's reserved
C operand, and the record is used: the next READ is the end.
C
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED')
      ONE = 'C03F'X
      INF = '807F'X
      WRITE (1) ONE, INF
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED',
     1 CONVERT='BIG_ENDIAN')
      Y = 0.0
      READ (1, IOSTAT=IOS) X, Y
      WRITE (6, '(1X,A,I3,F5.1,Z9.8)') 'INFINITY', IOS, X, Y
      READ (1, IOSTAT=IOS) X
      WRITE (6, '(1X,A,I3)') 'NEXT', IOS
      CLOSE (1, DISPOSE='DELETE')
C
C Writing F's reserved operand fails the same way, and writes no record.
C
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='LITTLE_ENDIAN')
      BAD = '8000'X
      WRITE (1, IOSTAT=IOS) 2.0, RESOP
      WRITE (6, '(1X,A,I3)') 'RESERVED', IOS
      WRITE (1) 3.0
      REWIND 1
      READ (1) X
      WRITE (6, '(1X,A,F5.1)') 'FIRST RECORD', X
      CLOSE (1, DISPOSE='DELETE')
C
      CALL GUNIT
      CALL DIRECT
      CALL KEYED
      END
C
C KINDS writes every kind of item under BIG_ENDIAN, then reads the record
C back as bytes: each integer and logical with its bytes the other way
C round, a BYTE and text as they are, REAL*4 and COMPLEX*8 in IEEE S,
C REAL*8 in T, REAL*16 in X, and each element of an array in turn.
C
      SUBROUTINE KINDS
      INTEGER*2 H, HS(3)
      LOGICAL*2 L
      BYTE B(48), K
      REAL*16 Q
      COMPLEX C
      DOUBLE PRECISION D
      INTEGER J
      DATA HS /1, 2, 3/
      H = 258
      L = .TRUE.
      K = 5
      Q = 1.5Q0
      C = (1.0, -0.5)
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='BIG_ENDIAN')
      WRITE (1) H, -2, L, K, HS, 'AB'
      WRITE (1) C, -2.25D0, Q
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED')
      READ (1) (B(J), J = 1, 17)
      WRITE (6, '(1X,A,17Z3.2)') 'INTEGERS', (B(J), J = 1, 17)
      READ (1) (B(J), J = 1, 32)
      WRITE (6, '(1X,A,8Z3.2)') 'COMPLEX', (B(J), J = 1, 8)
      WRITE (6, '(1X,A,8Z3.2)') 'REAL*8', (B(J), J = 9, 16)
      WRITE (6, '(1X,A,16Z3.2)') 'REAL*16', (B(J), J = 17, 32)
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED',
     1 CONVERT='BIG_ENDIAN')
      READ (1)
      READ (1) C, D, Q
      WRITE (6, '(1X,A,2F6.2,F6.2,F6.2)') 'READ BACK', C, D, Q
      CLOSE (1, DISPOSE='DELETE')
      END
C
C GUNIT's REAL*8 is G_floating: VAXD writes it as D, and IBM can't hold
C 1D300 (FOR$_FLOCONFAI, though the routine had IBM's largest to give).
C
      OPTIONS /G_FLOATING
      SUBROUTINE GUNIT
      BYTE B(8)
      INTEGER J, IOS
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='VAXD')
      WRITE (1) 1.5D0
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED')
      READ (1) B
      WRITE (6, '(1X,A,8Z3.2)') 'G AS D', B
      CLOSE (1, DISPOSE='DELETE')
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 CONVERT='IBM')
      WRITE (1, IOSTAT=IOS) 1D300
      WRITE (6, '(1X,A,I3)') 'TOO BIG FOR IBM', IOS
      CLOSE (1, DISPOSE='DELETE')
      END
C
C DIRECT converts each record as a sequential WRITE would; a record never
C written reads as zeros, which are zeros in every form.
C
      SUBROUTINE DIRECT
      BYTE B(8)
      INTEGER J, N
      REAL X
      OPEN (1, FILE='CV.DAT', STATUS='NEW', FORM='UNFORMATTED',
     1 ACCESS='DIRECT', RECL=2, CONVERT='CRAY')
      WRITE (1, REC=3) 7
      WRITE (1, REC=1) 9
      READ (1, REC=2) N, X
      WRITE (6, '(1X,A,I3,F5.1)') 'RECORD 2', N, X
      READ (1, REC=3) N
      WRITE (6, '(1X,A,I3)') 'RECORD 3', N
      CLOSE (1)
      OPEN (1, FILE='CV.DAT', STATUS='OLD', FORM='UNFORMATTED',
     1 ACCESS='DIRECT', RECL=2)
      READ (1, REC=1) B
      WRITE (6, '(1X,A,8Z3.2)') 'BYTES', B
      CLOSE (1, DISPOSE='DELETE')
      END
C
C KEYED: an indexed file's integer key is written big-endian like the rest
C of the record, but a keyed READ's value goes to RMS as the program holds
C it. So the record whose key was 256 is found by 65536, whose bytes are
C 256's reversed, and KEY=256 finds nothing (FOR$_ATTACCNON).
C
      SUBROUTINE KEYED
      INTEGER KEY, N, IOS
      OPEN (1, FILE='CV.IDX', STATUS='NEW', FORM='UNFORMATTED',
     1 ORGANIZATION='INDEXED', ACCESS='KEYED', RECORDTYPE='FIXED',
     2 RECL=2, KEY=(1:4:INTEGER), CONVERT='BIG_ENDIAN')
      WRITE (1) 1, 10
      WRITE (1) 256, 20
      READ (1, KEY=65536) KEY, N
      WRITE (6, '(1X,A,2I5)') 'KEY 65536', KEY, N
      READ (1, KEY=256, IOSTAT=IOS) KEY, N
      WRITE (6, '(1X,A,I5)') 'KEY 256', IOS
      CLOSE (1, DISPOSE='DELETE')
      END
