// PI Launcher (Project Independent Launcher) — an offline-first Minecraft launcher.
//
// Without arguments the GUI opens; --tui opens the terminal interface (the
// pi-launcher-tui build starts with it). To start a version without either:
//
//	pi-launcher --run-full --version <version> [--instance-name [name]] [--username <name>]
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"

	"pi/internal/applog"
	"pi/internal/config"
	"pi/internal/gui"
	"pi/internal/instance"
	"pi/internal/launcher"
	"pi/internal/tui"
)

// startTUI is set to "1" in the console build (pi-launcher-tui.exe,
// -ldflags "-X main.startTUI=1"), which opens the terminal interface by default.
var startTUI string

func main() {
	os.Exit(run())
}

// run is main without os.Exit, so deferred calls (closing the log) happen.
func run() (code int) {
	closeLog := applog.Init(config.Root())
	defer closeLog()
	defer applog.Recover("main")
	start := time.Now()
	args := os.Args[1:]
	slog.Info("PI Launcher starting",
		"version", launcher.Version, "os", runtime.GOOS, "arch", runtime.GOARCH, "go", runtime.Version(),
		"pid", os.Getpid(), "args", args, "data", config.Root(), "dataMode", config.RootMode())
	defer func() { slog.Info("PI Launcher exiting", "code", code, "uptime", time.Since(start).Round(time.Second)) }()
	cfg := config.Load()
	if cfg.DebugLog {
		applog.SetDebug(true)
	}
	bundle := translations()
	if hasFlag(args, "--run-full") || hasFlag(args, "--scan-java") || hasFlag(args, "--list") || hasFlag(args, "--help") || hasFlag(args, "-h") {
		attachConsole()
		return cli(args, i18n.NewLocalizer(bundle, append([]string{cfg.Language}, gui.SystemLanguages()...)...))
	}
	if (startTUI == "1" && !hasFlag(args, "--gui")) || hasFlag(args, "--tui") {
		ownConsole()
		if err := tui.Run(bundle, gui.SystemLanguages); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	startProfiler()
	gui.Run(bundle)
	return 0
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

const usage = `PI Launcher %s

Usage:
  pi-launcher                                   open the launcher
  pi-launcher --tui                             open the launcher in a terminal
  pi-launcher-tui [--gui]                       the console build: terminal by default
  pi-launcher --run-full --version <version> [--instance-name [name]] [--username <name>]
                                                launch without opening the launcher
  pi-launcher --list                            list instances
  pi-launcher --scan-java                       list Java installations

--run-full:
  --version        Minecraft version (e.g. 1.20.1).
  --instance-name  Instance to start. With a name, that instance is used (it is
                   created as a "full" vanilla instance when it does not exist).
                   Without a value (or when omitted) an instance named after the
                   version is used/created.
  --username       Offline player name (defaults to the active account).
`

func cli(args []string, loc *i18n.Localizer) int {
	if hasFlag(args, "--help") || hasFlag(args, "-h") {
		fmt.Printf(usage, launcher.Version)
		return 0
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if hasFlag(args, "--scan-java") {
		for _, j := range launcher.ScanJava(ctx) {
			fmt.Printf("Java %-12s %-8s %-22s %s\n", j.Version, j.Arch, j.Source, j.Path)
		}
		return 0
	}
	if hasFlag(args, "--list") {
		for _, in := range instance.List() {
			fmt.Printf("%-30s %-10s %-9s %s\n", in.Name, in.MCVersion, in.Format, in.LoaderLabel())
		}
		return 0
	}

	// --instance-name takes an optional value, which the flag package can't
	// express, so it is handled by hand.
	var version, instName, user string
	for i := 0; i < len(args); i++ {
		a := args[i]
		key, val, hasVal := strings.Cut(a, "=")
		next := func() string {
			if hasVal {
				return val
			}
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				return args[i]
			}
			return ""
		}
		switch key {
		case "--run-full":
		case "--version", "-version":
			version = next()
		case "--instance-name":
			instName = next()
		case "--username":
			user = next()
		default:
			fmt.Fprintf(os.Stderr, "unknown argument %q\n", a)
			fmt.Printf(usage, launcher.Version)
			return 2
		}
	}
	if version == "" && instName == "" {
		fmt.Fprintln(os.Stderr, "--run-full needs --version <version>")
		return 2
	}
	if instName == "" {
		instName = version
	}

	in := instance.Find(instName)
	if in == nil {
		if version == "" {
			fmt.Fprintf(os.Stderr, "instance %q does not exist (pass --version to create it)\n", instName)
			return 1
		}
		fmt.Printf("[PI] Creating full instance %q for %s\n", instName, version)
		var err error
		in, err = instance.New(instName, instance.FormatFull, version, "vanilla", "")
		if err != nil {
			slog.Error("cli: can't create instance", "name", instName, "version", version, "err", err)
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	} else if version != "" && in.MCVersion != version {
		fmt.Fprintf(os.Stderr, "[PI] warning: instance %q is Minecraft %s, not %s — launching it anyway\n", in.Name, in.MCVersion, version)
	}

	lastStage := ""
	lastPrint := time.Time{}
	rep := func(msg *i18n.LocalizeConfig, done, total int) {
		stage, _ := loc.Localize(msg)
		if stage != lastStage || time.Since(lastPrint) > time.Second || done == total {
			if total > 1 {
				fmt.Printf("\r[PI] %s %d/%d   ", stage, done, total)
			} else {
				fmt.Printf("\r[PI] %s   ", stage)
			}
			if stage != lastStage && lastStage != "" {
				fmt.Println()
			}
			lastStage, lastPrint = stage, time.Now()
		}
	}
	sess, err := launcher.Launch(ctx, in, launcher.LaunchOptions{
		Username: user,
		Echo:     os.Stdout,
		Presence: loc.MustLocalize(&i18n.LocalizeConfig{MessageID: "presence.playing", TemplateData: map[string]any{"Instance": in.Name}}),
		Text:     func(c *i18n.LocalizeConfig) string { s, _ := loc.Localize(c); return s },
	}, rep, func(s string) { fmt.Println("[PI]", s) })
	fmt.Println()
	if err != nil {
		slog.Error("cli: launch failed", "instance", in.Name, "err", err)
		fmt.Fprintln(os.Stderr, "[PI] launch failed:", err)
		return 1
	}
	select {
	case <-sess.Done():
	case <-ctx.Done():
		slog.Info("cli: interrupted, stopping the game", "instance", in.Name)
		sess.Kill()
		<-sess.Done()
	}
	fmt.Println("[PI] log saved to", sess.LogPath)
	var ee interface{ ExitCode() int }
	if err := sess.Err(); err != nil && errors.As(err, &ee) {
		return int(int32(ee.ExitCode()))
	}
	return 0
}
