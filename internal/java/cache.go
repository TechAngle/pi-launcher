package java

import (
	"encoding/json"
	"os"
	"os/exec"
)

// Hide prevents a console window from flashing on Windows.
func Hide(cmd *exec.Cmd) { hideWindow(cmd) }

// LoadCache reads previously scanned installs.
func LoadCache(path string) []Install {
	var out []Install
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	// drop installs that disappeared
	valid := out[:0]
	for _, i := range out {
		if _, err := os.Stat(i.Path); err == nil {
			valid = append(valid, i)
		}
	}
	return valid
}

// SaveCache writes the scan result.
func SaveCache(path string, installs []Install) error {
	data, err := json.MarshalIndent(installs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
