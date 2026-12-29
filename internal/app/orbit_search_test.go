package app

import (
	"os"
	"path/filepath"
	"testing"
	"douyin/internal/hub"
	"github.com/egoist/mygo/ui"
)

// The 引力场 search shows nothing under its tabs until it is typed in: no
// empty box, and the recent searches only once the box has the focus.
func TestOrbitSearchShowsNothingUntilFocused(t *testing.T) {
	home := &page{title: "引力场", grid: true}
	a := &app{mode: modeDouyin, home: home, picks: &page{title: "精选", grid: true, done: true}, feed: stub("推荐", 2),
		pages: []*page{home}, orbit: orbitState{source: orbitPicks}}
	a.openHubLog()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if dir := os.Getenv("DY_ORBIT_SHOT"); dir != "" {
		shoot(t, tt, filepath.Join(dir, "1-idle.png"))
	}
	if _, ok := tt.Find("搜索建议"); ok {
		t.Fatal("an empty popover shows under the tabs")
	}
	a.hub.RecordSearch("猫猫", hub.Douyin)
	tt.Frame()
	if dir := os.Getenv("DY_ORBIT_SHOT"); dir != "" {
		shoot(t, tt, filepath.Join(dir, "2-idle-with-recent.png"))
	}
	if tt.HasText("搜索历史") {
		t.Fatal("recent searches show before the box is focused")
	}
	// Click the input itself: at this width the field's 搜索 button also
	// shows 搜索, and Click("搜索") lands on the button, not the input.
	field, ok := tt.Access("搜索")
	if !ok {
		t.Fatalf("no search field: %q", tt.Texts())
	}
	tt.ClickAt(field.Bounds.X+20, field.Bounds.Y+field.Bounds.H/2)
	tt.Frame()
	if !tt.HasText("搜索历史") || !tt.HasText("猫猫") {
		t.Fatalf("focused box: %q", tt.Texts())
	}
	if dir := os.Getenv("DY_ORBIT_SHOT"); dir != "" {
		shoot(t, tt, filepath.Join(dir, "3-focused.png"))
	}
}
