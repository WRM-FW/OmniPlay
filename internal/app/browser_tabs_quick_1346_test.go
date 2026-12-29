package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"douyin/internal/hub"

	"github.com/egoist/mygo/ui"
)

// newQuickPanelApp is an app with its settings in a temp file.
func newQuickPanelApp(t *testing.T, settings string) *app {
	t.Helper()
	file := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(file, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newBrowserChromeTestApp()
	stubOfflineServices(a)
	a.loadSettings(file)
	a.openHubLog()
	t.Cleanup(func() { stopSettingsSave(a) })
	return a
}

// quickPanelRows are the channels 快速打开频道 shows, from the top down.
func quickPanelRows(a *app, tt *ui.Tester) []string {
	type row struct {
		name string
		y    float32
	}
	var rows []row
	for _, m := range a.quickChannels() {
		name := a.modeAboutOf(m).short
		if r, ok := tt.Find("在新标签页打开" + name); ok {
			rows = append(rows, row{name, r.Y})
		}
	}
	slices.SortFunc(rows, func(x, y row) int { return int(x.y - y.y) })
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.name
	}
	return names
}

// A right click on +, along the top or in the sidebar, offers OmniPlay's
// five modes, the most used first; a click opens one in a new tab. A pinned
// channel stays in front, through a restart too (#1346). History from a
// removed source counts for nobody, and a hidden mode is not offered.
func TestBrowserQuickPanel1346(t *testing.T) {
	t.Parallel()
	for _, layout := range []browserTabLayout{browserTabsTop, browserTabsSide} {
		t.Run(string(layout), func(t *testing.T) {
			a := newQuickPanelApp(t, `{"browserMode":true,"browserTabLayout":"`+string(layout)+`","hiddenModes":["tiktok"],"channelUses":{"youtube":3}}`)
			for i := range 4 {
				a.hub.Record(hub.Item{Source: hub.Bili, ID: fmt.Sprint("BV", i), Title: "视频"})
				a.hub.Record(hub.Item{Source: "hongguo", ID: fmt.Sprint(i), Title: "已移除模式的视频"})
			}
			a.hub.Record(hub.Item{Source: hub.YouTube, ID: "yt", Title: "视频"})
			tt := newTester(a)
			tt.Frame()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}
			open := func() {
				t.Helper()
				if err := tt.RightClick("新建标签页"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}

			open()
			if got, want := quickPanelRows(a, tt), []string{"哔哩哔哩", "YouTube", "主页", "抖音"}; !slices.Equal(got, want) {
				t.Fatalf("channels %q, want %q", got, want)
			}
			click("把抖音固定在前面")
			if got := quickPanelRows(a, tt); got[0] != "抖音" || got[1] != "哔哩哔哩" {
				t.Fatalf("with 抖音 pinned: %q", got)
			}
			n := len(a.browser.tabs)
			click("在新标签页打开YouTube")
			if cur := a.browserActiveTab(); len(a.browser.tabs) != n+1 || cur.mode != modeYouTube || len(quickPanelRows(a, tt)) != 0 {
				t.Fatalf("%d tabs, active %+v, panel %q; want YouTube in a new tab and no panel", len(a.browser.tabs), cur, quickPanelRows(a, tt))
			}
			click("新建标签页") // the left button
			if !a.browserActiveIsNewTab() || len(quickPanelRows(a, tt)) != 0 {
				t.Fatal("a click on + did not just open a new tab page")
			}

			open()
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if got := quickPanelRows(a, tt); len(got) != 0 {
				t.Fatalf("Esc left %q", got)
			}
			open()
			tt.ClickAt(1000, 700)
			tt.Frame()
			if got := quickPanelRows(a, tt); len(got) != 0 {
				t.Fatalf("a click outside left %q", got)
			}

			// YouTube opened once above: 3 counted + 1 in history + 1 open = 5,
			// ahead of 哔哩哔哩's 4, behind the pin.
			open()
			if got := quickPanelRows(a, tt); got[0] != "抖音" || got[1] != "YouTube" || got[2] != "哔哩哔哩" {
				t.Fatalf("with YouTube opened once more: %q", got)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if err := a.flushSettings(); err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(a.settingsFile)
			if err != nil {
				t.Fatal(err)
			}
			a = newQuickPanelApp(t, string(saved))
			tt = newTester(a)
			tt.Frame()
			open()
			if got := quickPanelRows(a, tt); len(got) != 4 || got[0] != "抖音" || got[1] != "YouTube" {
				t.Fatalf("after a restart: %q, want 抖音 in front, then YouTube", got)
			}
		})
	}
}

// The panel keeps inside a small window full of tabs (#1346). Find cuts what
// it finds at the window's edges, so the panel must stand clear of them.
func TestBrowserQuickPanelStaysInside1346(t *testing.T) {
	t.Parallel()
	for _, layout := range []browserTabLayout{browserTabsTop, browserTabsSide} {
		a := newQuickPanelApp(t, `{"browserMode":true,"browserTabLayout":"`+string(layout)+`"}`)
		for range 30 {
			a.openModeBrowserTab(modeBili, true)
		}
		a.openNewBrowserTab() // a video goes to 网页全屏 in a window this small
		const w, h, edge = 420, 320, 8
		tt := newTesterSized(a, w, h)
		tt.Frame()
		if layout == browserTabsTop { // the + stands after the last tab
			tt.Advance(time.Second)
			a.browser.topScroll.ScrollTo(a.browser.topScroll.MaxX, 0, ui.Smooth)
			tt.Frame()
			tt.Advance(time.Second)
		}
		if err := tt.RightClick("新建标签页"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if r, ok := tt.Find("快速打开频道"); !ok || r.X < edge || r.Y < edge || r.X+r.W > w-edge || r.Y+r.H > h-edge {
			t.Fatalf("%s: panel at %+v in %dx%d", layout, r, w, h)
		}
		if got := quickPanelRows(a, tt); len(got) != len(a.quickChannels()) {
			t.Fatalf("%s: panel shows %q, want all five modes", layout, got)
		}
	}
}
