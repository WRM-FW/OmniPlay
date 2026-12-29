package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"strings"
	"time"
)

// Shared helpers that used to live in the removed Hongguo / TVBox / live-hall
// mode files but are used by the four remaining platforms. hgClockPlayer and
// tvOKColor keep their old names: files outside this cleanup still use them.

// hgClockPlayer is an optional interface implemented by test doubles for
// videoPlayer so a player can drive position, duration, seek, volume, mute,
// and speed without instantiating a real AVPlayer or Media Foundation engine.
type hgClockPlayer interface {
	Position() time.Duration
	Duration() time.Duration
	Seeking() bool
	Seek(time.Duration)
	SetVolume(float64)
	SetMuted(bool)
	SetSpeed(float64)
}

// endReporter is an optional interface implemented by media.Live on
// platforms where episode completion must wait for split audio to drain after
// the muted video track reaches its last frame (#398).
type endReporter interface {
	Ended() bool
}

// tvOKColor is the green of a done / healthy state.
var tvOKColor = ui.Hex("#34c759")

var (
	iconFolder      = strokeIcon(`<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2.5h7.5A2.5 2.5 0 0 1 21 10v7.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z"/>`)
	iconLocationPin = strokeIcon(`<path d="M12 21s-6-5.2-6-10a6 6 0 1 1 12 0c0 4.8-6 10-6 10z"/><circle cx="12" cy="11" r="2.2"/>`)
	iconTrackList   = strokeIcon(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><path d="M3 6h.01"/><path d="M3 12h.01"/><path d="M3 18h.01"/>`)
)

// firstNonEmptyStr is the first of vals that is not blank, trimmed.
func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// onDiskFile reports whether dst exists on disk.
func onDiskFile(dst string) bool {
	_, err := os.Stat(dst)
	return err == nil
}

// humanSize is n bytes as "1.2 GB"; "" for none.
func humanSize(n int64) string {
	if n <= 0 {
		return ""
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// filterChip is a pill toggle in a filter row.
func filterChip(c *ui.Context, key, label string, on bool) bool {
	b := ui.ButtonBase(c.Key(key)).Height(30).PaddingX(12).Radius(fluentRadiusControl).Center().FocusRing(false).Label(tl(label))
	switch {
	case on:
		b.Background(pal.accent).Border(1, pal.accent)
	case b.Hovered():
		b.Background(pal.press).Border(1, pal.hairline)
	default:
		b.Background(pal.raised).Border(1, pal.hairline)
	}
	b.Children(func() {
		ui.Text(c, tl(label)).FontSize(13).FontWeight(boldWeight(onOff(on, 600, 400))).TextColor(onOff(on, pal.accentText, pal.text)).SingleLine()
	})
	return b.Clicked()
}

// rawText renders external untrusted/user prose (titles, author names,
// comments) directly without tl(). Running raw Chinese prose through tl()
// corrupts text that matches enText keys and churns the trSeen template
// cache in English UI. Allowlisted in i18n_audit_test.go
// (TestShownTextGoesThroughTl).
func rawText(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s)
}

// rawStr marks a dynamic external string (e.g. a title passed to .Label or
// .Tooltip) as intentionally bypassing tl() for the same reason as rawText.
// Allowlisted in i18n_audit_test.go (TestShownTextGoesThroughTl).
func rawStr(s string) string {
	return s
}

// iconStarLine is the outline star for an unsaved local bookmark; it lived
// in a deleted plugin file.
var iconStarLine = strokeIcon(`<path d="M12 2.8l2.8 5.7 6.3.9-4.6 4.4 1.1 6.3L12 17.1l-5.6 3 1.1-6.3L2.9 9.4l6.3-.9z"/>`)

// coverFade fades a cover in as it loads; it lived in the orbit home.
var coverFade = ui.ElementTransition{Duration: 120 * time.Millisecond, Enter: &ui.Motion{Opacity: 0}}
