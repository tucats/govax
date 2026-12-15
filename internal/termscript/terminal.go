package termscript

// A Terminal is the far end of a session the engine types at: a line
// with a program (govax's console, a user's process, a host program)
// reading its keys and sending it output (the phase doc's Decision 8).
// cmd/govax and internal/multitest give the engine their own Terminals;
// the package's tests use a fake one.
//
// The engine calls a Terminal's methods from one goroutine. The session
// behind it runs on others, so an implementation must be safe for that.
type Terminal interface {
	// Feed types keys at the line, as if from the keyboard.
	Feed(keys []byte)

	// Output is everything the line has been sent so far, from the start.
	// It only grows; the engine reads the part it hasn't yet seen.
	Output() []byte

	// Changed returns a channel that is closed (or receives) once Output
	// may have grown or the session's state has changed after the call.
	// The engine calls Changed, then looks at the state, then waits on the
	// channel, so a change between the look and the wait isn't missed.
	// The engine also looks again every PollInterval, so a Terminal that
	// can't signal every change is slow, never stuck.
	Changed() <-chan struct{}

	// WaitingForInput reports that the session is waiting for keys: a
	// read is armed, the output has drained, and the machine is idle
	// (Decision 9). A Terminal that can't know answers false, and its
	// scripts wait for text or for quiet instead of WAIT INPUT.
	WaitingForInput() bool

	// Ended reports that the session is over: the user logged out, or
	// the line was hung up.
	Ended() bool

	// HangUp ends the session as a modem's drop would.
	HangUp()
}

// A Breaker is a Terminal whose line has a BREAK condition (KEY BREAK).
// A Terminal that isn't one refuses BREAK when the script reaches it.
type Breaker interface {
	Break()
}

// An InputKnower is a Terminal that can say whether its WaitingForInput
// means anything. One whose KnowsInput is false (HostTerminal) makes WAIT
// INPUT fail at once; a Terminal that isn't one is taken to know.
type InputKnower interface {
	KnowsInput() bool
}

// A SelfAnswerer is a Terminal whose far end is a terminal of its own,
// which answers the host's requests itself (the web terminal's emulator
// in a browser answers a DA or a cursor position report as it draws). The
// session still notes each answer in the capture, where its own screen
// model sees the request, but doesn't type it, or the host would have it
// twice. A Terminal that isn't one has its answers typed by the session.
type SelfAnswerer interface {
	AnswersItself() bool
}

// A Resizer is a Terminal whose far end's screen can change size: SET
// SIZE tells it the new size, as a terminal emulator's window tells the
// host when it is resized. A Terminal that isn't one fails SET SIZE.
type Resizer interface {
	// Resize says the screen is now columns wide and rows long.
	Resize(columns, rows int) error
}
