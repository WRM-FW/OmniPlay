package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// shownAt is where label is drawn in the window, or false when it is not,
// or waits past the window's left edge.
func shownAt(tt *ui.Tester, label string) (ui.Rect, bool) {
	for _, in := range tt.AccessAll() {
		if in.Name == label && in.Bounds.W > 0 && in.Bounds.X >= 0 {
			return in.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func settleEdge(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// edgeOut rests the pointer at the window's left edge, below the top bar.
func edgeOut(tt *ui.Tester) {
	for range 2 {
		tt.Move(4, 400)
		settleEdge(tt)
	}
}

// restOn moves the pointer onto label and lets the dock answer.
func restOn(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := shownAt(tt, label)
	if !ok {
		t.Fatalf("no %q shown: %q", label, tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	settleEdge(tt)
}

// #890: over a video in 网页全屏 or 全屏, the left edge brings out the mode's
// own dock and, under it, 其他模式, which lists every other mode to switch to:
// both from the one edge, without leaving the video first.
func TestEdgeModesDouyinFullscreenOffersSidebarAndOtherModes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		enter func(*app)
	}{
		{"theater", func(a *app) { a.theater = true }},
		{"fullscreen", func(a *app) { a.setFullScreen(true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := fullDouyinDockApp(t, true)
			a.c = nil
			ready(t, a.feed.list[0])
			tt := newTesterSized(a, 1280, 900)
			settleEdge(tt)
			tc.enter(a)
			settleEdge(tt)
			if _, ok := shownAt(tt, "其他模式"); ok {
				t.Fatal("其他模式 shown at rest over the video")
			}

			edgeOut(tt)
			for _, label := range []string{"精选", "推荐", "关注", "其他模式"} {
				if r, ok := shownAt(tt, label); !ok || r.X < dockLeft {
					t.Fatalf("left edge in %s: %q at %+v, %v", tc.name, label, r, ok)
				}
			}
			other := "切换到 " + a.modeTitle(modeBili)
			if _, ok := shownAt(tt, other); ok {
				t.Fatal("the other modes listed before the pointer came to 其他模式")
			}
			restOn(t, tt, "其他模式")
			if _, ok := shownAt(tt, other); !ok {
				t.Fatalf("resting on 其他模式 did not list the modes: %q", tt.Texts())
			}
			if err := tt.Click(other); err != nil {
				t.Fatal(err)
			}
			settleEdge(tt)
			if a.mode != modeBili || a.edgeModesOpen {
				t.Fatalf("clicking %s: mode %v, list open %v", other, a.mode, a.edgeModesOpen)
			}
		})
	}
}
