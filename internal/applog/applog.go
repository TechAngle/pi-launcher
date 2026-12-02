// Package applog writes what the launcher itself does (startup, tasks,
// downloads, launches, errors) to <data folder>/PILauncher.log using log/slog.
//
// Game output is not part of it: every launch has its own file under
// <data folder>/logs.
//
// After Init, slog.Default() and the standard "log" package both write to
// the file. The level is Info, or Debug when PI_LOG_LEVEL=debug (Debug adds
// every HTTP request). Fatal Go crashes are written to the file too.
package applog

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	// FileName is the name of the launcher log inside the data folder.
	FileName = "PILauncher.log"
	// MaxSize is the size at which the log is moved to PILauncher.1.log
	// (replacing the older one) and a new file is started.
	MaxSize = 5 << 20
)

var (
	path  string
	level = new(slog.LevelVar)
	out   *rotatingFile
)

// Path is the full path of the log file ("" before Init).
func Path() string { return path }

// Init opens <dir>/PILauncher.log for appending and makes it the default
// slog logger. If the file can't be opened, logging goes to stderr. The
// returned function flushes and closes the file.
func Init(dir string) (closeFn func()) {
	if strings.EqualFold(os.Getenv("PI_LOG_LEVEL"), "debug") {
		level.Set(slog.LevelDebug)
	}
	path = filepath.Join(dir, FileName)
	var w io.Writer = os.Stderr
	f, err := openRotating(path, MaxSize)
	if err == nil {
		out = f
		w = f
		// runtime crashes (unrecovered panics in any goroutine, fatal errors)
		// end up in the log instead of a console nobody sees
		crashTo(f.f)
	}
	h := slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && len(groups) == 0 {
				return slog.String(slog.TimeKey, a.Value.Time().Format("2006-01-02 15:04:05.000"))
			}
			return a
		},
	})
	slog.SetDefault(slog.New(h))
	if err != nil {
		slog.Error("can't open the launcher log, logging to stderr", "path", path, "err", err)
	}
	return func() {
		if out != nil {
			out.Close()
		}
	}
}

// SetDebug switches Debug-level logging on or off.
func SetDebug(on bool) {
	if on {
		level.Set(slog.LevelDebug)
	} else {
		level.Set(slog.LevelInfo)
	}
}

// Recover logs a panic with its stack trace and re-panics. Use it as
// `defer applog.Recover("what")` at the top of goroutines and main.
func Recover(where string) {
	if r := recover(); r != nil {
		slog.Error("panic", "in", where, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
		panic(r)
	}
}

// Since is a small helper for "duration" attributes rounded to milliseconds.
func Since(t time.Time) slog.Attr {
	return slog.Duration("took", time.Since(t).Round(time.Millisecond))
}

// ---- file with size-based rotation ----

type rotatingFile struct {
	mu   sync.Mutex
	path string
	max  int64
	f    *os.File
	size int64
}

func openRotating(path string, max int64) (*rotatingFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	r := &rotatingFile{path: path, max: max}
	if st, err := os.Stat(path); err == nil && st.Size() >= max {
		r.rotate()
	}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *rotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

// rotate moves the current file to PILauncher.1.log (the file must be closed).
func (r *rotatingFile) rotate() {
	old := strings.TrimSuffix(r.path, filepath.Ext(r.path)) + ".1" + filepath.Ext(r.path)
	os.Remove(old)
	os.Rename(r.path, old)
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return 0, errors.New("log closed")
	}
	if r.size+int64(len(p)) > r.max && r.size > 0 {
		// the crash output holds its own handle, which blocks renaming on Windows
		crashTo(nil)
		r.f.Close()
		r.rotate()
		if err := r.open(); err != nil {
			r.f = nil
			return 0, err
		}
		crashTo(r.f)
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	crashTo(nil)
	err := r.f.Close()
	r.f = nil
	return err
}

// crashTo sends fatal crash output to f (nil: back to stderr).
func crashTo(f *os.File) {
	debug.SetCrashOutput(f, debug.CrashOptions{})
}
