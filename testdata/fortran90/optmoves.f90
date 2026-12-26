! Block moves under the optimizer (docs/planning/PHASE-206 - FORTRAN
! performance.md, subtask 3): a function's value of a derived type built
! where it is assigned, and records and strings moved a quadword at a time.
! Each case is one where doing so blindly would print something else: a
! function that reads, while it builds its value, the very variable the
! value is assigned to (as its argument, a module's variable, a pointer's
! target, its host's variable, a recursive unit's static variable), and
! moves whose two places overlap in part.
module optmoves_m
  implicit none

  type pair
    integer :: a(4)
  end type pair

  type(pair) :: shared
  type(pair), pointer :: gp

contains

  ! SWAPPED is P with its halves exchanged. It stores its first half before
  ! it reads P's first half, so it must not be building its value in P.
  function swapped(p) result(r)
    type(pair), intent(in) :: p
    type(pair) :: r

    r%a(1) = p%a(3)
    r%a(2) = p%a(4)
    r%a(3) = p%a(1)
    r%a(4) = p%a(2)
  end function swapped

  ! FROM_SHARED is the module's SHARED turned by one place, plus K.
  function from_shared(k) result(r)
    integer, intent(in) :: k
    type(pair) :: r

    r%a(1) = shared%a(4) + k
    r%a(2) = shared%a(1) + k
    r%a(3) = shared%a(2) + k
    r%a(4) = shared%a(3) + k
  end function from_shared

  ! THROUGH_POINTER is what GP points at, turned by one place.
  function through_pointer() result(r)
    type(pair) :: r

    r%a(1) = gp%a(4)
    r%a(2) = gp%a(1)
    r%a(3) = gp%a(2)
    r%a(4) = gp%a(3)
  end function through_pointer

  ! TWICE exchanges P's halves twice, the second time from its own value.
  function twice(p) result(r)
    type(pair), intent(in) :: p
    type(pair) :: r

    r = swapped(p)
    r = swapped(r)
    r%a(4) = r%a(4) + 100
  end function twice

  ! DEEP's static KEPT is assigned the value of DEEP itself, which reads
  ! KEPT while it builds that value.
  recursive function deep(n) result(r)
    integer, intent(in) :: n
    type(pair) :: r
    type(pair), save :: kept = pair((/ 1, 2, 3, 4 /))

    if (n == 0) then
      r%a(1) = kept%a(2)
      r%a(2) = kept%a(1) + 1
      r%a(3) = kept%a(4)
      r%a(4) = kept%a(3) + 1
    else
      kept = deep(n - 1)
      r = kept
    end if
  end function deep

  ! PUT assigns a function's value to a dummy argument.
  subroutine put(d, s)
    type(pair), intent(out) :: d
    type(pair), intent(in) :: s

    d = swapped(s)
  end subroutine put

end module optmoves_m

program optmoves
  use optmoves_m
  implicit none

  structure /inner/
    integer two(4)
  end structure
  structure /laid/
    union
      map
        record /inner/ s1
        integer pad
      end map
      map
        integer skip
        record /inner/ s2
      end map
    end union
  end structure

  type(pair) :: x, y, arr(3), h
  type(pair), target :: t
  record /laid/ r, ra(2)
  character(len=20) :: c
  character(len=12) :: w1, w2
  integer :: i, j, k

  ! A function's value built in the variable: its argument is another one.
  y = pair((/ 1, 2, 3, 4 /))
  x = swapped(y)
  write (*, 900) 'another', x%a

  ! The variable is the function's own argument.
  x = swapped(x)
  write (*, 900) 'itself', x%a

  ! The variable is the module's, which the function reads.
  shared = pair((/ 10, 20, 30, 40 /))
  shared = from_shared(1)
  write (*, 900) 'module', shared%a

  ! The variable is a pointer's target, which the function reads.
  t = pair((/ 5, 6, 7, 8 /))
  gp => t
  t = through_pointer()
  write (*, 900) 'target', t%a

  ! The variable is the host's, which an internal function reads.
  h = pair((/ 2, 4, 6, 8 /))
  h = inner_turn(3)
  write (*, 900) 'host', h%a

  ! Elements: another element's, then (I and J being equal) its own.
  do i = 1, 3
    arr(i) = pair((/ i, i * 2, i * 3, i * 4 /))
  end do
  i = 1
  j = 3
  arr(i) = swapped(arr(j))
  j = 1
  arr(i) = swapped(arr(j))
  write (*, 900) 'elements', arr(1)%a

  ! A function's value from its own value, a static variable in a
  ! recursive function, and a dummy argument.
  x = twice(y)
  write (*, 900) 'twice', x%a
  x = deep(1)
  x = deep(2)
  write (*, 900) 'deep', x%a
  call put(x, y)
  write (*, 900) 'dummy', x%a

  ! Records moved: two variables, two elements, an element onto itself.
  x = y
  arr(2) = arr(3)
  k = 2
  arr(k) = arr(k)
  write (*, 900) 'records', x%a, arr(2)%a

  ! A union's fields, laid over each other one integer apart: moved up,
  ! where the last part read is one the first part stored.
  r%s1%two = (/ 1, 2, 3, 4 /)
  r%s2%two(4) = 5
  r%s2 = r%s1
  write (*, 900) 'union', r%s1%two, r%s2%two(4)
  do i = 1, 2
    ra(i)%s1%two = (/ 10 * i + 1, 10 * i + 2, 10 * i + 3, 10 * i + 4 /)
    ra(i)%s2%two(4) = 10 * i + 5
  end do
  i = 2
  j = 2
  ra(i)%s2 = ra(j)%s1
  j = 1
  ra(j)%s2 = ra(i)%s1
  write (*, 900) 'unions', ra(1)%s1%two, ra(1)%s2%two(4), ra(2)%s1%two, ra(2)%s2%two(4)

  ! Strings: one moved up over itself, one moved down, two that are apart.
  c = 'ABCDEFGHIJKLMNOPQRST'
  c(4:15) = c(1:12)
  write (*, 910) c
  c = 'ABCDEFGHIJKLMNOPQRST'
  c(1:12) = c(4:15)
  write (*, 910) c
  w1 = 'twelve chars'
  w2 = w1
  c(9:20) = w2
  write (*, 910) c

900 format (1x, a, 10i4)
910 format (1x, a)

contains

  ! INNER_TURN is the host's H turned by one place, plus K.
  function inner_turn(k) result(r)
    integer, intent(in) :: k
    type(pair) :: r

    r%a(1) = h%a(4) + k
    r%a(2) = h%a(1) + k
    r%a(3) = h%a(2) + k
    r%a(4) = h%a(3) + k
  end function inner_turn

end program optmoves
