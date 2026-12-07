package netx

import (
	"errors"
	"net"
	"net/http"
	"runtime"
	"sync/atomic"
	"syscall"
)

// BlockedError is a connection the system refused to open for the launcher,
// before anything was sent: a firewall, an antivirus or a sandbox keeps it
// off the internet (on Windows the error is WSAEACCES, 10013, "An attempt
// was made to access a socket in a way forbidden by its access
// permissions"). Its message says so in the interface language.
type BlockedError struct{ Err error }

func (e *BlockedError) Error() string {
	if f := blockedText.Load(); f != nil {
		return (*f)()
	}
	return "The system blocked PI Launcher's internet access: a firewall, an antivirus or a sandbox stops it."
}

func (e *BlockedError) Unwrap() error { return e.Err }

var blockedText atomic.Pointer[func() string]

// SetBlockedText sets the (translated) message of a BlockedError.
func SetBlockedText(f func() string) { blockedText.Store(&f) }

// blocked reports whether err is the system refusing to open a connection.
func blocked(err error) bool {
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "dial" {
		return false
	}
	if runtime.GOOS == "windows" {
		return errors.Is(err, syscall.Errno(10013)) // WSAEACCES
	}
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM)
}

// Do sends req with Client. A connection the system blocked comes back as
// the bare *BlockedError, without the URL in front, so it reads as one
// sentence wherever it is shown.
func Do(req *http.Request) (*http.Response, error) {
	resp, err := Client.Do(req)
	var b *BlockedError
	if errors.As(err, &b) {
		return nil, b
	}
	return resp, err
}
