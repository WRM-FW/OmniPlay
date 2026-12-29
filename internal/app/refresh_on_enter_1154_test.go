package app

import (
	"path/filepath"
	"testing"
	"time"
	"douyin/internal/yt"
)

// 进入时刷新 (#1154): off, 抖音's 推荐 goes on with the video it was left on;
// on, coming back to 抖音 loads it anew, once, while an author's page pushed
// over it is left as it was.
func TestDouyinRefreshOnEnter1154(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	a := withRoots(&app{
		pages:        []*page{numberedList("推荐", false)},
		posted:       make(chan func(), 128),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		now:          func() time.Time { return now },
		newYTService: func(yt.Config) yt.Service { return &stubYTService{} },
	})
	stubOfflineServices(a)
	t.Cleanup(func() { a.ytClose(); stopSettingsSave(a) })
	tt := newTester(a)
	a.fill()
	settleList(t, a, tt, a.feed)
	away := func() string {
		t.Helper()
		a.switchMode(modeYouTube)
		a.switchMode(modeDouyin)
		settleList(t, a, tt, a.feed)
		return firstDesc(a.feed)
	}

	if got := away(); got != "推荐第1批" {
		t.Fatalf("off: back to %q, want 推荐第1批 kept", got)
	}
	a.refreshOnEnter = true
	if got := away(); got != "推荐第2批" {
		t.Fatalf("on: back to %q, want 推荐第2批", got)
	}
	if !a.current().RefreshOnEnter {
		t.Fatal("进入时刷新 is not saved")
	}

	author := numberedList("作者", true)
	a.open(author)
	settleList(t, a, tt, author)
	a.switchMode(modeYouTube)
	a.switchMode(modeDouyin)
	tt.Frame()
	if a.cur() != author || firstDesc(author) != "作者第1批" || firstDesc(a.feed) != "推荐第2批" {
		t.Fatalf("on, back over an author's page: top %q %q, 推荐 %q", a.cur().title, firstDesc(author), firstDesc(a.feed))
	}
}

