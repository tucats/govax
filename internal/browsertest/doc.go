// Package browsertest drives a real web browser at govax's web terminal
// (docs/planning/PHASE-182 - web browser under test.md): headless Chrome
// over the DevTools protocol (CDP), spoken over internal/websocket's
// client, with no chromedriver, npm, or Playwright.
//
// It is a test harness: govax's tests and tools/look import it, and no
// package of govax does, so it is never in govax's binary.
package browsertest
