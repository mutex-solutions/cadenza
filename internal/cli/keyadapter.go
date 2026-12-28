package cli

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	keyConns     = 32                    // connections of this user at one time
	keyUnsure    = 24                    // beside them, of nobody known: npm opens 15; the helper has room for 16 more without the pass
	keyLine      = 32                    // of nobody known, those that wait for their turn too
	keyAsks      = 128                   // taken before it is known whose they are, or before there is a place; more wait to be taken
	keyConnTime  = 11 * time.Minute      // the longest a connection lives; a grant has ten
	keyCloseTime = 5 * time.Second       // for the other side, once one side is done
	keyPauseTime = 50 * time.Millisecond // before taking connections again after a failure
	keyRootsSize = 4 << 20               // the most the system's certificates may be
)

// keyRootFiles are where systems keep the certificates they trust; the first
// one there is counts. Tests have their own.
var keyRootFiles = []string{
	"/etc/ssl/certs/ca-certificates.crt",                // Debian, Arch, Alpine
	"/etc/pki/tls/certs/ca-bundle.crt",                  // Fedora
	"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", // newer Fedora
	"/etc/ssl/ca-bundle.pem",                            // openSUSE
	"/etc/ssl/cert.pem",                                 // macOS
}

// keyAdapter opens a port on this computer that a program uses as its HTTPS
// proxy, and hands every connection to the key helper as request id. Another
// user's connection is closed at once: only so many may wait at the helper, and
// they would keep the program out. Nobody else gets anything without the pass
// either: the helper asks for it. addr is the port's address as a proxy setting
// has it, "http://127.0.0.1:…". stop closes the port and every connection, and
// returns when all are closed; the end of ctx closes them too.
func (a *App) keyAdapter(ctx context.Context, id string) (addr string, stop func(), err error) {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, kernel.Unavailable("can't open a port on this computer for the program")
	}
	return "http://" + l.Addr().String(), a.serveKeyConns(ctx, l, id), nil
}

// serveKeyConns takes connections from l until stop or the end of ctx.
func (a *App) serveKeyConns(ctx context.Context, l net.Listener, id string) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	context.AfterFunc(ctx, func() { l.Close() })
	var all sync.WaitGroup
	all.Go(func() { a.takeKeyConns(ctx, l, id, &all) })
	return func() {
		cancel()
		l.Close()
		all.Wait()
	}
}

func (a *App) takeKeyConns(ctx context.Context, l net.Listener, id string, all *sync.WaitGroup) {
	asks := make(chan struct{}, keyAsks)
	p := &keyPlaces{own: make(chan struct{}, keyConns), unsure: make(chan struct{}, keyUnsure), line: make(chan struct{}, keyLine)}
	for {
		select {
		case asks <- struct{}{}:
		case <-ctx.Done():
			return
		}
		program, err := l.Accept()
		if err != nil {
			<-asks
			if sleepCtx(ctx, keyPauseTime) != nil {
				return
			}
			continue
		}
		all.Go(func() {
			leave, ok := p.enter(ctx, program, sync.OnceFunc(func() { <-asks }))
			if !ok {
				program.Close()
				return
			}
			defer leave()
			a.carryKeyConn(ctx, id, program)
		})
	}
}

// keyPlaces are the places at the helper. Whoever they belong to, connections
// nobody knows the user of never fill those of this user's known ones.
type keyPlaces struct{ own, unsure, line chan struct{} }

// enter waits for the place program may have, if it may have one. It calls
// asked once another connection may be taken in its stead: one of nobody known
// holds up nobody while it waits.
func (p *keyPlaces) enter(ctx context.Context, program net.Conn, asked func()) (leave func(), ok bool) {
	defer asked()
	switch keyPeerOf(program) {
	case ownPeer:
		return waitPlace(ctx, p.own)
	case otherPeer:
		return nil, false
	}
	if !takePlace(p.line) {
		return nil, false
	}
	asked()
	free, ok := waitPlace(ctx, p.unsure)
	if !ok {
		<-p.line
		return nil, false
	}
	return func() { free(); <-p.line }, true
}

func waitPlace(ctx context.Context, places chan struct{}) (leave func(), ok bool) {
	select {
	case places <- struct{}{}:
		return func() { <-places }, true
	case <-ctx.Done():
		return nil, false
	}
}

// takePlace takes one of the places if one is free.
func takePlace(places chan<- struct{}) bool {
	select {
	case places <- struct{}{}:
		return true
	default:
		return false
	}
}

// carryKeyConn joins the program's connection with one of its own to the key
// helper, if the request still lives.
func (a *App) carryKeyConn(ctx context.Context, id string, program net.Conn) {
	defer program.Close()
	defer context.AfterFunc(ctx, func() { program.Close() })()
	k, err := a.keySocket(ctx)
	if err != nil {
		return
	}
	helper := k.Raw()
	defer helper.Close()
	if reply, err := k.Do(keywire.Control{Op: "open", ID: id}); err != nil || !reply.OK {
		return
	}
	joinKeyConns(program, helper)
}

// joinKeyConns copies both ways. When one side is done the other one has a
// moment left; then both are over.
func joinKeyConns(program, helper net.Conn) {
	until := func(t time.Time) { _, _ = program.SetDeadline(t), helper.SetDeadline(t) }
	end := time.Now().Add(keyConnTime)
	until(end)
	var last sync.Once
	carry := func(to, from net.Conn) {
		_, _ = io.Copy(to, from)
		_ = closeWrite(to)
		last.Do(func() {
			if soon := time.Now().Add(keyCloseTime); soon.Before(end) {
				until(soon)
			}
		})
	}
	var both sync.WaitGroup
	both.Go(func() {
		carry(helper, program)
		// Closed with something unread, the connection would take the end of
		// the helper's last answer with it.
		_, _ = io.Copy(io.Discard, program)
	})
	both.Go(func() { carry(program, helper) })
	both.Wait()
}

// keyCertFile writes what a program has to trust into a new folder only this
// person can read: the certificate of the grant's issuer, and those the system
// trusts. remove deletes the folder. A signal that ends the command deletes it
// too, and is then sent once more to do what it does without this: whoever
// listens for it as well hears it twice. What a killed command left goes with
// a later one.
func (a *App) keyCertFile(issuerPEM []byte) (file string, remove func(), err error) {
	issuer, ok := oneIssuer(issuerPEM)
	if !ok {
		return "", nil, kernel.Unavailable("the key helper gave no certificate")
	}
	roots, err := systemRoots()
	if err != nil {
		return "", nil, err
	}
	folder, err := a.keyFolder()
	if err != nil {
		return "", nil, err
	}
	sweepKeyRuns(folder)
	signals := make(chan os.Signal, 1)
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if !signal.Ignored(s) { // as under nohup
			signal.Notify(signals, s)
		}
	}
	dir, err := os.MkdirTemp(folder, keyRunPrefix+"*")
	if err != nil {
		signal.Stop(signals)
		return "", nil, kernel.Unavailable("can't make a folder for the program's certificates")
	}
	lock, err := filelock.Try(filepath.Join(dir, keyRunLock))
	remove = removeOnSignal(signals, func() {
		lock.Close()
		_ = os.RemoveAll(dir)
	})
	file = filepath.Join(dir, "certificates.pem")
	if err != nil || os.WriteFile(file, append(issuer, roots...), 0o600) != nil { //nolint:gosec // G703: in the folder just made
		remove()
		return "", nil, kernel.Unavailable("can't write the program's certificates")
	}
	return file, remove, nil
}

// removeOnSignal calls gone when a signal comes, and when remove is called:
// then also after a signal, for what came into the folder meanwhile.
func removeOnSignal(signals chan os.Signal, gone func()) (remove func()) {
	over := make(chan struct{})
	go func() {
		defer close(over)
		if s, came := <-signals; came {
			gone()
			signal.Stop(signals)
			endBy(s)
		}
	}()
	return sync.OnceFunc(func() {
		signal.Stop(signals) // nothing is sent to it any more
		close(signals)
		<-over
		gone()
	})
}

// endBy sends s to this process again.
func endBy(s os.Signal) {
	p, err := os.FindProcess(os.Getpid())
	if err != nil || p.Signal(s) != nil {
		os.Exit(1) // Windows can't
	}
}

// oneIssuer reads the one certificate the helper gave, and writes it anew.
func oneIssuer(given []byte) ([]byte, bool) {
	block, rest := pem.Decode(given)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !c.IsCA {
		return nil, false
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw}), true
}

// systemRoots are the certificates this system trusts; none where it keeps no
// file of them, and then the program trusts the issuer alone.
func systemRoots() ([]byte, error) {
	refused := kernel.Unavailable("can't read the certificates this system trusts")
	for _, name := range keyRootFiles {
		f, err := os.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, refused
		}
		defer f.Close()
		roots, err := io.ReadAll(io.LimitReader(f, keyRootsSize+1))
		if err != nil || len(roots) > keyRootsSize {
			return nil, refused
		}
		return roots, nil
	}
	return nil, nil
}
