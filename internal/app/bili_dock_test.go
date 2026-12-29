package app

import (
	"slices"
	"testing"
)

func TestBiliDockSettings(t *testing.T) {
	t.Parallel()
	a, tt, _ := newBiliTestApp(t, &stubBiliService{})
	file := a.settingsFile
	a.loadSettings(file)
	b := a.ensureBili()
	want := []string{"hist", "local-fav", "watchlater", "downloads", "home", "dynamic", "popular", "rank", "pgc", "live", "live-following", "mine"}
	if got := a.biliSidebar.ordered(); !slices.Equal(got, want) || len(a.biliSidebar.hidden) != 0 {
		t.Fatalf("default sidebar = %v hidden %v", got, a.biliSidebar.hidden)
	}
	// Sidebar entries are one list for every platform in 外观与窗口 now;
	// entries no longer reorder, and shared ones hide everywhere at once.
	a.openSettings(settingsLook)
	tt.Frame()
	if !tt.HasText("侧栏条目") {
		t.Fatalf("missing sidebar settings: %q", tt.Texts())
	}
	for _, label := range []string{"显示 历史", "显示 稍后再看", "显示 下载列表", "显示 首页", "显示 动态"} {
		clickScrolled(t, tt, label)
		tt.Frame()
	}
	if b.root != biliRootPopular {
		t.Fatalf("expected first visible page after hiding home, got %v", b.root)
	}
	if !a.dyDock.hidden["hist"] || !a.dyDock.hidden["downloads"] {
		t.Fatalf("shared entries not hidden in 抖音 too: %v", a.dyDock.hidden)
	}
	flushTestSettings(t, a)
	next, _, _ := newBiliTestApp(t, &stubBiliService{})
	next.loadSettings(file)
	if next.ensureBili().root != biliRootPopular || !slices.Equal(next.current().HiddenBiliDock, []string{"hist", "watchlater", "downloads", "home", "dynamic"}) {
		t.Fatalf("reloaded root %v, hidden %v", next.bili.root, next.current().HiddenBiliDock)
	}
	for _, id := range want[5:] {
		a.biliSidebar.hide(id, true, nil)
	}
	if a.biliSidebar.visiblePageCount(nil) != 1 || a.firstBiliRoot() != biliRootMine {
		t.Fatal("last page must stay visible")
	}
	tt.Frame()
	clickScrolled(t, tt, "恢复默认")
	tt.Frame()
	if s := a.current(); s.BiliDockOrder != nil || s.HiddenBiliDock != nil {
		t.Fatalf("reset left %v %v", s.BiliDockOrder, s.HiddenBiliDock)
	}
}
