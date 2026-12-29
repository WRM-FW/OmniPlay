package app

import (
	"slices"
	"testing"
)

// An order saved by the ten-mode original lists only OmniPlay's modes,
// in the saved order where it names them; the rest fall back to the
// navigation order. Hidden names of removed modes, and the home, drop out.
func TestModeOrderFromTenModes(t *testing.T) {
	t.Parallel()
	l := parseModeLayout(
		[]string{"weread", "douyin", "hongguo", "tiktok", "bilibili", "youtube", "renren", "tvbox", "fanqie", "live", "ximalaya", "dongpian"},
		[]string{"home", "hongguo", "tiktok"},
		nil,
	)
	if got, want := l.ordered(), []appMode{modeDouyin, modeBili, modeHome}; !slices.Equal(got, want) {
		t.Fatalf("ordered %v, want %v", got, want)
	}
	if got, want := l.shown(), []appMode{modeDouyin, modeBili, modeHome}; !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
	if got := (modeLayout{}).ordered(); !slices.Equal(got, builtinModes) {
		t.Fatalf("default ordered %v, want %v", got, builtinModes)
	}
}

// 频道顺序与显示 moves one mode a step and hides platforms; the home cannot
// be hidden, and reset restores the navigation order with all shown.
func TestModeOrderMoveHideReset(t *testing.T) {
	t.Parallel()
	var l modeLayout
	l.move(modeDouyin, -1)
	if got, want := l.ordered(), []appMode{modeHome, modeDouyin, modeBili}; !slices.Equal(got, want) {
		t.Fatalf("ordered %v, want %v", got, want)
	}
	l.hide(modeHome, true)
	l.hide(modeDouyin, true)
	if l.isHidden(modeHome) || !l.isHidden(modeDouyin) {
		t.Fatalf("hidden home=%v douyin=%v", l.isHidden(modeHome), l.isHidden(modeDouyin))
	}
	if got, want := l.shown(), []appMode{modeHome, modeBili}; !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
	l.reset()
	if !l.equal(modeLayout{}) || !slices.Equal(l.shown(), builtinModes) {
		t.Fatalf("after reset ordered %v shown %v", l.ordered(), l.shown())
	}
}

// Ctrl+1..Ctrl+3 keep the fixed order (主页/哔哩哔哩/抖音):
// the group key names do not follow a reordered layout.
func TestModeGroupKeysFixedOrder(t *testing.T) {
	t.Parallel()
	if len(modeGroupActionIDs) != 3 {
		t.Fatalf("modeGroupActionIDs has %d, want 3", len(modeGroupActionIDs))
	}
	for i := range builtinModes {
		if got, want := modeGroupKeyName(i), "Ctrl+"+string(rune('1'+i)); got != want {
			t.Fatalf("modeGroupKeyName(%d) = %q, want %q", i, got, want)
		}
	}
	for i, m := range builtinModes {
		if got, want := modeGroupKeyName(i), "Ctrl+"+string(rune('1'+i)); got != want {
			t.Fatalf("modeGroupKeyName(%d) = %q, want %q", i, got, want)
		}
		if got := (modeLayout{}).modeKeyName(m); got != modeGroupKeyName(i) {
			t.Fatalf("modeKeyName(%v) = %q, want %q", m, got, modeGroupKeyName(i))
		}
	}
}
