package webline

import (
	"crypto/tls"
	"os"
	"sync"
	"time"
)

// A renewed certificate, taken up while the server runs.
//
// A certificate from Let's Encrypt (or Tailscale's, which is one) lasts
// 90 days or less, and its client renews it in its files every few
// weeks. govax reads the files when it starts; so that a renewal needn't
// wait for a restart, the server looks at them again as it runs, and
// takes up what it finds.
//
// The server presents its certificate through the TLS configuration's
// GetCertificate, which each handshake calls (getCertificate). That
// call is also when the server looks: at most once each
// Config.CertificateInterval, it reads the files' sizes and modification
// times (their stamp). A change is taken up once the files have the same
// stamp at two looks in a row, so that files a renewal writes one after
// the other aren't read between the two, or halfway through one. The
// new certificate is loaded as at the start (LoadCertificate), and
// replaces the old for the handshakes that follow; connections already
// made keep the one they agreed on. If it can't be loaded, the server
// keeps the one it has, and looks again when the files change again.
//
// A certificate govax made for itself is made again, as at the start,
// once it nears its end (madeRenewal before it), so that a server that
// runs for years never presents one that has expired.
//
// Each certificate taken up, and each change that couldn't be, is told
// to Config.CertificateReloaded. The look is made by whichever handshake
// comes when it is due; one that finds another handshake looking goes on
// with the certificate the server has.

// DefaultCertificateInterval is how often, at most, the server looks at
// its certificate's files, by default.
const DefaultCertificateInterval = time.Minute

// fileStamp is what the server compares to see that a certificate's
// files changed: each file's size and modification time, or that it is
// missing or can't be looked at.
type fileStamp struct {
	cert, key fileState
}

type fileState struct {
	size, modified int64
	missing        bool
}

// stampOf is the stamp of the files at certPath and keyPath.
func stampOf(certPath, keyPath string) fileStamp {
	return fileStamp{cert: stateOf(certPath), key: stateOf(keyPath)}
}

func stateOf(path string) fileState {
	info, err := os.Stat(path)
	if err != nil {
		return fileState{missing: true}
	}

	return fileState{size: info.Size(), modified: info.ModTime().UnixNano()}
}

// certificateWatch is the server's state for its looks at the
// certificate's files, under mu.
type certificateWatch struct {
	mu sync.Mutex

	// next is when the next look is due.
	next time.Time

	// seen is the files' stamp at the last look.
	seen fileStamp

	// failed is the stamp of files that couldn't be loaded, when failing
	// is set: they are not tried again until they change.
	failed  fileStamp
	failing bool
}

// getCertificate is the TLS configuration's GetCertificate: the
// server's certificate, after a look at its files if one is due.
func (s *Server) getCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.lookAtCertificate(time.Now())

	return &s.cert.Load().cert, nil
}

// lookAtCertificate looks at the certificate's files if a look is due
// at now, and takes up a change in them, or makes govax's own again
// near its end (see above).
func (s *Server) lookAtCertificate(now time.Time) {
	w := &s.watch

	// Another handshake is looking: this one goes on without waiting.
	if !w.mu.TryLock() {
		return
	}
	defer w.mu.Unlock()

	c := s.cert.Load()
	if c == nil || c.certPath == "" || now.Before(w.next) {
		return
	}

	w.next = now.Add(s.cfg.CertificateInterval)

	stamp := stampOf(c.certPath, c.keyPath)
	settled := stamp == w.seen
	w.seen = stamp

	if w.failing && stamp == w.failed {
		return
	}

	changed := stamp != c.stamp && settled
	due := c.ours && c.NotAfter.Sub(now) < madeRenewal

	if !changed && !due {
		return
	}

	next, err := LoadCertificate(c.certPath, c.keyPath, c.names, c.ours)
	if err != nil {
		w.failed, w.failing = stamp, true
		s.certificateReloaded(nil, err)

		return
	}

	w.failing = false
	w.seen = next.stamp
	s.cert.Store(next)
	s.certificateReloaded(next, nil)
}

func (s *Server) certificateReloaded(c *Certificate, err error) {
	if s.cfg.CertificateReloaded != nil {
		s.cfg.CertificateReloaded(c, err)
	}
}

// CertificatePath is the file the certificate was loaded from, "" for
// one not loaded from a file.
func (c *Certificate) CertificatePath() string { return c.certPath }
