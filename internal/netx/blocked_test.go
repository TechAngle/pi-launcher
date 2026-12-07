package netx

import (
	"errors"
	"net"
	"net/http"
	"os"
	"runtime"
	"syscall"
	"testing"
)

type failing struct{ err error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestBlocked(t *testing.T) {
	errno := syscall.EACCES
	if runtime.GOOS == "windows" {
		errno = syscall.Errno(10013)
	}
	// what Windows gives when a firewall or sandbox refuses the connection
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("bind", errno)}
	other := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connectex", syscall.Errno(10061))}

	saved := Client.Transport
	defer func() { Client.Transport = saved }()
	SetBlockedText(func() string { return "blocked!" })
	defer blockedText.Store(nil)

	Client.Transport = logTransport{failing{refused}}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/x", nil)
	_, err := Do(req)
	var b *BlockedError
	if !errors.As(err, &b) || err.Error() != "blocked!" || !errors.Is(err, errno) {
		t.Fatalf("blocked: %T %v", err, err)
	}

	Client.Transport = logTransport{failing{other}}
	if _, err := Do(req); errors.As(err, &b) {
		t.Fatalf("connection refused taken for blocked: %v", err)
	}
	// errors of reading files are not network blocks
	if blocked(&os.PathError{Op: "open", Err: errno}) {
		t.Error("file error taken for blocked")
	}
}
