# PI Launcher (Project Independent Launcher)

An offline-first Minecraft launcher for Windows, written in Go with the [nucular](https://github.com/aarzilli/nucular) GUI library, with six accent themes (pink, red, gray, lime, yellow, blue), each on a white or black background.

## Features

- **Offline usernames.** The first run creates `PIL_player<4 digits>`. Add, remove and switch names from the **Username** list in the header (**⚙ Manage users…**) or in Settings. UUIDs are generated the same way vanilla servers do it for offline players.
- **Instance groups.** Sort instances into named, coloured groups that show as foldable sections in the instance list. Use **Groups…** under the list (or **Edit groups…** in an instance's settings) to create, rename, recolour (11 presets or any `#rrggbb`), reorder and delete groups. Deleting a group keeps its instances. Each instance picks its group in **Instance settings → Group**. Groups are stored in `<data>/groups.json`.
- **Two instance formats**, chosen when the instance is created and fixed after that:
  - **Instance:** only the game files (mods, configs, saves) live in the instance folder. `versions/`, `libraries/` and `assets/` are shared in `<data>/shared`.
  - **Full:** the instance folder holds its own complete copy of the version, so it is fully standalone.
- **Vanilla, Fabric, Quilt, Forge and NeoForge.** Forge and NeoForge are installed by running their official installer with `--installClient`.
- **Modrinth modpacks** (`.mrpack`) and **CurseForge modpacks** (`manifest.json` zips). The list keeps loading as you scroll, and each pack shows its full description with headings, lists and images (PNG, JPEG, GIF, WebP; SVG badges are skipped), plus its gallery. Each one gets an optional **"Check for updates"** checkbox and a one-click update. An update replaces only the files that came from the pack.
- **Mods tab** for building an instance by hand:
  - Search Modrinth or CurseForge, filtered to the instance's Minecraft version and loader.
  - Required dependencies are installed automatically.
  - Enable/disable (`.disabled`) or delete files, and update all mods at once.
  - Works for resource packs and shader packs too.
- **Java scanning like Prism.** It looks in:
  - `JAVA_HOME` and `PATH`
  - the Windows registry: JavaSoft, Adoptium, Zulu, Liberica, Microsoft, Corretto and Semeru keys
  - vendor folders under Program Files
  - Minecraft launcher runtimes (including the Store version)
  - Prism, PolyMC, TLauncher and ATLauncher Java folders, plus `~/.jdks`, Scoop and SDKMAN

  Each candidate is probed (`-XShowSettings:properties`) and duplicates are merged by `java.home`. Every Minecraft version automatically gets the Java major version it needs. You can override this globally or per instance.
- **Java downloads.** When no installed Java fits a Minecraft version, the launcher downloads the one it needs (8, 16, 17, 21 or 25) before starting the game. These are the same Java builds Mojang's official launcher uses. The **Java** tab can also download any of them by hand. See [Java](#java).
- **Keyboard shortcuts.** Switch tabs with **Ctrl+1…9**, search with **Ctrl+F**, refresh with **F5**, pick and play an instance with the arrows and **Enter**, and more. **F1** lists them. See [Keyboard shortcuts](#keyboard-shortcuts).
- **Terminal version.** `pi-launcher-tui.exe` (or `pi-launcher.exe --tui`) is the same launcher driven by the keyboard in a terminal: play, stop and repair instances, read live game logs, create instances, install Modrinth modpacks, manage players and the main settings. See [Terminal interface](#terminal-interface).
- **Skins and capes, offline.** Every player name can have its own skin (classic or slim) and cape on the **Skins** tab, which shows the player in 3D (drag to turn it) and previews a file before you use it. Other PI Launcher players see your skin once it is on [Ely.by](https://ely.by). Each instance turns them on or off in its settings (**Use the launcher's skins**; on by default). See [Skins](#skins).
- **In-game overlay.** Press **Shift+F1** in the game for a panel with the play time, what you're doing, the game's memory and buttons for screenshots, the game folder, the game log and stopping the game. Finished downloads pop up in the corner while you play. See [In-game overlay](#in-game-overlay).
- **Logs.** Every launch writes `<data>/logs/<instance>/<timestamp>.log`. The built-in viewer has:
  - colouring by level (debug/info/warn/error, stack traces, launcher lines)
  - a filter box and per-level toggles
  - wrap, and follow for live games
  - copy
  - a memory cap: each window keeps at most the last 50,000 lines, and a running game keeps its last 20,000 lines in memory. The log file always has everything.

  **Open in editor** uses VS Code, Sublime Text, Notepad, the system default or a custom program (set this in Settings).


## Keyboard shortcuts

The window version has these shortcuts; **F1** shows them in the launcher. They work while no dialog is open, and keys a text field uses (Enter, arrows, Ctrl+V...) stay with the field.

| Keys | What they do |
| --- | --- |
| **Ctrl+1** … **Ctrl+9** | Open a tab, in the order of the sidebar |
| **Ctrl+Tab** / **Ctrl+Shift+Tab**, **Ctrl+PgDn** / **Ctrl+PgUp** | Next / previous tab |
| **Ctrl+F** | Go to the search field of the tab (New instance, Modrinth, CurseForge, Mods) or of a log window |
| **F5** | Refresh the tab: instances, search results, mods, Ely.by skin, Java scan, logs |
| **↑** / **↓** | Previous / next instance in the list (Instances tab) |
| **Enter** | Play the selected instance (Instances tab) |
| **Ctrl+Enter** | Play the selected instance from any tab |
| **Esc** | Leave a text field; close a dialog or log window |
| **Ctrl+C**, **X**, **V**, **A**, **Z** | Copy, cut, paste, select all and undo in text fields (right-click gives Cut / Copy / Paste too) |
| **Ctrl+=** / **Ctrl+-** / **Ctrl+0** | Bigger / smaller interface; default size (saved like the UI scale in Settings) |
| **Ctrl+,** | Settings |
| **Ctrl+U** | Manage users |
| **F1** | The list of shortcuts |
| **Ctrl+Q** | Close PI Launcher |

In dialogs, **Enter** presses the main button and **Esc** cancels. Pasting into a one-line field drops line breaks at the ends of the copied text and turns the ones inside into spaces.

## Java

The launcher picks Java for each launch in this order:

1. the instance's own Java setting,
2. the Java chosen on the **Java** tab,
3. the best installed Java for the version's major version (found by the scan),
4. a download of that version, unless **Download the Java a game needs when it isn't installed** is turned off on the **Java** tab,
5. a newer installed Java, as a last resort.

Downloads come from Mojang's Java runtime index (`piston-meta.mojang.com`), so they are the builds the official launcher uses. Every file is checked against its SHA-1. Each version goes to `<data>/java/<component>/` (for example `java-runtime-delta` for Java 21), shows as **PI Launcher** in the Java list and is used only by this launcher. The status line shows the download's progress, and it can be cancelled. An interrupted download resumes where it stopped. Pressing a version's button again updates it to Mojang's newest build of it.

On Windows on ARM, Java 21 and 25 are native; Java 8, 16 and 17 use the x64 builds.

## In-game overlay

While a game runs, PI Launcher keeps a see-through window over it. It is a separate window, not a mod, so it works with every Minecraft version and loader and changes nothing in the game.

- **Shift+F1** (while the game is in front) opens the panel: the instance, what you're doing (main menu, world or server), play time, the game's memory use and its maximum, and the time. Its buttons open the **Screenshots** folder, the **Game folder** and the **Game log**; **Stop game** needs a second click.
- **Shift+F1**, **Esc** or a click next to the panel closes it.
- In a window, opening the panel moves the focus to it. Minecraft then shows its pause menu (singleplayer pauses) and frees the mouse. Closing the panel gives the focus back to the game.
- In fullscreen the game keeps the focus, so it doesn't minimize. Press **Esc** in the game to get the mouse, then click the panel.
- The first time the game window comes to the front, a notice in its top-right corner reminds you of Shift+F1. Downloads and installs that finish or fail while you play show there too.
- Shift+F1 is taken only while a game window is in front; other programs get it as usual. If another program already uses Shift+F1, the launcher log says so and the overlay can't be opened.
- Turn it off in **Settings → In-game overlay** (or on the terminal version's Settings screen).
- Windows only. It is drawn by the launcher, so it needs the launcher to stay open while you play (closing the launcher leaves the game running without it).

## Skins

The **Skins** tab gives each offline player name a skin and a cape. Pick a PNG with **Browse…** (or paste its path): the player in the 3D view puts it on at once, so you can look at it from every side (drag to turn) before you press **Use as skin** or **Use as cape**. Choose the **Classic (Steve)** or **Slim (Alex)** model. Skins must be 64×64 or 64×32 pixels; capes 64×32 (or 22×17, or a larger 2:1 image). They are stored in `<data>/skins/<name>/`.

Skins are local-first: a skin set here works offline and is never uploaded by the launcher.

- When an instance with skins turned on starts, the launcher runs a small skin server on `127.0.0.1` (a random port) and starts the game with [authlib-injector](https://github.com/yushijinhun/authlib-injector) as a Java agent pointed at it, so the game asks the launcher, not Mojang, for the players' textures.
- authlib-injector is bundled in the exe (see [internal/skins/agent](internal/skins/agent) for the version, checksum and licence) and written to `<data>/skins/authlib-injector.jar` when needed.
- Players keep the vanilla offline UUID, so worlds and player data are the same with skins on or off.
- Turn skins off for an instance with **Instance settings → Skins**. Then the game starts exactly as before, with no agent.
- The launch log shows `[PI] Skins: on`, `off for this instance`, or `none set for <name>, Ely.by off`.

### Sharing skins through Ely.by

[Ely.by](https://ely.by) is a free skin service many offline launchers use: anyone can look up the skin of an Ely.by account by its name. PI Launcher uses it to share skins between players:

- A player with no skin on this PC wears their Ely.by skin, in the Skins tab and in the game. That goes for you and for everyone else in the world.
- To let others see your skin, sign in to Ely.by with an account that has your player name (sign-up is free), add your skin there and put it on. **Upload to Ely.by** on the Skins tab opens the page (and the folder with your `skin.png`); the tab tells you whether others see the skin you have here, a different one, or none.
- Other PI Launcher players (and players of other launchers that show Ely.by skins) see it in LAN worlds opened by a PI Launcher player (the host's launcher hands everyone's skins to the game) and on servers that load skins from Ely.by. Servers in offline mode that don't load skins send no skins at all, so there everyone keeps the default skin.
- A skin you set here that is the same picture as your Ely.by one is given to the game with its Ely.by address, so it works for the other players too.
- Every PI Launcher signs textures with the same key, so games started by different PI Launchers accept each other's skins. The key protects nothing (all players are offline); it only satisfies the game's signature check.
- The launcher asks Ely.by for the names of the players whose skins the game needs (and of the player shown on the Skins tab), and keeps the answers for 10 minutes. Turn it off with **Show skins from Ely.by** on the Skins tab (or *Skins from Ely.by* in the terminal settings); then nothing is looked up and players without a skin here wear the default one.
- If someone else owns your name on Ely.by, others see their skin instead of yours.

## Terminal interface

`pi-launcher-tui.exe` is a console build of the same program. It opens the launcher in the terminal it was started from (Windows Terminal, PowerShell, cmd) and uses the same data folder, instances, players and settings as the window version, so both can be used side by side. `pi-launcher.exe --tui` does the same in a new console window, and `pi-launcher-tui.exe --gui` opens the window version.

Switch screens with **Tab** / **Shift+Tab** or the digits **1–5**. The bottom line always lists the keys for the current screen.

| Screen | What it does |
| --- | --- |
| 1 Instances | List and details. **Enter** play, **s** stop, **r** install / repair, **l** game log (live while the game runs: **/** filter, **f** follow), **o** open the folder, **t** skins on/off, **d** delete, **n** new |
| 2 New instance | Name, format, Minecraft version (a filterable list; **Ctrl+S** shows snapshots), loader and loader version, then **Create & install** |
| 3 Modrinth | **/** to search modpacks, **Enter** to choose a version and install it, **f** for the instance format |
| 4 Usernames | **Enter** use, **a** add, **r** random name, **d** remove; shows who has a skin or cape |
| 5 Settings | Language, max memory, parallel downloads, Discord status and world/server names, the in-game overlay, downloading Java when needed; on the last row **←→** chooses a Java version and **Enter** downloads it |

Downloads run one at a time, with a progress bar in the status line. **Ctrl+X** cancels a download. **q** (or **Ctrl+C**) quits; while games are still running it asks first, and the games keep running after the launcher closes. Everything else (themes, fonts, choosing a Java, CurseForge, mods, groups, skins) is set in the window version.

## Discord Rich Presence

Your Discord profile follows what you do.

**In the launcher** (window or terminal version), the status shows **In the launcher** and, under it:

- the running download or install with its progress, such as "Installing Fabric 1.20.1 (40%)",
- the modpack you have selected on the Modrinth or CurseForge tab ("Looking at Better MC"),
- otherwise the tab or screen you're on, such as "Browsing Modrinth modpacks".

**While a game runs**, it shows **Playing <instance>**, the play time and what you're doing in the game, read from the game's log:

| In the game | Status |
| --- | --- |
| starting up | Loading the game |
| title screen and menus | In the main menu |
| a singleplayer world | Singleplayer: <world name> |
| a server | Playing on <server address> |

- The picture's tooltip shows the Minecraft version and loader.
- Modpack instances from Modrinth (and CurseForge, if an API key is set) show the modpack's own picture, with the launcher's in the corner, and a **View the modpack** button that links to its page. Discord shows buttons only to other people, not on your own profile.
- Server addresses that are IP addresses, or LAN and local servers, are never shown, only "Playing multiplayer". Turn off **Show the world or server name while playing** to hide world and server names entirely.
- The game doesn't log leaving a server on your own, so the server stays in the status until you join another world or server or close the game. Being kicked is logged and switches back to "In the main menu".
- Chat messages are ignored, so nobody can change your status by typing in chat.

When the game closes, the status goes back to the launcher one. Game status also works for `--run-full`.

Discord limits how often a status can change, so changes show up within a few seconds. If Discord starts after the launcher, the launcher connects within about 15 seconds.

It is on by default and uses the built-in PI Launcher Discord application. In **Settings → Discord Rich Presence** you can turn it off, turn world and server names off, or press **Test** to check that it works. The terminal version has the same two switches on its Settings screen.

The Application ID and the image are not in the settings window. They live in `<data>/discord_config.ini`, which is created on first start. **Edit file** in Settings opens it:

```ini
client_id=
; an asset key from the app's Rich Presence → Art Assets, or an https:// link
large_image=
```

Changes apply while the launcher runs. An empty `client_id` means the built-in app; put your own Application ID there to use your own app. Values set in Settings by older versions are moved into this file automatically.

The launcher talks to the desktop client over its local IPC pipe, so no extra libraries are needed.

## Fonts

Three fonts are embedded in the exe. Licenses are in [internal/fonts/NOTICE.md](internal/fonts/NOTICE.md).

- **Interface:** Lato Semibold (SIL Open Font License).
- **Symbols:** DejaVu Sans Bold fills in ♥ ▶ ■ ✕ ★, which Lato doesn't have.
- **Log viewer:** DejaVu Sans Mono.

In **Settings → Fonts** you can choose the interface font and the log font from the built-in fonts or any installed TrueType font (`.ttf`, `.ttc`), or point to a font file. You can also change the font size. A preview line shows Latin, Cyrillic, Greek, symbols and CJK.

Every font is a fallback chain: chosen font → DejaVu → Segoe UI Symbol → (optional) a Windows CJK font such as Microsoft YaHei. A character the chosen font lacks is taken from the next font that has it, instead of showing up as `?` or an empty box. The CJK fallback is off by default because it adds about 20 MB of memory.

Game output is read as UTF-8: the launcher starts Java with `-Dstdout.encoding=UTF-8` (and related flags). Lines that still arrive in the Windows ANSI code page, which older Java versions use, are converted. Cyrillic chat and log messages no longer turn into `?`.

## Languages

The interface is available in English, Ukrainian, Spanish and French. By default the launcher follows the Windows display language (falling back to English). To pick one yourself, use **Settings → Appearance → Language**; the choice is saved as `language` in `settings.json` and applies right away.

Translations use [go-i18n](https://github.com/nicksnyder/go-i18n). The texts live in [cmd/pi-launcher/locales](cmd/pi-launcher/locales), one YAML message file per language (`en.yaml`, `uk.yaml`, `es.yaml`, `fr.yaml`), and are embedded in the exe. Keys are nested and the code looks them up joined with dots, for example `tab.settings`. Values are templates: keep every `{{.Name}}` field, in any order. Counted messages have one entry per [plural form](https://cldr.unicode.org/index/cldr-spec/plural-rules) of the language, for example:

```yaml
browse:
  count:
    one: "{{.Count}} модпак"
    few: "{{.Count}} модпаки"
    many: "{{.Count}} модпаків"
    other: "{{.Count}} модпака"
```

A message missing from a translation falls back to English.

To add a language, copy `en.yaml` to `<code>.yaml` (an ISO 639-1 code such as `de`), translate the values and set `language.name` to the language's own name. `go test ./cmd/pi-launcher/` checks that every file has the same messages, fields and plural forms as English, and that every message used in the code exists and gets exactly the fields it uses.

## Building

With [Task](https://taskfile.dev) (`task --list` shows everything):

```powershell
task build      # pi-launcher.exe and pi-launcher-tui.exe
task run        # build and start; task run -- --list passes arguments
task ci         # gofmt check, go vet and all tests
task release    # dist/: the Windows .zip and SHA256SUMS.txt
task icon       # remake the exe icon from misc/icon/pi_launcher.png
task clean
```

Without Task, `.\build.ps1` builds both exes. It runs `go build -tags nucular_shiny -ldflags "-H windowsgui -s -w" -o pi-launcher.exe ./cmd/pi-launcher`, then the same build without `-H windowsgui` and with `-X main.startTUI=1` for `pi-launcher-tui.exe`.

PI Launcher currently builds for Windows only. The code for other systems (`*_other.go`, `*_unix.go`) is kept; building for them stops at `cmd/pi-launcher/unsupported.go`, and deleting that file brings them back.

The version shown in the launcher comes from `git describe`: a `v1.2.3` tag gives `1.2.3`, otherwise the commit id. Builds without Task show `0.1.0-dev`.

- `-tags nucular_shiny` selects nucular's software renderer. The default Gio backend keeps every glyph as a separate GPU texture for each text colour and used about 200 MB. The software renderer uses about 70–90 MB. Building without the tag still works; it just uses more memory.
- nucular comes from `third_party/nucular`, a copy with a crash fix (see `PI_LAUNCHER_PATCHES.md` there).
- The icon comes from `misc/icon/pi_launcher.png`. `go run ./tools/winres` (or `task icon`) turns it into `cmd/pi-launcher/rsrc_windows_*.syso` with every size Windows uses (16–256 px). `go build` links those files into the exe by itself, so they are committed; remake them after changing the picture. The launcher also puts the icon on its window, which the GUI toolkit would otherwise give the generic one.
- `-H windowsgui` hides the console for the GUI. CLI mode re-attaches to the console it was started from. The terminal interface needs a console of its own, hence the second build; `-X main.startTUI=1` makes it start in the terminal interface.

To look at memory use, start the launcher with `PI_PPROF=127.0.0.1:6060` and open `http://127.0.0.1:6060/debug/pprof/`. Nothing listens unless the variable is set.

## Command line

```text
pi-launcher --run-full --version <version> [--instance-name [name]] [--username <name>]
pi-launcher --list
pi-launcher --scan-java
pi-launcher --help
```

`--run-full` starts the game without opening the launcher window. The game output goes to the console and to the log file.

- If `--instance-name` is given with a name, that instance is used.
- If `--instance-name` has no value, or is left out, the launcher uses an instance named after the version.

Either way, if the instance doesn't exist yet it is created as a **Full** vanilla instance and installed first.

## Data folder

The data folder is `%APPDATA%\PILauncher` by default.

**Portable mode** keeps everything (settings, instances, worlds, logs, cache) in a `data` folder next to the exe, so the launcher can live on a USB stick:

- Turn it on or off in **Settings → Folders → Portable mode**. A caution explains that after the restart the launcher looks for all files in the local folder instead of the default one. Nothing is moved, so copy instances over yourself if you want them. **Restart now** applies it.
- The setting is the `portable.txt` file next to the exe. You can also create or delete it by hand.
- The exe must be in a writable folder, not Program Files.

`PI_LAUNCHER_HOME`, if set, overrides both.

## Updates

At startup PI Launcher asks GitHub for the latest release of `TechAngle/pi-launcher` (a fork's CI build uses its own repository). When a newer version is out, a dialog shows its release notes with **Download** (the Windows zip), **Release page**, **Skip this version** and **Later**. **Settings → Updates** turns the startup check off and has **Check now**. Development builds (a version that isn't a release tag, such as `0.1.0-dev` or a commit id) don't compare versions, so only **Check now** reports the latest release for them.

## Launcher log

The launcher writes what it does to `<data>\PILauncher.log`, using Go's `log/slog` text format. This is separate from the game logs in `<data>\logs`. It records:

- start and exit, with version, arguments and data folder,
- background tasks: start, finish or failure, and how long they took,
- installs and launches: Java choice, game PID, exit code and play time,
- created and deleted instances, groups and mod files, and portable-mode changes,
- Discord connection changes, failed HTTP requests, and errors shown in the status bar,
- crashes (Go panics), with their stack traces.

**Settings → Folders → Open log** opens it. **Detailed log**, or the environment variable `PI_LOG_LEVEL=debug`, adds every HTTP request and the Forge/NeoForge installer output. The file is appended across runs; at 5 MB it moves to `PILauncher.1.log` and a new one starts.

When every request fails at once with `bind: An attempt was made to access a socket in a way forbidden by its access permissions` (Windows error 10013), the system itself keeps the launcher off the internet: a firewall, an antivirus, or a sandbox it was started from (for example a shell that blocks network access). The launcher then says so instead of showing the raw error, and the log has one warning about it. Start the launcher normally, for example from Explorer, or allow it in your security software.

## CurseForge

The CurseForge API needs a free key. Get one at <https://console.curseforge.com> and paste it in **Settings → CurseForge**. Modrinth works without a key.

## Continuous integration

`.github/workflows/ci.yml` runs on every push to `main` and on pull requests. It runs `task ci` and `task release` on Windows and keeps the archives as the run's `pi-launcher` artifact.

Pushing a tag that starts with `v` also creates a GitHub release with those files:

```powershell
git tag v0.1.0
git push origin v0.1.0
```

## Tests

`task test` runs all offline tests.

```powershell
go test ./internal/richdoc/ ./internal/discord/
```

These run offline: the description parser (Markdown and HTML) and the Discord presence logic.

```powershell
go test -tags integration ./internal/platform/
```

These integration tests use the network: they check loader version lists and a Modrinth mod install with its dependencies.

`go test -tags integration ./internal/discord/` checks the Discord IPC connection. It needs the Discord desktop client to be running.
