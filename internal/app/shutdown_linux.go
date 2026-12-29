//go:build linux && !android && !mydouyin_web

package app

import (
	"douyin/internal/media"
	"log"
	"time"
)

func init() {
	shutdownPlayback = func() bool {
		stopped := media.ShutdownPlayback(2 * time.Second)
		if !stopped {
			log.Print("media: timed out waiting for playback shutdown")
		}
		return stopped
	}
}
