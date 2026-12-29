package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"github.com/egoist/mygo/ui"
	"douyin/internal/bili"
	"douyin/internal/yt"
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

func TestSidebarRefresh1294_YouTube(t *testing.T) {
	t.Parallel()
	var homeCalls, searchCalls atomic.Int32
	var failHome atomic.Bool
	svc := &stubYTService{
		homeFn: func(context.Context, string) (yt.FeedPage, error) {
			n := homeCalls.Add(1)
			if failHome.Load() {
				return yt.FeedPage{}, errors.New("yt home down")
			}
			return yt.FeedPage{Items: []yt.Video{{ID: fmt.Sprintf("yt1294home%02d", n), Title: fmt.Sprintf("YT首页批%d", n)}}}, nil
		},
		searchFn: func(context.Context, string, string) (yt.FeedPage, error) {
			n := searchCalls.Add(1)
			return yt.FeedPage{Items: []yt.Video{{ID: fmt.Sprintf("yt1294srch%02d", n), Title: fmt.Sprintf("YT搜索批%d", n)}}}, nil
		},
	}
	a := withRoots(&app{
		pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 128),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		newYTService: func(yt.Config) yt.Service { return svc },
	})
	stubOfflineServices(a)
	tt := newTester(a)
	t.Cleanup(func() { a.ytClose(); stopSettingsSave(a) })

	a.switchMode(modeYouTube)
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT首页批1") })
	assertNoRefreshBtn(t, tt, "YouTube home")

	clickDockItem(t, tt, "首页")
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT首页批2") })
	tt.Key(0, ui.KeyF5)
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT首页批3") })
	tt.Key(ui.Cmd, ui.KeyR)
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT首页批4") })

	a.ytSearch("golang")
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT搜索批1") })
	assertNoRefreshBtn(t, tt, "YouTube search")
	tt.Key(0, ui.KeyF5)
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT搜索批2") })

	a.ytSelectRoot(ytRootHome)
	failHome.Store(true)
	clickDockItem(t, tt, "首页")
	waitYTPost(t, a, tt, func() bool { return tt.HasText("yt home down") && tt.HasText("重试") })
	failHome.Store(false)
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click 重试: %v", err)
	}
	waitYTPost(t, a, tt, func() bool { return tt.HasText("YT首页批6") })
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
