package console

import (
	"io"
	"sync"
)

// TerminalOutput is the console's output (what DCL, the console's own
// commands, and the machine write: Console.Out) when its terminal is
// driven (drivenloop.go): it goes to the terminal's driver, as a session's
// output does, so that the driver knows where the cursor is (its echo of
// Interrupt, a broadcast in the middle of a line) and holds it while a
// line is being typed. Until process 1 has its terminal it goes to host,
// the host terminal. Either way each line ends with a carriage return and
// a line feed, as a terminal in raw mode needs: a line feed alone gets a
// carriage return before it.
type TerminalOutput struct {
	mu     sync.Mutex
	c      *Console
	host   io.Writer
	lastCR bool
}

// NewTerminalOutput returns the console's output for a driven terminal,
// host until Bind gives it its console.
func NewTerminalOutput(host io.Writer) *TerminalOutput {
	return &TerminalOutput{host: host}
}

// Bind makes o write to c's process 1's terminal, once it has one.
func (o *TerminalOutput) Bind(c *Console) {
	o.mu.Lock()
	o.c = c
	o.mu.Unlock()
}

func (o *TerminalOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	w := o.host

	if c := o.c; c != nil && c.RTL != nil {
		if t := c.RTL.Terminal(); t != nil && t.Driven() {
			w = t.Output()
		}
	}

	if _, err := w.Write(o.crlf(p)); err != nil {
		return 0, err
	}

	return len(p), nil
}

// crlf is p with a carriage return before each line feed that has none.
func (o *TerminalOutput) crlf(p []byte) []byte {
	out := make([]byte, 0, len(p)+8)

	for _, b := range p {
		if b == '\n' && !o.lastCR {
			out = append(out, '\r')
		}

		out = append(out, b)
		o.lastCR = b == '\r'
	}

	return out
}
