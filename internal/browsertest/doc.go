// Package browsertest drives a real web browser, so that tests can use the web
// terminal of govax as a person does. It loads the page, types keys, resizes
// the window, reads the screen of the emulator, and takes screenshots.
//
// It controls headless Chrome through the Chrome DevTools Protocol (CDP), and
// Safari through W3C WebDriver. It speaks both protocols itself, and so needs
// no chromedriver, npm, Selenium, or Playwright.
//
// This is a test harness. The tests of internal/webline, internal/multitest,
// and internal/sshline use it, and so does the program tools/look. No package
// that is part of the govax program may import it (TestNotInGovax). It may
// therefore import net/http, which WebDriver requires. In govax itself, only
// internal/webline may do that.
//
// # Writing a browser test
//
// A [Browser] displays one page. The body of a test usually has this
// form:
//
//	b := browsertest.ForTest(t, browsertest.Options{})
//	if err := b.Open(url); err != nil {
//		t.Fatal(err)
//	}
//	if err := b.Key("RETURN"); err != nil {
//		t.Fatal(err)
//	}
//	var picture string
//	if err := b.Evaluate("govaxTerminal.picture()", &picture); err != nil {
//		t.Fatal(err)
//	}
//	browsertest.NoErrors(t, b)
//
// [ForTest] starts the browser and closes it when the test ends. If the
// browser is not available, it skips the test and gives the reason.
// [NoErrors] fails the test if the page reported an error.
//
// Keys have the names that terminal scripts use, such as RETURN, PF1, KP7,
// and CTRL/Z (vtscreen.KeyNames). The table in keys.go maps each name to a key
// of the browser: PF1, for example, is the key above the 7 on a numeric
// keypad. The page maps the key back to a name in its own table,
// internal/webline/static/keyboard.js. A change to one table must be made in
// the other. The browser tests of webline press every key to compare them.
//
// # The test hook of the page
//
// The page has a JavaScript object for tests, window.govaxTerminal
// (internal/webline/static/main.js). Its functions include these:
//
//   - picture() returns the screen in the form of vtscreen.Screen.Picture.
//   - size() returns the columns and rows, and connection() the state of the
//     WebSocket.
//   - received(from) and sent(from) return the bytes in each direction. The
//     page keeps the last 8 MiB.
//   - drawn() returns a promise that is fulfilled when the screen has been
//     drawn. Evaluate waits for a promise.
//
// # Running the tests
//
// The tests run with "go test" wherever a browser is installed:
//
//	go test ./internal/browsertest ./internal/webline        Chrome, if installed
//	GOVAX_CHROME=/path/to/chrome go test ...                 a Chrome elsewhere
//	GOVAX_BROWSER=none go test ./...                         no browser tests
//	GOVAX_BROWSER=safari go test -p 1 ./internal/browsertest ./internal/webline -run Browser
//
// [FindChrome] looks where Chrome is usually installed on macOS, Linux, and
// Windows. Each test starts a Chrome of its own with a temporary profile, so
// tests can run in parallel.
//
// # Safari
//
// Safari needs some preparation, and a person must do it:
//
//  1. Run "safaridriver --enable" once, which requires the password of an
//     administrator.
//  2. In the settings of Safari, on the Advanced page, select "Show features
//     for web developers". Then turn on Develop > Allow Remote Automation.
//  3. Quit Safari before the tests start. A Safari that is already running
//     refuses the sessions of the driver.
//  4. Leave its window uncovered while the tests run. macOS does not draw a
//     covered window, and the page then never runs requestAnimationFrame. A
//     test fails with a timeout at "starting the browser" or with a screenshot
//     of the wrong size.
//
// Safari allows one automation session at a time. A lock makes the sessions
// take turns, even between test processes. If Safari refuses a session
// ("session not created", after 30 seconds), automation is off, and the other
// Safari tests of the process fail at once with the same error. Run
// "safaridriver --enable" again, because an update of Safari can undo it.
//
// WebDriver has some limits. It cannot press F13 to F20, which include HELP
// and DO. It reports the = of the keypad as the one on the main keyboard, so
// PF2 is pressed as F2. It cannot read the console of the page, so
// Browser.Errors returns only what a hook in the page records after the page
// has loaded.
//
// # Chrome
//
// chrome.go starts Chrome with a debugging port that Chrome chooses, and reads
// the port from the file DevToolsActivePort in the profile. One WebSocket
// ([CDP]) carries the commands for both the browser and the page. A session
// id distinguishes those for the page.
//
// Two details of the code are deliberate:
//
//   - A key event omits nativeVirtualKeyCode. That field is the key code of
//     the host operating system. When it held a Windows code on a Mac, some
//     keys became commands of the browser, and typing SYSTEM hid the page.
//   - Even a headless window includes the bar of the browser in its size. The
//     code measures that frame once and sets the window and the page
//     together. The page would otherwise see an intermediate size and report
//     it to govax.
//
// # Looking at the page
//
// tools/look starts a fresh system in a temporary directory, runs a session
// at the page, and writes screenshots (NN-name.png) with the text of the
// screen beside them (NN-name.txt):
//
//	go run ./tools/look -out /tmp/look              the default session
//	go run ./tools/look -out /tmp/look SCRIPT       a session of your own
//	go run ./tools/look -script FILE                a terminal script
//
// Use it after a change to the appearance of the page, which no test can
// judge. tools/README.md describes the statements of SCRIPT.
//
// # Terminal scripts in a browser
//
// A [Terminal] lets a terminal script (internal/termscript) run at the page.
// It implements the Terminal interface of that package without importing it. A
// script reaches it through the connection web-govax.
//
// The script engine works in bytes and the browser in keys, so
// [Terminal.Feed] converts the bytes back to key presses. The same key has
// different bytes in different modes. The Terminal therefore follows the
// modes with a vtscreen.Screen of its own, to which it writes all that the
// page receives. It discards the replies of that Screen, because the page
// answers the host itself.
//
// A script often waits until govax is ready for input. If the Terminal has a
// [Host], which is the far end of the connection, it can tell exactly: a read
// is waiting, and both ends have counted the same number of bytes, so none is
// on its way. Without a Host, as when govax is another process, a script must
// wait for text.
//
// # Further reading
//
// The designs are in docs/planning/PHASE-182 - web browser under test.md and
// docs/planning/PHASE-184 - web terminal milestone.md.
package browsertest
