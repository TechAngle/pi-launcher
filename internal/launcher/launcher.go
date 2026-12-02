// Package launcher ties everything together: installing instances, choosing
// Java, launching the game and capturing its output into log files.
package launcher

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pi/internal/config"
	"pi/internal/discord"
	"pi/internal/instance"
	"pi/internal/java"
	"pi/internal/loaders"
	"pi/internal/mojang"
)

const (
	Name    = "PI Launcher"
	Version = "0.1.0"
)

// Reporter is used for progress output.
type Reporter func(stage string, done, total int)

// Logger receives informational lines.
type Logger func(string)

var (
	manifestMu sync.Mutex
	manifest   *mojang.Manifest
)

// Manifest returns the (cached) Mojang version manifest.
func Manifest(ctx context.Context) (*mojang.Manifest, error) {
	manifestMu.Lock()
	defer manifestMu.Unlock()
	if manifest != nil {
		return manifest, nil
	}
	m, err := mojang.FetchManifest(ctx, config.CacheDir())
	if err != nil {
		return nil, err
	}
	manifest = m
	return m, nil
}

func javaCachePath() string { return filepath.Join(config.Root(), "java.json") }

var (
	javaMu    sync.Mutex
	javaFound []java.Install
	javaInit  bool
)

// Javas returns the known java installs (from cache; scanning if never scanned).
func Javas(ctx context.Context) []java.Install {
	javaMu.Lock()
	if javaInit {
		defer javaMu.Unlock()
		return append([]java.Install(nil), javaFound...)
	}
	javaMu.Unlock()
	cached := java.LoadCache(javaCachePath())
	if len(cached) == 0 {
		return ScanJava(ctx)
	}
	javaMu.Lock()
	javaFound, javaInit = cached, true
	javaMu.Unlock()
	return append([]java.Install(nil), cached...)
}

// ScanJava rescans the system for java installations.
func ScanJava(ctx context.Context) []java.Install {
	found := java.Scan(ctx, filepath.Join(config.Root(), "java"))
	java.SaveCache(javaCachePath(), found)
	javaMu.Lock()
	javaFound, javaInit = found, true
	javaMu.Unlock()
	return append([]java.Install(nil), found...)
}

// ChooseJava picks a java executable for an instance.
func ChooseJava(ctx context.Context, in *instance.Instance, required int) (string, error) {
	if in != nil && in.JavaPath != "" {
		if _, err := os.Stat(in.JavaPath); err == nil {
			return in.JavaPath, nil
		}
	}
	s := config.Get()
	if s.DefaultJava != "" {
		if _, err := os.Stat(s.DefaultJava); err == nil {
			return s.DefaultJava, nil
		}
	}
	installs := Javas(ctx)
	if p := java.Pick(installs, required); p != nil {
		return p.Path, nil
	}
	// last resort: anything that is at least the required version
	for _, i := range installs {
		if i.Major >= required {
			return i.Path, nil
		}
	}
	return "", fmt.Errorf("no Java %d+ found – install it (e.g. Adoptium Temurin %d) and press \"Scan\" on the Java tab", required, required)
}

// Install installs the loader and every file needed to start the instance.
func Install(ctx context.Context, in *instance.Instance, rep Reporter, log Logger) error {
	if log == nil {
		log = func(string) {}
	}
	if rep == nil {
		rep = func(string, int, int) {}
	}
	m, err := Manifest(ctx)
	if err != nil && !in.Installed {
		return fmt.Errorf("cannot fetch version list: %w", err)
	}
	d := in.Runtime()
	rep("Preparing "+in.MCVersion, 0, 1)
	if err := d.EnsureVanillaJSON(ctx, m, in.MCVersion); err != nil {
		return err
	}
	if in.VersionID == "" || !fileExists(d.VersionJSON(in.VersionID)) {
		javaPath := ""
		if in.Loader == loaders.Forge || in.Loader == loaders.NeoForge {
			// the installer itself needs a JVM; use the one the game wants
			javaPath, err = ChooseJava(ctx, in, d.RequiredJava(in.MCVersion))
			if err != nil {
				return err
			}
		}
		rep("Installing "+loaders.DisplayName(in.Loader), 0, 1)
		id, err := loaders.Install(ctx, d, m, in.Loader, in.MCVersion, in.LoaderVersion, javaPath, log)
		if err != nil {
			return err
		}
		in.VersionID = id
		if in.LoaderVersion == "" && in.Loader != loaders.Vanilla {
			in.LoaderVersion = guessLoaderVersion(in.Loader, id, in.MCVersion)
		}
	}
	workers := config.Get().Downloads
	if err := d.Install(ctx, m, in.VersionID, workers, mojang.Reporter(rep)); err != nil {
		return err
	}
	in.Installed = true
	return in.Save()
}

func guessLoaderVersion(loader, id, mc string) string {
	switch loader {
	case loaders.Fabric, loaders.Quilt:
		// fabric-loader-0.15.11-1.20.1
		s := strings.TrimSuffix(id, "-"+mc)
		if i := strings.LastIndex(s, "-"); i >= 0 {
			return s[i+1:]
		}
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Session is a running (or finished) game process.
type Session struct {
	Instance *instance.Instance
	LogPath  string
	Started  time.Time

	mu      sync.Mutex
	lines   []string // the most recent output (at most maxSessionLines)
	dropped int      // lines removed from the front of lines
	cmd     *exec.Cmd
	done    chan struct{}
	exitErr error
	onLine  func(string)
}

// maxSessionLines bounds the output kept in memory per game; the complete
// output is always in the log file.
const maxSessionLines = 20000

// Lines returns a snapshot of the captured output (the most recent lines).
func (s *Session) Lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.lines...)
}

// LinesSince returns the lines after the first n ever produced, and the new
// total. If some of them were already dropped from memory, it starts at the
// oldest line still kept.
func (s *Session) LinesSince(n int) ([]string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := s.dropped + len(s.lines)
	if n < s.dropped {
		n = s.dropped
	}
	if n >= total {
		return nil, total
	}
	return append([]string(nil), s.lines[n-s.dropped:]...), total
}

// LineCount returns the number of captured lines.
func (s *Session) LineCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped + len(s.lines)
}

func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) Running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *Session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

// Kill terminates the game.
func (s *Session) Kill() {
	if s.cmd != nil && s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
}

func (s *Session) addLine(l string) {
	s.mu.Lock()
	s.lines = append(s.lines, l)
	if len(s.lines) > maxSessionLines+maxSessionLines/4 {
		// trim in chunks so appends stay cheap
		cut := len(s.lines) - maxSessionLines
		s.lines = append([]string(nil), s.lines[cut:]...)
		s.dropped += cut
	}
	cb := s.onLine
	s.mu.Unlock()
	if cb != nil {
		cb(l)
	}
}

// LaunchOptions controls Launch.
type LaunchOptions struct {
	Username string
	// OnLine is called for every output line (may be nil).
	OnLine func(string)
	// Echo copies the output to this writer as well (CLI mode).
	Echo io.Writer
}

// Launch installs if necessary and starts the game.
func Launch(ctx context.Context, in *instance.Instance, opts LaunchOptions, rep Reporter, log Logger) (*Session, error) {
	if log == nil {
		log = func(string) {}
	}
	if !in.Installed || in.VersionID == "" || !fileExists(in.Runtime().VersionJSON(in.VersionID)) {
		if err := Install(ctx, in, rep, log); err != nil {
			return nil, err
		}
	} else {
		// verify / repair quickly (libraries are hash-checked; assets size-checked)
		if err := in.Runtime().Install(ctx, nil, in.VersionID, config.Get().Downloads, mojang.Reporter(rep)); err != nil {
			// offline? try to continue anyway
			log("warning: could not verify files: " + err.Error())
		}
	}
	s := config.Get()
	user := opts.Username
	if user == "" {
		user = s.Username()
	}
	maxMem := s.MaxMemoryMB
	if in.MaxMemoryMB > 0 {
		maxMem = in.MaxMemoryMB
	}
	jvmArgs := strings.Fields(s.JVMArgs)
	if in.JVMArgs != "" {
		jvmArgs = strings.Fields(in.JVMArgs)
	}
	// print the game output as UTF-8 so non-Latin text (Cyrillic etc.) survives;
	// put first so the user's own arguments can still override it
	jvmArgs = append([]string{"-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Dsun.stdout.encoding=UTF-8", "-Dsun.stderr.encoding=UTF-8"}, jvmArgs...)
	d := in.Runtime()
	cmdSpec, err := d.BuildCommand(mojang.LaunchOptions{
		VersionID:       in.VersionID,
		GameDir:         in.GameDir(),
		NativesDir:      in.NativesDir(),
		Username:        user,
		MinMemoryMB:     s.MinMemoryMB,
		MaxMemoryMB:     maxMem,
		ExtraJVM:        jvmArgs,
		LauncherName:    "PILauncher",
		LauncherVersion: Version,
	})
	if err != nil {
		return nil, err
	}
	javaPath, err := ChooseJava(ctx, in, cmdSpec.JavaMajor)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(in.LogsDir(), 0o755); err != nil {
		return nil, err
	}
	logPath := filepath.Join(in.LogsDir(), time.Now().Format("2006-01-02_15-04-05")+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(javaPath, cmdSpec.Args...)
	cmd.Dir = in.GameDir()
	java.Hide(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	sess := &Session{Instance: in, LogPath: logPath, Started: time.Now(), cmd: cmd, done: make(chan struct{}), onLine: opts.OnLine}
	header := []string{
		fmt.Sprintf("[PI] %s %s", Name, Version),
		fmt.Sprintf("[PI] Instance: %s (%s, %s %s)", in.Name, in.Format, in.MCVersion, in.LoaderLabel()),
		fmt.Sprintf("[PI] Java: %s (needs %d)", javaPath, cmdSpec.JavaMajor),
		fmt.Sprintf("[PI] Player: %s (offline)", user),
		"[PI] Game dir: " + in.GameDir(),
		"[PI] Command: " + redactCmd(javaPath, cmdSpec.Args),
		"",
	}
	writeLine := func(l string) {
		fmt.Fprintln(logFile, l)
		if opts.Echo != nil {
			fmt.Fprintln(opts.Echo, l)
		}
		sess.addLine(l)
	}
	for _, l := range header {
		writeLine(l)
	}
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, err
	}
	in.LastPlayed = time.Now()
	in.Save()
	presenceStart(in, sess)
	updateLatest(in, logPath)

	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			writeLine(fixEncoding(sc.Text()))
		}
		io.Copy(io.Discard, pr)
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-readerDone
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = int(int32(ee.ExitCode()))
		} else if err != nil {
			code = -1
		}
		writeLine(fmt.Sprintf("[PI] Process exited with code %d after %s", code, time.Since(sess.Started).Round(time.Second)))
		logFile.Close()
		presenceStop(sess)
		sess.mu.Lock()
		sess.exitErr = err
		sess.mu.Unlock()
		close(sess.done)
	}()
	return sess, nil
}

func redactCmd(java string, args []string) string {
	out := []string{quote(java)}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-cp" || a == "-classpath" {
			out = append(out, a, "<classpath>")
			i++
			continue
		}
		out = append(out, quote(a))
	}
	return strings.Join(out, " ")
}

func quote(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

// updateLatest keeps a copy pointer "latest.txt" with the newest log path.
func updateLatest(in *instance.Instance, logPath string) {
	os.WriteFile(filepath.Join(in.LogsDir(), "latest.txt"), []byte(logPath), 0o644)
	pruneLogs(in.LogsDir(), 50)
}

func pruneLogs(dir string, keep int) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var logs []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
			logs = append(logs, e.Name())
		}
	}
	if len(logs) <= keep {
		return
	}
	// names are timestamps, so lexical order == chronological order
	for _, n := range logs[:len(logs)-keep] {
		os.Remove(filepath.Join(dir, n))
	}
}

func presenceKey(s *Session) string { return s.LogPath }

// presenceStart shows the game on the user's Discord profile (if enabled).
// It runs asynchronously so a misbehaving Discord client can never block a launch.
func presenceStart(in *instance.Instance, s *Session) {
	cfg := config.Get()
	if !cfg.DiscordEnabled {
		return
	}
	state := "Minecraft " + in.MCVersion
	if l := in.LoaderLabel(); l != "Vanilla" {
		state += " · " + l
	}
	dc := config.Discord()
	act := discord.Activity{
		Details:    "Playing " + in.Name,
		State:      state,
		Start:      s.Started,
		LargeImage: dc.LargeImage,
		LargeText:  Name + " " + Version,
	}
	go discord.Default.Set(dc.ClientID, presenceKey(s), act)
}

func presenceStop(s *Session) {
	// always drop the entry (presence may have been disabled meanwhile); with
	// nothing left to show the manager just disconnects
	go discord.Default.Remove(config.Discord().ClientID, presenceKey(s))
}
