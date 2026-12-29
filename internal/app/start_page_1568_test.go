package app

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
)

// #1568: 启动页, chosen on a mode's card in 设置, is the page the mode opens on
// at the next launch. The mode in use stays where it is. B 站 picks any of
// its sidebar pages; 抖音's own 抖音启动页 offers 精选 or 推荐.
func TestStartPage1568(t *testing.T) {
	a, tt := allModesApp(t)
	file := filepath.Join(t.TempDir(), "settings.json")
	a.settingsFile = file

	a.switchMode(modeBili)
	tt.Frame()
	a.openModeSettings(modeBili)
	tt.Frame()
	clickScrolled(t, tt, "启动页选择")
	tt.Frame()
	item, ok := tt.AccessByRole(ui.RoleOption, "热门")
	if !ok {
		t.Fatalf("B 站 offers no 热门: %q", tt.Texts())
	}
	tt.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
	tt.Frame()
	if got := a.startPages[modeBili.String()]; got != "popular" {
		t.Fatalf("B 站: chose 热门, kept %q", got)
	}

	a.settingsOpen = false
	a.switchMode(modeDouyin)
	tt.Frame()
	a.openModeSettings(modeDouyin)
	tt.Frame()
	r, ok := tt.Find("抖音启动页选择")
	if !ok {
		t.Fatalf("抖音 offers no 抖音启动页选择: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W*0.75, r.Y+r.H/2) // 推荐, the second segment
	tt.Frame()
	if a.launchPage != "feed" {
		t.Fatalf("抖音: chose 推荐, kept %q", a.launchPage)
	}

	a.settingsOpen = false
	if err := a.flushSettings(); err != nil {
		t.Fatal(err)
	}

	next, tt := allModesApp(t)
	next.mode = modeDouyin // a fresh launch, before the saved mode lands
	next.loadSettings(file)
	next.mode = modeDouyin
	next.switchMode(modeBili)
	tt.Frame()
	if next.bili.root != biliRootPopular {
		t.Errorf("B 站 opens on %s", next.bili.root.title())
	}
	if next.launchPage != "feed" || next.launchRoot() != next.feed {
		t.Errorf("抖音 opens on %s", next.launchRoot().title)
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
	a.switchMode(modeDouyin)
	tt.Frame()
	if a.pages[0] != a.feed {
		t.Errorf("抖音 opens on %s, want 推荐", a.pages[0].title)
	}
	a.switchMode(modeBili)
	tt.Frame()
	if a.bili.root != biliRootHome {
		t.Errorf("B 站 opens on %s", a.bili.root.title())
	}
}
