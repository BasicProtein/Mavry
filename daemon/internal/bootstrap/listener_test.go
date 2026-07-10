package bootstrap

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildListenerInfoUsesActualLoopbackAddress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	info := BuildListenerInfo(listener.Addr(), "token-value")

	if info.Endpoint == "http://127.0.0.1:0" {
		t.Fatalf("endpoint used unresolved port: %s", info.Endpoint)
	}
	if info.Token != "token-value" {
		t.Fatalf("token = %q, want token-value", info.Token)
	}
	if info.ProcessID != os.Getpid() {
		t.Fatalf("process id = %d, want %d", info.ProcessID, os.Getpid())
	}
}

func TestWriteListenerInfoCreatesReadableJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "listener.json")
	info := ListenerInfo{
		Endpoint:  "http://127.0.0.1:49152",
		Token:     "token-value",
		ProcessID: 1234,
	}

	if err := WriteListenerInfo(path, info); err != nil {
		t.Fatalf("write listener info: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read listener info: %v", err)
	}

	var decoded ListenerInfo
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("decode listener info: %v", err)
	}

	if decoded != info {
		t.Fatalf("decoded = %#v, want %#v", decoded, info)
	}
}
