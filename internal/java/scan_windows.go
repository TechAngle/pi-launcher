//go:build windows

package java

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// registryCandidates mirrors Prism's registry scanning: it looks at the
// JavaSoft keys plus the keys written by the common OpenJDK vendors' MSIs.
func registryCandidates() []candidate {
	var out []candidate
	roots := []struct {
		key  registry.Key
		path string
		src  string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\JavaSoft\Java Runtime Environment`, "Registry (Oracle JRE)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\JavaSoft\Java Development Kit`, "Registry (Oracle JDK)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\JavaSoft\JRE`, "Registry (Oracle JRE)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\JavaSoft\JDK`, "Registry (Oracle JDK)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Eclipse Adoptium`, "Registry (Adoptium)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Eclipse Foundation`, "Registry (Eclipse)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\AdoptOpenJDK`, "Registry (AdoptOpenJDK)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Azul Systems\Zulu`, "Registry (Zulu)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\BellSoft\Liberica`, "Registry (Liberica)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\JDK`, "Registry (Microsoft)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Semeru`, "Registry (Semeru)"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Amazon Corretto`, "Registry (Corretto)"},
		{registry.CURRENT_USER, `SOFTWARE\Eclipse Adoptium`, "Registry (Adoptium)"},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\JDK`, "Registry (Microsoft)"},
	}
	views := []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY}
	for _, r := range roots {
		for _, view := range views {
			walkRegistry(r.key, r.path, view, 0, func(home string) {
				home = strings.TrimSpace(home)
				if home == "" {
					return
				}
				out = append(out, candidate{filepath.Join(home, "bin", "java.exe"), r.src})
			})
		}
	}
	return out
}

func walkRegistry(root registry.Key, path string, view uint32, depth int, found func(string)) {
	if depth > 5 {
		return
	}
	k, err := registry.OpenKey(root, path, registry.READ|view)
	if err != nil {
		return
	}
	defer k.Close()
	for _, name := range []string{"JavaHome", "Path", "InstallationPath"} {
		if v, _, err := k.GetStringValue(name); err == nil {
			found(v)
		}
	}
	subs, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return
	}
	for _, s := range subs {
		walkRegistry(root, path+`\`+s, view, depth+1, found)
	}
}
