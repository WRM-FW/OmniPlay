package app

func (a *app) refreshAtEscapeRoot() bool {
	if !a.escapeRefresh || a.clear || a.settingsOpen {
		return false
	}
	switch a.mode {
	case modeDouyin, modeTikTok:
		if len(a.pages) != 1 || a.cur() == nil {
			return false
		}
		a.refreshKey()
		return true
	case modeBili:
		if a.bili == nil || len(a.bili.stack) != 0 {
			return false
		}
		a.biliRefreshKey()
		return true
	case modeYouTube:
		if a.yt == nil || len(a.yt.stack) != 0 {
			return false
		}
		a.ytRefreshKey()
		return true
	default:
		return false
	}
}
