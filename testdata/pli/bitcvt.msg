%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(1) value is converted to BIT(10) by the assignment
  at line 11 of DUA1:[000000]BITCVT.PLI;1
      W = 1;
          ^
%PLIG-W-ASSIGNCVT, this FIXED DECIMAL(2) value is converted to BIT(4) by the assignment
  at line 13 of DUA1:[000000]BITCVT.PLI;1
      B = 10;
          ^
%PLIG-W-ASSIGNCVT, this FIXED BINARY(15) value is converted to BIT(20) by the assignment
  at line 16 of DUA1:[000000]BITCVT.PLI;1
      V = K;
          ^
%PLIG-W-ASSIGNCVT, this FLOAT BINARY(24) value is converted to BIT(24) by the assignment
  at line 19 of DUA1:[000000]BITCVT.PLI;1
      Y = X;
          ^
%PLIG-W-ASSIGNCVT, this BIT(4) value is converted to FIXED BINARY(15) by the assignment
  at line 23 of DUA1:[000000]BITCVT.PLI;1
      K = B;
          ^
%PLIG-W-ASSIGNCVT, this BIT(4) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 24 of DUA1:[000000]BITCVT.PLI;1
      D = B;
          ^
%PLIG-W-ASSIGNCVT, this BIT(4) value is converted to FLOAT DECIMAL(6) by the assignment
  at line 25 of DUA1:[000000]BITCVT.PLI;1
      F = B;
          ^
%PLIG-W-ASSIGNCVT, this BIT(40) value is converted to FIXED BINARY(15) by the assignment
  at line 28 of DUA1:[000000]BITCVT.PLI;1
      K = L;
          ^
%PLIG-W-NOTARITH, this BIT(4) value is converted to FIXED BINARY(31) as an operand of +
  at line 30 of DUA1:[000000]BITCVT.PLI;1
      K = B + 1;
          ^
%PLIG-W-ASSIGNCVT, this BIT(4) value is converted to CHARACTER(6) by the assignment
  at line 33 of DUA1:[000000]BITCVT.PLI;1
      C = B;
          ^
%PLIG-W-ASSIGNCVT, this CHARACTER(4) value is converted to BIT(4) by the assignment
  at line 36 of DUA1:[000000]BITCVT.PLI;1
      B = S;
          ^
%PLIG-W-NOTBIT, this FIXED BINARY(15) value is converted to a bit string for IF's test
  at line 42 of DUA1:[000000]BITCVT.PLI;1
      IF K THEN PUT SKIP LIST('wrong');
         ^
%PLIG-W-NOTBIT, this FIXED BINARY(15) value is converted to a bit string for IF's test
  at line 44 of DUA1:[000000]BITCVT.PLI;1
      IF K THEN PUT SKIP LIST('three is true');
         ^
%PLIG-W-NOTBIT, this CHARACTER(4) value is converted to a bit string for IF's test
  at line 46 of DUA1:[000000]BITCVT.PLI;1
      IF S THEN PUT SKIP LIST('wrong');
         ^
%PLIG-W-NOTBIT, this CHARACTER(4) value is converted to a bit string as ^'s operand
  at line 47 of DUA1:[000000]BITCVT.PLI;1
      IF ^S THEN PUT SKIP LIST('not 0000 is true');
          ^
%PLIG-W-ASSIGNCVT, this BIT(4) value is converted to FIXED BINARY(15) by the assignment
  at line 51 of DUA1:[000000]BITCVT.PLI;1
      B, K = '1100'B;
             ^
%PLIG-W-ASSIGNCVT, this CHARACTER(4) value is converted to BIT(4) by the assignment
  at line 53 of DUA1:[000000]BITCVT.PLI;1
      S, B = '0110';
             ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 17 warning(s), 0 informational message(s)
