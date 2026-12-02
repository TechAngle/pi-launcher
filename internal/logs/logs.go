// Package logs lists log files, classifies log lines for highlighting and
// opens files in external editors.
package logs

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"pi/internal/config"
	"pi/internal/i18n"
)

// Level of a log line.
type Level int

const (
	LevelPlain Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
	LevelStack
	LevelLauncher
)

var (
	reBracket = regexp.MustCompile(`(?i)/(TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL|SEVERE)\]`)
	reLevel   = regexp.MustCompile(`(?i)\[(TRACE|DEBUG|INFO|WARN|WARNING|ERROR|FATAL|SEVERE)\]`)
	reStack   = regexp.MustCompile(`^\s+(at |\.\.\. \d+ more)`)
	reCaused  = regexp.MustCompile(`^(Caused by: |Exception in thread|\S+(Exception|Error)(: |$))`)
	// reTime matches the leading "[12:34:56]" or "[12:34:56] [Render thread/INFO]:" prefix.
	reTime = regexp.MustCompile(`^\[\d{2}:\d{2}:\d{2}(\.\d+)?\]`)
)

// Classify returns the level of a single line.
func Classify(line string) Level {
	if strings.HasPrefix(line, "[PI]") {
		return LevelLauncher
	}
	if reStack.MatchString(line) {
		return LevelStack
	}
	m := reBracket.FindStringSubmatch(line)
	if m == nil {
		m = reLevel.FindStringSubmatch(line)
	}
	if m != nil {
		switch strings.ToUpper(m[1]) {
		case "TRACE", "DEBUG":
			return LevelDebug
		case "INFO":
			return LevelInfo
		case "WARN", "WARNING":
			return LevelWarn
		case "ERROR", "SEVERE":
			return LevelError
		case "FATAL":
			return LevelFatal
		}
	}
	if reCaused.MatchString(line) {
		return LevelError
	}
	return LevelPlain
}

// SplitPrefix splits "[12:34:56] [thread/INFO]: message" into the prefix and message.
func SplitPrefix(line string) (prefix, rest string) {
	if !reTime.MatchString(line) {
		return "", line
	}
	if i := strings.Index(line, "]: "); i >= 0 && i < 120 {
		return line[:i+3], line[i+3:]
	}
	loc := reTime.FindStringIndex(line)
	return line[:loc[1]], line[loc[1]:]
}

// File is a log file on disk.
type File struct {
	Instance string
	Path     string
	Name     string
	Size     int64
	Modified time.Time
}

// List returns log files grouped by instance folder name (newest first).
func List() map[string][]File {
	out := map[string][]File{}
	ents, _ := os.ReadDir(config.LogsDir())
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(config.LogsDir(), e.Name())
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".log") {
				continue
			}
			info, err := f.Info()
			if err != nil {
				continue
			}
			out[e.Name()] = append(out[e.Name()], File{Instance: e.Name(), Path: filepath.Join(dir, f.Name()),
				Name: f.Name(), Size: info.Size(), Modified: info.ModTime()})
		}
		sort.Slice(out[e.Name()], func(a, b int) bool { return out[e.Name()][a].Name > out[e.Name()][b].Name })
	}
	return out
}

// Read reads a log file as lines.
func Read(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil, nil
	}
	return strings.Split(s, "\n"), nil
}

// EditorChoices lists editors shown in settings.
var EditorChoices = []string{config.EditorSystem, config.EditorVSCode, config.EditorSublime, config.EditorNotepad, config.EditorCustom}

// EditorLabel is a pretty name for an editor id.
func EditorLabel(id string) string {
	switch id {
	case config.EditorVSCode:
		return "Visual Studio Code"
	case config.EditorSublime:
		return "Sublime Text"
	case config.EditorNotepad:
		return i18n.T("editor.notepad")
	case config.EditorCustom:
		return i18n.T("editor.custom")
	default:
		return i18n.T("editor.system")
	}
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if filepath.IsAbs(p) {
			if _, err := os.Stat(p); err == nil {
				return p
			}
			continue
		}
		if lp, err := exec.LookPath(p); err == nil {
			return lp
		}
	}
	return ""
}

// OpenInEditor opens a file with the configured editor.
func OpenInEditor(path string) error {
	s := config.Get()
	local := os.Getenv("LOCALAPPDATA")
	pf := os.Getenv("ProgramFiles")
	var exe string
	switch s.Editor {
	case config.EditorVSCode:
		exe = firstExisting("code", filepath.Join(local, "Programs", "Microsoft VS Code", "Code.exe"),
			filepath.Join(pf, "Microsoft VS Code", "Code.exe"), "/usr/bin/code", "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code")
	case config.EditorSublime:
		exe = firstExisting("subl", filepath.Join(pf, "Sublime Text", "subl.exe"), filepath.Join(pf, "Sublime Text 3", "subl.exe"),
			filepath.Join(pf, "Sublime Text", "sublime_text.exe"), "/Applications/Sublime Text.app/Contents/SharedSupport/bin/subl")
	case config.EditorNotepad:
		if runtime.GOOS == "windows" {
			exe = "notepad.exe"
		} else {
			exe = firstExisting("gedit", "kate", "mousepad", "xed", "nano")
		}
	case config.EditorCustom:
		exe = s.CustomEditor
	}
	if exe == "" {
		return OpenDefault(path)
	}
	cmd := exec.Command(exe, path)
	return cmd.Start()
}

// OpenDefault opens a file or folder with the OS default handler.
func OpenDefault(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			cmd = exec.Command("explorer.exe", path)
		} else {
			cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
		}
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}
