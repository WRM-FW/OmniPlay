package app

import (
	"errors"
	"testing"
	"github.com/egoist/mygo/ui"
)

type fakeGlobalShortcutHost struct {
	callbacks map[string]func()
	reject    map[string]bool
}

func newFakeGlobalShortcutHost() *fakeGlobalShortcutHost {
	return &fakeGlobalShortcutHost{
		callbacks: map[string]func(){},
		reject:    map[string]bool{},
	}
}

func (f *fakeGlobalShortcutHost) Register(acc string, fn func()) error {
	if f.reject[acc] {
		return errors.New("already registered by another application")
	}
	if _, exists := f.callbacks[acc]; exists {
		return errors.New("accelerator already registered")
	}
	f.callbacks[acc] = fn
	return nil
}

func (f *fakeGlobalShortcutHost) Unregister(acc string) {
	delete(f.callbacks, acc)
}

func TestPipPinToggle(t *testing.T) {
	t.Parallel()
	p := stub("推荐", 2)
	for _, s := range p.list {
		ready(t, s)
	}
	a := withRoots(&app{pages: []*page{p}})
	if a.pipUnpinned || !a.pipPinned() {
		t.Fatalf("PiP should default to pinned: pipUnpinned=%v pipPinned=%v", a.pipUnpinned, a.pipPinned())
	}

	a.setPip(true)
	pt := newPipTester(a, 480, 270)
	pt.Move(240, 120)
	pt.Frame()

	if _, ok := pt.Access("取消置顶"); !ok {
		t.Fatalf("expected pinned PiP bar to show 取消置顶; texts=%q", pt.Texts())
	}
	if err := pt.Click("取消置顶"); err != nil {
		t.Fatal(err)
	}
	pt.Frame()
	if !a.pipUnpinned || a.pipPinned() {
		t.Fatalf("clicking 取消置顶 should unpin PiP: pipUnpinned=%v pipPinned=%v", a.pipUnpinned, a.pipPinned())
	}
	if _, ok := pt.Access("窗口置顶"); !ok {
		t.Fatalf("expected unpinned PiP bar to show 窗口置顶; texts=%q", pt.Texts())
	}

	// Playback controls continue working while PiP is unpinned.
	if err := pt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	pt.Frame()
	if !a.paused {
		t.Fatal("expected PiP 暂停 button to pause playback while unpinned")
	}
	if err := pt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	pt.Frame()
	if a.paused {
		t.Fatal("expected PiP 播放 button to resume playback while unpinned")
	}
	if err := pt.Click("下一个"); err != nil {
		t.Fatal(err)
	}
	pt.Frame()
	if p.idx != 1 || !a.pipUnpinned {
		t.Fatalf("expected PiP 下一个 to advance while preserving unpinned state: idx=%d pipUnpinned=%v", p.idx, a.pipUnpinned)
	}

	// Clicking 窗口置顶 re-pins PiP, and Cmd+Shift+T toggles it from the keyboard.
	if err := pt.Click("窗口置顶"); err != nil {
		t.Fatal(err)
	}
	pt.Frame()
	if a.pipUnpinned || !a.pipPinned() {
		t.Fatalf("clicking 窗口置顶 should re-pin PiP: pipUnpinned=%v pipPinned=%v", a.pipUnpinned, a.pipPinned())
	}
	pt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	pt.Frame()
	if !a.pipUnpinned {
		t.Fatal("expected Cmd+Shift+T in PiP to unpin PiP")
	}
}

