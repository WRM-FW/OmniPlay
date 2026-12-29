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

func clickDockItem(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == label && info.Bounds.W > 0 && info.Bounds.X < 90 {
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			return
		}
	}
	t.Fatalf("dock item %q not found in left sidebar; texts=%q", label, tt.Texts())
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

func TestSidebarRefresh1294_BiliPopularAndTikTok(t *testing.T) {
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

	a.ttFeed = numberedList("For You", false)
	a.mode = modeTikTok
	a.pages = []*page{a.ttFeed}
	a.fill()
	settleList(t, a, tt, a.ttFeed)
	clickDockItem(t, tt, "For You")
	settleList(t, a, tt, a.ttFeed)
	if got := firstDesc(a.ttFeed); got != "For You第2批" {
		t.Fatalf("after For You re-click = %q, want For You第2批", got)
	}
}
