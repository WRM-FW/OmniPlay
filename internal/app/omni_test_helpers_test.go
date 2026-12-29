package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"github.com/egoist/mygo/ui"
	"douyin/internal/bili"
	"douyin/internal/media"
	"douyin/internal/yt"
)

// Shared test helpers that used to live in the removed Hongguo / TVBox test
// files. fakeHGVideoPlayer stays as an alias: browser-tab and external-player
// tests outside this cleanup still name it.

// waitUntil runs posted work and frames until cond holds.
func waitUntil(t *testing.T, a *app, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.After(giveUp)
	for !cond() {
		select {
		case fn := <-a.posted:
			fn()
			tt.Frame()
		case <-time.After(5 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
		}
	}
}

// clickScrolledDrain clicks label, scrolling the settings list until it shows.
func clickScrolledDrain(t *testing.T, a *app, tt *ui.Tester, label string) {
	t.Helper()
	for range 120 {
		err := tt.Click(label)
		if err == nil {
			return
		}
		if msg := err.Error(); !strings.Contains(msg, "outside the window") && !strings.Contains(msg, "no visible area") {
			t.Fatal(err)
		}
		tt.Scroll(550, 200, 0, 80)
		tt.Advance(100 * time.Millisecond)
		drainFrames(a, tt, 1)
	}
	t.Fatalf("could not scroll %q into view", label)
}

// drainFrames runs posted work, then n frames.
func drainFrames(a *app, tt *ui.Tester, n int) {
	for range n {
	drain:
		for {
			select {
			case fn := <-a.posted:
				fn()
			default:
				break drain
			}
		}
		tt.Frame()
	}
}

// fakeVideoPlayer is a videoPlayer test double with a clock.
type fakeVideoPlayer struct {
	mu      sync.Mutex
	url     string
	opts    media.StreamOptions
	playing bool
	closed  bool
	err     error
	pos     time.Duration
	dur     time.Duration
	seeking bool
	volume  float64
	muted   bool
	speed   float64
	seeks   []time.Duration
}

type fakeHGVideoPlayer = fakeVideoPlayer

func (f *fakeVideoPlayer) Play() {
	f.mu.Lock()
	f.playing = true
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) Pause() {
	f.mu.Lock()
	f.playing = false
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) Playing() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.playing && !f.closed && f.err == nil
}

func (f *fakeVideoPlayer) Close() {
	f.mu.Lock()
	f.closed = true
	f.playing = false
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *fakeVideoPlayer) Err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

func (f *fakeVideoPlayer) Size() (int, int) { return 720, 1280 }

func (f *fakeVideoPlayer) Position() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pos
}

func (f *fakeVideoPlayer) Duration() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dur
}

func (f *fakeVideoPlayer) Seeking() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seeking
}

func (f *fakeVideoPlayer) Seek(t time.Duration) {
	f.mu.Lock()
	f.pos = t
	f.seeks = append(f.seeks, t)
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) seekLog() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Duration(nil), f.seeks...)
}

func (f *fakeVideoPlayer) SetVolume(v float64) {
	f.mu.Lock()
	f.volume = v
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) SetMuted(m bool) {
	f.mu.Lock()
	f.muted = m
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) SetSpeed(s float64) {
	f.mu.Lock()
	f.speed = s
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) setPos(d time.Duration) {
	f.mu.Lock()
	f.pos = d
	f.mu.Unlock()
}

func (f *fakeVideoPlayer) setErr(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

// openedStreamRecord is a stream a test opener was asked for.
type openedStreamRecord struct {
	url    string
	opts   media.StreamOptions
	player *fakeVideoPlayer
}

// stubOfflineServices fills nil mode-service factories with offline test
// fakes so tests switching modes or running hub search do not hit live
// servers.
func stubOfflineServices(a *app) {
	if a.newBiliService == nil {
		a.newBiliService = func(bili.Config) bili.Service { return &stubBiliService{} }
	}
	if a.newYTService == nil {
		a.newYTService = func(yt.Config) yt.Service { return &stubYTService{} }
	}
}

// fakeAudioPlayer is a dyMusicAudio test double.
type fakeAudioPlayer struct {
	mu       sync.Mutex
	url      string
	playing  bool
	ended    bool
	closed   bool
	muted    bool
	norm     bool
	volume   float64
	speed    float64
	position time.Duration
	duration time.Duration
	err      error
}

func newFakeAudioPlayer(url string, dur time.Duration) *fakeAudioPlayer {
	if dur <= 0 {
		dur = 10 * time.Minute
	}
	return &fakeAudioPlayer{url: url, volume: 1, speed: 1, duration: dur}
}

func (p *fakeAudioPlayer) Play() {
	p.mu.Lock()
	if !p.closed {
		p.playing = true
	}
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) Pause() {
	p.mu.Lock()
	p.playing = false
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) Seek(at time.Duration) {
	p.mu.Lock()
	p.position = max(0, at)
	p.ended = false
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) SetSpeed(rate float64) {
	p.mu.Lock()
	p.speed = rate
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) Ended() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ended
}

func (p *fakeAudioPlayer) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.closed && p.playing
}

func (p *fakeAudioPlayer) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.position
}

func (p *fakeAudioPlayer) Duration() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.duration
}

func (p *fakeAudioPlayer) SetMuted(m bool) {
	p.mu.Lock()
	p.muted = m
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) SetVolume(v float64) {
	p.mu.Lock()
	p.volume = v
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) SetLoudnessNorm(on bool) {
	p.mu.Lock()
	p.norm = on
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *fakeAudioPlayer) Close() {
	p.mu.Lock()
	p.closed = true
	p.playing = false
	p.mu.Unlock()
}

func (p *fakeAudioPlayer) setEnded(v bool) {
	p.mu.Lock()
	p.ended = v
	if v {
		p.playing = false
	}
	p.mu.Unlock()
}

// fakeAudioTracker opens fakeAudioPlayers and remembers them.
type fakeAudioTracker struct {
	mu      sync.Mutex
	players []*fakeAudioPlayer
}

func (tr *fakeAudioTracker) open(_ context.Context, rawURL string, _ media.StreamOptions) (dyMusicAudio, error) {
	p := newFakeAudioPlayer(rawURL, 600*time.Second)
	tr.mu.Lock()
	tr.players = append(tr.players, p)
	tr.mu.Unlock()
	return p, nil
}

func (tr *fakeAudioTracker) last() *fakeAudioPlayer {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if len(tr.players) == 0 {
		return nil
	}
	return tr.players[len(tr.players)-1]
}
