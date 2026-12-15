// Package browsertest drives a real web browser at govax's web terminal
// (docs/planning/PHASE-182 - web browser under test.md): headless Chrome
// over the DevTools protocol (CDP), spoken over internal/websocket's
// client, and Safari over W3C WebDriver, with no chromedriver, npm,
// Selenium, or Playwright. Tests use it to load the page, log in, type
// keys, resize the window, read the emulator's screen, and take
// screenshots; tools/look uses it to leave screenshots for a person, or
// Claude, to look at.
//
// It is a test harness: govax's tests and tools/look import it, and no
// package of govax does (TestNotInGovax), so it is never in govax's
// binary. That is why it may import net/http, for Safari's WebDriver,
// which otherwise only internal/webline may (webline's TestOnlyImporter).
//
// # The interface
//
// A Browser shows one page: Open, Key, Type, Paste, Resize, Evaluate,
// Screenshot, Errors, Close. Keys are named as govax's terminal scripts
// name them (RETURN, PF1, KP7, UP, CTRL/Z, FIND, ...: vtscreen's
// KeyNames), so that Phase 184 can run a terminal script through the
// browser; keys.go says which browser key each name is (Enter, the
// keypad's NumLock or Clear, Numpad7, ArrowUp, Ctrl with KeyZ, Home, ...),
// and the page's keyboard.js turns the key back into the name. Type types
// text as a US keyboard types it, a carriage return as RETURN.
//
// Start starts the browser GOVAX_BROWSER names (chrome, the default, or
// safari); ForTest starts it for a test, closes it when the test ends,
// and skips the test, saying why, when there is no browser. NoErrors
// fails a test whose page had errors.
//
// # Running the browser tests
//
// The tests that use a browser are browsertest's own (against a page of
// their own) and internal/webline's browser_test.go (the page itself,
// before a fake host and before a whole system). They run with "go test"
// wherever the browser is, and skip where it isn't, so the suite passes
// on a machine with no browser:
//
//	go test ./internal/browsertest ./internal/webline        Chrome, if installed
//	GOVAX_CHROME=/path/to/chrome go test ...                 a Chrome elsewhere
//	GOVAX_BROWSER=none go test ./...                         no browser tests
//	GOVAX_BROWSER=safari go test -p 1 ./internal/browsertest ./internal/webline -run Browser
//
// Chrome is found at GOVAX_CHROME or where it is usually installed on
// macOS, Linux, and Windows (FindChrome). Each test starts its own
// headless Chrome with a scratch profile, removed when it ends; Chrome
// starts in well under a second.
//
// Safari needs its user to have run "safaridriver --enable" once (an
// administrator's password) and to have turned on Develop > Allow Remote
// Automation (Settings > Advanced > Show features for web developers
// shows the Develop menu). Quit Safari before the tests start: a Safari
// already running is under its user's control, and it refuses the
// driver's sessions. Leave its window uncovered while they run: a
// window macOS doesn't draw runs no requestAnimationFrame, and a test
// fails at "starting the browser" with a timeout, or with a screenshot
// of the wrong size. Its window is visible, and it allows one
// automation session at a time, so its sessions take turns
// (lockSafari), across test processes too. Its WebDriver can't press
// F13 to F20 (HELP and DO among them), and gives its keypad's = to the
// page as the main keyboard's, so PF2 is pressed as F2; nor can it see a
// page's console: its Errors are what a hook in the page after its load
// records. If Safari refuses a session ("session not created", after
// 30 seconds), its automation is off: the rest of the test process's
// Safari tests fail at once with the same error (refusedBefore), and the
// cure is to run "safaridriver --enable" again (an update may undo it),
// quit Safari, and try one test with -v.
//
// # Chrome
//
// chrome.go starts Chrome with --headless=new and --remote-debugging-port=0
// in a scratch profile, whose DevToolsActivePort file then names the port
// and the browser's WebSocket path. One WebSocket (a CDP, cdp.go) carries
// the browser's commands and the page's: the page is attached with
// Target.attachToTarget's flatten, and its commands and events carry the
// session id that gave. The page's errors come from Runtime's
// exceptionThrown and consoleAPICalled events and Log's entryAdded (a
// resource that didn't load, a Content Security Policy violation).
//
// Two lessons are in the code. A key event's nativeVirtualKeyCode is the
// operating system's own code, not Windows', and giving Windows' codes on
// a Mac made some keys browser commands (typing SYSTEM hid the page, which
// then drew no frames); the field is left out. Even a headless window's
// bounds include the browser's bar, so the frame is measured once and a
// resize is the page's size and the frame, in one step: the page sees no
// size between, which it would report to govax.
//
// # Looking at the page
//
// A test reads the emulator's screen through the page's test hook,
// window.govaxTerminal (internal/webline/static/main.js): picture() is
// the screen in vtscreen's picture form, size() its columns and rows,
// connection() the WebSocket's state, received(from) and sent(from) the
// bytes each way (the last 8 MiB, with their offsets), drawn() a promise
// kept once the screen is drawn, and more for the page's parts (the
// settings, the bell, the keypad, a paste under way).
// Evaluate("govaxTerminal.picture()", &s) gives the text.
//
// To see the page as a person does, take a screenshot:
//
//	go run ./tools/look -out /tmp/look              the default session
//	go run ./tools/look -out /tmp/look SCRIPT       a session of your own
//	go run ./tools/look -script FILE                a terminal script
//
// tools/look makes a fresh system in a scratch directory, logs in, runs
// the script's keys and waits, and leaves NN-name.png (the window) and
// NN-name.txt (the screen's text) for each SHOT. Claude looks at a PNG
// with its file reader, as it would read any image; the text beside it
// says exactly what the emulator holds. tools/README.md describes the
// script.
//
// # Terminal scripts at the page
//
// terminal.go's Terminal is a termscript.Terminal at the page (Phase
// 184): a script's keys go in as key events, its output is what the page
// received. Feed decodes the bytes a KEY or TYPE gives back into key
// presses (keySteps), by the modes the page's emulator is in, followed
// from the bytes it received in a vtscreen of its own: the cursor keys
// in DECCKM, the keypad in DECKPAM. The page answers a host's request
// (a DA, a cursor report) itself, so the Terminal is a SelfAnswerer and
// drops the replies its model makes. Given a Host, the line's far end
// (multitest's Web), it knows when govax waits for input: a read armed,
// output drained, the machine idle, and the keys and bytes counted at
// both ends the same, so nothing is in flight. Without one (tools/look
// -script, govax in another process), a SYNC waits for its text. Resize
// makes the screen columns by rows, the window sized by the page's cell
// (ResizeScreen). A script reaches it by the library's web-govax
// connection (TRANSPORT BROWSER).
package browsertest
