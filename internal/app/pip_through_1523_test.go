package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
)

const pipThroughAcc = "Ctrl+Alt+X"

// #1523: 鼠标穿透 is never on without a key to turn it off.
func TestPipThrough1523NeedsItsKey(t *testing.T) {
	t.Parallel()
	host := newFakeGlobalShortcutHost()
	a := withRoots(&app{pages: []*page{stub("推荐", 2)}, globalKeys: host})
	ready(t, a.feed.list[0])
	a.setKeyBindings(defaultBindings)
	host.reject[pipThroughAcc] = true
	a.setPip(true)
	pt := newPipTester(a, 480, 270)
	a.togglePipThrough()
	pt.Frame()
	if a.pipThrough.on || !pt.HasText("穿透快捷键被别的程序占用，先换一个") || a.keyNote(actPipThrough) != "这个键被别的程序占用了，换一个" {
		t.Fatalf("key held by another app: on %v, note %q, shown %q", a.pipThrough.on, a.keyNote(actPipThrough), pt.Texts())
	}

	delete(host.reject, pipThroughAcc) // the other app quit
	a.togglePipThrough()
	if !a.pipThrough.on || host.callbacks[pipThroughAcc] == nil {
		t.Fatalf("key free again: on %v, keys %v", a.pipThrough.on, host.callbacks)
	}

	a.bindKey(actPipThrough, 0, keyCombo{ui.Ctrl | ui.Alt, ui.KeyT})
	if !a.pipThrough.on || host.callbacks["Ctrl+Alt+T"] == nil || host.callbacks[pipThroughAcc] != nil {
		t.Fatalf("key changed while on: on %v, keys %v", a.pipThrough.on, host.callbacks)
	}
	a.unbindKey(actPipThrough, 0)
	if a.pipThrough.on || len(host.callbacks) != 0 {
		t.Fatalf("key taken away while on: on %v, keys %v", a.pipThrough.on, host.callbacks)
	}
	a.togglePipThrough()
	pt.Frame()
	if a.pipThrough.on || !pt.HasText("先给「小窗鼠标穿透」设快捷键") {
		t.Fatalf("no key: on %v, shown %q", a.pipThrough.on, pt.Texts())
	}
}

// #1523: a Ctrl + Alt + X someone already gave 老板键 stays 老板键's, and
// 交换 between the two works with 小窗 open.
func TestPipThrough1523YieldsToAKeySetBefore(t *testing.T) {
	t.Parallel()
	b := resolveKeys(map[string]string{"boss": pipThroughAcc})
	if got := b[actBoss].combos; len(got) != 1 || len(b[actPipThrough].combos) != 0 {
		t.Fatalf("老板键 %v, 小窗鼠标穿透 %v", got, b[actPipThrough].combos)
	}

	host := newFakeGlobalShortcutHost()
	a := withRoots(&app{pages: []*page{stub("推荐", 2)}, globalKeys: host})
	a.setKeyBindings(defaultBindings)
	a.bindKey(actBoss, 0, keyCombo{ui.Ctrl | ui.Alt, ui.KeyB})
	a.setPip(true)
	a.bindKey(actBoss, 0, keyCombo{ui.Ctrl | ui.Alt, ui.KeyX})
	if a.bossErr != "" || a.bossAcc != pipThroughAcc || a.pipThrough.acc != "Ctrl+Alt+B" {
		t.Fatalf("交换: 老板键 %q (%s), 小窗鼠标穿透 %q (%s); keys %s", a.bossAcc, a.bossErr, a.pipThrough.acc, a.pipThrough.keyErr, fmt.Sprint(host.callbacks))
	}
}
