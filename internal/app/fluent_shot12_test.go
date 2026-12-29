package app

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFluentShot12: unified sidebar on both platforms, merged
// 平台与账号 settings, unified 侧栏条目 list. DY_FLUENT_SHOT12=dir.
func TestFluentShot12(t *testing.T) {
	dir := os.Getenv("DY_FLUENT_SHOT12")
	if dir == "" {
		t.Skip("no DY_FLUENT_SHOT12")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := fullDouyinDockApp(t, true)
	a.dockLabels = true
	tt := newTesterSized(a, 1440, 900)
	tt.Frame()
	shoot(t, tt, filepath.Join(dir, "01-douyin-sidebar.png"))

	b, bt := newBiliPlayingApp(t, &stubBiliService{})
	bt.SetSize(1440, 900)
	bt.Frame()
	shoot(t, bt, filepath.Join(dir, "01b-bili-sidebar.png"))
	_ = b

	a.openSettings(settingsModes)
	tt.Frame()
	shoot(t, tt, filepath.Join(dir, "02-settings-platform-accounts.png"))

	a.openSettings(settingsLook)
	tt.Frame()
	shoot(t, tt, filepath.Join(dir, "03-settings-look.png"))
}
