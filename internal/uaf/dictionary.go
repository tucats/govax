package uaf

import "strings"

// The password dictionary (docs/SECURITY.md, finding S1-9).
//
// VMS refuses a new password that a user chooses (SET PASSWORD, or the
// change a login forces) when it is found in the system's dictionary,
// %SYSTEM-F-PWDINDIC, unless the account has the DISPWDDIC flag. VMS's
// dictionary is a file of English words that ships with it; govax's is
// its own, much smaller, list below: the passwords that guessers try
// first (the commonest passwords, keyboard runs, names of the defaults
// and roles that systems ship with, VMS's own accounts among them).
//
// A password is in the dictionary when, in capitals with its blanks
// taken out (as every password is compared), it is a listed word; or a
// listed word followed by digits, "$" or "_" (PASSWORD1, SUMMER2026,
// WELCOME$); or one character repeated (AAAAAA, 000000). A password that
// has the account's username in it, or is the username backwards, is
// too easy to guess, %SYSTEM-F-PWDWEAK (TooEasy). The dictionary's
// rules are govax's. VMS 7.1 looks for the password whole: it refused
// COMPUTER and took COMPUTER42 and 4COMPUTER (testdata/tty211's P03,
// testdata/pwd211's Q08 and Q09). govax refuses a word with such an
// ending because its list is short, and a guesser tries those next.
// AUTHORIZE, as on VMS, checks none of
// them: a password the system manager gives is the manager's choice.

// dictionaryWords are the listed words, in capitals.
var dictionaryWords = func() map[string]bool {
	words := map[string]bool{}

	for w := range strings.FieldsSeq(dictionaryText) {
		words[w] = true
	}

	return words
}()

// dictionaryText is the list, in no order but by kind.
const dictionaryText = `
PASSWORD PASSWD PASSW0RD PASS PASSCODE PASSPHRASE SECRET LETMEIN LOGIN LOGON
WELCOME CHANGEME CHANGEIT DEFAULT NOPASSWORD NOPASS NONE NOTHING BLANK TEMP
TEMPORARY TEST TESTING TESTER DEMO SAMPLE EXAMPLE GUEST VISITOR USER USERNAME
ADMIN ADMINISTRATOR ADMIN1 ROOT TOOR SUPERUSER SUPERVISOR SYSADMIN SYSMGR
MANAGER OPERATOR SUPPORT SERVICE MAINTENANCE BACKUP REMOTE SECURITY MASTER
OWNER ACCESS PRIVATE PUBLIC LOCAL NETWORK SERVER CONSOLE TERMINAL
SYSTEM SYSTEST UETP FIELD DECNET DIGITAL DEC VAX VMS OPENVMS VAXVMS MICROVAX
VAXSTATION ALPHA DCL RMS VAXCLUSTER CLUSTER SYSTEM_MANAGER SIMH GOVAX EMULATOR
QWERTY QWERTYUI QWERTYUIOP ASDF ASDFGH ASDFGHJKL ZXCV ZXCVBN ZXCVBNM QAZWSX
QAZXSW QWEASD QWE123 ASD123 ZAQ12WSX 1QAZ2WSX 1Q2W3E4R 1Q2W3E 1Q2W3E4R5T
Q1W2E3R4 ABC ABCD ABCDE ABCDEF ABCDEFG ABCDEFGH ABC123 ABCD1234 A1B2C3 AA123456
123 1234 12345 123456 1234567 12345678 123456789 1234567890 0123456789
987654321 87654321 7654321 654321 54321 123123 321321 123321 112233 121212
131313 123654 159753 147258 147258369 789456 789456123 456789 246810 13579
696969 1212 2020 2021 2022 2023 2024 2025 2026 2027
LOVE ILOVEYOU IHATEYOU LOVELY LOVER SWEET SWEETHEART HONEY BABY ANGEL
PRINCESS PRINCE KING QUEEN LADY HELLO HELLO123 HI HEY THANKYOU PLEASE
SUNSHINE SUMMER WINTER SPRING AUTUMN FALL MONDAY FRIDAY SUNDAY JANUARY
FEBRUARY MARCH APRIL MAY JUNE JULY AUGUST SEPTEMBER OCTOBER NOVEMBER
DECEMBER CHRISTMAS EASTER BIRTHDAY HAPPY SMILE FREEDOM LIBERTY TRUST
TRUSTNO1 WHATEVER NOTHING SOMETHING ANYTHING EVERYTHING FOREVER COMPUTER
INTERNET LAPTOP DESKTOP COMPANY BUSINESS OFFICE WORK HOME FAMILY FRIEND
FRIENDS MONEY MONKEY DRAGON TIGER TIGGER LION EAGLE FALCON SHARK BEAR WOLF
DOLPHIN HORSE PONY PUPPY KITTY KITTEN CAT DOG DOGGY BUSTER MAX BAILEY
CHARLIE BUDDY ROCKY GINGER PEPPER COOKIE CHEESE BANANA ORANGE APPLE CHERRY
CHOCOLATE COFFEE PIZZA BUTTER SUGAR SHADOW MATRIX NINJA HUNTER KILLER
SNIPER RANGER SOLDIER WARRIOR KNIGHT WIZARD MAGIC MERLIN GANDALF BATMAN
SUPERMAN SPIDERMAN IRONMAN STARWARS STARTREK JEDI POKEMON NINTENDO GAMER
SOCCER FOOTBALL BASEBALL BASKETBALL HOCKEY GOLF TENNIS JORDAN YANKEES
COWBOYS LAKERS CHELSEA ARSENAL LIVERPOOL BARCELONA DALLAS AUSTIN BOSTON
CHICAGO LONDON PARIS MUSTANG CORVETTE FERRARI PORSCHE MERCEDES HARLEY
THUNDER LIGHTNING STORM RAINBOW SKY STAR SUN MOON SILVER GOLD DIAMOND
BLUE RED GREEN BLACK WHITE PURPLE YELLOW
MICHAEL JENNIFER JESSICA ASHLEY AMANDA DANIEL MATTHEW JOSHUA ANDREW DAVID
ROBERT THOMAS JAMES JOHN GEORGE WILLIAM RICHARD JOSEPH CHARLES MICHELLE
NICOLE SARAH ELIZABETH HANNAH TAYLOR MAGGIE JASMINE PATRICK ANTHONY
ACCOUNT ACCOUNTING FINANCE SALES MARKETING STUDENT TEACHER SCHOOL COLLEGE
UNIVERSITY SECRET1 TOPSECRET LETMEIN1 OPENSESAME SESAME ACCESSDENIED
`

// InDictionary reports whether password is in the dictionary (this
// file's opening comment).
func InDictionary(password string) bool {
	text := normalPassword(password)

	if text == "" || dictionaryWords[text] || dictionaryWords[strings.TrimRight(text, suffixChars)] {
		return true
	}

	return strings.Count(text, text[:1]) == len(text)
}

// TooEasy reports whether password is too easy to guess for the account
// username: one that has the username anywhere in it, or the username
// backwards. VMS 7.1 refused Q211's Q211VN4WZ8, VN4Q211WZ8, and
// VN4WZ8Q211 as PWDWEAK, and took 112QVN4WZ8, which begins with the
// username backwards (testdata/pwd211's Q03 to Q06; testdata/tty211's
// P01, P03, and P04 are T211's). The username backwards and nothing
// more is govax's own rule: no probe's username was long enough to be a
// password. Whether VMS has a shortest username for the rule is
// unconfirmed too: here a username of one letter refuses every password
// with that letter in it.
func TooEasy(username, password string) bool {
	user, text := strings.ToUpper(strings.TrimSpace(username)), normalPassword(password)
	if user == "" {
		return false
	}

	if strings.Contains(text, user) {
		return true
	}

	reversed := []byte(user)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}

	return text == string(reversed)
}

// suffixChars are what a guesser adds to a word: digits, "$", and "_".
const suffixChars = "0123456789$_"
