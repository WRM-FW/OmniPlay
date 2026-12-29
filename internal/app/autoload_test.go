package app

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"github.com/egoist/mygo/ui"
	"douyin/internal/dy"
)

// A 相关推荐 list too short to scroll fills itself a page at a time, without
// a press on 更多, and stops after autoLoadFills pages while its end never
// left the view: a source of tiny pages is not drained. 更多 stays for the
// rest (#893).
func TestAutoLoadFillsShortList(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 8)})
	var calls int
	sh := &sheet{done: true, tab: sheetTabRelated, v: dy.Video{ID: "v"}}
	sh.rel = &sheetFeed{
		items: []dy.Video{{ID: "r1", Desc: "相关一"}, {ID: "r2", Desc: "相关二"}},
		next: func() ([]dy.Video, error) {
			calls++
			return []dy.Video{{ID: fmt.Sprint("n", calls), Desc: fmt.Sprint("后续", calls)}}, nil
		},
	}
	tt := ui.NewTester(func(c *ui.Context) { a.commentPanel(c, sh, sideW(1100)) }, 1100, 760)
	if sh.rel.busy {
		t.Fatal("loaded before the end stayed in view")
	}
	for range autoLoadFills + 2 {
		tt.Advance(time.Second)
		if !sh.rel.busy {
			break
		}
		drainPost(t, a)
		tt.Frame()
	}
	if calls != autoLoadFills || len(sh.rel.items) != 2+autoLoadFills {
		t.Fatalf("%d pages loaded by themselves, %d videos; want %d pages", calls, len(sh.rel.items), autoLoadFills)
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("no 更多 once the list stopped: %v", err)
	}
	drainPost(t, a)
	if calls != autoLoadFills+1 {
		t.Fatalf("更多 loaded %d pages in all", calls)
	}
}

// 更多通知 is gone from the press: the notifications load on as their end
// shows. A failed page says why and offers 重试, and is not asked again by
// itself.
func TestNotesLoadByThemselves(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 8)})
	var calls atomic.Int32
	n := &notes{items: []dy.Notice{{User: dy.User{Name: "甲"}, Action: "赞了你的作品"}}}
	n.next = func() ([]dy.Notice, error) {
		if calls.Add(1) == 1 {
			return []dy.Notice{{User: dy.User{Name: "乙"}, Action: "关注了你"}}, nil
		}
		return nil, errors.New("通知没载入")
	}
	a.notes = n
	tt := ui.NewTester(func(c *ui.Context) { a.notePanel(c, n) }, 400, 700)
	tt.Advance(time.Second)
	if !n.fetching {
		t.Fatal("notifications did not load on by themselves")
	}
	drainPost(t, a)
	tt.Frame()
	if !tt.HasText("乙") {
		t.Fatalf("second page: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	drainPost(t, a)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if n.fetching || calls.Load() != 2 || !tt.HasText("通知没载入") {
		t.Fatalf("after a failure: fetching %v, %d calls, %q", n.fetching, calls.Load(), tt.Texts())
	}
	if err := tt.Click("重试"); err != nil || !n.fetching {
		t.Fatalf("重试: %v", err)
	}
}

