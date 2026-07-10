package bootstrap

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

type ListenerInfo struct {
	Endpoint  string `json:"endpoint"`
	Token     string `json:"token"`
	ProcessID int    `json:"processId"`
}

func BuildListenerInfo(addr net.Addr, token string) ListenerInfo {
	return ListenerInfo{
		Endpoint:  fmt.Sprintf("http://%s", addr.String()),
		Token:     token,
		ProcessID: os.Getpid(),
	}
}

func WriteListenerInfo(path string, info ListenerInfo) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	content, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}

	content = append(content, '\n')
	return os.WriteFile(path, content, 0o600)
}
