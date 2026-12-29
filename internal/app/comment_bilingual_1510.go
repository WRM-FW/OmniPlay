package app

import "github.com/egoist/mygo/ui"

// 一键翻译 and 自动双语 over YouTube's comments and X's replies (#1510).
// 一键翻译 translates every foreign comment loaded; 自动双语, a setting,
// does so by itself as comments load and shows each translation under its
// original. Both only queue: the comment list drawing is what sends the next
// requests, so a list left behind asks for nothing more.

const (
	// YouTube's go to the custom translator or the free chain, many to a
	// request; X translates a post at a time.
	ytCommentTransBatch   = 12
	commentTransParallel  = 2
	pluginTransMaxFailRun = 3 // X's failures in a row that drop the queue
)

// setCommentBilingual turns 自动双语 on or off. Off puts the originals back
// and drops what is still queued.
func (a *app) setCommentBilingual(on bool) {
	a.commentBilingual = on
	a.saveSettings()
}

// commentTransBar is the line over a comment list: how the translating goes,
// 一键翻译 and 自动双语. It reports whether 一键翻译 was clicked.
func (a *app) commentTransBar(c *ui.Context, key string, busy bool, padX float32) (all bool) {
	ui.Row(c.Key(key)).Padding(6, padX, 6, padX).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(onOff(busy, "正在翻译评论…", "外语评论翻译"))).FontSize(12).TextColor(pal.muted).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		chip := func(id, label string, lit bool) ui.Element {
			b := ui.ButtonBase(c.Key(key + id)).Height(24).PaddingX(10).Radius(fluentRadiusCard).Center().Shrink(0).
				FocusRing(false).Cursor(ui.CursorPointer).Label(tl(label))
			b.Background(onOff(lit, pal.accent.Alpha(0.16), onOff(b.Hovered(), pal.hover, pal.pillBg))).Children(func() {
				ui.Text(c, tl(label)).FontSize(11.5).FontWeight(boldWeight(onOff(lit, 600, 500))).
					TextColor(onOff(lit, pal.accent, pal.muted)).SingleLine()
			})
			return b
		}
		all = chip("-all", "一键翻译", false).Disabled(busy).Clicked()
		if chip("-auto", onOff(a.commentBilingual, "自动双语：开", "自动双语：关"), a.commentBilingual).Clicked() {
			a.setCommentBilingual(!a.commentBilingual)
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
	return all
}

// ---------- X ----------

func init() {
	enText = mergeEnText(enText, map[string]string{
		"外语评论翻译":    "Translate comments",
		"正在翻译评论…":   "Translating comments…",
		"一键翻译":      "Translate all",
		"自动双语：开":    "Auto bilingual: On",
		"自动双语：关":    "Auto bilingual: Off",
		"没有需要翻译的评论": "No comments to translate",
	})
}
