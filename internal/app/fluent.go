package app

import "github.com/egoist/mygo/ui"

// OmniPlay's Windows 11 Fluent design system. Every user-visible surface
// draws from these tokens and controls; the original project's visual
// language (platform-pink selection, capsule pills, floating docks,
// centered dialogs on black) is retired. Colors follow the Win11
// Settings / Microsoft Store layering: Mica ground, card layer, control
// fill, hairline stroke, and the Windows system accent for anything
// chosen, focused or primary. Platform brand colors survive only as
// small content badges (palette.badge).

const (
	fluentRadiusCard    = 8  // cards, dialogs, menus, search box
	fluentRadiusControl = 4  // buttons, chips, inputs, nav rows use 6 below
	fluentRadiusNav     = 10 // sidebar rows, ChatGPT-style
	fluentNavRowH       = 38
	fluentControlH      = 32
	fluentPagePad       = 32 // page content inset, Store/Settings style
	fluentCaptionSafe   = 12 // gap kept between content and caption buttons
	// 4px grid: every bar's padding, gap and control size is a multiple
	// of fluentGrid, so top bar, player bar and caption share baselines.
	fluentGrid  = 4
	fluentGapS  = 8
	fluentGapM  = 12
	fluentGapL  = 16
	fluentBarH  = 44 // player control bar
	fluentIconH = 32 // icon buttons in bars (16 glyph + 8 padding a side)
)

// sysAccent is the Windows system accent as the frame reports it
// (c.Theme().Accent), remembered so paletteFor can build the palette
// before the theme is applied. Zero until the first frame: the Win11
// default blue stands in.
var sysAccent ui.Color

func fluentAccent(dark bool) ui.Color {
	if sysAccent != (ui.Color{}) {
		return sysAccent
	}
	return onOff(dark, ui.Hex("#4cc2ff"), ui.Hex("#0067c0"))
}

// captionInsetRight is the width the window's caption buttons
// (minimize/maximize/close) occupy at the top right, plus a safety gap.
// Every title-bar row must keep its content clear of it at any width.
func captionInsetRight(c *ui.Context) float32 {
	bar := c.TitleBar()
	// Reserve the full caption zone (three 46px buttons) even when the
	// frame reports it as zero or auto-hidden: a title-bar control must
	// never slide under, or past, the minimize button.
	return max(bar.Right, 138) + fluentCaptionSafe
}

// outlinedIconButton is the quiet title-bar icon button: 32px square,
// 8px corners, hairline stroke, light gray fill on hover. draw renders
// the glyph (spinningRefresh for refresh buttons).
func outlinedIconButton(c *ui.Context, icon *ui.SVG, label string, draw func(*ui.Context, ui.Element, *ui.SVG, float32) ui.Element) ui.Element {
	b := ui.ButtonBase(c).Size(32, 32).Center().Radius(fluentRadiusCard).
		Border(1, pal.hairline).Label(tl(label)).TextColor(pal.muted).FocusRing(false)
	bg := ui.Transparent
	if b.Pressed() {
		bg = pal.press
	} else if b.Hovered() {
		bg = pal.hover
	}
	b.Background(bg)
	return b.Children(func() { draw(c, b, icon, 15) })
}

// outlinedRefreshButton is outlinedIconButton for refresh actions; the
// glyph turns a full circle on click.
func outlinedRefreshButton(c *ui.Context, label string) ui.Element {
	return outlinedIconButton(c, iconRefresh, label, spinningRefresh)
}

// fluentChip is the Win11 filter chip: 4px corners, control fill with a
// hairline stroke; chosen is the accent fill with white text — never a
// platform color, never a full capsule.
func fluentChip(c *ui.Context, key, label string, on bool, act func()) {
	b := ui.ButtonBase(c.Key(key)).Height(30).PaddingX(12).Radius(fluentRadiusControl).Center().
		FocusRing(false).Label(tl(label))
	switch {
	case on:
		b.Background(pal.accent).Border(1, pal.accent)
	case b.Hovered():
		b.Background(pal.press).Border(1, pal.hairline)
	default:
		b.Background(pal.raised).Border(1, pal.hairline)
	}
	b.Children(func() {
		ui.Text(c, tl(label)).FontSize(13).FontWeight(boldWeight(onOff(on, 600, 400))).
			TextColor(onOff(on, pal.accentText, pal.text)).SingleLine()
	})
	if b.Clicked() && act != nil {
		act()
	}
}

// fluentSegmented is the Win11 segmented control: one track with a
// hairline stroke, the chosen segment a raised white/dark card.
func fluentSegmented(c *ui.Context, key string, labels []string, sel int, pick func(int)) {
	ui.Row(c.Key(key)).Height(32).Padding(2).Gap(2).Radius(6).AlignItems(ui.Center).
		Background(pal.hover).Border(1, pal.hairline).Children(func() {
		for i, label := range labels {
			on := i == sel
			b := ui.ButtonBase(c.Key(key + ":" + label)).Height(26).PaddingX(12).Radius(fluentRadiusControl).
				Center().FocusRing(false).Label(tl(label))
			switch {
			case on:
				b.Background(pal.raised).Border(1, pal.hairline).Shadow(0, 1, 3, -1, pal.cardShadow)
			case b.Hovered():
				b.Background(pal.hover)
			}
			b.Children(func() {
				ui.Text(c, tl(label)).FontSize(13).FontWeight(boldWeight(onOff(on, 600, 400))).
					TextColor(onOff(on, pal.text, pal.muted)).SingleLine()
			})
			if b.Clicked() && pick != nil {
				pick(i)
			}
		}
	})
}

// fluentSearchBox is the Win11 search box: card fill, hairline stroke,
// and a 2px accent underline while focused.
func fluentSearchBox(c *ui.Context, key string, value *string, placeholder, label string, focused bool) ui.Element {
	return ui.Row(c.Key(key)).Height(36).Radius(fluentRadiusCard).Padding(0, 6, 0, 12).Gap(8).
		AlignItems(ui.Center).Background(pal.raised).
		Border(1, onOff(focused, pal.hairline, pal.searchBorder)).
		Shadow(0, 1, 2, -1, pal.cardShadow)
}

// fluentAccentUnderline draws the focused search box's accent rule.
func fluentAccentUnderline(c *ui.Context) {
	ui.Box(c).Absolute().Left(8).Right(8).Bottom(0).Height(2).Radius(1).Background(pal.accent)
}

// fluentCardSurface styles an element as a Win11 card layer.
func fluentCardSurface(el ui.Element, hovered bool) ui.Element {
	return el.Background(onOff(hovered, pal.layerHover, pal.raised)).
		Border(1, pal.cardBorder).Radius(fluentRadiusCard)
}

// Segoe Fluent Icons-style line glyphs for the shell, drawn as strokes.
var iconNavToggle = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9.5 4v16"/>`)

// iconPanelRight is the side-panel toggle glyph (right pane), replacing
// the 展开栏/收起栏 text chip in the player controls.
var iconPanelRight = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M14.5 4v16"/>`)
var iconHome = strokeIcon(`<path d="m3 10.5 9-7.5 9 7.5"/><path d="M5 9.5V21h14V9.5"/><path d="M9.5 21v-6h5v6"/>`)
