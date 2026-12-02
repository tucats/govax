%PLIG-W-ASSIGNCVT, this COMPLEX FIXED DECIMAL(2,1) value is converted to CHARACTER(40) VARYING by the assignment
  at line 11 of DUA1:[000000]CPLXTEXT.PLI;1
      C = D;  PUT SKIP LIST('"' || C || '"');
          ^
%PLIG-W-ASSIGNCVT, this COMPLEX FLOAT DECIMAL(5) value is converted to CHARACTER(40) VARYING by the assignment
  at line 13 of DUA1:[000000]CPLXTEXT.PLI;1
      C = Z;  PUT SKIP LIST('"' || C || '"');
          ^
%PLIG-W-ASSIGNCVT, this COMPLEX FIXED BINARY(15) value is converted to CHARACTER(40) VARYING by the assignment
  at line 15 of DUA1:[000000]CPLXTEXT.PLI;1
      C = K;  PUT SKIP LIST('"' || C || '"');
          ^
%PLIG-W-ASSIGNCVT, this COMPLEX FIXED DECIMAL(3,1) value is converted to CHARACTER(40) VARYING by the assignment
  at line 16 of DUA1:[000000]CPLXTEXT.PLI;1
      C = 1.2-0.3I;  PUT SKIP LIST('"' || C || '"');
          ^
%PLIG-W-ASSIGNCVT, this COMPLEX FIXED DECIMAL(2,1) value is converted to CHARACTER(12) by the assignment
  at line 17 of DUA1:[000000]CPLXTEXT.PLI;1
      S = D;  PUT SKIP LIST('"' || S || '"');
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to COMPLEX FLOAT DECIMAL(5) by the assignment
  at line 20 of DUA1:[000000]CPLXTEXT.PLI;1
      Z = C;  PUT SKIP LIST(REAL(Z), IMAG(Z));
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to COMPLEX FLOAT DECIMAL(5) by the assignment
  at line 22 of DUA1:[000000]CPLXTEXT.PLI;1
      Z = C;  PUT SKIP LIST(REAL(Z), IMAG(Z));
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to COMPLEX FLOAT DECIMAL(5) by the assignment
  at line 24 of DUA1:[000000]CPLXTEXT.PLI;1
      Z = C;  PUT SKIP LIST(REAL(Z), IMAG(Z));
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to COMPLEX FLOAT DECIMAL(5) by the assignment
  at line 26 of DUA1:[000000]CPLXTEXT.PLI;1
      Z = C;  PUT SKIP LIST(REAL(Z), IMAG(Z));
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(6) value is converted to COMPLEX FLOAT DECIMAL(5) by the assignment
  at line 27 of DUA1:[000000]CPLXTEXT.PLI;1
      Z = '1.5+2I';  PUT SKIP LIST(REAL(Z), IMAG(Z));
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to COMPLEX FIXED DECIMAL(2,1) by the assignment
  at line 29 of DUA1:[000000]CPLXTEXT.PLI;1
      D = C;  PUT SKIP LIST(REAL(D), IMAG(D));
          ^
%PLIG-W-ASSIGNCVT, this FIXED BINARY(15) value is converted to BIT(8) by the assignment
  at line 32 of DUA1:[000000]CPLXTEXT.PLI;1
      B = K;  PUT SKIP LIST(B);
          ^
%PLIG-W-ASSIGNCVT, this BIT(8) value is converted to FIXED BINARY(15) by the assignment
  at line 34 of DUA1:[000000]CPLXTEXT.PLI;1
      K = B;  PUT SKIP LIST(REAL(K), IMAG(K));
          ^
%PLIG-W-ASSIGNCVT, this COMPLEX FIXED DECIMAL(2,1) value is converted to CHARACTER(40) VARYING by the assignment
  at line 36 of DUA1:[000000]CPLXTEXT.PLI;1
      C, Z = D;  PUT SKIP LIST('"' || C || '"', REAL(Z), IMAG(Z));
             ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to FLOAT DECIMAL(5) by the assignment
  at line 39 of DUA1:[000000]CPLXTEXT.PLI;1
      R = C;  PUT SKIP LIST(R);
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to FLOAT DECIMAL(5) by the assignment
  at line 41 of DUA1:[000000]CPLXTEXT.PLI;1
      R = C;  PUT SKIP LIST(R);
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(40) VARYING value is converted to FLOAT DECIMAL(5) by the assignment
  at line 43 of DUA1:[000000]CPLXTEXT.PLI;1
      R = C;  PUT SKIP LIST(R);
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(6) value is converted to FLOAT DECIMAL(5) by the assignment
  at line 44 of DUA1:[000000]CPLXTEXT.PLI;1
      R = '4.5-1I';  PUT SKIP LIST(R);
          ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 18 warning(s), 0 informational message(s)
