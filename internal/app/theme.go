package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// palette is one appearance's colors, for the whole window, in Windows 11
// Fluent terms: the #F3F3F3 / #202020 ground Mica shows through, white /
// #2C2C2C cards, and hairlines at 8% ink. accent is the platform's own
// badge color; the theme's accent is the system accent (see view).
type palette struct {
	dark                bool
	bgHex               string // the window's, shown as it resizes
	bg, raised, popover ui.Color
	well                ui.Color // where a cover shows once loaded
	text, muted, faint  ui.Color
	strong              ui.Color // ink marking what is chosen
	hairline            ui.Color
	hover, press        ui.Color
	accent              ui.Color // the Windows system accent: chosen, focused, primary
	accentText          ui.Color // text on the accent
	badge               ui.Color // the platform's brand color, content badges only
	layerHover          ui.Color // card layer while hovered
	micaTint            ui.Color // sidebar gray ground
	sidebar             ui.Color // opaque sidebar card (auto-hide overlay)
	danger              ui.Color
	veil                []ui.GradientStop // transparent: the Mica ground shows through

	searchTint, searchFocus, searchBorder, focusBorder, searchInset, searchShadow ui.Color
	dockShadow, dockActiveBg, dockHoverBg                                         ui.Color
	pillBg, pillHoverBg, pillBorder                                               ui.Color
	tabActiveBg, tabActiveBd, tabHoverBg                                          ui.Color
	cardBorder, cardHoverBd, cardShadow                                           ui.Color
	popoverBd, popoverHover                                                       ui.Color
}

var (
	lightPal = palette{
		bgHex:      "#f7f7f7",
		bg:         ui.Hex("#ffffff"),
		raised:     ui.Hex("#f7f7f7"),
		popover:    ui.Hex("#ffffff"),
		well:       ui.Hex("#eaeaea"),
		text:       ui.Hex("#1b1b1b"),
		muted:      ui.Hex("#5d5d5d"),
		faint:      ui.RGBA(0, 0, 0, 0.45),
		strong:     ui.Hex("#1b1b1b"),
		hairline:   ui.RGBA(0, 0, 0, 0.08),
		hover:      ui.RGBA(0, 0, 0, 0.04),
		press:      ui.RGBA(0, 0, 0, 0.08),
		accent:     ui.Hex("#0067c0"),
		accentText: white,
		badge:      ui.Hex("#0067c0"),
		layerHover: ui.Hex("#f0f0f0"),
		micaTint:   ui.Hex("#f7f7f7"),
		sidebar:    ui.Hex("#f7f7f7"),
		danger:     ui.Hex("#c42b1c"),
		veil: []ui.GradientStop{
			{Color: ui.RGBA(243, 243, 243, 0), At: 0},
			{Color: ui.RGBA(243, 243, 243, 0), At: 1},
		},
		searchTint:   ui.Hex("#ffffff"),
		searchFocus:  ui.Hex("#ffffff"),
		searchBorder: ui.RGBA(0, 0, 0, 0.08),
		focusBorder:  ui.RGBA(0, 0, 0, 0.45),
		searchInset:  ui.RGBA(255, 255, 255, 1),
		searchShadow: ui.RGBA(0, 0, 0, 0.08),
		dockShadow:   ui.RGBA(0, 0, 0, 0.12),
		dockActiveBg: ui.RGBA(0, 0, 0, 0.08),
		dockHoverBg:  ui.RGBA(0, 0, 0, 0.04),
		pillBg:       ui.RGBA(255, 255, 255, 0.7),
		pillHoverBg:  ui.Hex("#ffffff"),
		pillBorder:   ui.RGBA(0, 0, 0, 0.08),
		tabActiveBg:  ui.Hex("#ffffff"),
		tabActiveBd:  ui.RGBA(0, 0, 0, 0.08),
		tabHoverBg:   ui.RGBA(0, 0, 0, 0.04),
		cardBorder:   ui.RGBA(0, 0, 0, 0.08),
		cardHoverBd:  ui.RGBA(0, 0, 0, 0.2),
		cardShadow:   ui.RGBA(0, 0, 0, 0.12),
		popoverBd:    ui.RGBA(0, 0, 0, 0.08),
		popoverHover: ui.RGBA(0, 0, 0, 0.04),
	}

	darkPal = palette{
		dark:       true,
		bgHex:      "#171717",
		bg:         ui.Hex("#212121"),
		raised:     ui.Hex("#2c2c2c"),
		popover:    ui.Hex("#2c2c2c"),
		well:       ui.Hex("#2c2c2c"),
		text:       ui.Hex("#ffffff"),
		muted:      ui.Hex("#c8c8c8"),
		faint:      ui.RGBA(255, 255, 255, 0.45),
		strong:     white,
		hairline:   ui.RGBA(255, 255, 255, 0.08),
		hover:      ui.RGBA(255, 255, 255, 0.06),
		press:      ui.RGBA(255, 255, 255, 0.1),
		accent:     ui.Hex("#4cc2ff"),
		accentText: ui.Hex("#000000"),
		badge:      ui.Hex("#4cc2ff"),
		layerHover: ui.Hex("#323232"),
		micaTint:   ui.Hex("#171717"),
		sidebar:    ui.Hex("#171717"),
		danger:     ui.Hex("#ff99a4"),
		veil: []ui.GradientStop{
			{Color: ui.RGBA(32, 32, 32, 0), At: 0},
			{Color: ui.RGBA(32, 32, 32, 0), At: 1},
		},
		searchTint:   ui.Hex("#2c2c2c"),
		searchFocus:  ui.Hex("#2c2c2c"),
		searchBorder: ui.RGBA(255, 255, 255, 0.08),
		focusBorder:  ui.RGBA(255, 255, 255, 0.45),
		searchInset:  ui.RGBA(255, 255, 255, 0.08),
		searchShadow: ui.RGBA(0, 0, 0, 0.3),
		dockShadow:   ui.RGBA(0, 0, 0, 0.4),
		dockActiveBg: ui.RGBA(255, 255, 255, 0.1),
		dockHoverBg:  ui.RGBA(255, 255, 255, 0.06),
		pillBg:       ui.RGBA(255, 255, 255, 0.06),
		pillHoverBg:  ui.RGBA(255, 255, 255, 0.1),
		pillBorder:   ui.RGBA(255, 255, 255, 0.08),
		tabActiveBg:  ui.RGBA(255, 255, 255, 0.1),
		tabActiveBd:  ui.RGBA(255, 255, 255, 0.08),
		tabHoverBg:   ui.RGBA(255, 255, 255, 0.06),
		cardBorder:   ui.RGBA(255, 255, 255, 0.08),
		cardHoverBd:  ui.RGBA(255, 255, 255, 0.25),
		cardShadow:   ui.RGBA(0, 0, 0, 0.4),
		popoverBd:    ui.RGBA(255, 255, 255, 0.08),
		popoverHover: ui.RGBA(255, 255, 255, 0.06),
	}
)

// Platform badge colors, kept in the palette for platform marks only; the
// window theme's accent is the Windows system accent.
var (
	douyinAccent  = ui.Hex("#fe2c55")
	tiktokAccent  = ui.Hex("#fe2c55")
	biliAccent    = ui.Hex("#fb7299")
	youtubeAccent = ui.Hex("#ff0033")
)

// paletteFor returns the window palette for the given appearance and mode
// without mutating lightPal or darkPal. Every mode shares the Fluent
// ground and the Windows system accent; the platform's brand color is
// kept apart in badge, for small content marks only — it never colors
// selection, focus or chrome.
func paletteFor(dark bool, mode appMode) palette {
	p := onOff(dark, darkPal, lightPal)
	p.accent = fluentAccent(dark)
	p.accentText = onOff(dark, ui.Hex("#000000"), white)
	switch mode {
	case modeBili:
		p.badge = biliAccent
	case modeYouTube:
		p.badge = youtubeAccent
	case modeDouyin:
		p.badge = douyinAccent
	case modeTikTok:
		p.badge = tiktokAccent
	}
	return p
}

// pageWash is the flat Fluent ground a page stands on: no gradient wash,
// so Mica shows through where the window material provides it.
func pageWash() ui.LinearGradient {
	return ui.LinearGradient{From: pal.bg, To: pal.bg, Angle: 0}
}

func (a *app) paletteFor(dark bool, mode appMode) palette {
	return paletteFor(dark, mode)
}

// effectiveThemeFor returns the theme preference ("dark", "light", or ""
// for follow system); every mode follows the one global choice.
func (a *app) effectiveThemeFor(mode appMode) string {
	if a == nil {
		return ""
	}
	return a.orbit.theme
}

// isDarkFor reports whether mode renders with a dark appearance.
func (a *app) isDarkFor(mode appMode) bool {
	switch a.effectiveThemeFor(mode) {
	case "dark":
		return true
	case "light":
		return false
	default:
		if a == nil || a.win == nil {
			return false
		}
		return mygo.Theme.IsDark()
	}
}

// effectiveIsDark reports whether the currently active mode renders dark.
func (a *app) effectiveIsDark() bool {
	return a.isDarkFor(a.mode)
}

// orbitIsDark reports whether the global window theme is dark: as chosen, or
// as the system is.
func (a *app) orbitIsDark() bool {
	switch a.orbit.theme {
	case "dark":
		return true
	case "light":
		return false
	default:
		if a.win == nil {
			return false
		}
		return mygo.Theme.IsDark()
	}
}

func (a *app) effectiveThemeSource() mygo.ThemeSource {
	switch a.effectiveThemeFor(a.mode) {
	case "dark":
		return mygo.ThemeDark
	case "light":
		return mygo.ThemeLight
	default:
		return mygo.ThemeSystem
	}
}

// linuxGTKTitlebarButtonCSS keeps GTK3 titlebar window control buttons sized at
// 18px across normal, :hover, and :active states. Under KDE Breeze, :hover and
// :active swap in a 36x36 SVG without repeating background-size, causing the
// hover circle to zoom and clip (#1274). On macOS and Windows SetGTKCSS is a no-op.
const linuxGTKTitlebarButtonCSS = `headerbar.mygo-window-controls button.titlebutton,
headerbar.mygo-window-controls button.titlebutton:hover,
headerbar.mygo-window-controls button.titlebutton:active {
	background-size: 18px 18px;
	background-repeat: no-repeat;
	background-position: center;
}`

var (
	applyNativeThemeSource = func(src mygo.ThemeSource) { mygo.Theme.SetSource(src) }
	applyNativeGTKCSS      = func(css string) error { return mygo.Theme.SetGTKCSS(css) }
)

// applyThemeSource has the native parts (menus, scroll bars, window caption
// buttons) follow the effective theme for the active mode and applies the
// Linux GTK titlebutton CSS constraint.
func (a *app) applyThemeSource() {
	if a.win == nil {
		return
	}
	src := a.effectiveThemeSource()
	applyNativeThemeSource(src)
	_ = applyNativeGTKCSS(linuxGTKTitlebarButtonCSS)
	a.appliedThemeSource = src
	a.appliedThemeSourceSet = true
}

// syncThemeSource updates the native theme source only when the effective theme
// for a.mode differs from the last applied native theme source.
func (a *app) syncThemeSource() {
	if a.win == nil {
		return
	}
	if !a.appliedThemeSourceSet || a.appliedThemeSource != a.effectiveThemeSource() {
		a.applyThemeSource()
	}
}

func (a *app) toggleOrbitTheme() {
	a.orbit.theme = onOff(a.orbitIsDark(), "light", "dark")
	a.applyThemeSource()
}

// toggleEffectiveTheme toggles the global theme; there are no per-mode
// overrides in OmniPlay.
func (a *app) toggleEffectiveTheme() {
	a.toggleOrbitTheme()
}
