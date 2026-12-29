package app

import (
	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// 抖音 replies opened under a comment page by their button alone:
// 继续展开 reveals five at a time, always at a press, 楼中楼回复自动加载
// or not; 收起 stands beside it (#1505). B站's auto-load is
// TestBiliReplyThreadAutoLoadSwitch1164's. Not parallel: it draws the
// threads alone, reading pal as other tests set it.
func TestReplyThreadsPageByHand1505(t *testing.T) {
	for _, tc := range []struct {
		name, more, less string
		build            func(t *testing.T, a *app) (view func(*ui.Context), loading, open func() bool)
	}{
		{"douyin", "继续展开", "收起", func(t *testing.T, a *app) (func(*ui.Context), func() bool, func() bool) {
			a.mode = modeDouyin
			th := &thread{open: true, items: []dy.Comment{{ID: "r", Text: "回复"}},
				next: func() ([]dy.Comment, error) { return nil, nil }}
			a.sheet = &sheet{threads: map[string]*thread{"cm": th}}
			return func(c *ui.Context) { a.replyThreadActions(c, a.sheet, dy.Comment{ID: "cm", Replies: 200}) },
				func() bool { return th.fetching }, func() bool { return th.open }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := func(auto bool) (*ui.Tester, func() bool, func() bool) {
				a := &app{posted: make(chan func(), 8)} // never drained: a page asked for stays on its way
				a.settingsSave.replyAutoLoad = auto
				view, loading, open := tc.build(t, a)
				tt := ui.NewTester(view, 420, 600)
				for range 3 {
					tt.Advance(time.Second)
				}
				return tt, loading, open
			}

			tt, loading, open := start(false)
			if loading() {
				t.Fatal("off, the thread loaded on by itself")
			}
			clickAll(t, tt, tc.more)
			if !loading() {
				t.Fatalf("%s asked for nothing", tc.more)
			}

			tt, _, open = start(false)
			clickAll(t, tt, tc.less)
			if open() {
				t.Fatalf("%s left the thread open", tc.less)
			}

			tt, loading, _ = start(true)
			if loading() {
				t.Fatal("on, the 抖音 thread loaded by itself; 继续展开 is always at a press")
			}
			clickAll(t, tt, tc.more)
			if !loading() {
				t.Fatalf("on, %s asked for nothing", tc.more)
			}
		})
	}
}
