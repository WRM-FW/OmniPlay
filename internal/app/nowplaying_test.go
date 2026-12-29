package app

import (
	"github.com/egoist/mygo"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// fakeNowPlaying stands for the system's media controls (mygo.NowPlaying).
type fakeNowPlaying struct {
	sets      []mygo.NowPlayingInfo
	playbacks []mygo.PlaybackState
	clears    int
	handlers  map[int]func(mygo.MediaCommand, time.Duration)
	nextID    int
}

func newFakeNowPlaying() *fakeNowPlaying {
	return &fakeNowPlaying{handlers: map[int]func(mygo.MediaCommand, time.Duration){}}
}

func (f *fakeNowPlaying) Set(info mygo.NowPlayingInfo) { f.sets = append(f.sets, info) }
func (f *fakeNowPlaying) SetPlayback(s mygo.PlaybackState, _ time.Duration) {
	f.playbacks = append(f.playbacks, s)
}
func (f *fakeNowPlaying) Clear() { f.clears++ }
func (f *fakeNowPlaying) OnCommand(fn func(mygo.MediaCommand, time.Duration)) func() {
	id := f.nextID
	f.nextID++
	f.handlers[id] = fn
	return func() { delete(f.handlers, id) }
}

// press sends a media key, as the system does to each handler.
func (f *fakeNowPlaying) press(t *testing.T, cmd mygo.MediaCommand, pos time.Duration) {
	t.Helper()
	if len(f.handlers) != 1 {
		t.Fatalf("media key %v with %d command handlers, want 1", cmd, len(f.handlers))
	}
	for _, fn := range f.handlers {
		fn(cmd, pos)
	}
}

func (f *fakeNowPlaying) last(t *testing.T) mygo.NowPlayingInfo {
	t.Helper()
	if len(f.sets) == 0 {
		t.Fatal("nothing shown in the system's media controls")
	}
	return f.sets[len(f.sets)-1]
}

func hasCommands(c, want mygo.MediaCommand) bool { return c&want == want }

func TestNowPlayingDouyinFeed(t *testing.T) {
	t.Parallel()
	p := stub("推荐", 2)
	p.list[0].v.Desc, p.list[0].v.Duration = "第一条 #话题\n换行", time.Minute
	p.list[1].v.Desc, p.list[1].v.Author = "第二条", "另一位"
	ready(t, p.list[0])
	ready(t, p.list[1])
	host := newFakeNowPlaying()
	a := withRoots(&app{pages: []*page{p}})
	a.nowPlaying.host = host
	clock := time.Now()
	a.now = func() time.Time { return clock }
	tt := newTester(a)
	tt.Frame()
	tt.Frame()
	tt.Frame()

	info := host.last(t)
	if len(host.sets) != 1 || len(host.playbacks) != 0 {
		t.Fatalf("frames with nothing changed told the system again: sets=%d playbacks=%d", len(host.sets), len(host.playbacks))
	}
	if info.Title != "第一条 #话题 换行" || info.Artist != "作者" || info.Album != a.modeTitle(modeDouyin) || info.State != mygo.PlaybackPlaying || info.Duration != time.Minute {
		t.Fatalf("shown %+v", info)
	}
	if !hasCommands(info.Commands, mygo.MediaPlay|mygo.MediaPause|mygo.MediaNext|mygo.MediaPrevious|mygo.MediaSeek) || info.Commands&mygo.MediaStop != 0 {
		t.Fatalf("commands = %b", info.Commands)
	}

	host.press(t, mygo.MediaPause, 0)
	if !a.paused || host.playbacks[len(host.playbacks)-1] != mygo.PlaybackPaused {
		t.Fatalf("pause key: paused=%v playbacks=%v", a.paused, host.playbacks)
	}
	host.press(t, mygo.MediaPause, 0) // paused already: nothing to do
	if !a.paused || len(host.playbacks) != 1 {
		t.Fatalf("second pause key: paused=%v playbacks=%v", a.paused, host.playbacks)
	}
	host.press(t, mygo.MediaPlay, 0)
	if a.paused || host.playbacks[len(host.playbacks)-1] != mygo.PlaybackPlaying {
		t.Fatalf("play key: paused=%v playbacks=%v", a.paused, host.playbacks)
	}

	host.press(t, mygo.MediaNext, 0)
	if a.cur().idx != 1 {
		t.Fatalf("next key: idx = %d, want 1", a.cur().idx)
	}
	clock = clock.Add(nowPlayingSettle)
	a.syncNowPlaying()
	if info := host.last(t); info.Title != "第二条" || info.Artist != "另一位" {
		t.Fatalf("after next: %+v", info)
	}

	// 老板键 hides the app from the system's controls, and gives the keys back.
	a.bossHidden = true
	a.syncNowPlaying()
	if host.clears != 1 || len(host.handlers) != 0 {
		t.Fatalf("boss key: clears=%d handlers=%d", host.clears, len(host.handlers))
	}
	a.bossHidden = false
	tt.Frame()
	if len(host.handlers) != 1 || host.last(t).Title != "第二条" {
		t.Fatalf("back from boss key: handlers=%d shown=%+v", len(host.handlers), host.last(t))
	}
}

// Videos swiped past are not told to the system, which passes each on to a
// Bluetooth speaker; the one the user stays on is, once (#1613).
func TestNowPlayingTellsOnlyTheVideoStayedOn(t *testing.T) {
	t.Parallel()
	p := stub("推荐", 5)
	for i, s := range p.list {
		s.v.Desc = "视频" + string(rune('A'+i))
		ready(t, s)
	}
	host := newFakeNowPlaying()
	a := withRoots(&app{pages: []*page{p}})
	a.nowPlaying.host = host
	clock := time.Now()
	a.now = func() time.Time { return clock }
	tt := newTester(a)
	tt.Frame()
	for range 4 {
		a.lastNav = time.Time{} // step takes one in 0.4 s
		a.step(1)
		tt.Frame()
		clock = clock.Add(nowPlayingSettle / 2)
		tt.Frame()
	}
	if len(host.sets) != 1 || host.last(t).Title != "视频A" {
		t.Fatalf("while swiping: %d told, last %q", len(host.sets), host.last(t).Title)
	}
	clock = clock.Add(nowPlayingSettle / 2)
	tt.Frame()
	tt.Frame()
	if len(host.sets) != 2 || host.last(t).Title != "视频E" {
		t.Fatalf("after staying: %d told, last %q", len(host.sets), host.last(t).Title)
	}
}

func TestNowPlayingText(t *testing.T) {
	t.Parallel()
	if got := nowPlayingText(" 一\x00二\r\n三\u0085四\xff 😀 ", 240); got != "一 二 三 四 😀" {
		t.Errorf("control characters: %q", got)
	}
	for _, s := range []string{strings.Repeat("长", 3000), strings.Repeat("a😀", 500), strings.Repeat("👨‍👩‍👧", 100)} {
		got := nowPlayingText(s, nowPlayingTitleMax)
		if len(got) > nowPlayingTitleMax || len(got) < nowPlayingTitleMax-30 || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
			t.Errorf("cut to %d bytes: %q", len(got), got)
		}
	}
}

func TestNowPlayingJumped(t *testing.T) {
	t.Parallel()
	start := time.Now()
	n := nowPlayingShown{meta: nowPlayingMeta{dur: 10 * time.Second, rate: 1}, state: mygo.PlaybackPlaying, since: start}
	at := start.Add(23 * time.Second) // twice round, and 3 s in
	for _, tc := range []struct {
		pos         time.Duration
		loops, want bool
	}{
		{3 * time.Second, true, false},
		{3 * time.Second, false, true},
		{8 * time.Second, true, true}, // sought
	} {
		if got := n.jumped(tc.pos, at, tc.loops); got != tc.want {
			t.Errorf("at %v, loops %v: jumped = %v", tc.pos, tc.loops, got)
		}
	}
}

func TestNowPlayingSystemMediaControlsCanBeDisabledAndRestored(t *testing.T) {
	t.Parallel()
	p := stub("推荐", 2)
	p.list[0].v.Desc, p.list[1].v.Desc = "第一条", "第二条"
	ready(t, p.list[0])
	ready(t, p.list[1])
	host := newFakeNowPlaying()
	a := withRoots(&app{pages: []*page{p}})
	a.nowPlaying.host = host
	tt := newTester(a)
	tt.Frame()
	if len(host.handlers) != 1 || len(host.sets) != 1 {
		t.Fatalf("default media controls: handlers=%d sets=%d, want one each", len(host.handlers), len(host.sets))
	}

	a.setSystemMediaControls(false)
	if len(host.handlers) != 0 || host.clears != 1 {
		t.Fatalf("disabling media controls: handlers=%d clears=%d, want 0 and 1", len(host.handlers), host.clears)
	}
	sets := len(host.sets)
	a.step(1)
	tt.Frame()
	if len(host.sets) != sets || len(host.handlers) != 0 || host.clears != 1 {
		t.Fatalf("media controls while disabled: handlers=%d clears=%d sets=%d", len(host.handlers), host.clears, len(host.sets))
	}

	a.setSystemMediaControls(true)
	if len(host.handlers) != 1 || len(host.sets) != sets+1 || host.last(t).Title != "第二条" {
		t.Fatalf("restoring media controls: handlers=%d sets=%d last=%+v", len(host.handlers), len(host.sets), host.last(t))
	}
}

// noCommands is the system's media controls less their commands: a handler
// registered there would stay for good, and keep every test's app in memory.
type noCommands struct{ *mygo.NowPlayingModule }

func (noCommands) OnCommand(func(mygo.MediaCommand, time.Duration)) (off func()) { return func() {} }

func init() { nowPlayingSystem = noCommands{mygo.NowPlaying} }
