! Recursion: every variable of a recursive procedure is in its frame on the
! stack. Fibonacci's numbers the slow way, a quicksort of 800 keys, and
! the moves of a tower of twelve rings.
program recurs
  implicit none
  integer :: keys(800), i, seed, check, moves

  write (*, '(1x, a, i10)') 'fib   ', fib(21)

  seed = 4711
  do i = 1, 800
    seed = mod(seed * 1103 + 12345, 32749)
    keys(i) = seed
  end do
  call quick(keys, 1, 800)
  check = 0
  do i = 2, 800
    if (keys(i - 1) > keys(i)) check = check + 1000000
    check = mod(check * 3 + keys(i), 99991)
  end do
  write (*, '(1x, a, 3i10)') 'sorted', check, keys(1), keys(800)

  moves = 0
  call hanoi(12, 1, 3, 2, moves)
  write (*, '(1x, a, i10)') 'moves ', moves

contains

  recursive function fib(n) result(f)
    integer, intent(in) :: n
    integer :: f

    if (n < 2) then
      f = n
    else
      f = fib(n - 1) + fib(n - 2)
    end if
  end function fib

  recursive subroutine quick(a, lo, hi)
    integer, intent(inout) :: a(:)
    integer, intent(in) :: lo, hi
    integer :: i, j, pivot, t

    if (lo >= hi) return
    pivot = a((lo + hi) / 2)
    i = lo
    j = hi
    do
      do while (a(i) < pivot)
        i = i + 1
      end do
      do while (a(j) > pivot)
        j = j - 1
      end do
      if (i <= j) then
        t = a(i)
        a(i) = a(j)
        a(j) = t
        i = i + 1
        j = j - 1
      end if
      if (i > j) exit
    end do
    call quick(a, lo, j)
    call quick(a, i, hi)
  end subroutine quick

  recursive subroutine hanoi(n, from, to, via, count)
    integer, intent(in) :: n, from, to, via
    integer, intent(inout) :: count

    if (n == 0) return
    call hanoi(n - 1, from, via, to, count)
    count = count + 1
    call hanoi(n - 1, via, to, from, count)
  end subroutine hanoi

end program recurs
