package corevms

import "io"

// setConsoleIn gives env a terminal of its own whose input is in and
// whose output is its present terminal's: what a test that scripts a
// process's terminal input sets up. A Terminal other processes share is
// left as it is.
func (env *Environment) setConsoleIn(in io.Reader) {
	env.terminal = NewTerminal("", in, env.consoleOut())
}

// setConsoleOut gives env a terminal of its own whose output is out and
// whose input is its present terminal's.
func (env *Environment) setConsoleOut(out io.Writer) {
	env.terminal = NewTerminal("", env.consoleIn(), out)
}
