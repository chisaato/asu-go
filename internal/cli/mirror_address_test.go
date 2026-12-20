package cli

import (
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestResolveMirrorCacheURL(t *testing.T) {
	logger := zap.NewNop()

	got, ok := resolveMirrorCacheURL("http://192.168.5.25:8965/", ":8965", logger)
	if !ok || got != "http://192.168.5.25:8965" {
		t.Fatalf("手工覆盖应优先并去掉末尾斜杠: %q %v", got, ok)
	}

	if _, ok := resolveMirrorCacheURL("", "127.0.0.1:8965", logger); ok {
		t.Fatal("回环监听地址不应返回可用地址")
	}

	got, ok = resolveMirrorCacheURL("", "192.168.5.25:8965", logger)
	if !ok || got != "http://192.168.5.25:8965" {
		t.Fatalf("明确监听地址应直接使用: %q %v", got, ok)
	}

	got, ok = resolveMirrorCacheURL("", ":8965", logger)
	if !ok || !strings.HasPrefix(got, "http://") || !strings.HasSuffix(got, ":8965") {
		t.Fatalf("通配监听应推断出带端口的地址: %q %v", got, ok)
	}

	if _, ok := resolveMirrorCacheURL("", "unix:///run/asu.sock", logger); ok {
		t.Fatal("无法推断时不应返回地址")
	}
}
