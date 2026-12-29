package app

import (
	"douyin/internal/dy"
	"fmt"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"time"
)

// numberedList is a list whose every load from the top is a new batch, its
// one video "<title>第N批".
func numberedList(title string, grid bool) *page {
	n := 0
	p := &page{title: title, grid: grid}
	p.restart = func() dy.Pager[dy.Video] {
		n++
		batch, sent := n, false
		return func() ([]dy.Video, error) {
			if sent {
				return nil, nil
			}
			sent = true
			return []dy.Video{{ID: fmt.Sprintf("%s-%d", title, batch), Desc: fmt.Sprintf("%s第%d批", title, batch), Author: "作者"}}, nil
		}
	}
	p.next = p.restart()
	return p
}

func firstDesc(p *page) string {
	if len(p.list) == 0 {
		return ""
	}
	return p.list[0].v.Desc
}

// settleList runs what the app posts until p has a list and fetches no more.
func settleList(t *testing.T, a *app, tt *ui.Tester, p *page) {
	t.Helper()
	for p.fetching || len(p.list) == 0 {
		select {
		case fn := <-a.posted:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatalf("%s never loaded", p.title)
		}
	}
	tt.Frame()
}

// F5, ⌘R (Ctrl+R) and the 刷新列表 button load 抖音's list showing anew, as
// its root pressed again does; over a video played from the covers the keys
// leave it playing (#1010).
func TestDouyinRefreshKeysAndButton1010(t *testing.T) {
	t.Parallel()
	a := withRoots(&app{pages: []*page{numberedList("推荐", false)}, posted: make(chan func(), 64)})
	a.live = numberedList("直播", true)
	tt := newTester(a)
	a.root(a.live)
	settleList(t, a, tt, a.live)
	want := func(p *page, desc, after string) {
		t.Helper()
		settleList(t, a, tt, p)
		if got := firstDesc(p); got != desc {
			t.Fatalf("after %s: %q, want %q", after, got, desc)
		}
	}
	want(a.live, "直播第1批", "opening 直播")

	tt.Key(0, ui.KeyF5)
	want(a.live, "直播第2批", "F5")
	tt.Key(ui.Cmd, ui.KeyR)
	want(a.live, "直播第3批", "⌘R")
	if err := tt.Click("刷新列表"); err != nil {
		t.Fatal(err)
	}
	want(a.live, "直播第4批", "刷新列表")

	a.play(a.live, 0)
	tt.Frame()
	gen := a.live.gen
	tt.Key(0, ui.KeyF5)
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
	if a.live.gen != gen || !a.live.playing {
		t.Fatalf("the keys over a video playing: gen %d → %d, playing %v", gen, a.live.gen, a.live.playing)
	}
	a.root(a.live) // pressed again over its video: the covers first
	if a.live.playing || a.live.gen != gen {
		t.Fatalf("直播 pressed over its video: playing %v, gen %d → %d", a.live.playing, gen, a.live.gen)
	}
	a.root(a.live) // and again: anew
	want(a.live, "直播第5批", "直播 pressed again")

	a.root(a.feed)
	settleList(t, a, tt, a.feed)
	tt.Key(0, ui.KeyF5)
	want(a.feed, "推荐第2批", "F5 on 推荐")
}

// A root's covers shown again listStaleAfter after they loaded load anew,
// from another root or from another mode, so 直播 drops rooms long ended;
// a video playing, and 推荐, which always plays one, are left as they are
// (#1010).
func TestDouyinStaleListRefreshes1010(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	a := withRoots(&app{
		pages:        []*page{numberedList("推荐", false)},
		posted:       make(chan func(), 128),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		now:          func() time.Time { return now },
	})
	stubOfflineServices(a)
	t.Cleanup(func() { stopSettingsSave(a) })
	a.live = numberedList("直播", true)
	tt := newTester(a)
	a.fill()
	settleList(t, a, tt, a.feed)
	a.root(a.live)
	settleList(t, a, tt, a.live)

	away := func(d time.Duration) {
		a.root(a.picks)
		now = now.Add(d)
		a.root(a.live)
		settleList(t, a, tt, a.live)
	}
	away(10 * time.Minute)
	if got := firstDesc(a.live); got != "直播第1批" {
		t.Fatalf("back after 10 min: %q, want the same covers", got)
	}
	away(15 * time.Minute) // 25 min since it loaded
	if got := firstDesc(a.live); got != "直播第2批" {
		t.Fatalf("back after 25 min: %q, want 直播第2批", got)
	}

	// Another mode for an hour, then back: anew.
	a.switchMode(modeBili)
	now = now.Add(time.Hour)
	a.switchMode(modeDouyin)
	settleList(t, a, tt, a.live)
	if got := firstDesc(a.live); got != "直播第3批" {
		t.Fatalf("back from Bilibili after an hour: %q, want 直播第3批", got)
	}

	// A video playing from the covers keeps playing.
	a.play(a.live, 0)
	a.root(a.picks)
	now = now.Add(time.Hour)
	a.root(a.live)
	tt.Frame()
	if !a.live.playing || firstDesc(a.live) != "直播第3批" {
		t.Fatalf("back to a video playing: playing %v, %q", a.live.playing, firstDesc(a.live))
	}
	a.switchMode(modeBili)
	now = now.Add(time.Hour)
	a.switchMode(modeDouyin)
	tt.Frame()
	if !a.live.playing || firstDesc(a.live) != "直播第3批" {
		t.Fatalf("back from Bilibili to a video playing: playing %v, %q", a.live.playing, firstDesc(a.live))
	}

	// 推荐 plays its videos: kept, as the one watched.
	a.root(a.feed)
	settleList(t, a, tt, a.feed)
	feed := firstDesc(a.feed)
	a.root(a.live)
	now = now.Add(time.Hour)
	a.root(a.feed)
	tt.Frame()
	if got := firstDesc(a.feed); got != feed {
		t.Fatalf("推荐 after an hour away: %q, want %q kept", got, feed)
	}
}
