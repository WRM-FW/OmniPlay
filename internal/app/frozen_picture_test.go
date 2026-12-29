package app

import (
	"slices"
	"testing"
	"time"
)

// #1511: the clock runs on while the picture stands. Each thing is tried in
// turn until pictures come again; a clock that waits for data, a window that
// draws nothing, and a video paused or seeking try none.
func TestFrozenPictureTriesInTurn1511(t *testing.T) {
	t.Parallel()
	const frame = 100 * time.Millisecond
	type phase struct {
		frames   int
		every    time.Duration // between frames of the window
		clock    time.Duration // the clock moves by, each
		pictures uint64        // new ones, each
		idle     bool          // paused, seeking, out of sight
	}
	play := phase{frames: 100, every: frame, clock: frame, pictures: 3}
	freeze := func(d time.Duration) phase { return phase{frames: int(d / frame), every: frame, clock: frame} }
	for _, tc := range []struct {
		name   string
		phases []phase
		want   []int
	}{
		{"plays", []phase{play}, nil},
		{"a short hitch", []phase{play, freeze(1500 * time.Millisecond), play}, nil},
		{"a nudge is enough", []phase{play, freeze(2100 * time.Millisecond), play}, []int{thawNudge}},
		{"freezes for good", []phase{play, freeze(30 * time.Second)}, []int{thawNudge, thawSeek, thawReopen}},
		{"freezes again later", []phase{play, freeze(2100 * time.Millisecond), play, freeze(2100 * time.Millisecond), play}, []int{thawNudge, thawNudge}},
		{"key frames only", []phase{play, freeze(2100 * time.Millisecond), {frames: 1, every: frame, clock: frame, pictures: 1}, freeze(3100 * time.Millisecond)}, []int{thawNudge, thawSeek}},
		{"waits for data", []phase{play, {frames: 300, every: frame}}, nil},
		{"window draws nothing", []phase{play, {frames: 10, every: 3 * time.Second, clock: 3 * time.Second}, play}, nil},
		{"paused or seeking", []phase{play, {frames: 300, every: frame, clock: frame, idle: true}, play}, nil},
		{"no picture yet", []phase{freeze(30 * time.Second)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f frozenPicture
			now, pos, pictures := time.Unix(1_800_000_000, 0), time.Duration(0), uint64(0)
			var got []int
			for _, ph := range tc.phases {
				for range ph.frames {
					now, pos, pictures = now.Add(ph.every), pos+ph.clock, pictures+ph.pictures
					if try := f.step(now, pos, pictures, !ph.idle); try != 0 {
						got = append(got, try)
					}
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("tried %v, want %v", got, tc.want)
			}
		})
	}
}

