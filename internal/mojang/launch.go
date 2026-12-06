package mojang

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// OfflineUUID returns the same UUID the vanilla server uses for offline players.
func OfflineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = (h[6] & 0x0f) | 0x30
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// LaunchOptions describes everything needed to build a command line.
type LaunchOptions struct {
	VersionID       string
	GameDir         string
	NativesDir      string
	Username        string
	MinMemoryMB     int
	MaxMemoryMB     int
	ExtraJVM        []string
	Width           int
	Height          int
	LauncherName    string
	LauncherVersion string
	// UserType and AccessToken default to an offline ("legacy", "0") session.
	UserType    string
	AccessToken string
}

// Command is a prepared java invocation (without the java executable itself).
type Command struct {
	Args      []string
	JavaMajor int
	MainClass string
}

var placeholder = regexp.MustCompile(`\$\{([a-zA-Z_]+)\}`)

// BuildCommand resolves version, prepares natives/legacy assets and returns the arguments.
func (d Dirs) BuildCommand(o LaunchOptions) (*Command, error) {
	v, err := d.Resolve(o.VersionID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.GameDir, 0o755); err != nil {
		return nil, err
	}
	if o.NativesDir == "" {
		o.NativesDir = filepath.Join(d.Versions(), o.VersionID, "natives")
	}
	if err := d.extractNatives(v, o.NativesDir); err != nil {
		return nil, err
	}
	assetsRoot, err := d.prepareLegacyAssets(v, o.GameDir)
	if err != nil {
		return nil, err
	}

	// classpath
	sep := string(os.PathListSeparator)
	var cp []string
	seen := map[string]bool{}
	for _, l := range v.Libraries {
		if !rulesAllow(l.Rules, nil) {
			continue
		}
		if l.nativeClassifier() != "" && (l.Downloads == nil || l.Downloads.Artifact == nil) {
			continue
		}
		p := d.LibraryPath(l)
		if seen[p] {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("missing library %s (%s) – reinstall the version", l.Name, p)
		}
		seen[p] = true
		cp = append(cp, p)
	}
	jarID := v.Jar
	if jarID == "" {
		jarID = v.ID
	}
	if _, err := os.Stat(d.VersionJar(jarID)); err == nil {
		cp = append(cp, d.VersionJar(jarID))
	}

	uuid := OfflineUUID(o.Username)
	if o.UserType == "" {
		o.UserType = "legacy"
	}
	if o.AccessToken == "" {
		o.AccessToken = "0"
	}
	vars := map[string]string{
		"auth_player_name":    o.Username,
		"version_name":        o.VersionID,
		"game_directory":      o.GameDir,
		"assets_root":         d.Assets(),
		"game_assets":         assetsRoot,
		"assets_index_name":   d.assetIndexID(v),
		"auth_uuid":           strings.ReplaceAll(uuid, "-", ""),
		"auth_access_token":   o.AccessToken,
		"auth_session":        o.AccessToken,
		"auth_xuid":           "0",
		"clientid":            "0",
		"user_type":           o.UserType,
		"user_properties":     "{}",
		"version_type":        v.Type,
		"natives_directory":   o.NativesDir,
		"launcher_name":       o.LauncherName,
		"launcher_version":    o.LauncherVersion,
		"classpath":           strings.Join(cp, sep),
		"classpath_separator": sep,
		"library_directory":   d.Libraries(),
		"resolution_width":    fmt.Sprint(o.Width),
		"resolution_height":   fmt.Sprint(o.Height),
	}
	if vars["version_type"] == "" {
		vars["version_type"] = "release"
	}
	expand := func(s string) string {
		return placeholder.ReplaceAllStringFunc(s, func(m string) string {
			k := m[2 : len(m)-1]
			if val, ok := vars[k]; ok {
				return val
			}
			return m
		})
	}
	feats := Features{"has_custom_resolution": o.Width > 0 && o.Height > 0}

	var jvm, game []string
	if o.MinMemoryMB > 0 {
		jvm = append(jvm, fmt.Sprintf("-Xms%dM", o.MinMemoryMB))
	}
	if o.MaxMemoryMB > 0 {
		jvm = append(jvm, fmt.Sprintf("-Xmx%dM", o.MaxMemoryMB))
	}
	jvm = append(jvm, o.ExtraJVM...)

	if v.Arguments != nil && len(v.Arguments.JVM) > 0 {
		for _, a := range v.Arguments.JVM {
			if !rulesAllow(a.Rules, feats) {
				continue
			}
			for _, s := range a.Values {
				jvm = append(jvm, expand(s))
			}
		}
	} else {
		// pre-1.13 versions: add the classic arguments ourselves
		if runtime.GOOS == "windows" {
			jvm = append(jvm, "-XX:HeapDumpPath=MojangTricksIntelDriversForPerformance_javaw.exe_minecraft.exe.heapdump")
		}
		if runtime.GOOS == "darwin" {
			jvm = append(jvm, "-XstartOnFirstThread")
		}
		jvm = append(jvm,
			"-Djava.library.path="+o.NativesDir,
			"-Dminecraft.launcher.brand="+o.LauncherName,
			"-Dminecraft.launcher.version="+o.LauncherVersion,
			"-cp", vars["classpath"])
	}
	if v.Arguments != nil && len(v.Arguments.Game) > 0 {
		for _, a := range v.Arguments.Game {
			if !rulesAllow(a.Rules, feats) {
				continue
			}
			for _, s := range a.Values {
				game = append(game, expand(s))
			}
		}
	}
	if v.MinecraftArguments != "" {
		for _, s := range strings.Fields(v.MinecraftArguments) {
			game = append(game, expand(s))
		}
		if o.Width > 0 && o.Height > 0 {
			game = append(game, "--width", vars["resolution_width"], "--height", vars["resolution_height"])
		}
	}
	if v.MainClass == "" {
		return nil, fmt.Errorf("version %s has no main class", v.ID)
	}
	args := append(jvm, v.MainClass)
	args = append(args, game...)
	major := 8
	if v.JavaVersion != nil && v.JavaVersion.MajorVersion > 0 {
		major = v.JavaVersion.MajorVersion
	}
	return &Command{Args: args, JavaMajor: major, MainClass: v.MainClass}, nil
}

// RequiredJava returns the java major version a version wants (8 when unknown).
func (d Dirs) RequiredJava(id string) int {
	v, err := d.Resolve(id)
	if err != nil || v.JavaVersion == nil || v.JavaVersion.MajorVersion == 0 {
		return 8
	}
	return v.JavaVersion.MajorVersion
}
