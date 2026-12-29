package app

import (
	"testing"
)

func TestPlatformVolumeMemory1670(t *testing.T) {
	a := &app{mode: modeDouyin, volume: 1, platformVolumeMemory: true}
	a.setVolumeManually(0.32, false)
	if got := a.platformVolumes["douyin"]; got != 0.32 {
		t.Fatalf("Douyin memory = %v, want 0.32", got)
	}
	a.setVolume(0.8, true)
	if got := a.platformVolumes["douyin"]; got != 0.32 {
		t.Fatalf("temporary mute overwrote Douyin memory with %v", got)
	}
	a.mode = modeTikTok
	a.setVolumeManually(0.67, false)
	a.mode = modeDouyin
	a.restorePlatformVolume(modeDouyin)
	if got := a.volume; got != 0.32 {
		t.Fatalf("restored Douyin volume = %v, want 0.32", got)
	}
	a.mode = modeTikTok
	a.restorePlatformVolume(modeTikTok)
	if got := a.volume; got != 0.67 {
		t.Fatalf("restored TikTok volume = %v, want 0.67", got)
	}
}

func TestPlatformVolumeMemory1670StartupPriority(t *testing.T) {
	a := &app{
		mode:                 modeDouyin,
		volume:               1,
		startupVolPct:        50,
		platformVolumeMemory: true,
		platformVolumes:      map[string]float64{"douyin": 0.2, "tiktok": 0.73},
	}
	if got := a.initialPlatformVolume(modeDouyin, 1); got != 0.5 {
		t.Fatalf("fixed startup volume = %v, want 0.5", got)
	}
	a.startupVolPct = 0
	if got := a.initialPlatformVolume(modeTikTok, 1); got != 0.73 {
		t.Fatalf("TikTok platform volume = %v, want 0.73", got)
	}
}
