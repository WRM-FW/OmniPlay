package app

import (
	"context"
	"douyin/internal/bili"
	"fmt"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// clickDockItem clicks label's sidebar entry: the leftmost element of that
// name. The unified sidebar's entries sit right of the mode rail (X=90 in
// the test window), so a fixed left-edge cutoff no longer finds them.
func clickDockItem(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r := railButton(t, tt, label)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
}

func assertNoRefreshBtn(t *testing.T, tt *ui.Tester, where string) {
	t.Helper()
	if tt.HasText("刷新") || tt.HasText("刷新热门") {
		t.Fatalf("%s should not render redundant standalone 刷新 button; texts=%q", where, tt.Texts())
	}
}

func waitAppPost(t *testing.T, a *app, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(giveUp)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			tt.Frame()
			return
		}
		select {
		case fn := <-a.posted:
			fn()
		case <-time.After(8 * time.Millisecond):
		}
	}
	t.Fatalf("timeout waiting for %s; texts=%q", what, tt.Texts())
}

func TestSidebarRefresh1294_BiliPopularAndDouyin(t *testing.T) {
	t.Parallel()
	var popCalls atomic.Int32
	svc := &stubBiliService{
		popularFn: func(context.Context, int) ([]bili.Video, bool, error) {
			n := popCalls.Add(1)
			return []bili.Video{{BVID: fmt.Sprintf("BV1pop%d", n), Title: fmt.Sprintf("B站热门批%d", n), Owner: bili.Author{Name: "UP"}}}, false, nil
		},
	}
	a := withRoots(&app{
		pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 128),
		settingsFile:   filepath.Join(t.TempDir(), "settings.json"),
		newBiliService: func(bili.Config) bili.Service { return svc },
	})
	stubOfflineServices(a)
	tt := newTester(a)
	t.Cleanup(func() { a.biliClose(); stopSettingsSave(a) })

	a.switchMode(modeBili)
	a.biliSelectRoot(biliRootPopular)
	waitUntil(t, a, tt, "bili popular 1", func() bool { return tt.HasText("B站热门批1") })
	assertNoRefreshBtn(t, tt, "Bilibili popular")
	clickDockItem(t, tt, "热门")
	waitUntil(t, a, tt, "bili popular 2", func() bool { return tt.HasText("B站热门批2") })
	tt.Key(0, ui.KeyF5)
	waitUntil(t, a, tt, "bili popular 3", func() bool { return tt.HasText("B站热门批3") })

	a.feed = numberedList("推荐", false)
	a.mode = modeDouyin
	a.pages = []*page{a.feed}
	a.fill()
	settleList(t, a, tt, a.feed)
	clickDockItem(t, tt, "推荐")
	settleList(t, a, tt, a.feed)
	if got := firstDesc(a.feed); got != "推荐第2批" {
		t.Fatalf("after 推荐 re-click = %q, want 推荐第2批", got)
	}
}
