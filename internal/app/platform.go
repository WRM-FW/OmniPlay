package app

import (
	"errors"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/media"
	"douyin/internal/netproxy"
)

// platformSnapshot is the Douyin short-video state put aside while another
// surface is live, so answers arriving there land in the right place.
type platformSnapshot struct {
	pages    []*page
	stacks   map[*page][]*page
	me       dy.User
	signedIn bool
	mine     map[string]*page
	mineTab  string
}

// applyProxySetting sets the shared overseas proxy for web tabs; "" auto-
// detects the system proxy (internal/netproxy).
func (a *app) applyProxySetting(raw string) error {
	trimmed := strings.TrimSpace(raw)
	upstream, err := netproxy.Parse(trimmed)
	if err != nil {
		return err
	}
	if a.proxyURL != trimmed {
		a.changeWebProxy(upstream)
	}
	a.proxyURL = trimmed
	a.proxyDraft = trimmed
	return nil
}

// videoOptions is how the player fetches v: Douyin's headers.
func (a *app) videoOptions(v dy.Video) media.StreamOptions {
	return a.videoOptionsFunc()(v)
}

// videoOptionsFunc is videoOptions as a function, to call later off the UI
// thread.
func (a *app) videoOptionsFunc() func(dy.Video) media.StreamOptions {
	return func(dy.Video) media.StreamOptions { return media.StreamOptions{Headers: videoHeaders} }
}

// videoRefetch is how a video is fetched again once its signed address
// stopped working: Douyin's detail. Nil for a local file.
func (a *app) videoRefetch(v dy.Video) func(id string) (dy.Video, error) {
	if isLocalVideo(v) || a.mode != modeDouyin || a.c == nil {
		return nil
	}
	return a.c.Video
}

// liveOptions is videoOptions for a live room's stream.
func (a *app) liveOptions() media.StreamOptions {
	return media.StreamOptions{Headers: liveHeaders}
}

// fetchImage downloads cover/avatar images through the Douyin client.
func (a *app) fetchImage(u string) ([]byte, error) {
	if a.c != nil {
		return a.c.Image(u)
	}
	return nil, errors.New("image client unavailable")
}

// imageFailed is kept as a no-op hook for the image loader; Douyin covers
// failing needs no toast.
func (a *app) imageFailed(err error) {}

// openActiveLogin launches the Douyin login flow.
func (a *app) openActiveLogin() {
	a.openLogin()
}

// allUsers reads every page of next, and what it got before an error.
func allUsers(next dy.Pager[dy.User]) ([]dy.User, error) {
	var us []dy.User
	for {
		batch, err := next()
		if err != nil || len(batch) == 0 {
			return us, err
		}
		us = append(us, batch...)
	}
}

// setFollows keeps us as the accounts the Douyin account follows, atop its
// 关注. A failed load says why, unless it got some, or there are some from
// before.
func (a *app) setFollows(us []dy.User, err error) {
	switch {
	case err == nil || len(us) > 0:
		a.follows, a.followMsg = us, ""
	case len(a.follows) == 0:
		a.followMsg = "关注列表没载入：" + err.Error()
	}
}

// accountCooldown is how long an account's counts, or the accounts it
// follows, once asked for, are taken as current: the card opened or 关注
// entered again within it asks for nothing.
const accountCooldown = 30 * time.Second

// syncGate lets one fetch of a thing run at a time, and none within
// accountCooldown of the last one's start. Only the UI goroutine touches it.
type syncGate struct {
	busy bool
	at   time.Time
}

func (g *syncGate) start() bool {
	if g.busy || time.Since(g.at) < accountCooldown {
		return false
	}
	g.busy, g.at = true, time.Now()
	return true
}

// accountSync is the Douyin account's gates: for its counts, and for the
// accounts it follows.
type accountSync struct{ me, follows syncGate }

func (a *app) accountSync() *accountSync {
	return &a.dySync
}

// refreshMe fetches the Douyin account anew, as its card opens or 关注 is
// entered, so a follow made on the phone or the web shows without a
// restart. 我的's tabs stay as they were.
func (a *app) refreshMe() {
	if a.c == nil || a.me.ID == "" {
		return
	}
	g := &a.dySync.me
	if !g.start() {
		return
	}
	fetch := a.c.Self
	go func() {
		me, err := fetch()
		a.post(func() {
			g.busy = false
			if err != nil {
				return
			}
			if a.me.ID == me.ID {
				a.me = me
			}
		})
	}()
}

// refreshFollows fetches the accounts the Douyin account follows anew, for
// the top of 关注.
func (a *app) refreshFollows() {
	if a.c == nil || a.me.ID == "" || !a.signedIn {
		return
	}
	g := &a.dySync.follows
	if !g.start() {
		return
	}
	next, gen := a.c.Following(a.me.ID), a.acctGen
	go func() {
		us, err := allUsers(next)
		a.post(func() {
			g.busy = false
			if a.acctGen != gen { // another Douyin account's now
				return
			}
			a.setFollows(us, err)
		})
	}()
}

// douyinSave is Douyin's 收藏 as setSaved takes it.
func douyinSave(c *dy.Client) func(dy.Video, bool) error {
	return func(v dy.Video, on bool) error { return c.SetSaved(v.ID, v.AwemeType, on) }
}
