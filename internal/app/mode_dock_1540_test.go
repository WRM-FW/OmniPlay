package app

import (
	"slices"
	"testing"
)

// The last page stays, and is the one shown should a file hide them all.
func TestSidebarKeepsAPage1540(t *testing.T) {
	t.Parallel()
	cat := newDockCatalog([]dockSpec{
		{id: "feed", label: "推荐", isPage: true},
		{id: "follow", label: "关注", isPage: true},
		{id: "live", label: "直播", isPage: true},
	})
	a := &app{hiddenDocks: map[string][]string{
		"douyin":      {"feed", "follow", "live"},
		"gone-plugin": {"home"},
	}}
	if l := a.modeDockLayout(modeDouyin, cat); l.isHidden("feed", nil) || !l.isHidden("follow", nil) || !l.isHidden("live", nil) {
		t.Fatalf("hidden %v", l.hidden)
	}
	a.hideDockEntry(modeDouyin, cat, "live", false)
	a.hideDockEntry(modeDouyin, cat, "feed", true)
	a.hideDockEntry(modeDouyin, cat, "live", true) // the last one: refused
	if l := a.modeDockLayout(modeDouyin, cat); l.isHidden("live", nil) || l.visiblePageCount(nil) != 1 {
		t.Fatalf("hidden %v", l.hidden)
	}
	if !slices.Equal(a.hiddenDocks["gone-plugin"], []string{"home"}) {
		t.Fatalf("saved %v", a.hiddenDocks)
	}
}
