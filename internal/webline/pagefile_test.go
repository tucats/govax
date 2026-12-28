package webline

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestPageCompression: every one of the page's files is served as it is
// written to a request that doesn't accept gzip, and compressed, if it is
// text, to one that does; each form has an entity tag of its own, which
// a request that names it is answered 304 for.
func TestPageCompression(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	pages, err := pageFiles()
	if err != nil {
		t.Fatal(err)
	}

	var plain, packed, zippedFiles int

	err = filepath.WalkDir("static", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		want, err := os.ReadFile(file)
		if err != nil {
			return err
		}

		rel, err := filepath.Rel("static", file)
		if err != nil {
			return err
		}

		name := filepath.ToSlash(rel)
		url := "/" + name

		f := pages[name]
		if f == nil {
			t.Errorf("%s: not among the server's files", name)

			return nil
		}

		// As it is: "identity" keeps Go's client from asking for gzip
		// itself.
		resp, body := get(t, "GET", addr, url, "", "Accept-Encoding", "identity")
		if resp.StatusCode != 200 || body != string(want) || resp.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s as it is: status %d, encoding %q, %d bytes, want %d",
				name, resp.StatusCode, resp.Header.Get("Content-Encoding"), len(body), len(want))
		}

		tag := resp.Header.Get("ETag")
		if tag == "" || tag != f.tag {
			t.Errorf("%s: ETag %q, want %q", name, tag, f.tag)
		}

		if resp, body := get(t, "GET", addr, url, "", "Accept-Encoding", "identity", "If-None-Match", tag); resp.StatusCode != 304 || body != "" {
			t.Errorf("%s with its tag: status %d and %d bytes, want 304 and none", name, resp.StatusCode, len(body))
		}

		plain += len(want)

		// Compressed.
		resp, body = get(t, "GET", addr, url, "", "Accept-Encoding", "gzip, deflate, br")

		if f.zipped == nil {
			if compressible[filepath.Ext(name)] && len(want) > 1000 {
				t.Errorf("%s: %d bytes of text with no compressed form", name, len(want))
			}

			if resp.StatusCode != 200 || body != string(want) || resp.Header.Get("Content-Encoding") != "" {
				t.Errorf("%s, never compressed: status %d, encoding %q", name, resp.StatusCode, resp.Header.Get("Content-Encoding"))
			}

			packed += len(want)

			return nil
		}

		zippedFiles++
		packed += len(body)

		if resp.StatusCode != 200 || resp.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s compressed: status %d, encoding %q", name, resp.StatusCode, resp.Header.Get("Content-Encoding"))
		}

		if got := resp.Header.Get("Content-Length"); got != strconv.Itoa(len(body)) {
			t.Errorf("%s compressed: Content-Length %q for %d bytes", name, got, len(body))
		}

		if got := resp.Header.Get("Content-Type"); got != contentTypes[filepath.Ext(name)] {
			t.Errorf("%s compressed: Content-Type %q", name, got)
		}

		zr, err := gzip.NewReader(bytes.NewReader([]byte(body)))
		if err != nil {
			t.Fatalf("%s compressed: %v", name, err)
		}

		if got, err := io.ReadAll(zr); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s compressed: expands to %d bytes (%v), want the file's %d", name, len(got), err, len(want))
		}

		zipTag := resp.Header.Get("ETag")
		if zipTag == "" || zipTag == tag {
			t.Errorf("%s: the compressed form's ETag %q, the plain form's %q", name, zipTag, tag)
		}

		// Both forms tell a cache that the reply depends on the header.
		for form, encoding := range map[string]string{"plain": "identity", "compressed": "gzip"} {
			if resp, _ := get(t, "GET", addr, url, "", "Accept-Encoding", encoding); resp.Header.Get("Vary") != "Accept-Encoding" {
				t.Errorf("%s, %s: Vary %q", name, form, resp.Header.Get("Vary"))
			}
		}

		// The compressed form's tag: 304. The other form's: the file.
		if resp, body := get(t, "GET", addr, url, "", "Accept-Encoding", "gzip", "If-None-Match", zipTag); resp.StatusCode != 304 || body != "" {
			t.Errorf("%s compressed, with its tag: status %d and %d bytes, want 304 and none", name, resp.StatusCode, len(body))
		}

		if resp, _ := get(t, "GET", addr, url, "", "Accept-Encoding", "gzip", "If-None-Match", tag); resp.StatusCode != 200 {
			t.Errorf("%s compressed, with the plain form's tag: status %d, want 200", name, resp.StatusCode)
		}

		// HEAD has the headers and no content.
		if resp, body := get(t, "HEAD", addr, url, "", "Accept-Encoding", "gzip"); resp.StatusCode != 200 || body != "" ||
			resp.Header.Get("Content-Encoding") != "gzip" || resp.Header.Get("Content-Length") != strconv.Itoa(len(f.zipped)) {
			t.Errorf("%s, HEAD: status %d, encoding %q, length %q, %d bytes", name, resp.StatusCode,
				resp.Header.Get("Content-Encoding"), resp.Header.Get("Content-Length"), len(body))
		}

		// A part of the compressed form has the part's length.
		if resp, body := get(t, "GET", addr, url, "", "Accept-Encoding", "gzip", "Range", "bytes=0-9"); resp.StatusCode != 206 ||
			body != string(f.zipped[:10]) || resp.Header.Get("Content-Length") != "10" {
			t.Errorf("%s, a range: status %d, length %q, %d bytes", name, resp.StatusCode, resp.Header.Get("Content-Length"), len(body))
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if zippedFiles < 20 {
		t.Errorf("only %d files were served compressed", zippedFiles)
	}

	// The page's text is about a third of its size compressed.
	t.Logf("the page's files: %d bytes as they are, %d compressed", plain, packed)

	if packed*2 > plain {
		t.Errorf("the page is %d bytes compressed, more than half of its %d", packed, plain)
	}

	// Go's own client asks for gzip and expands it: what a browser does.
	if resp, body := get(t, "GET", addr, "/main.js", ""); !resp.Uncompressed || body != string(pages["main.js"].data) {
		t.Errorf("main.js to a client that expands gzip itself: expanded %v, %d bytes", resp.Uncompressed, len(body))
	}
}

// TestAcceptsGzip: the Accept-Encoding headers that accept gzip, and
// those that don't.
func TestAcceptsGzip(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		headers []string
		want    bool
	}{
		{nil, false},
		{[]string{""}, false},
		{[]string{"gzip"}, true},
		{[]string{"GZIP"}, true},
		{[]string{"x-gzip"}, true},
		{[]string{"gzip, deflate, br, zstd"}, true},
		{[]string{"br;q=1.0, gzip;q=0.8, *;q=0.1"}, true},
		{[]string{"deflate", "gzip"}, true},
		{[]string{"gzip ; q=0.5"}, true},
		{[]string{"gzip;q=0"}, false},
		{[]string{"gzip;q=0.000"}, false},
		{[]string{"gzip;q=many"}, false},
		{[]string{"identity"}, false},
		{[]string{"br, deflate"}, false},
		{[]string{"gzipped"}, false},
		{[]string{"*"}, true},
		{[]string{"*;q=0"}, false},
		{[]string{"*, gzip;q=0"}, false},
		{[]string{"gzip, *;q=0"}, true},
	} {
		if got := acceptsGzip(c.headers); got != c.want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", c.headers, got, c.want)
		}
	}
}
