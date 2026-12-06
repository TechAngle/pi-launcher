package skins

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"sync"
)

// authlib-injector (https://github.com/yushijinhun/authlib-injector) ships
// inside the launcher, so skins work without ever going online; see
// agent/README.md for the version and licence.
//
//go:embed agent/authlib-injector.jar
var agentJar []byte

var agentMu sync.Mutex

func agentPath() string { return filepath.Join(Dir(), "authlib-injector.jar") }

// Agent writes the bundled authlib-injector next to the skins (when it isn't
// there already) and returns its path.
func Agent() (string, error) {
	agentMu.Lock()
	defer agentMu.Unlock()
	p := agentPath()
	if have, err := os.ReadFile(p); err == nil && bytes.Equal(have, agentJar) {
		return p, nil
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, agentJar, 0o644); err != nil {
		return "", err
	}
	return p, os.Rename(tmp, p)
}

// JVMArgs returns the Java arguments that make a game take its skins from
// the launcher.
func JVMArgs() ([]string, error) {
	jar, err := Agent()
	if err != nil {
		return nil, err
	}
	url, err := Serve()
	if err != nil {
		return nil, err
	}
	return []string{
		"-javaagent:" + jar + "=" + url,
		"-Dauthlibinjector.noShowServerName",
	}, nil
}
