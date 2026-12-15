package webline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPageFiles: the page's own files keep to what the security review
// (docs/planning/PHASE-184 - web terminal milestone.md, subtask 9) found
// them to be, which the server's Content Security Policy enforces in a
// browser and this test holds in the source:
//
//   - the page has no script or style written in it, no style
//     attributes, and no event handler attributes: its scripts and its
//     style are files of their own, which the policy's 'self' allows;
//   - nothing names another origin (an http, https, ws, or wss URL; an
//     SVG's namespace is a name, not a place the browser goes);
//   - no script makes HTML from a string (innerHTML and the like) or
//     code from one (eval, Function), and none fetches anything: the
//     page's one connection is its WebSocket;
//   - nothing is kept in the browser but the settings, in localStorage:
//     no cookies, session storage, IndexedDB, caches, or service worker.
func TestPageFiles(t *testing.T) {
	t.Parallel()

	var names []string

	for _, pattern := range []string{"static/*.js", "static/vt100/*.js", "static/*.html", "static/*.css", "static/*.svg"} {
		more, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatal(err)
		}

		names = append(names, more...)
	}

	if len(names) < 20 {
		t.Fatalf("only %d of the page's files found: %v", len(names), names)
	}

	var (
		url      = regexp.MustCompile(`(?i)\b(https?|wss?)://`)
		svgNS    = regexp.MustCompile(`xmlns(:\w+)?="http://www\.w3\.org/[^"]*"`)
		makeCode = regexp.MustCompile(`\b(innerHTML|outerHTML|insertAdjacentHTML|document\.write|eval|Function|fetch|XMLHttpRequest|EventSource|importScripts|postMessage|window\.open)\b`)
		storage  = regexp.MustCompile(`\b(localStorage|sessionStorage|indexedDB|cookie|caches|serviceWorker)\b`)

		// In the page: a script element with something in it, a style
		// element, a style attribute, or an on... handler.
		inline = regexp.MustCompile(`(?is)<script\b[^>]*>\s*[^<\s]|<style\b|\sstyle\s*=|\son[a-z]+\s*=`)
	)

	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		text := svgNS.ReplaceAllString(string(data), "")

		lines := strings.Split(text, "\n")

		for i, line := range lines {
			at := name + ":" + strings.TrimSpace(line)

			if url.MatchString(line) {
				t.Errorf("%d: names another origin: %s", i+1, at)
			}

			if !strings.HasSuffix(name, ".js") {
				continue
			}

			// A comment may name what it describes.
			code := line
			if c := strings.Index(code, "//"); c >= 0 {
				code = code[:c]
			}

			if trimmed := strings.TrimSpace(code); strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") {
				continue
			}

			if makeCode.MatchString(code) {
				t.Errorf("%d: makes HTML or code from a string, or fetches: %s", i+1, at)
			}

			// Only the settings are kept: main.js gives settings.js the
			// browser's localStorage.
			if m := storage.FindString(code); m != "" && !(m == "localStorage" && filepath.Base(name) == "main.js") {
				t.Errorf("%d: keeps something in the browser (%s): %s", i+1, m, at)
			}
		}

		if strings.HasSuffix(name, ".html") && inline.MatchString(text) {
			t.Errorf("%s: a script, style, or handler written in the page: %q", name, inline.FindString(text))
		}
	}
}
