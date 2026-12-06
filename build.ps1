# Builds pi-launcher.exe (window) and pi-launcher-tui.exe (terminal).
#
# -tags nucular_shiny selects nucular's software renderer. The default Gio
# backend uploads every glyph as its own GPU texture (per text colour) and
# used ~200 MB; the software renderer stays around 70 MB.
# -H windowsgui hides the console window for the GUI (CLI mode re-attaches).
go build -tags nucular_shiny -ldflags "-H windowsgui -s -w" -o pi-launcher.exe ./cmd/pi-launcher
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
# the console build starts in the terminal interface
go build -tags nucular_shiny -ldflags "-X main.startTUI=1 -s -w" -o pi-launcher-tui.exe ./cmd/pi-launcher
if ($LASTEXITCODE -eq 0) { Write-Host "built pi-launcher.exe and pi-launcher-tui.exe" }
exit $LASTEXITCODE
