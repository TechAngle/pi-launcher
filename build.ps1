# Builds pi-launcher.exe.
#
# -tags nucular_shiny selects nucular's software renderer. The default Gio
# backend uploads every glyph as its own GPU texture (per text colour) and
# used ~200 MB; the software renderer stays around 70 MB.
# -H windowsgui hides the console window for the GUI (CLI mode re-attaches).
go build -tags nucular_shiny -ldflags "-H windowsgui -s -w" -o pi-launcher.exe ./cmd/pi-launcher
if ($LASTEXITCODE -eq 0) { Write-Host "built pi-launcher.exe" }
exit $LASTEXITCODE
