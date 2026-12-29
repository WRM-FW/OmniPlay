package app

import (
	"encoding/json"
	"slices"
	"testing"
)

// dockPageAt is the entry id of the page m is at, as its sidebar marks it.
func dockPageAt(t *testing.T, a *app, m appMode) string {
	t.Helper()
	for _, it := range a.shownDock(m, a.modeDockCatalog(m), a.modeDockState(m)) {
		if it.isPage && it.on {
			return it.id
		}
	}
	t.Fatalf("%v is at no page its sidebar shows", m)
	return ""
}

// #1540: 设置 → 外观与窗口 lists the entries of the mode in use. One hidden
// leaves its sidebar and no other's; hiding the page shown opens the first one
// left; after a restart the mode opens there.
func TestSidebarEntriesHideByMode1540(t *testing.T) {
	a, tt := allModesApp(t)
	for _, tc := range []struct {
		mode    appMode
		pages   []string // hidden in turn, the first one shown first
		gone    []string
		at      string
		another string // stays
	}{
		{modeTikTok, []string{"For You"}, []string{"tt-feed"}, "tt-follow", "关注"},
	} {
		a.settingsOpen, a.sidebarModeSet = false, false
		a.switchMode(tc.mode)
		tt.Frame()
		a.openSettings(settingsLook)
		tt.Frame()
		for _, label := range tc.pages {
			clickScrolled(t, tt, "显示 "+label)
			tt.Frame()
		}
		if got := slices.Sorted(slices.Values(a.current().HiddenDocks[tc.mode.String()])); !slices.Equal(got, slices.Sorted(slices.Values(tc.gone))) {
			t.Fatalf("%v hides %v, want %v", tc.mode, got, tc.gone)
		}
		if got := dockPageAt(t, a, tc.mode); got != tc.at {
			t.Fatalf("%v is at %s, want %s", tc.mode, got, tc.at)
		}
		a.settingsOpen = false
		tt.Frame()
		if !tt.HasText(tc.another) {
			t.Fatalf("%v lost %s: %q", tc.mode, tc.another, tt.Texts())
		}
	}
	if s := a.current(); s.HiddenDock != nil || s.HiddenBiliDock != nil || s.LocalFavDockOff {
		t.Fatalf("抖音, B 站 or 本地收藏 changed: %v %v %v", s.HiddenDock, s.HiddenBiliDock, s.LocalFavDockOff)
	}

	b, err := json.Marshal(a.current())
	if err != nil {
		t.Fatal(err)
	}
	var s settings
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	next, nt := allModesApp(t)
	next.applySettings(s, false, "")
	for m, want := range map[appMode]string{modeTikTok: "tt-follow"} {
		next.switchMode(m)
		nt.Frame()
		if got := dockPageAt(t, next, m); got != want {
			t.Fatalf("after a restart %v opens at %s, want %s", m, got, want)
		}
	}
}

// The last page stays, and is the one shown should a file hide them all.
func TestSidebarKeepsAPage1540(t *testing.T) {
	t.Parallel()
	a := settingsApp(t, `{"hiddenDocks":{"tiktok":["tt-feed","tt-follow","tt-live"],"gone-plugin":["home"]},"hiddenDock":["local-fav"]}`)
	cat := a.modeDockCatalog(modeTikTok)
	if l := a.modeDockLayout(modeTikTok, cat); l.isHidden("tt-feed", nil) || !l.isHidden("tt-follow", nil) || !l.isHidden("tt-live", nil) {
		t.Fatalf("hidden %v", l.hidden)
	}
	a.hideDockEntry(modeTikTok, cat, "tt-live", false)
	a.hideDockEntry(modeTikTok, cat, "tt-feed", true)
	a.hideDockEntry(modeTikTok, cat, "tt-live", true) // the last one: refused
	if l := a.modeDockLayout(modeTikTok, cat); l.isHidden("tt-live", nil) || l.visiblePageCount(nil) != 1 {
		t.Fatalf("hidden %v", l.hidden)
	}
	if s := a.current(); !slices.Equal(s.HiddenDocks["gone-plugin"], []string{"home"}) || !slices.Equal(s.HiddenDock, []string{"local-fav"}) {
		t.Fatalf("saved %v, 抖音 %v", s.HiddenDocks, s.HiddenDock)
	}
}

// TikTok opens at the first page left, back from another mode too.
func TestSidebarTikTokPage1540(t *testing.T) {
	a, tt := allModesApp(t)
	a.switchMode(modeTikTok)
	tt.Frame()
	cat := a.modeDockCatalog(modeTikTok)
	a.hideDockEntry(modeTikTok, cat, "tt-feed", true)
	if a.pages[0] != a.ttFollow {
		t.Fatalf("at %q, want 关注", a.pages[0].title)
	}
	a.switchMode(modeDouyin)
	a.hideDockEntry(modeTikTok, cat, "tt-follow", true)
	a.switchMode(modeTikTok)
	if a.pages[0] != a.ttLive {
		t.Fatalf("back at %q, want 直播", a.pages[0].title)
	}
}
