! Pointers: a table of chains of nodes, each node allocated once, found again
! by walking its chain and comparing names a character at a time, with a
! SELECT CASE on what each name ends in.
program chains
  implicit none

  type node
    character(len=8) :: name
    integer :: uses
    type(node), pointer :: next
  end type node

  type head
    type(node), pointer :: first
  end type head

  type(head) :: table(0:30)
  type(node), pointer :: p
  character(len=8) :: w
  integer :: i, n, h, made, longest, digits, vowels, others, k

  do i = 0, 30
    nullify (table(i)%first)
  end do

  n = 17
  made = 0
  digits = 0
  vowels = 0
  others = 0
  do i = 1, 6000
    n = mod(n * 57 + 91, 211)
    w = 'SYM' // char(65 + mod(n, 26)) // char(48 + mod(n, 10))
    h = 0
    do k = 1, 8
      h = mod(h * 2 + ichar(w(k:k)), 31)
    end do
    p => table(h)%first
    do while (associated(p))
      if (p%name == w) exit
      p => p%next
    end do
    if (.not. associated(p)) then
      allocate (p)
      p%name = w
      p%uses = 0
      p%next => table(h)%first
      table(h)%first => p
      made = made + 1
    end if
    p%uses = p%uses + 1
    select case (w(4:4))
    case ('A', 'E', 'I', 'O', 'U')
      vowels = vowels + 1
    case ('B':'D', 'F':'H')
      others = others + 2
    case default
      others = others + 1
    end select
    select case (mod(n, 10))
    case (0:4)
      digits = digits + 1
    case (7, 9)
      digits = digits + 3
    end select
  end do

  longest = 0
  n = 0
  do i = 0, 30
    k = 0
    p => table(i)%first
    do while (associated(p))
      k = k + 1
      n = n + p%uses
      p => p%next
    end do
    if (k > longest) longest = k
  end do
  write (*, '(1x, a, 3i8)') 'chains', made, longest, n
  write (*, '(1x, a, 3i8)') 'cases ', vowels, others, digits
end program chains
