package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"douyin/internal/netproxy"
	"douyin/internal/yt"
)

// A link to one of the four platforms may show what it leads to under the
// text, by its title and picture. Any other link stays a link: a stranger
// wrote it, and asking its host for a preview would tell that host who
// opened the post.

// embedPages are the platforms whose pages give a title and a picture to a
// plain request. YouTube and TikTok answer oEmbed instead; Douyin gives
// neither, so its links stay links.
var embedPages = []string{"bilibili.com"}

const (
	linkEmbedTimeout  = 12 * time.Second
	linkEmbedRetry    = 5 * time.Minute // before one that failed is asked for again
	linkEmbedsKept    = 300
	linkEmbedMaxBytes = 1 << 20

	// linkEmbedUserAgent is what a preview request calls itself; the
	// platforms answer a browser's name and refuse a library's.
	linkEmbedUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// linkCard is what a previewed link shows.
type linkCard struct {
	Kind        string
	URL         string
	Domain      string
	Title       string
	Description string
	ImageURL    string
	ImageAspect float64
}

// linkEmbed is what one link shows: its card, or nothing while it loads and
// when there is nothing to show.
type linkEmbed struct {
	page *linkCard
	at   time.Time
	busy bool
}

func (e *linkEmbed) ready() bool { return e.page != nil }

// linkEmbed is what raw shows, asked for the first time it is needed.
func (a *app) linkEmbed(raw string) *linkEmbed {
	e := a.linkEmbeds[raw]
	if e != nil && (e.busy || e.ready() || time.Since(e.at) < linkEmbedRetry) {
		return e
	}
	load := a.linkEmbedLoader(raw)
	e = &linkEmbed{at: time.Now(), busy: load != nil}
	if a.linkEmbeds == nil || len(a.linkEmbeds) >= linkEmbedsKept {
		a.linkEmbeds = map[string]*linkEmbed{}
	}
	a.linkEmbeds[raw] = e
	if load == nil {
		return e
	}
	if a.linkEmbedSlots == nil {
		a.linkEmbedSlots = make(chan struct{}, 3)
	}
	slots := a.linkEmbedSlots
	go func() {
		slots <- struct{}{}
		ctx, cancel := context.WithTimeout(context.Background(), linkEmbedTimeout)
		page, err := load(ctx)
		cancel()
		<-slots
		a.post(func() {
			e.busy, e.at = false, time.Now()
			if err == nil {
				e.page = page
			}
		})
	}()
	return e
}

type linkEmbedLoad func(context.Context) (*linkCard, error)

func (a *app) linkEmbedLoader(raw string) linkEmbedLoad {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	page := func(read func(context.Context, *http.Client) (*linkCard, error)) linkEmbedLoad {
		client := a.linkEmbedClient()
		return func(ctx context.Context) (*linkCard, error) {
			card, err := read(ctx, client)
			if err != nil {
				return nil, err
			}
			card.Kind, card.URL, card.Domain = "link", raw, strings.TrimPrefix(host, "www.")
			return card, nil
		}
	}
	oembed := func(endpoint, link string) linkEmbedLoad {
		return page(func(ctx context.Context, c *http.Client) (*linkCard, error) {
			return readOEmbed(ctx, c, endpoint+"?format=json&url="+url.QueryEscape(link))
		})
	}
	switch {
	case embedHost(host, []string{"youtube.com", "youtu.be"}):
		id := yt.ExtractVideoID(raw)
		if id == "" {
			return nil
		}
		return oembed("https://www.youtube.com/oembed", "https://www.youtube.com/watch?v="+id)
	case embedHost(host, []string{"tiktok.com"}) && strings.Contains(u.Path, "/video/"):
		return oembed("https://www.tiktok.com/oembed", raw)
	case embedHost(host, embedPages) && strings.Trim(u.Path, "/") != "":
		return page(func(ctx context.Context, c *http.Client) (*linkCard, error) {
			return readPagePreview(ctx, c, raw)
		})
	}
	return nil
}

func embedHost(host string, sites []string) bool {
	return slices.ContainsFunc(sites, func(site string) bool { return hostMatchesDomain(host, site) })
}

// embedRedirectHosts are where a preview request may be sent on: the page
// platforms, and the oEmbed endpoints' own hosts.
var embedRedirectHosts = []string{"bilibili.com", "youtube.com", "tiktok.com"}

func (a *app) linkEmbedClient() *http.Client {
	tr := a.linkEmbedTransport
	if tr == nil {
		var res netproxy.Resolver
		_ = res.Set(strings.TrimSpace(a.proxyURL))
		t := netproxy.NewTransport(res.Proxy)
		t.DisableKeepAlives = true // a client a link
		tr = t
	}
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !embedHost(strings.ToLower(req.URL.Hostname()), embedRedirectHosts) {
			return errors.New("link embed: redirected elsewhere")
		}
		return nil
	}}
}

func embedGet(ctx context.Context, c *http.Client, link string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", linkEmbedUserAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("link embed: HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func readOEmbed(ctx context.Context, c *http.Client, link string) (*linkCard, error) {
	resp, err := embedGet(ctx, c, link)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var o struct {
		Title        string `json:"title"`
		AuthorName   string `json:"author_name"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, linkEmbedMaxBytes)).Decode(&o); err != nil {
		return nil, err
	}
	if o.Title == "" {
		return nil, errors.New("link embed: no title")
	}
	return &linkCard{Title: o.Title, Description: o.AuthorName, ImageURL: o.ThumbnailURL, ImageAspect: 16.0 / 9}, nil
}

// readPagePreview reads the Open Graph tags in a page's head.
func readPagePreview(ctx context.Context, c *http.Client, link string) (*linkCard, error) {
	resp, err := embedGet(ctx, c, link)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	tags := map[string]string{}
	z := html.NewTokenizer(io.LimitReader(resp.Body, linkEmbedMaxBytes))
read:
	for {
		switch z.Next() {
		case html.ErrorToken:
			break read
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == "body" {
				break read
			}
			if t.Data != "meta" {
				continue
			}
			var name, content string
			for _, at := range t.Attr {
				switch at.Key {
				case "property", "name":
					name = strings.ToLower(at.Val)
				case "content":
					content = strings.TrimSpace(at.Val)
				}
			}
			if tags[name] == "" {
				tags[name] = content
			}
		}
	}
	card := &linkCard{
		Title:       tags["og:title"],
		Description: browserFirstNonEmpty(tags["og:description"], tags["description"]),
	}
	if card.Title == "" {
		return nil, errors.New("link embed: no title")
	}
	if img, err := resp.Request.URL.Parse(tags["og:image"]); err == nil && tags["og:image"] != "" {
		card.ImageURL = img.String()
	}
	return card, nil
}
