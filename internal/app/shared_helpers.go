package app

import (
	"os"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"douyin/internal/atomicfile"
	"douyin/internal/bili"
	"douyin/internal/tiktok"
)

// watchFootMaxHeight caps the watch page foot under the stage.
func watchFootMaxHeight(winH float32, descOpen bool) float32 {
	if winH <= 0 {
		if descOpen {
			return 320
		}
		return 220
	}
	avail := max(float32(360), winH-76)
	if descOpen {
		return min(float32(400), max(float32(220), avail*0.45))
	}
	return min(float32(260), max(float32(170), avail*0.34))
}

// watchDesc is the description under a watch page's stage.
func watchDesc(c *ui.Context, key string, open *bool, scroll *ui.ScrollState, text func(lines int) ui.Element, more func()) {
	ui.Column(c.Key(key)).FillWidth().AlignItems(ui.Stretch).Gap(2).Label(tl("简介")).Children(func() {
		cut := false
		if text != nil {
			cut = text(onOff(*open, 0, 2)).Truncated()
		}
		if *open && more != nil {
			more()
		}
		if (*open || cut || more != nil) && biliTextButton(c, key+":toggle", onOff(*open, "收起", "展开")) {
			*open = !*open
			scroll.Y = 0
		}
	})
}

func (a *app) descRuns(c *ui.Context, desc string, lines int) ui.Element {
	if biliLinkPattern.MatchString(desc) {
		return a.biliCommentRuns(c, nil, bili.Comment{Content: desc}, 13, lines)
	}
	return ui.Text(c, tl(desc)).FontSize(13).TextColor(pal.muted).MaxLines(lines).Selectable()
}

func ytFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func writeFileAtomic(dir, dst string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicfile.Write(dst, data, 0o600)
}

// ytCommentTarget is the language comments translate into: the window's.
func (a *app) ytCommentTarget() string {
	if uiLang() == langEnglish {
		return "en"
	}
	return a.subtitleTranslateTarget()
}

func ytCommentNeedsTranslation(text, target string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if strings.HasPrefix(target, "zh") {
		return !tiktok.IsMostlyChinese(text)
	}
	for _, r := range text {
		if r > unicode.MaxASCII && unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
