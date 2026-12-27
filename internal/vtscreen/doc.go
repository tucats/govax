// Package vtscreen models the screen and the keyboard of a VT100, the DEC
// video terminal that most VMS software expects. It accepts the bytes that a
// host sends to a terminal, and maintains the characters, the cursor, and the
// modes that a real VT100 would then have. It also converts the name of a key
// to the bytes that the key sends.
//
// govax uses the model to test programs that fill the screen, such as EDT,
// the VMS text editor. Such a program seldom sends its text as whole lines.
// It moves the cursor, writes a few characters, and erases the rest of a
// line. These bytes, for example, write "Hi" at line 5, column 10, in bold
// (ESC is the byte 1B hexadecimal):
//
//	ESC [ 5 ; 10 H  ESC [ 1 m  H i  ESC [ 0 m
//
// To know what a user sees on line 5, a test must apply all of that as the
// terminal does.
//
// The package is a leaf and imports nothing of govax. These packages use it:
//
//   - internal/termscript, the terminal script engine, follows the screen of
//     the session and encodes the keys that a script names.
//   - internal/browsertest presses the keys that it names in a real browser.
//   - The tests of internal/webline and internal/edt compare screens with it.
//
// No terminal of a govax user depends on it.
//
// # The specification
//
// The behavior follows chapter 3 of the DEC VT100 User Guide (EK-VT100-UG),
// "Programmer Information". The model is a VT100 with the advanced video
// option, which adds combined renditions (bold, underline, blink, and
// reverse) and 132 columns with full height. It has a few abilities that a
// VT100 did not, because VMS uses them with later terminals:
//
//   - the 8-bit forms of some control sequences, such as the byte 9B
//     hexadecimal for ESC [
//   - the bytes A0 to FF hexadecimal as Latin-1 characters
//   - the keys of the LK201 keyboard, such as FIND and F10
//   - any screen size, set by [New] and [Screen.Resize]
//
// If the guide leaves a point open, the choice that the model makes is
// recorded as unconfirmed in docs/planning/PHASE-165 - terminal scripts.md.
//
// # Reading the bytes
//
// [Screen.Write] accepts the bytes of the host in pieces of any size. The
// state machine in parse.go sorts them into three kinds:
//
//   - A printable character is written at the cursor, through the character
//     set that is in use (charset.go). The line-drawing set, for example,
//     turns the letter q into a horizontal line.
//   - A control character acts at once, even in the middle of an escape
//     sequence. ESC begins a new sequence, and CAN and SUB abandon one.
//   - An escape sequence is collected to its final character and then
//     dispatched to the method that carries it out. A sequence that a VT100
//     does not know is ignored.
//
// Some sequences ask the terminal a question, such as what kind it is or
// where its cursor is. The Screen keeps its answers until
// [Screen.TakeReplies] collects them, and the caller sends them to the host.
//
// # Looking at the screen
//
// [Screen.Row] and [Screen.Text] return plain text. [Screen.Picture] returns a
// form for comparison in tests: the rows, with the cursor and the renditions
// described around them. [Screen.State] describes what a picture omits, such
// as the tab stops, the saved cursor, and the character sets.
//
// Lines and columns in the interface start at 1, as in the guide. The code
// inside counts from 0.
//
// # Keys
//
// [KeyCode] returns the bytes that a named key sends, such as RETURN, UP, PF1,
// KP7, or CTRL/Z. Some keys depend on the modes that the host has set. The
// cursor key UP sends ESC [ A, but ESC O A in cursor key mode (DECCKM).
// [Screen.Key] uses the current modes of the Screen.
//
// The table in keys.go gives each key a kind, which determines the modes that
// matter, and the parts of its code. To add a key:
//
//  1. Add its entry to the table, and a new kind if no existing one fits.
//  2. Add a case to keys_test.go for each mode that affects it.
//  3. Add its name to section 9 of docs/SCRIPTING.md.
//
// # Adding an escape sequence
//
//  1. Add a case to the function that dispatches the form of the sequence.
//     Control sequences (ESC [ ...) are in csiDispatch, and their private
//     modes (ESC [ ? ...) in setPrivateMode. escDispatch has ESC with a final
//     character, escInterByte and lineDispatch have the forms with another
//     character between, and vt52Dispatch has VT52 mode.
//  2. Write the method that carries it out, in screen.go.
//  3. Test it against a screen that you worked out by hand from the guide.
//     Never copy the expected screen from a run.
//  4. If the sequence moves the cursor or erases, add it to movesCursor in
//     internal/termscript, so that a capture starts a new line there.
//  5. Make the same change to the emulator of the web terminal, in
//     internal/webline/static/vt100. That emulator is JavaScript, and
//     TestVT100CrossCheck in internal/webline fails if the two models differ
//     in any picture, state, or reply. TestVT100CrossCheckKeys compares the
//     keys.
//
// # Limits
//
// A Screen is not safe for use by several goroutines at once. Its smallest
// size is 2 by 2. BREAK is not a character but a condition of the line, so
// KeyCode returns ErrBreak for it. FuzzScreen writes random bytes to a Screen
// to check that no input causes a panic.
package vtscreen
