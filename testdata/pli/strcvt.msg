%PLIG-W-INITCVT, this INITIAL value, FIXED DECIMAL(2), is converted to CHARACTER(6)
  at line 10 of DUA1:[000000]STRCVT.PLI;1
      DECLARE T CHARACTER(6) STATIC INITIAL(42);
                                            ^
%PLIG-W-INITCVT, this INITIAL value, CHARACTER(5), is converted to FIXED DECIMAL(4,1)
  at line 11 of DUA1:[000000]STRCVT.PLI;1
      DECLARE G FIXED DECIMAL(4,1) INITIAL('12.25');
                                           ^
%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(7,5) value is converted to CHARACTER(12) by the assignment
  at line 16 of DUA1:[000000]STRCVT.PLI;1
      C = D;
          ^
%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(5,2) value is converted to CHARACTER(20) VARYING by the assignment
  at line 32 of DUA1:[000000]STRCVT.PLI;1
      V = F;
          ^
%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(1) value is converted to CHARACTER(12) by the assignment
  at line 34 of DUA1:[000000]STRCVT.PLI;1
      C = 5;
          ^
%PLIG-W-ASSIGNCVT, this FLOAT DECIMAL(2) value is converted to CHARACTER(12) by the assignment
  at line 36 of DUA1:[000000]STRCVT.PLI;1
      C = -1.5E1;
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(8) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 40 of DUA1:[000000]STRCVT.PLI;1
      F = ' -1.5E1 ';
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(7) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 42 of DUA1:[000000]STRCVT.PLI;1
      F = '3.14159';
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(0) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 44 of DUA1:[000000]STRCVT.PLI;1
      F = '';
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(8) value is converted to FIXED BINARY(31) by the assignment
  at line 46 of DUA1:[000000]STRCVT.PLI;1
      K = '  +123  ';
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(3) value is converted to FIXED BINARY(15,4) by the assignment
  at line 48 of DUA1:[000000]STRCVT.PLI;1
      B = '1.7';
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(3) value is converted to FLOAT BINARY(24) by the assignment
  at line 50 of DUA1:[000000]STRCVT.PLI;1
      Y = '0.1';
          ^
%PLIG-W-NOTARITH, this CHARACTER(4) value is converted to FIXED DECIMAL(31) as an operand of +
  at line 53 of DUA1:[000000]STRCVT.PLI;1
      K = S + 1;
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(4) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 54 of DUA1:[000000]STRCVT.PLI;1
      F = S;
          ^
%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(1) value is converted to CHARACTER(12) by the assignment
  at line 56 of DUA1:[000000]STRCVT.PLI;1
      C, K = 7;
             ^
%PLIG-W-ASSIGNCVT, this CHARACTER(3) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 58 of DUA1:[000000]STRCVT.PLI;1
      S, F = '2.5';
             ^
%PLIG-W-ASSIGNCVT, this FLOAT BINARY(31) value is converted to CHARACTER(20) VARYING by the assignment
  at line 60 of DUA1:[000000]STRCVT.PLI;1
      V = 1E-3 * K;
          ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 17 warning(s), 0 informational message(s)
