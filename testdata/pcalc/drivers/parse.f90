! PARSE: fcalc's modules FCLEXER and FCTREE on lines of every kind of
! token, operator, and error: each line's tokens, then its tree (or its
! error), a copy of the tree, and the nodes left in use once both are
! freed. PCALC's twin, parse.pli, must print the same lines.
program drvparse
  use fckinds
  use fcmessages
  use fcvalues
  use fclexer
  use fctree
  implicit none
  integer, parameter :: n = 55
  type(token) :: tokens(line_length + 1)
  type(node), pointer :: p, q
  integer :: i, k, count
  character(len=300) :: line
  integer :: length

  digits = 15
  number_format = f_scientific
  do i = 1, n
    call line_of(i, line, length)
    call say('line ' // line(:length))
    call tokenize(line(:length), tokens, count)
    if (failed()) then
      call report()
    else
      do k = 1, count
        call show_token(tokens(k))
      end do
    end if
    call clear_error()
    call scan_line(line(:length))
    p => parse_expression()
    if (failed()) then
      call report()
    else
      if (.not. at_end()) call say('extra at column ' // trim(int_text(current_column())))
      call dump(p, 0)
      q => copy_tree(p)
      call dump(q, 0)
      call free_tree(q)
    end if
    call free_tree(p)
    call say('nodes ' // trim(int_text(nodes_in_use())))
  end do

contains

  function int_text(k) result(text)
    integer, intent(in) :: k
    character(len=12) :: text

    write (text, '(I12)') k
    text = adjustl(text)
  end function int_text

  subroutine show_token(t)
    type(token), intent(in) :: t
    character(len=30) :: x

    write (x, '(ES26.16E3)') t%number
    if (t%imaginary) then
      call say('  ' // trim(int_text(t%kind)) // ' ' // trim(int_text(t%column)) // ' [' // trim(t%text) &
        // '] ' // trim(adjustl(x)) // ' i')
    else
      call say('  ' // trim(int_text(t%kind)) // ' ' // trim(int_text(t%column)) // ' [' // trim(t%text) &
        // '] ' // trim(adjustl(x)))
    end if
  end subroutine show_token

  recursive subroutine dump(p, depth)
    type(node), pointer :: p
    integer, intent(in) :: depth
    type(node), pointer :: kid

    if (.not. associated(p)) then
      call say(repeat(' ', depth) // 'null')
      return
    end if
    call say(repeat(' ', depth) // 'kind ' // trim(int_text(p%kind)) // ' op ' // trim(int_text(p%op)) // &
      ' col ' // trim(int_text(p%column)) // ' [' // trim(p%name) // '] ' // trim(format_value(p%number)))
    kid => p%kid
    do while (associated(kid))
      call dump(kid, depth + 2)
      kid => kid%next
    end do
  end subroutine dump

  subroutine line_of(i, line, length)
    integer, intent(in) :: i
    character(len=*), intent(out) :: line
    integer, intent(out) :: length

    select case (i)
    case (1)
      line = '1 + 2 * 3'
    case (2)
      line = '-2^2'
    case (3)
      line = '2^3^2'
    case (4)
      line = '2^-1'
    case (5)
      line = 'a .* b ./ c .^ d'
    case (6)
      line = 'x'' + y.'''
    case (7)
      line = '[1, 2; 3, 4]'
    case (8)
      line = 'f(1, 2:3, :, ::2, 1:, :4, 1:2:3)'
    case (9)
      line = 'not a and b or c'
    case (10)
      line = '1 <= 2 == 3'
    case (11)
      line = '1 <> 2'
    case (12)
      line = '5! mod 3'
    case (13)
      line = '0x1F + 0o17 + 0b101 + 0Xffi + 0B11'
    case (14)
      line = '1.5e-3 + .5 + 5. + 3i + 2.5E+10i'
    case (15)
      line = '1e300'
    case (16)
      line = '1e301'
    case (17)
      line = '1e-400'
    case (18)
      line = '1e-301'
    case (19)
      line = '123456789012345678901234567890'
    case (20)
      line = '0.1 + 0.2'
    case (21)
      line = '1.7976931348623157e300'
    case (22)
      line = '2.2250738585072014e-300'
    case (23)
      line = '9.99999999999999999e299'
    case (24)
      line = 'name_with$dollar + Mixed_Case'
    case (25)
      line = 'aVeryLongNameThatIsMoreThanThirtyOneCharactersLong'
    case (26)
      line = '(1 + 2'
    case (27)
      line = '1 + )'
    case (28)
      line = '[1, 2'
    case (29)
      line = '1 # 2'
    case (30)
      line = '((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((((' // &
        '(((((((((((((((((((1))))))))))))))))))))))))))))))))))))))))))))))))))))))))))))' // &
        ')))))))))))))))))))))))))))))))))))))))'
    case (31)
      line = '--------------------------------------------------------------------------------' // &
        '---------------------1'
    case (32)
      line = '0b102'
    case (33)
      line = '0x'
    case (34)
      line = '0xg'
    case (35)
      line = 'f()'
    case (36)
      line = 'mod'
    case (37)
      line = '3 \ 4'
    case (38)
      line = 'x - - y'
    case (39)
      line = '1 2'
    case (40)
      line = '  ' // achar(9) // ' 7 '
    case (41)
      line = '3ix'
    case (42)
      line = '4i'
    case (43)
      line = '1e'
    case (44)
      line = '1e+'
    case (45)
      line = '2 ** 3'
    case (46)
      line = 'a(1)(2)'
    case (47)
      line = '[1, 2, 3]'''
    case (48)
      line = '- + - 1'
    case (49)
      line = ''
    case (50)
      line = '0.000123e-2'
    case (51)
      line = '12.5e2i'
    case (52)
      line = 'f(:)'
    case (53)
      line = 'g(1:, :2)'
    case (54)
      line = '1 < 2 > 3'
    case (55)
      line = 'x >= y'
    end select
    length = len_trim(line)
  end subroutine line_of
end program drvparse
