package app

import (
	"os"
	"path/filepath"
	"testing"
	"github.com/egoist/mygo/ui"
)

// #1568: 启动页, chosen on a mode's card in 设置, is the page the mode opens on
// at the next launch. The mode in use stays where it is.
func TestStartPage1568(t *testing.T) {
	a, tt := allModesApp(t)
	file := filepath.Join(t.TempDir(), "settings.json")
	a.settingsFile = file
	for _, tc := range []struct {
		mode        appMode
		label, page string
	}{
		{modeBili, "热门", "popular"},
		{modeYouTube, "订阅", "subs"},
		{modeTikTok, "关注", "tt-follow"},
	} {
		a.settingsOpen = false
		a.switchMode(tc.mode)
		tt.Frame()
		a.openModeSettings(tc.mode)
		tt.Frame()
		clickScrolled(t, tt, "启动页选择")
		tt.Frame()
		item, ok := tt.AccessByRole(ui.RoleOption, tc.label)
		if !ok {
			t.Fatalf("%v offers no %s: %q", tc.mode, tc.label, tt.Texts())
		}
		tt.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
		tt.Frame()
		if got := a.startPages[tc.mode.String()]; got != tc.page {
			t.Fatalf("%v: chose %s, kept %q", tc.mode, tc.label, got)
		}
	}
	a.settingsOpen = false
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}

	next, tt := allModesApp(t)
	next.loadSettings(file)
	for m, page := range map[appMode]string{modeYouTube: "subs"} {
		next.switchMode(m)
		tt.Frame()
		if got := dockPageAt(t, next, m); got != page {
			t.Errorf("%v opens on %s, want %s", m, got, page)
		}
	}
	next.switchMode(modeBili)
	tt.Frame()
	if next.bili.root != biliRootPopular {
		t.Errorf("B 站 opens on %s", next.bili.root.title())
	}
	next.switchMode(modeTikTok)
	if next.pages[0] != next.ttFollow {
		t.Errorf("TikTok opens on %s", next.pages[0].title)
	}
}

// A 启动页 the sidebar has since hidden, or no longer has, gives way to one it shows.
func TestStartPageHidden1568(t *testing.T) {
	a, tt := allModesApp(t)
	file := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(file, []byte(`{"startPages":{"youtube":"gone","bilibili":"popular"},"hiddenBiliDock":["popular"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadSettings(file)
	a.switchMode(modeYouTube)
	tt.Frame()
	if got := dockPageAt(t, a, modeYouTube); got != "home" {
		t.Errorf("YouTube opens on %s, want home", got)
	}
	a.switchMode(modeBili)
	tt.Frame()
	if a.bili.root != biliRootHome {
		t.Errorf("B 站 opens on %s", a.bili.root.title())
	}
}

