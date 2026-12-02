//go:build !windows

package java

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

func registryCandidates() []candidate { return nil }
