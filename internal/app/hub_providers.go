package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
	"douyin/internal/hub"
	"douyin/internal/yt"
)

// hubEnsure sets up src's mode without entering it, so the hub can search it
// and load its covers, as entering it the first time would. OmniPlay has
// four sources; Douyin's client is up from launch, so it needs nothing.
func (a *app) hubEnsure(src hub.Source) {
	switch src {
	case hub.TikTok:
		a.ensureTikTokClient()
	case hub.Bili:
		a.ensureBili()
	case hub.YouTube:
		a.ensureYT()
	}
}

// hubProviders are the modes that can answer right now: their client is up,
// and for a history, signed in. Search works signed out on every site.
func (a *app) hubProviders() []hub.Provider {
	var ps []hub.Provider
	if a.c != nil {
		ps = append(ps, dyHubProvider{a: a})
	}
	if a.tt != nil {
		ps = append(ps, ttHubProvider{a: a})
	}
	if a.bili != nil && a.bili.svc != nil {
		ps = append(ps, biliHubProvider{a: a, b: a.bili})
	}
	if a.yt != nil && a.yt.svc != nil {
		ps = append(ps, ytHubProvider{a: a, y: a.yt})
	}
	return ps
}

// hubHistoryNow runs off the UI thread with providers captured before launch.
func (a *app) hubHistoryNow(ctx context.Context, providers []hub.Provider) []hub.Item {
	local := a.hub.Recent(0)
	server, _ := hub.RecentAll(ctx, providers)
	return a.hub.Visible(hub.Merge(local, server))
}

// dyHubProvider is 抖音's way into the hub.
type dyHubProvider struct{ a *app }

func (p dyHubProvider) Source() hub.Source { return hub.Douyin }

func (p dyHubProvider) Recent(context.Context) ([]hub.Item, error) {
	c := p.a.c
	if c == nil || !p.a.signedIn {
		return nil, nil
	}
	vs, err := c.History()()
	if err != nil {
		return nil, err
	}
	// The time 观看历史 gives is when Douyin was told, up to minutes after the
	// watching: a video deleted from the timeline meanwhile would come back as
	// watched since. Its items stay undated, filling in metadata and following
	// the timed ones.
	return dyHubItems(vs, hub.Douyin), nil
}

func (p dyHubProvider) Search(_ context.Context, q string) ([]hub.Item, error) {
	c := p.a.c
	if c == nil {
		return nil, nil
	}
	vs, err := c.SearchGeneralElseVideos(q)()
	if err != nil {
		return nil, err
	}
	return dyHubItems(vs, hub.Douyin), nil
}

// Feed is one page of 抖音推荐 for the aggregate home, ads left out. The
// client takes no context; signed out it still answers, with fewer videos.
// An error comes back as the client gave it, for the home to degrade on.
func (p dyHubProvider) Feed() ([]hub.Item, error) {
	c := p.a.c
	if c == nil {
		return nil, nil
	}
	vs, err := c.Feed()
	if err != nil {
		return nil, err
	}
	vs = slices.DeleteFunc(vs, func(v dy.Video) bool { return v.Ad })
	return dyHubItems(vs, hub.Douyin), nil
}

func dyHubItems(vs []dy.Video, src hub.Source) []hub.Item {
	out := make([]hub.Item, 0, len(vs))
	for _, v := range vs {
		if src == hub.Douyin && v.Live != nil {
			v = normalizeLiveCardVideo(v)
		}
		if v.ID == "" {
			continue
		}
		out = append(out, hub.Item{
			Source:      src,
			ID:          v.ID,
			Title:       v.Desc,
			Author:      v.Author,
			UID:         v.AuthorUID,
			Cover:       v.Cover,
			ContentKind: dyContentKind(v),
			Live:        v.Live != nil,
			Duration:    v.Duration,
		})
	}
	return out
}

// ttHubProvider serves TikTok's search; TikTok has no history API, so its
// timeline comes from the local log alone.
type ttHubProvider struct{ a *app }

func (p ttHubProvider) Source() hub.Source { return hub.TikTok }

func (p ttHubProvider) Recent(context.Context) ([]hub.Item, error) { return nil, nil }

func (p ttHubProvider) Search(_ context.Context, q string) ([]hub.Item, error) {
	if p.a.tt == nil {
		return nil, nil
	}
	vs, err := p.a.tt.Search(q)()
	if err != nil {
		return nil, err
	}
	return dyHubItems(vs, hub.TikTok), nil
}

// Feed is one batch of TikTok's For You for the aggregate home. The client
// takes no context and falls back to explore/SSR signed out; it reaches
// TikTok through the proxy ensureTikTokClient set from a.proxyURL. An error
// comes back as the client gave it, for the home to degrade on.
func (p ttHubProvider) Feed() ([]hub.Item, error) {
	if p.a.tt == nil {
		return nil, nil
	}
	vs, err := p.a.tt.Feed()
	if err != nil {
		return nil, err
	}
	return dyHubItems(vs, hub.TikTok), nil
}

// biliHubProvider serves 哔哩哔哩: its search, and its history when signed in.
// A Bangumi episode goes on the timeline as its season, with the episode in
// Ref, so the card reopens it in the Bangumi player.
type biliHubProvider struct {
	a *app
	b *biliApp
}

func (p biliHubProvider) Source() hub.Source { return hub.Bili }

func (p biliHubProvider) Recent(ctx context.Context) ([]hub.Item, error) {
	if !p.b.signedIn {
		return nil, nil
	}
	page, err := p.b.svc.History(ctx, bili.HistoryCursor{})
	if err != nil {
		return nil, err
	}
	out := make([]hub.Item, 0, len(page.Items))
	for _, it := range page.Items {
		pos := it.Progress
		if pos < 0 { // finished
			pos = it.Video.Duration
		}
		item := hub.Item{
			Source:    hub.Bili,
			ID:        it.Video.BVID,
			Title:     it.Video.Title,
			Author:    it.Video.Owner.Name,
			Cover:     it.Video.Cover,
			Duration:  it.Video.Duration,
			Progress:  pos,
			WatchedAt: it.ViewAt,
			Ref:       it.Video.CID, // the part, as biliReportProgress records it
		}
		if it.Business == "pgc" {
			if it.SeasonID <= 0 {
				continue
			}
			item.ID, item.Ref, item.Author = biliSeasonID(it.SeasonID), it.EPID, ""
		}
		if item.ID == "" {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

// biliSeasonID is a Bangumi season's id on the timeline, one entry for the
// whole season as for a drama: "ss" and the number, as the player names it.
func biliSeasonID(season int64) string { return "ss" + strconv.FormatInt(season, 10) }

// biliSeasonOf reads a season back from biliSeasonID, 0 for a plain video.
func biliSeasonOf(id string) int64 {
	if !strings.HasPrefix(id, "ss") {
		return 0
	}
	n, _ := strconv.ParseInt(id[2:], 10, 64)
	return n
}

func biliHubItems(vs []bili.Video) []hub.Item {
	out := make([]hub.Item, 0, len(vs))
	for _, v := range vs {
		if v.BVID == "" {
			continue
		}
		out = append(out, hub.Item{
			Source:   hub.Bili,
			ID:       v.BVID,
			Title:    v.Title,
			Author:   v.Owner.Name,
			Cover:    v.Cover,
			Duration: v.Duration,
		})
	}
	return out
}

func (p biliHubProvider) Search(ctx context.Context, q string) ([]hub.Item, error) {
	vs, _, err := p.b.svc.Search(ctx, q, 1)
	if err != nil {
		return nil, err
	}
	return biliHubItems(vs), nil
}

// Feed is Bilibili's web homepage recommendation for the aggregate home.
// It answers signed out (generic, not personalised); the client goes direct
// (biliConfig Direct), bypassing the proxy. An error comes back as the
// service gave it, for the home to degrade on.
func (p biliHubProvider) Feed(ctx context.Context) ([]hub.Item, error) {
	if p.b == nil || p.b.svc == nil {
		return nil, nil
	}
	vs, err := p.b.svc.Recommend(ctx, 0)
	if err != nil {
		return nil, err
	}
	return biliHubItems(vs), nil
}

// ytHubProvider serves YouTube: its search, and its library history when
// signed in. YouTube's feed carries no watch time, so its items stay undated
// and keep the feed's order after the timed ones.
type ytHubProvider struct {
	a *app
	y *ytApp
}

func (p ytHubProvider) Source() hub.Source { return hub.YouTube }

func (p ytHubProvider) Recent(ctx context.Context) ([]hub.Item, error) {
	if !p.y.signedIn {
		return nil, nil
	}
	page, err := p.y.svc.LibraryFeed(ctx, yt.BrowseHistory, "")
	if err != nil {
		return nil, err
	}
	return ytHubItems(page.Items), nil
}

func ytHubItems(vs []yt.Video) []hub.Item {
	out := make([]hub.Item, 0, len(vs))
	for _, v := range vs {
		if v.ID == "" {
			continue
		}
		out = append(out, hub.Item{
			Source:   hub.YouTube,
			ID:       v.ID,
			Title:    v.Title,
			Author:   v.Author,
			Cover:    v.Cover,
			Live:     v.IsLive,
			Duration: time.Duration(v.DurationSec) * time.Second,
		})
	}
	return out
}

func (p ytHubProvider) Search(ctx context.Context, q string) ([]hub.Item, error) {
	page, err := p.y.svc.Search(ctx, q, "")
	if err != nil {
		return nil, err
	}
	return ytHubItems(page.Items), nil
}

// Feed is YouTube's home (FEwhat_to_watch) for the aggregate home. It is
// personalised signed in and may come back empty signed out; the client
// reaches YouTube through a.proxyURL (ytConfig), or the OS/env proxy when
// that is empty. An error comes back as the service gave it, for the home
// to degrade on.
func (p ytHubProvider) Feed(ctx context.Context) ([]hub.Item, error) {
	if p.y == nil || p.y.svc == nil {
		return nil, nil
	}
	page, err := p.y.svc.TopicFeed(ctx, yt.BrowseHome, "")
	if err != nil {
		return nil, err
	}
	return ytHubItems(page.Items), nil
}
