package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The proxy setting persists, and a saved mode naming a removed platform
// falls back to the aggregate home instead of opening nothing.
func TestSettingsPersistProxyAndRemovedModeFallsBack(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "settings.json")
	a := &app{settingsFile: file, mode: modeDouyin}
	if err := a.applyProxySetting("socks5://127.0.0.1:1080"); err != nil {
		t.Fatalf("applyProxySetting: %v", err)
	}
	flushTestSettings(t, a)

	b := &app{}
	b.loadSettings(file)
	if b.mode != modeDouyin {
		t.Fatalf("reloaded mode = %v, want Douyin", b.mode)
	}
	if b.proxyURL != "socks5://127.0.0.1:1080" {
		t.Fatalf("reloaded proxyURL = %q", b.proxyURL)
	}

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), `"douyin"`, `"tiktok"`, 1))
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	c := &app{}
	c.loadSettings(file)
	if c.mode != modeHome {
		t.Fatalf("removed mode reloaded as %v, want home", c.mode)
	}
}
