package webline

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The page's files as the server sends them.
//
// The files are part of govax's build, and the same for every request.
// The server therefore prepares them once, when the first Server is
// made, and keeps the result for the life of the process (pageFiles):
//
//   - each file's content, so that a request reads nothing from the
//     embedded files (which a release build keeps compressed, and would
//     decompress each time: internal/embedzip);
//   - for a file of text, the same content compressed with gzip, which a
//     browser that says it accepts gzip is sent instead. The page's
//     JavaScript is about a third of its size compressed, which matters
//     to a browser on a slow connection;
//   - an entity tag (the ETag header) for each of the two forms, made
//     from the content. A browser that kept a file sends the tag back
//     (If-None-Match), and is answered 304 with no content when the
//     file hasn't changed. The files are sent with "Cache-Control:
//     no-cache", which makes a browser ask each time, so that a new
//     govax's page is used at once; the tags make that asking cheap.
//
// Compression and secrets. Compressing a reply that holds both a secret
// and text an attacker chose lets the attacker learn the secret from the
// reply's length, even under TLS (the attacks named CRIME and BREACH).
// That does not arise here, and must not be made to: the only replies
// compressed are these files, which are public, hold nothing of the
// request, and are the same for everyone. The terminal session, where
// passwords travel, is a WebSocket, and internal/websocket agrees to no
// compression of it (TestCompressionHoldsNoSecret).

// contentTypes are the page's files' types, by extension, rather than
// the host's tables, which differ from one system to the next.
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".ico":  "image/x-icon",
	".json": "application/json",
}

// compressible are the extensions of the files sent compressed: those
// of text. A picture's format (PNG, ICO) is compressed already.
var compressible = map[string]bool{
	".html": true,
	".js":   true,
	".css":  true,
	".svg":  true,
	".json": true,
}

// pageFile is one of the page's files, ready to send.
type pageFile struct {
	// kind is the file's Content-Type.
	kind string

	// data is the file's content, and tag its entity tag.
	data []byte
	tag  string

	// zipped is the content compressed with gzip, and zippedTag that
	// form's entity tag; zipped is nil for a file that isn't sent
	// compressed. The two forms have tags of their own because a tag
	// names the exact bytes of a reply, and a cache between the server
	// and a browser may hold both.
	zipped    []byte
	zippedTag string
}

// pageFiles gives the page's files by the names requests use
// ("index.html", "vt100/parser.js"), prepared at its first call and kept.
var pageFiles = sync.OnceValues(loadPageFiles)

// loadPageFiles prepares every file under Files' "static" directory.
func loadPageFiles() (map[string]*pageFile, error) {
	pages, err := fs.Sub(Files, "static")
	if err != nil {
		return nil, fmt.Errorf("webline: the page's files: %w", err)
	}

	all := map[string]*pageFile{}

	err = fs.WalkDir(pages, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		data, err := fs.ReadFile(pages, name)
		if err != nil {
			return err
		}

		f, err := newPageFile(name, data)
		if err != nil {
			return err
		}

		all[name] = f

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("webline: the page's files: %w", err)
	}

	return all, nil
}

// newPageFile prepares the file called name, whose content is data.
func newPageFile(name string, data []byte) (*pageFile, error) {
	ext := path.Ext(name)

	kind, ok := contentTypes[ext]
	if !ok {
		kind = "application/octet-stream"
	}

	// The tag is the start of the content's SHA-256 hash, which changes
	// whenever the content does. A tag is written in quotation marks.
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:12])

	f := &pageFile{kind: kind, data: data, tag: `"` + hash + `"`}

	if !compressible[ext] {
		return f, nil
	}

	// The compressing is done once, so it can take the slowest and best
	// setting. The gzip header is left without a name or a time, so the
	// same file always gives the same bytes.
	var buf bytes.Buffer

	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}

	if _, err := zw.Write(data); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}

	// A very small file can come out larger: it is sent as it is.
	if buf.Len() < len(data) {
		f.zipped = buf.Bytes()
		f.zippedTag = `"` + hash + `-gzip"`
	}

	return f, nil
}

// serveFile answers a GET or HEAD for one of the page's files.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	f, ok := s.pages[name]
	if !ok {
		http.NotFound(w, r)

		return
	}

	h := w.Header()
	h.Set("Content-Type", f.kind)

	// The files are govax's build's: a browser checks for a new govax's
	// before using what it kept.
	h.Set("Cache-Control", "no-cache")

	body, tag := f.data, f.tag

	if f.zipped != nil {
		// Vary tells a cache on the way that the reply depends on the
		// request's Accept-Encoding, so that it never gives the
		// compressed form to a client that didn't ask for it. Both forms
		// carry it.
		h.Add("Vary", "Accept-Encoding")

		if acceptsGzip(r.Header.Values("Accept-Encoding")) {
			body, tag = f.zipped, f.zippedTag

			h.Set("Content-Encoding", "gzip")

			// ServeContent leaves the length of encoded content to its
			// caller, except in a reply to a request for part of it,
			// where it sets the part's length itself.
			h.Set("Content-Length", strconv.Itoa(len(body)))
		}
	}

	h.Set("ETag", tag)

	// ServeContent answers 304 when the request's If-None-Match names
	// the tag, sends no content for a HEAD, and serves a part of the
	// file to a request with a Range header.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

// acceptsGzip reports whether a request with these Accept-Encoding
// headers accepts a reply compressed with gzip (RFC 9110, section
// 12.5.3). Each header is a list of encodings separated by commas, and
// each encoding may have a weight, as in "gzip;q=0.8, br". A weight of 0
// refuses the encoding, and "*" stands for every encoding the list
// doesn't name. A request with no such header gets the file as it is.
func acceptsGzip(headers []string) bool {
	// Each is 1 when the list accepts it, 0 when it refuses it, and -1
	// when the list doesn't name it.
	named, any := -1, -1

	for _, header := range headers {
		for item := range strings.SplitSeq(header, ",") {
			coding, params, _ := strings.Cut(item, ";")

			accepted := 1

			for param := range strings.SplitSeq(params, ";") {
				key, value, _ := strings.Cut(param, "=")
				if !strings.EqualFold(strings.TrimSpace(key), "q") {
					continue
				}

				// A weight that isn't a number accepts nothing.
				if q, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err != nil || q <= 0 {
					accepted = 0
				}
			}

			switch strings.ToLower(strings.TrimSpace(coding)) {
			case "gzip", "x-gzip":
				named = accepted
			case "*":
				any = accepted
			}
		}
	}

	if named >= 0 {
		return named == 1
	}

	return any == 1
}
